package web

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gsender/internal/config"
	"gsender/internal/progress"
	"gsender/internal/server"
)

//go:embed static/*
var staticFS embed.FS

// ActiveTransfer mantiene la información del archivo .pkg que se está instalando actualmente.
type ActiveTransfer struct {
	FilePath string
	FileName string
	FileSize int64
	TaskID   int
	Tracker  *progress.ProgressTracker
	Canceled atomic.Bool
}

// WebServer coordina las APIs REST, la interfaz gráfica y la descarga hacia la PS4.
type WebServer struct {
	port           string
	mu             sync.RWMutex
	activeTransfer *ActiveTransfer
}

// NewWebServer crea una nueva instancia del servidor web.
func NewWebServer(port string) *WebServer {
	return &WebServer{
		port: port,
	}
}

// Router configura y devuelve el multiplexor de rutas HTTP.
func (ws *WebServer) Router() http.Handler {
	mux := http.NewServeMux()

	// Frontend SPA embebido
	staticSub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(staticSub))
	mux.Handle("/", fileServer)

	// APIs REST
	mux.HandleFunc("/api/config", ws.handleConfig)
	mux.HandleFunc("/api/detect-ip", ws.handleDetectIP)
	mux.HandleFunc("/api/browse", ws.handleBrowse)
	mux.HandleFunc("/api/install", ws.handleInstall)
	mux.HandleFunc("/api/cancel", ws.handleCancel)
	mux.HandleFunc("/api/progress", ws.handleProgress)
	mux.HandleFunc("/api/progress-events", ws.handleProgressEvents)
	mux.HandleFunc("/api/cover", ws.handleCover)
	mux.HandleFunc("/api/cover/generic", ws.handleGenericCover)

	// Endpoint para descarga de paquetes por parte de la PS4
	mux.HandleFunc("/pkg/", ws.handlePkgDownload)

	return mux
}

// Start inicia el servidor web y queda a la espera de peticiones.
func (ws *WebServer) Start() error {
	addr := ":" + ws.port
	return http.ListenAndServe(addr, ws.Router())
}

