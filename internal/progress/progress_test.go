package progress

import (
	"testing"
	"time"
)

func TestFormatBytes(t *testing.T) {
	tests := []struct {
		input    int64
		expected string
	}{
		{0, "0 B"},
		{-10, "0 B"},
		{500, "500 B"},
		{1024, "1.00 KB"},
		{1536, "1.50 KB"},
		{1048576, "1.00 MB"},
		{1073741824, "1.00 GB"},
		{5368709120, "5.00 GB"},
	}

	for _, tt := range tests {
		res := FormatBytes(tt.input)
		if res != tt.expected {
			t.Errorf("FormatBytes(%d) = %s, expected %s", tt.input, res, tt.expected)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		input    time.Duration
		expected string
	}{
		{-1 * time.Second, "0s"},
		{0, "0s"},
		{45 * time.Second, "45s"},
		{90 * time.Second, "1m 30s"},
		{3665 * time.Second, "1h 1m 5s"},
	}

	for _, tt := range tests {
		res := FormatDuration(tt.input)
		if res != tt.expected {
			t.Errorf("FormatDuration(%v) = %s, expected %s", tt.input, res, tt.expected)
		}
	}
}

func TestRenderProgressBar(t *testing.T) {
	bar0 := RenderProgressBar(0, 10)
	if bar0 != "░░░░░░░░░░" {
		t.Errorf("RenderProgressBar(0, 10) = %s", bar0)
	}

	bar50 := RenderProgressBar(50, 10)
	if bar50 != "█████░░░░░" {
		t.Errorf("RenderProgressBar(50, 10) = %s", bar50)
	}

	bar100 := RenderProgressBar(100, 10)
	if bar100 != "██████████" {
		t.Errorf("RenderProgressBar(100, 10) = %s", bar100)
	}
}

func TestProgressTracker(t *testing.T) {
	tracker := NewProgressTracker(1000)
	if tracker.CurrentBytes() != 0 {
		t.Errorf("Expected initial bytes to be 0")
	}

	tracker.UpdateBytes(500)
	if tracker.CurrentBytes() != 500 {
		t.Errorf("Expected bytes to be 500, got %d", tracker.CurrentBytes())
	}
	if !tracker.IsStarted() {
		t.Errorf("Expected tracker to be started")
	}

	// Comprobar que no retroceda
	tracker.UpdateBytes(200)
	if tracker.CurrentBytes() != 500 {
		t.Errorf("Expected bytes to remain 500, got %d", tracker.CurrentBytes())
	}

	tracker.UpdateBytes(1000)
	if tracker.CurrentBytes() != 1000 {
		t.Errorf("Expected bytes to be 1000, got %d", tracker.CurrentBytes())
	}
}
