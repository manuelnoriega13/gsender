package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"gsender/internal/config"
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

	// Crear archivo dummy .pkg
	pkgPath := filepath.Join(tempDir, "GameTest.pkg")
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

	if len(resp.Files) != 1 || resp.Files[0].Name != "GameTest.pkg" {
		t.Errorf("Expected 1 pkg file 'GameTest.pkg', got: %+v", resp.Files)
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
