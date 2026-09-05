package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	PS4IP   string `json:"ps4_ip"`
	LocalIP string `json:"local_ip"`
}

type Payload struct {
	Type     string   `json:"type"`
	Packages []string `json:"packages"`
}

func getConfigPath() string {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return ".gsender.json"
	}
	return filepath.Join(homeDir, ".gsender.json")
}

func loadConfig() (Config, error) {
	var c Config
	data, err := os.ReadFile(getConfigPath())
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(data, &c)
	return c, err
}

func saveConfig(c Config) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(getConfigPath(), data, 0644)
}

func formatBytes(b int64) string {
	if b <= 0 {
		return "0 B"
	}
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

func formatDuration(d time.Duration) string {
	if d <= 0 {
		return "0s"
	}
	d = d.Round(time.Second)
	h := d / time.Hour
	d -= h * time.Hour
	m := d / time.Minute
	d -= m * time.Minute
	s := d / time.Second

	if h > 0 {
		return fmt.Sprintf("%dh %dm %ds", h, m, s)
	}
	if m > 0 {
		return fmt.Sprintf("%dm %ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

func renderProgressBar(percent float64, width int) string {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	filled := int(percent / 100 * float64(width))
	empty := width - filled
	return strings.Repeat("█", filled) + strings.Repeat("░", empty)
}

func parseRangeStart(rangeHeader string) int64 {
	if rangeHeader == "" || !strings.HasPrefix(rangeHeader, "bytes=") {
		return 0
	}
	bytesSpec := strings.TrimPrefix(rangeHeader, "bytes=")
	parts := strings.Split(bytesSpec, ",")
	firstRange := strings.TrimSpace(parts[0])
	rangeParts := strings.Split(firstRange, "-")
	if len(rangeParts) > 0 && rangeParts[0] != "" {
		start, err := strconv.ParseInt(rangeParts[0], 10, 64)
		if err == nil && start >= 0 {
			return start
		}
	}
	return 0
}

type progressResponseWriter struct {
	http.ResponseWriter
	onWrite func(n int)
}

func (w *progressResponseWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	if n > 0 && w.onWrite != nil {
		w.onWrite(n)
	}
	return n, err
}

func (w *progressResponseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

type ProgressTracker struct {
	totalSize    int64
	currentBytes atomic.Int64
	started      atomic.Bool
	completed    atomic.Bool
	stopChan     chan struct{}
	wg           sync.WaitGroup
}

func NewProgressTracker(totalSize int64) *ProgressTracker {
	return &ProgressTracker{
		totalSize: totalSize,
		stopChan:  make(chan struct{}),
	}
}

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
					etaStr = formatDuration(time.Duration(remSecs) * time.Second)
				} else if cur >= pt.totalSize {
					etaStr = "0s"
				}

				bar := renderProgressBar(percent, 25)
				fmt.Printf("\r\033[K[%s] %5.1f%% | %s / %s | %s/s | Restante: %s",
					bar,
					percent,
					formatBytes(cur),
					formatBytes(pt.totalSize),
					formatBytes(int64(speedEMA)),
					etaStr,
				)

				if cur >= pt.totalSize && !pt.completed.Load() {
					pt.completed.Store(true)
					fmt.Printf("\n\n[✓] ¡Transferencia completada al 100%% (%s)!\n", formatBytes(pt.totalSize))
					fmt.Println("[i] La consola está finalizando la instalación. Revisa tu TV.")
					fmt.Println("    Presiona 'Enter' para apagar el servidor y salir.")
				}
			}
		}
	}()
}