func (ws *WebServer) handleConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method == http.MethodGet {
		cfg, _ := config.Load()
		_ = json.NewEncoder(w).Encode(cfg)
		return
	}

	if r.Method == http.MethodPost {
		var newCfg config.Config
		if err := json.NewDecoder(r.Body).Decode(&newCfg); err != nil {
			http.Error(w, `{"error":"JSON inválido"}`, http.StatusBadRequest)
			return
		}
		if newCfg.PS4IP == "" || newCfg.LocalIP == "" {
			http.Error(w, `{"error":"Las IPs no pueden estar vacías"}`, http.StatusBadRequest)
			return
		}
		if err := config.Save(newCfg); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"%v"}`, err), http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
		return
	}

	http.Error(w, `{"error":"Método no permitido"}`, http.StatusMethodNotAllowed)
}

func (ws *WebServer) handleDetectIP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	localIP := config.DetectLocalIP()
	_ = json.NewEncoder(w).Encode(map[string]string{"local_ip": localIP})
}

type BrowseItem struct {
	Name             string `json:"name"`
	Path             string `json:"path"`
	Size             int64  `json:"size,omitempty"`
	SizeFormatted    string `json:"size_formatted,omitempty"`
	ModTime          int64  `json:"mod_time,omitempty"`
	ModTimeFormatted string `json:"mod_time_formatted,omitempty"`
	TitleID          string `json:"title_id,omitempty"`
	CoverURL         string `json:"cover_url,omitempty"`
}

type BrowseResponse struct {
	CurrentPath string       `json:"current_path"`
	ParentPath  string       `json:"parent_path"`
	Directories []BrowseItem `json:"directories"`
	Files       []BrowseItem `json:"files"`
	Error       string       `json:"error,omitempty"`
}

func (ws *WebServer) handleBrowse(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	target := r.URL.Query().Get("path")

	homeDir, _ := os.UserHomeDir()
	cwd, _ := os.Getwd()

	switch target {
	case "", "__cwd":
		target = cwd
	case "__home":
		target = homeDir
	case "__downloads":
		target = filepath.Join(homeDir, "Downloads")
	}

	absPath, err := filepath.Abs(target)
	if err != nil {
		_ = json.NewEncoder(w).Encode(BrowseResponse{Error: "Ruta inválida: " + err.Error()})
		return
	}

	entries, err := os.ReadDir(absPath)
	if err != nil {
		_ = json.NewEncoder(w).Encode(BrowseResponse{Error: "No se puede leer la carpeta: " + err.Error()})
		return
	}

	parent := filepath.Dir(absPath)
	if parent == absPath {
		parent = ""
	}

	var dirs []BrowseItem
	var files []BrowseItem

	for _, entry := range entries {
		name := entry.Name()
		// Ignorar archivos y carpetas ocultas
		if strings.HasPrefix(name, ".") {
			continue
		}

		fullPath := filepath.Join(absPath, name)

		if entry.IsDir() {
			dirs = append(dirs, BrowseItem{
				Name: name,
				Path: fullPath,
			})
		} else if strings.HasSuffix(strings.ToLower(name), ".pkg") {
			info, err := entry.Info()
			var size int64 = 0
			var modTime int64 = 0
			var modTimeFormatted string = ""
			if err == nil {
				size = info.Size()
				modTime = info.ModTime().Unix()
				modTimeFormatted = info.ModTime().Format("2006-01-02 15:04")
			}

			titleID := ExtractTitleID(name)
			coverURL := "/api/cover/generic"
			if titleID != "" {
				coverURL = "/api/cover?cusa=" + titleID
				// Pre-cargar carátula en segundo plano si no existe en caché
				go func(id string) {
					_, _ = GetOrFetchCover(id)
				}(titleID)
			}

			files = append(files, BrowseItem{
				Name:             name,
				Path:             fullPath,
				Size:             size,
				SizeFormatted:    progress.FormatBytes(size),
				ModTime:          modTime,
				ModTimeFormatted: modTimeFormatted,
				TitleID:          titleID,
				CoverURL:         coverURL,
			})
		}
	}

	resp := BrowseResponse{
		CurrentPath: absPath,
		ParentPath:  parent,
		Directories: dirs,
		Files:       files,
	}
	_ = json.NewEncoder(w).Encode(resp)
}

type InstallRequest struct {
	FilePath string `json:"filepath"`
}

func (ws *WebServer) handleInstall(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Método no permitido"}`, http.StatusMethodNotAllowed)
		return
	}

	var req InstallRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"JSON inválido"}`, http.StatusBadRequest)
		return
	}

	ws.mu.Lock()
	if ws.activeTransfer != nil && ws.activeTransfer.Tracker != nil &&
		!ws.activeTransfer.Canceled.Load() && !ws.activeTransfer.Tracker.IsCompleted() {
		currentName := ws.activeTransfer.FileName
		ws.mu.Unlock()
		http.Error(w, fmt.Sprintf(`{"error":"Ya se está instalando '%s'. Debes esperar a que termine o cancelarla antes de iniciar otra."}`, currentName), http.StatusConflict)
		return
	}
	ws.mu.Unlock()

	if !strings.HasSuffix(strings.ToLower(req.FilePath), ".pkg") {
		http.Error(w, `{"error":"El archivo debe tener extensión .pkg"}`, http.StatusBadRequest)
		return
	}

	fileInfo, err := os.Stat(req.FilePath)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"No se puede abrir el archivo: %v"}`, err), http.StatusBadRequest)
		return
	}
	if fileInfo.IsDir() {
		http.Error(w, `{"error":"La ruta corresponde a un directorio"}`, http.StatusBadRequest)
		return
	}

	cfg, err := config.Load()
	if err != nil || cfg.PS4IP == "" || cfg.LocalIP == "" {
		http.Error(w, `{"error":"IPs no configuradas. Por favor configúralas antes de iniciar"}`, http.StatusBadRequest)
		return
	}

	absPath, err := filepath.Abs(req.FilePath)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"Error al resolver ruta: %v"}`, err), http.StatusInternalServerError)
		return
	}

	baseFile := filepath.Base(absPath)
	fileSize := fileInfo.Size()

	tracker := progress.NewProgressTracker(fileSize)

	ws.mu.Lock()
	if ws.activeTransfer != nil && ws.activeTransfer.Tracker != nil &&
		!ws.activeTransfer.Canceled.Load() && !ws.activeTransfer.Tracker.IsCompleted() {
		currentName := ws.activeTransfer.FileName
		ws.mu.Unlock()
		http.Error(w, fmt.Sprintf(`{"error":"Ya se está instalando '%s'. Debes esperar a que termine o cancelarla antes de iniciar otra."}`, currentName), http.StatusConflict)
		return
	}

	ws.activeTransfer = &ActiveTransfer{
		FilePath: absPath,
		FileName: baseFile,
		FileSize: fileSize,
		Tracker:  tracker,
	}
	ws.mu.Unlock()

	// URL accesible desde la PS4
	escapedName := url.PathEscape(baseFile)
	pkgURL := fmt.Sprintf("http://%s:%s/pkg/%s", cfg.LocalIP, ws.port, escapedName)

	// Enviar comando a la PS4
	taskID, err := server.SendInstallRequest(cfg.PS4IP, pkgURL)
	if err != nil {
		ws.mu.Lock()
		ws.activeTransfer = nil
		ws.mu.Unlock()
		http.Error(w, fmt.Sprintf(`{"error":"Error de comunicación con la PS4: %v"}`, err), http.StatusBadGateway)
		return
	}

	ws.mu.Lock()
	if ws.activeTransfer != nil {
		ws.activeTransfer.TaskID = taskID
	}
	ws.mu.Unlock()

	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": true,
		"message": "Orden de instalación enviada a la PS4 exitosamente",
		"task_id": taskID,
		"pkg_url": pkgURL,
	})
}

func (ws *WebServer) handleCancel(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Método no permitido"}`, http.StatusMethodNotAllowed)
		return
	}

	ws.mu.Lock()
	active := ws.activeTransfer
	ws.mu.Unlock()

	if active == nil {
		http.Error(w, `{"error":"No hay ninguna transferencia activa para cancelar"}`, http.StatusBadRequest)
		return
	}

	active.Canceled.Store(true)

	cfg, _ := config.Load()
	if active.TaskID > 0 && cfg.PS4IP != "" {
		_ = server.CancelTask(cfg.PS4IP, active.TaskID)
	}

	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": true,
		"message": "Instalación cancelada correctamente en la PS4",
	})
}

