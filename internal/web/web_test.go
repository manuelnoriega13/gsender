package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gsender/internal/config"
	"gsender/internal/progress"
)

func TestWebRouterStatic(t *testing.T) {
	ws := NewWebServer("8080")
	router := ws.Router()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for index, got %d", rec.Code)
	}

	body := rec.Body.String()
	if !bytes.Contains([]byte(body), []byte("gsender")) {
		t.Errorf("Expected index.html to contain 'gsender'")
	}
}

func TestWebConfigAPI(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	ws := NewWebServer("8080")
	router := ws.Router()

	// 1. Guardar configuración vía POST
	newCfg := config.Config{
		PS4IP:   "192.168.1.75",
		LocalIP: "192.168.1.200",
	}
	body, _ := json.Marshal(newCfg)

	req := httptest.NewRequest(http.MethodPost, "/api/config", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for POST /api/config, got %d. Body: %s", rec.Code, rec.Body.String())
	}

	// 2. Leer configuración vía GET
	reqGet := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	recGet := httptest.NewRecorder()

	router.ServeHTTP(recGet, reqGet)

	if recGet.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for GET /api/config, got %d", recGet.Code)
	}

	var loaded config.Config
	_ = json.Unmarshal(recGet.Body.Bytes(), &loaded)
	if loaded.PS4IP != newCfg.PS4IP || loaded.LocalIP != newCfg.LocalIP {
		t.Errorf("Config mismatch. Got %+v, expected %+v", loaded, newCfg)
	}
}

func TestWebBrowseAPI(t *testing.T) {
	tempDir := t.TempDir()

	// Crear archivo dummy .pkg con código CUSA
	pkgPath := filepath.Join(tempDir, "GameTest_CUSA23910.pkg")
	_ = os.WriteFile(pkgPath, []byte("pkg-test-content"), 0644)

	// Crear subdirectorio dummy
	subDirPath := filepath.Join(tempDir, "SubFolder")
	_ = os.Mkdir(subDirPath, 0755)

	ws := NewWebServer("8080")
	router := ws.Router()

	req := httptest.NewRequest(http.MethodGet, "/api/browse?path="+tempDir, nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK, got %d", rec.Code)
	}

	var resp BrowseResponse
	err := json.Unmarshal(rec.Body.Bytes(), &resp)
	if err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if len(resp.Files) != 1 || resp.Files[0].Name != "GameTest_CUSA23910.pkg" {
		t.Errorf("Expected 1 pkg file 'GameTest_CUSA23910.pkg', got: %+v", resp.Files)
	} else {
		if resp.Files[0].ModTime <= 0 || resp.Files[0].ModTimeFormatted == "" {
			t.Errorf("Expected valid ModTime and ModTimeFormatted, got: %+v", resp.Files[0])
		}
		if resp.Files[0].TitleID != "CUSA23910" {
			t.Errorf("Expected TitleID 'CUSA23910', got %q", resp.Files[0].TitleID)
		}
		if resp.Files[0].CoverURL != "/api/cover?cusa=CUSA23910" {
			t.Errorf("Expected CoverURL '/api/cover?cusa=CUSA23910', got %q", resp.Files[0].CoverURL)
		}
	}

	if len(resp.Directories) != 1 || resp.Directories[0].Name != "SubFolder" {
		t.Errorf("Expected 1 directory 'SubFolder', got: %+v", resp.Directories)
	}
}

func TestWebProgressAPI(t *testing.T) {
	ws := NewWebServer("8080")
	router := ws.Router()

	req := httptest.NewRequest(http.MethodGet, "/api/progress", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK, got %d", rec.Code)
	}

	var payload ProgressPayload
	_ = json.Unmarshal(rec.Body.Bytes(), &payload)

	if payload.HasActiveTransfer {
		t.Errorf("Expected HasActiveTransfer to be false initially")
	}
}

func TestWebCancelAPI(t *testing.T) {
	ws := NewWebServer("8080")
	router := ws.Router()

	// Cancelar cuando no hay transferencia activa -> 400 Bad Request
	req := httptest.NewRequest(http.MethodPost, "/api/cancel", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("Expected 400 Bad Request when no transfer active, got %d", rec.Code)
	}

	// Establecer transferencia activa simulada con TaskID = 0
	ws.activeTransfer = &ActiveTransfer{
		FileName: "test.pkg",
		TaskID:   0,
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/cancel", nil)
	rec2 := httptest.NewRecorder()

	router.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK when canceling active transfer, got %d", rec2.Code)
	}

	if !ws.activeTransfer.Canceled.Load() {
		t.Errorf("Expected active transfer to be marked as Canceled")
	}
}

func TestWebInstallConcurrentBlocked(t *testing.T) {
	tempDir := t.TempDir()
	pkgPath := filepath.Join(tempDir, "Game2.pkg")
	_ = os.WriteFile(pkgPath, []byte("pkg2-content"), 0644)

	ws := NewWebServer("8080")
	router := ws.Router()

	// 1. Simular transferencia en curso
	ws.activeTransfer = &ActiveTransfer{
		FileName: "Game1.pkg",
		Tracker:  progress.NewProgressTracker(1024),
	}

	installBody, _ := json.Marshal(InstallRequest{FilePath: pkgPath})
	req := httptest.NewRequest(http.MethodPost, "/api/install", bytes.NewBuffer(installBody))
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	// Debe rechazar con 409 Conflict
	if rec.Code != http.StatusConflict {
		t.Fatalf("Expected 409 Conflict when install is in progress, got %d. Body: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Ya se está instalando 'Game1.pkg'") {
		t.Errorf("Expected error message to mention current game, got: %s", rec.Body.String())
	}

	// 2. Simular que la transferencia previa fue cancelada
	ws.activeTransfer.Canceled.Store(true)

	req2 := httptest.NewRequest(http.MethodPost, "/api/install", bytes.NewBuffer(installBody))
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)

	// Ya no debe devolver 409 Conflict (avanza a la siguiente validación, por ej. IPs de config)
	if rec2.Code == http.StatusConflict {
		t.Errorf("Expected install not to be blocked by conflict after cancellation, got 409")
	}

	// 3. Simular que la transferencia previa se completó
	ws.activeTransfer.Canceled.Store(false)
	ws.activeTransfer.Tracker.SetCompleted(true)

	req3 := httptest.NewRequest(http.MethodPost, "/api/install", bytes.NewBuffer(installBody))
	rec3 := httptest.NewRecorder()
	router.ServeHTTP(rec3, req3)

	if rec3.Code == http.StatusConflict {
		t.Errorf("Expected install not to be blocked by conflict after completion, got 409")
	}
}