func (pt *ProgressTracker) Stop() {
	select {
	case <-pt.stopChan:
	default:
		close(pt.stopChan)
	}
	pt.wg.Wait()
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Uso:")
		fmt.Println("  gsender init          - Configura y guarda las IPs")
		fmt.Println("  gsender ips           - Muestra las IPs guardadas")
		fmt.Println("  gsender clear         - Borra las IPs guardadas")
		fmt.Println("  gsender <archivo.pkg> - Envía el juego a la PS4")
		os.Exit(1)
	}

	cmd := os.Args[1]

	switch cmd {
	case "init":
		reader := bufio.NewReader(os.Stdin)

		fmt.Print("Ingresa la IP de la PS4 (ej. 192.168.1.60): ")
		ps4IP, _ := reader.ReadString('\n')
		ps4IP = strings.TrimSpace(ps4IP)

		fmt.Print("Ingresa tu IP local (ej. 192.168.1.100): ")
		localIP, _ := reader.ReadString('\n')
		localIP = strings.TrimSpace(localIP)

		if ps4IP == "" || localIP == "" {
			fmt.Println("Error: Las IPs no pueden estar vacías.")
			os.Exit(1)
		}

		cfg := Config{PS4IP: ps4IP, LocalIP: localIP}
		err := saveConfig(cfg)
		if err != nil {
			fmt.Printf("Error al guardar la configuración: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("\n[✓] Configuración guardada exitosamente.")

	case "ips":
		cfg, err := loadConfig()
		if err != nil || cfg.PS4IP == "" {
			fmt.Println("[!] No hay IPs configuradas. Ejecuta 'gsender init' primero.")
		} else {
			fmt.Println("Configuración actual:")
			fmt.Printf("  - IP PS4:   %s\n", cfg.PS4IP)
			fmt.Printf("  - IP Local: %s\n", cfg.LocalIP)
		}

	case "clear":
		err := os.Remove(getConfigPath())
		if err != nil && !os.IsNotExist(err) {
			fmt.Printf("Error al borrar configuración: %v\n", err)
		} else {
			fmt.Println("[✓] IPs limpiadas de la memoria.")
		}

	default:
		filename := cmd

		// VALIDACIÓN ESTRICTA DEL ARCHIVO .PKG
		if !strings.HasSuffix(strings.ToLower(filename), ".pkg") {
			fmt.Println("Error: El archivo tiene que ser .pkg")
			os.Exit(1)
		}

		fileInfo, err := os.Stat(filename)
		if err != nil {
			fmt.Printf("Error: No se pudo acceder al archivo '%s': %v\n", filename, err)
			os.Exit(1)
		}
		if fileInfo.IsDir() {
			fmt.Printf("Error: '%s' es un directorio, debe ser un archivo .pkg\n", filename)
			os.Exit(1)
		}
		fileSize := fileInfo.Size()

		cfg, err := loadConfig()
		if err != nil || cfg.PS4IP == "" || cfg.LocalIP == "" {
			fmt.Println("Error: IPs no configuradas. Por favor, ejecuta 'gsender init' primero.")
			os.Exit(1)
		}

		// Resuelve la ruta absoluta para servir el directorio exacto
		absPath, err := filepath.Abs(filename)
		if err != nil {
			fmt.Printf("Error al resolver la ruta del archivo: %v\n", err)
			os.Exit(1)
		}
		fileDir := filepath.Dir(absPath)
		baseFile := filepath.Base(absPath)

		pkgURL := fmt.Sprintf("http://%s:8080/%s", cfg.LocalIP, baseFile)
		targetURL := fmt.Sprintf("http://%s:12800/api/install", cfg.PS4IP)

		tracker := NewProgressTracker(fileSize)

		fileServer := http.FileServer(http.Dir(fileDir))
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reqFile := strings.TrimPrefix(r.URL.Path, "/")
			if reqFile == baseFile {
				startOffset := parseRangeStart(r.Header.Get("Range"))
				var reqTransferred atomic.Int64
				tracker.UpdateBytes(startOffset)

				pw := &progressResponseWriter{
					ResponseWriter: w,
					onWrite: func(n int) {
						written := reqTransferred.Add(int64(n))
						tracker.UpdateBytes(startOffset + written)
					},
				}
				fileServer.ServeHTTP(pw, r)
				return
			}
			fileServer.ServeHTTP(w, r)
		})

		server := &http.Server{
			Addr:    ":8080",
			Handler: handler,
		}

		// Levantar el servidor web de Go de fondo
		go func() {
			fmt.Printf("[+] Levantando servidor interno en el puerto 8080...\n")
			fmt.Printf("[+] Sirviendo archivo: %s (%s)\n", baseFile, formatBytes(fileSize))
			if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				fmt.Printf("[!] Error en el servidor web: %v\n", err)
			}
		}()
		defer server.Close()

		// Damos 1 segundo para que el servidor escuche correctamente el puerto
		time.Sleep(1 * time.Second)

		payload := Payload{
			Type:     "direct",
			Packages: []string{pkgURL},
		}

		jsonData, _ := json.Marshal(payload)

		fmt.Printf("\n[+] Enviando orden de instalación a la PS4...\n")
		resp, err := http.Post(targetURL, "application/json", bytes.NewBuffer(jsonData))
		if err != nil {
			fmt.Printf("\n[!] Error de conexión: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()

		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode == http.StatusOK {
			fmt.Println("\n[✓] ¡Comando enviado con éxito! Revisa la pantalla de tu TV.")

			fmt.Println("\n========================================================")
			fmt.Println("⚠️  IMPORTANTE: No cierres esta terminal.")
			fmt.Println("El servidor interno está transfiriendo el archivo a la PS4.")
			fmt.Println("Presiona 'Enter' SOLAMENTE cuando la consola termine de instalar el juego.")
			fmt.Println("========================================================")

			tracker.StartDisplay()

			bufio.NewReader(os.Stdin).ReadBytes('\n')
			tracker.Stop()
			fmt.Println("\n[+] Cerrando servidor. ¡Disfruta el juego!")
		} else {
			fmt.Printf("\n[x] Error HTTP %d: %s\n", resp.StatusCode, string(body))
		}
	}
}
