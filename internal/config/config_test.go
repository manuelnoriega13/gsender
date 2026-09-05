package config

import (
	"os"
	"testing"
)

func TestConfigSaveAndLoad(t *testing.T) {
	// Usar un directorio temporal para no afectar el home real del usuario
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	expected := Config{
		PS4IP:   "192.168.1.50",
		LocalIP: "192.168.1.10",
	}

	err := Save(expected)
	if err != nil {
		t.Fatalf("Save error: %v", err)
	}

	loaded, err := Load()
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}

	if loaded.PS4IP != expected.PS4IP || loaded.LocalIP != expected.LocalIP {
		t.Errorf("Config mismatch. Got %+v, expected %+v", loaded, expected)
	}

	err = Clear()
	if err != nil {
		t.Fatalf("Clear error: %v", err)
	}

	if _, err := os.Stat(GetPath()); !os.IsNotExist(err) {
		t.Errorf("Expected config file to be deleted")
	}
}
