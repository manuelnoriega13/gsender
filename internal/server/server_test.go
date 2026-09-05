package server

import (
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"gsender/internal/progress"
)

func TestParseRangeStart(t *testing.T) {
	tests := []struct {
		header   string
		expected int64
	}{
		{"", 0},
		{"invalid", 0},
		{"bytes=0-", 0},
		{"bytes=1048576-", 1048576},
		{"bytes=500-1000", 500},
		{"bytes=2048-, 5000-", 2048},
	}

	for _, tt := range tests {
		res := ParseRangeStart(tt.header)
		if res != tt.expected {
			t.Errorf("ParseRangeStart(%s) = %d, expected %d", tt.header, res, tt.expected)
		}
	}
}

func TestNewFileHandlerTracking(t *testing.T) {
	tempDir := t.TempDir()
	fileName := "test.pkg"
	filePath := filepath.Join(tempDir, fileName)
	fileData := []byte("1234567890abcdefghijklmnopqrstuvwxyz") // 36 bytes

	if err := os.WriteFile(filePath, fileData, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	tracker := progress.NewProgressTracker(int64(len(fileData)))
	handler := NewFileHandler(tempDir, fileName, tracker)

	req := httptest.NewRequest("GET", "/"+fileName, nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	resp := rec.Result()
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("Failed to read response body: %v", err)
	}

	if string(body) != string(fileData) {
		t.Errorf("Body mismatch. Got %s, expected %s", string(body), string(fileData))
	}

	if tracker.CurrentBytes() != int64(len(fileData)) {
		t.Errorf("Tracker bytes mismatch. Got %d, expected %d", tracker.CurrentBytes(), len(fileData))
	}
}

func TestCancelTask(t *testing.T) {
	err := CancelTask("192.168.1.1", 0)
	if err != nil {
		t.Errorf("Expected nil error for taskID <= 0, got %v", err)
	}
}
