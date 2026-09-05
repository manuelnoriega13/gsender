package config

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
)

// Config almacena las direcciones IP requeridas para la comunicación.
type Config struct {
	PS4IP   string `json:"ps4_ip"`
	LocalIP string `json:"local_ip"`
}

// GetPath devuelve la ruta del archivo de configuración (~/.gsender.json).
func GetPath() string {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return ".gsender.json"
	}
	return filepath.Join(homeDir, ".gsender.json")
}

// Load lee y deserializa la configuración desde el disco.
func Load() (Config, error) {
	var c Config
	data, err := os.ReadFile(GetPath())
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(data, &c)
	return c, err
}

// Save serializa y escribe la configuración en disco.
func Save(c Config) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(GetPath(), data, 0644)
}

// Clear elimina el archivo de configuración.
func Clear() error {
	err := os.Remove(GetPath())
	if err != nil && os.IsNotExist(err) {
		return nil
	}
	return err
}

// DetectLocalIP intenta detectar la dirección IPv4 local activa de la computadora.
func DetectLocalIP() string {
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err == nil {
		defer conn.Close()
		if localAddr, ok := conn.LocalAddr().(*net.UDPAddr); ok {
			return localAddr.IP.String()
		}
	}

	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}
	for _, addr := range addrs {
		if ipNet, ok := addr.(*net.IPNet); ok && !ipNet.IP.IsLoopback() {
			if ipNet.IP.To4() != nil {
				return ipNet.IP.String()
			}
		}
	}
	return "127.0.0.1"
}
