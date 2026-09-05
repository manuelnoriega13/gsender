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

// InstallResponse representa la respuesta devuelta por /api/install de RPI.
type InstallResponse struct {
	Status string `json:"status"`
	TaskID int    `json:"task_id"`
	Error  string `json:"error,omitempty"`
}

// TaskPayload es el formato para comandos de control de tareas en RPI.
type TaskPayload struct {
	TaskID int `json:"task_id"`
}

// SendInstallRequest envía la orden POST a la API de la PS4 para iniciar la instalación y retorna el task_id si está disponible.
func SendInstallRequest(ps4IP, pkgURL string) (int, error) {
	targetURL := fmt.Sprintf("http://%s:12800/api/install", ps4IP)

	payload := Payload{
		Type:     "direct",
		Packages: []string{pkgURL},
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return 0, fmt.Errorf("error al serializar payload: %w", err)
	}

	resp, err := http.Post(targetURL, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return 0, fmt.Errorf("error de conexión con la PS4: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("error HTTP %d de la consola: %s", resp.StatusCode, string(body))
	}

	var installResp InstallResponse
	if err := json.Unmarshal(body, &installResp); err == nil && installResp.TaskID > 0 {
		return installResp.TaskID, nil
	}

	return 0, nil
}

// StopTask envía la orden POST a la API /api/stop_task de la PS4 para detener la tarea activa.
func StopTask(ps4IP string, taskID int) error {
	targetURL := fmt.Sprintf("http://%s:12800/api/stop_task", ps4IP)
	payload := TaskPayload{TaskID: taskID}
	data, _ := json.Marshal(payload)

	resp, err := http.Post(targetURL, "application/json", bytes.NewBuffer(data))
	if err != nil {
		return fmt.Errorf("error al contactar PS4 para detener tarea: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("PS4 stop_task falló con código %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

// UnregisterTask envía la orden POST a la API /api/unregister_task de la PS4 para desregistrar la tarea.
func UnregisterTask(ps4IP string, taskID int) error {
	targetURL := fmt.Sprintf("http://%s:12800/api/unregister_task", ps4IP)
	payload := TaskPayload{TaskID: taskID}
	data, _ := json.Marshal(payload)

	resp, err := http.Post(targetURL, "application/json", bytes.NewBuffer(data))
	if err != nil {
		return fmt.Errorf("error al contactar PS4 para desregistrar tarea: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("PS4 unregister_task falló con código %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

// CancelTask coordina la detención y desregistro de la tarea en la PS4.
func CancelTask(ps4IP string, taskID int) error {
	if taskID <= 0 {
		return nil
	}
	_ = StopTask(ps4IP, taskID)
	return UnregisterTask(ps4IP, taskID)
}

