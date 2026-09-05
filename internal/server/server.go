package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"

	"gsender/internal/progress"
)

// Payload representa el formato JSON requerido por la API de PS4 Remote Package Installer.
type Payload struct {
	Type     string   `json:"type"`
	Packages []string `json:"packages"`
}

// ParseRangeStart extrae el byte de inicio de una cabecera HTTP "Range: bytes=start-end".
func ParseRangeStart(rangeHeader string) int64 {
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

// ProgressResponseWriter envuelve http.ResponseWriter para contabilizar los bytes enviados al cliente.
type ProgressResponseWriter struct {
	http.ResponseWriter
	OnWrite func(n int)
}

// Write escribe los datos al ResponseWriter original y notifica el número de bytes.
func (w *ProgressResponseWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	if n > 0 && w.OnWrite != nil {
		w.OnWrite(n)
	}
	return n, err
}

// Flush implementa http.Flusher si el ResponseWriter subyacente lo soporta.
func (w *ProgressResponseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// NewFileHandler crea un handler HTTP que sirve el archivo .pkg rastreando bytes transferidos.
func NewFileHandler(fileDir, baseFile string, tracker *progress.ProgressTracker) http.Handler {
	fileServer := http.FileServer(http.Dir(fileDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqFile := strings.TrimPrefix(r.URL.Path, "/")
		if reqFile == baseFile {
			startOffset := ParseRangeStart(r.Header.Get("Range"))
			var reqTransferred atomic.Int64
			tracker.UpdateBytes(startOffset)

			pw := &ProgressResponseWriter{
				ResponseWriter: w,
				OnWrite: func(n int) {
					written := reqTransferred.Add(int64(n))
					tracker.UpdateBytes(startOffset + written)
				},
			}
			fileServer.ServeHTTP(pw, r)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}

// SendInstallRequest envía la orden POST a la API de la PS4 para iniciar la instalación.
func SendInstallRequest(ps4IP, pkgURL string) error {
	targetURL := fmt.Sprintf("http://%s:12800/api/install", ps4IP)

	payload := Payload{
		Type:     "direct",
		Packages: []string{pkgURL},
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("error al serializar payload: %w", err)
	}

	resp, err := http.Post(targetURL, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("error de conexión con la PS4: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("error HTTP %d de la consola: %s", resp.StatusCode, string(body))
	}

	return nil
}
