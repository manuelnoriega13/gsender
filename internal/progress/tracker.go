package progress

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// StatusSnapshot contiene una instantánea del estado de transferencia para APIs y Web UI.
type StatusSnapshot struct {
	TotalBytes       int64   `json:"total_bytes"`
	CurrentBytes     int64   `json:"current_bytes"`
	Percentage       float64 `json:"percentage"`
	SpeedBytesPerSec int64   `json:"speed_bytes_per_sec"`
	SpeedFormatted   string  `json:"speed_formatted"`
	ETAFormatted     string  `json:"eta_formatted"`
	IsStarted        bool    `json:"is_started"`
	IsCompleted      bool    `json:"is_completed"`
}

// ProgressTracker gestiona el seguimiento del progreso de transferencia en tiempo real.
type ProgressTracker struct {
	totalSize    int64
	currentBytes atomic.Int64
	started      atomic.Bool
	completed    atomic.Bool
	stopChan     chan struct{}
	wg           sync.WaitGroup

	mu        sync.Mutex
	lastBytes int64
	lastTime  time.Time
	speedEMA  float64
}

// NewProgressTracker inicializa un nuevo rastreador con el tamaño total esperado.
func NewProgressTracker(totalSize int64) *ProgressTracker {
	return &ProgressTracker{
		totalSize: totalSize,
		stopChan:  make(chan struct{}),
		lastTime:  time.Now(),
	}
}

// UpdateBytes actualiza los bytes transferidos de forma monótona ascendente.
func (pt *ProgressTracker) UpdateBytes(bytesSent int64) {
	if bytesSent > 0 && !pt.started.Load() {
		pt.started.Store(true)
	}
	for {
		cur := pt.currentBytes.Load()
		if bytesSent <= cur {
			break
		}
		if pt.currentBytes.CompareAndSwap(cur, bytesSent) {
			break
		}
	}
	if pt.totalSize > 0 && pt.currentBytes.Load() >= pt.totalSize {
		pt.completed.Store(true)
	}
}

// TotalBytes retorna el tamaño total asignado.
func (pt *ProgressTracker) TotalBytes() int64 {
	return pt.totalSize
}

// CurrentBytes retorna los bytes transferidos actualmente.
func (pt *ProgressTracker) CurrentBytes() int64 {
	return pt.currentBytes.Load()
}

// IsStarted indica si la transferencia ha comenzado.
func (pt *ProgressTracker) IsStarted() bool {
	return pt.started.Load()
}

// IsCompleted indica si la transferencia ha finalizado.
func (pt *ProgressTracker) IsCompleted() bool {
	return pt.completed.Load() || (pt.totalSize > 0 && pt.currentBytes.Load() >= pt.totalSize)
}

// SetCompleted marca manualmente el estado de completado.
func (pt *ProgressTracker) SetCompleted(c bool) {
	pt.completed.Store(c)
}

// Snapshot genera una captura instantánea con velocidad, porcentaje y ETA calculados.
func (pt *ProgressTracker) Snapshot() StatusSnapshot {
	cur := pt.currentBytes.Load()
	started := pt.started.Load()
	completed := pt.completed.Load() || (pt.totalSize > 0 && cur >= pt.totalSize)

	pt.mu.Lock()
	now := time.Now()
	if !pt.lastTime.IsZero() {
		elapsed := now.Sub(pt.lastTime).Seconds()
		if elapsed >= 0.2 {
			instantSpeed := float64(cur-pt.lastBytes) / elapsed
			if instantSpeed < 0 {
				instantSpeed = 0
			}
			if pt.speedEMA == 0 {
				pt.speedEMA = instantSpeed
			} else {
				pt.speedEMA = 0.7*pt.speedEMA + 0.3*instantSpeed
			}
			pt.lastBytes = cur
			pt.lastTime = now
		}
	} else {
		pt.lastBytes = cur
		pt.lastTime = now
	}
	speed := pt.speedEMA
	pt.mu.Unlock()

	var percent float64 = 0
	if pt.totalSize > 0 {
		percent = float64(cur) / float64(pt.totalSize) * 100
		if percent > 100 {
			percent = 100
		}
	}

	etaStr := "--"
	if speed > 1024 && cur < pt.totalSize {
		remBytes := pt.totalSize - cur
		remSecs := float64(remBytes) / speed
		etaStr = FormatDuration(time.Duration(remSecs) * time.Second)
	} else if cur >= pt.totalSize {
		etaStr = "0s"
	}

	return StatusSnapshot{
		TotalBytes:       pt.totalSize,
		CurrentBytes:     cur,
		Percentage:       percent,
		SpeedBytesPerSec: int64(speed),
		SpeedFormatted:   FormatBytes(int64(speed)) + "/s",
		ETAFormatted:     etaStr,
		IsStarted:        started,
		IsCompleted:      completed,
	}
}

// StartDisplay arranca una goroutine para refrescar la barra de progreso en terminal cada 500 ms.
func (pt *ProgressTracker) StartDisplay() {
	pt.wg.Add(1)
	go func() {
		defer pt.wg.Done()
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-pt.stopChan:
				return
			case <-ticker.C:
				if pt.completed.Load() {
					continue
				}

				if !pt.started.Load() {
					fmt.Print("\r\033[K[⌛] Esperando que la PS4 inicie la descarga...")
					continue
				}

				snap := pt.Snapshot()

				bar := RenderProgressBar(snap.Percentage, 25)
				fmt.Printf("\r\033[K[%s] %5.1f%% | %s / %s | %s | Restante: %s",
					bar,
					snap.Percentage,
					FormatBytes(snap.CurrentBytes),
					FormatBytes(snap.TotalBytes),
					snap.SpeedFormatted,
					snap.ETAFormatted,
				)

				if snap.CurrentBytes >= pt.totalSize && !pt.completed.Load() {
					pt.completed.Store(true)
					fmt.Printf("\n\n[✓] ¡Transferencia completada al 100%% (%s)!\n", FormatBytes(pt.totalSize))
					fmt.Println("[i] La consola está finalizando la instalación. Revisa tu TV.")
					fmt.Println("    Presiona 'Enter' para apagar el servidor y salir.")
				}
			}
		}
	}()
}

// Stop finaliza de manera ordenada la goroutine de visualización.
func (pt *ProgressTracker) Stop() {
	select {
	case <-pt.stopChan:
	default:
		close(pt.stopChan)
	}
	pt.wg.Wait()
}
