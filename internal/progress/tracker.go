package progress

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// ProgressTracker gestiona el seguimiento del progreso de transferencia en tiempo real.
type ProgressTracker struct {
	totalSize    int64
	currentBytes atomic.Int64
	started      atomic.Bool
	completed    atomic.Bool
	stopChan     chan struct{}
	wg           sync.WaitGroup
}

// NewProgressTracker inicializa un nuevo rastreador con el tamaño total esperado.
func NewProgressTracker(totalSize int64) *ProgressTracker {
	return &ProgressTracker{
		totalSize: totalSize,
		stopChan:  make(chan struct{}),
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

// StartDisplay arranca una goroutine para refrescar la barra de progreso en terminal cada 500 ms.
func (pt *ProgressTracker) StartDisplay() {
	pt.wg.Add(1)
	go func() {
		defer pt.wg.Done()
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()

		var lastBytes int64 = 0
		lastTime := time.Now()
		var speedEMA float64 = 0

		for {
			select {
			case <-pt.stopChan:
				return
			case now := <-ticker.C:
				if pt.completed.Load() {
					continue
				}

				cur := pt.currentBytes.Load()
				if !pt.started.Load() {
					fmt.Print("\r\033[K[⌛] Esperando que la PS4 inicie la descarga...")
					continue
				}

				elapsed := now.Sub(lastTime).Seconds()
				if elapsed > 0 {
					instantSpeed := float64(cur-lastBytes) / elapsed
					if instantSpeed < 0 {
						instantSpeed = 0
					}
					if speedEMA == 0 {
						speedEMA = instantSpeed
					} else {
						// Suavizado EMA con factor alfa 0.3
						speedEMA = 0.7*speedEMA + 0.3*instantSpeed
					}
				}
				lastBytes = cur
				lastTime = now

				var percent float64 = 0
				if pt.totalSize > 0 {
					percent = float64(cur) / float64(pt.totalSize) * 100
					if percent > 100 {
						percent = 100
					}
				}

				etaStr := "--"
				if speedEMA > 1024 && cur < pt.totalSize {
					remBytes := pt.totalSize - cur
					remSecs := float64(remBytes) / speedEMA
					etaStr = FormatDuration(time.Duration(remSecs) * time.Second)
				} else if cur >= pt.totalSize {
					etaStr = "0s"
				}

				bar := RenderProgressBar(percent, 25)
				fmt.Printf("\r\033[K[%s] %5.1f%% | %s / %s | %s/s | Restante: %s",
					bar,
					percent,
					FormatBytes(cur),
					FormatBytes(pt.totalSize),
					FormatBytes(int64(speedEMA)),
					etaStr,
				)

				if cur >= pt.totalSize && !pt.completed.Load() {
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
