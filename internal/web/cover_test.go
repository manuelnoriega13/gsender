package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractTitleID(t *testing.T) {
	tests := []struct {
		filename string
		expected string
	}{
		{
			filename: "[SuperPSX]-CHRONO.CROSS.THE.RADICAL.DREAMERS.EDITION_CUSA23910_v1.00_[9.00]_PS4-1.pkg",
			expected: "CUSA23910",
		},
		{
			filename: "God_of_War_cusa-07408.pkg",
			expected: "CUSA07408",
		},
		{
			filename: "The_Last_of_Us_cusa_00557.pkg",
			expected: "CUSA00557",
		},
		{
			filename: "my_game_cusa12345.pkg",
			expected: "CUSA12345",
		},
		{
			filename: "random_update.pkg",
			expected: "",
		},
		{
			filename: "cusa123.pkg", // Menos de 5 dígitos
			expected: "",
		},
	}

	for _, tt := range tests {
		got := ExtractTitleID(tt.filename)
		if got != tt.expected {
			t.Errorf("ExtractTitleID(%q) = %q, expected %q", tt.filename, got, tt.expected)
		}
	}
}

func TestComputeTMDBURL(t *testing.T) {
	// Caso conocido verificado: CUSA23910
	url, err := ComputeTMDBURL("CUSA23910")
	if err != nil {
		t.Fatalf("ComputeTMDBURL failed: %v", err)
	}

	expectedURL := "https://tmdb.np.dl.playstation.net/tmdb2/CUSA23910_00_B7C69BB1D0787708F0D7124A132ABEE104D680C4/CUSA23910_00.json"
	if url != expectedURL {
		t.Errorf("ComputeTMDBURL returned %s, expected %s", url, expectedURL)
	}
}

func TestCoverGenericEndpoint(t *testing.T) {
	ws := NewWebServer("8080")
	router := ws.Router()

	req := httptest.NewRequest(http.MethodGet, "/api/cover/generic", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK, got %d", rec.Code)
	}

	ct := rec.Header().Get("Content-Type")
	if !strings.Contains(ct, "image/svg+xml") {
		t.Errorf("Expected image/svg+xml content type, got %s", ct)
	}

	body := rec.Body.String()
	if !strings.Contains(body, "<svg") || !strings.Contains(body, "PS4 PKG") {
		t.Errorf("Expected valid SVG body containing PS4 PKG, got: %s", body)
	}
}

func TestCoverCachingAndServing(t *testing.T) {
	tempHome := t.TempDir()
	t.Setenv("HOME", tempHome)

	cacheDir := GetCoversCacheDir()
	testCUSA := "CUSA99999"
	testImagePath := filepath.Join(cacheDir, testCUSA+".png")

	// Escribir imagen simulada en caché
	dummyContent := []byte("fake-png-content-for-caching")
	if err := os.WriteFile(testImagePath, dummyContent, 0644); err != nil {
		t.Fatalf("Failed to write test image: %v", err)
	}
	defer os.Remove(testImagePath)

	// GetOrFetchCover debe resolverla desde caché
	gotPath, err := GetOrFetchCover(testCUSA)
	if err != nil {
		t.Fatalf("GetOrFetchCover failed on cached file: %v", err)
	}
	if gotPath != testImagePath {
		t.Errorf("Expected path %s, got %s", testImagePath, gotPath)
	}

	// Probar endpoint HTTP /api/cover?cusa=CUSA99999
	ws := NewWebServer("8080")
	router := ws.Router()

	req := httptest.NewRequest(http.MethodGet, "/api/cover?cusa="+testCUSA, nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK, got %d", rec.Code)
	}
	if rec.Body.String() != string(dummyContent) {
		t.Errorf("Expected body to match dummyContent, got: %s", rec.Body.String())
	}

	// Probar fallback a genérico cuando no existe ni se encuentra
	reqFallback := httptest.NewRequest(http.MethodGet, "/api/cover?cusa=NONEXISTENT_CUSA", nil)
	recFallback := httptest.NewRecorder()

	router.ServeHTTP(recFallback, reqFallback)

	if recFallback.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for fallback generic cover, got %d", recFallback.Code)
	}
	if !strings.Contains(recFallback.Body.String(), "<svg") {
		t.Errorf("Expected fallback to return SVG generic cover")
	}
}