type ProgressPayload struct {
	HasActiveTransfer    bool    `json:"has_active_transfer"`
	FileName             string  `json:"filename,omitempty"`
	TaskID               int     `json:"task_id,omitempty"`
	TotalFormatted       string  `json:"total_formatted,omitempty"`
	TransferredFormatted string  `json:"transferred_formatted,omitempty"`
	Percentage           float64 `json:"percentage"`
	SpeedFormatted       string  `json:"speed_formatted,omitempty"`
	ETAFormatted         string  `json:"eta_formatted,omitempty"`
	IsStarted            bool    `json:"is_started"`
	IsCompleted          bool    `json:"is_completed"`
	IsCanceled           bool    `json:"is_canceled"`
}

func (ws *WebServer) getProgressPayload() ProgressPayload {
	ws.mu.RLock()
	active := ws.activeTransfer
	ws.mu.RUnlock()

	if active == nil || active.Tracker == nil {
		return ProgressPayload{HasActiveTransfer: false}
	}

	isCanceled := active.Canceled.Load()
	snap := active.Tracker.Snapshot()
	return ProgressPayload{
		HasActiveTransfer:    true,
		FileName:             active.FileName,
		TaskID:               active.TaskID,
		TotalFormatted:       progress.FormatBytes(snap.TotalBytes),
		TransferredFormatted: progress.FormatBytes(snap.CurrentBytes),
		Percentage:           snap.Percentage,
		SpeedFormatted:       snap.SpeedFormatted,
		ETAFormatted:         snap.ETAFormatted,
		IsStarted:            snap.IsStarted,
		IsCompleted:          snap.IsCompleted,
		IsCanceled:           isCanceled,
	}
}

func (ws *WebServer) handleProgress(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ws.getProgressPayload())
}

func (ws *WebServer) handleProgressEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming no soportado", http.StatusInternalServerError)
		return
	}

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			payload := ws.getProgressPayload()
			data, _ := json.Marshal(payload)
			_, err := fmt.Fprintf(w, "data: %s\n\n", data)
			if err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (ws *WebServer) handlePkgDownload(w http.ResponseWriter, r *http.Request) {
	ws.mu.RLock()
	active := ws.activeTransfer
	ws.mu.RUnlock()

	if active == nil || active.Tracker == nil || active.Canceled.Load() {
		http.Error(w, "No hay ningún paquete activo para descargar", http.StatusNotFound)
		return
	}

	startOffset := server.ParseRangeStart(r.Header.Get("Range"))
	var reqTransferred atomic.Int64
	active.Tracker.UpdateBytes(startOffset)

	pw := &server.ProgressResponseWriter{
		ResponseWriter: w,
		OnWrite: func(n int) {
			if active.Canceled.Load() {
				panic(http.ErrAbortHandler)
			}
			written := reqTransferred.Add(int64(n))
			active.Tracker.UpdateBytes(startOffset + written)
		},
	}

	http.ServeFile(pw, r, active.FilePath)
}

func (ws *WebServer) handleCover(w http.ResponseWriter, r *http.Request) {
	cusa := strings.TrimSpace(r.URL.Query().Get("cusa"))
	if cusa == "" {
		ws.handleGenericCover(w, r)
		return
	}

	localPath, err := GetOrFetchCover(cusa)
	if err != nil || localPath == "" {
		ws.handleGenericCover(w, r)
		return
	}

	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, localPath)
}

func (ws *WebServer) handleGenericCover(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write([]byte(GenericCoverSVG))
}

