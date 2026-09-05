package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Config struct {
	PS4IP   string `json:"ps4_ip"`
	LocalIP string `json:"local_ip"`
}

type Payload struct {
	Type     string   `json:"type"`
	Packages []string `json:"packages"`
}

func getConfigPath() string {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return ".gsender.json"
	}
	return filepath.Join(homeDir, ".gsender.json")
}

func loadConfig() (Config, error) {
	var c Config
	data, err := os.ReadFile(getConfigPath())
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(data, &c)
	return c, err
}

func saveConfig(c Config) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(getConfigPath(), data, 0644)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Uso:")
		fmt.Println("  gsender init          - Configura y guarda las IPs")
		fmt.Println("  gsender ips           - Muestra las IPs guardadas")
		fmt.Println("  gsender clear         - Borra las IPs guardadas")
		fmt.Println("  gsender <archivo.pkg> - Envía el juego a la PS4")
		os.Exit(1)
	}

	cmd := os.Args[1]

	switch cmd {
	case "init":
		reader := bufio.NewReader(os.Stdin)

		fmt.Print("Ingresa la IP de la PS4 (ej. 192.168.1.60): ")
		ps4IP, _ := reader.ReadString('\n')
		ps4IP = strings.TrimSpace(ps4IP)

		fmt.Print("Ingresa tu IP local (ej. 192.168.1.100): ")
		localIP, _ := reader.ReadString('\n')
		localIP = strings.TrimSpace(localIP)

		if ps4IP == "" || localIP == "" {
			fmt.Println("Error: Las IPs no pueden estar vacías.")
			os.Exit(1)
		}

		cfg := Config{PS4IP: ps4IP, LocalIP: localIP}
		err := saveConfig(cfg)
		if err != nil {
			fmt.Printf("Error al guardar la configuración: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("\n[✓] Configuración guardada exitosamente.")

	case "ips":
		cfg, err := loadConfig()
		if err != nil || cfg.PS4IP == "" {
			fmt.Println("[!] No hay IPs configuradas. Ejecuta 'gsender init' primero.")
		} else {
			fmt.Println("Configuración actual:")
			fmt.Printf("  - IP PS4:   %s\n", cfg.PS4IP)
			fmt.Printf("  - IP Local: %s\n", cfg.LocalIP)
		}

	case "clear":
		err := os.Remove(getConfigPath())
		if err != nil && !os.IsNotExist(err) {
			fmt.Printf("Error al borrar configuración: %v\n", err)
		} else {
			fmt.Println("[✓] IPs limpiadas de la memoria.")
		}

	default:
		filename := cmd

		// VALIDACIÓN ESTRICTA DEL ARCHIVO .PKG
		if !strings.HasSuffix(strings.ToLower(filename), ".pkg") {
			fmt.Println("Error: El archivo tiene que ser .pkg")
			os.Exit(1)
		}

		cfg, err := loadConfig()
		if err != nil || cfg.PS4IP == "" || cfg.LocalIP == "" {
			fmt.Println("Error: IPs no configuradas. Por favor, ejecuta 'gsender init' primero.")
			os.Exit(1)
		}

		// Resuelve la ruta absoluta para servir el directorio exacto
		absPath, err := filepath.Abs(filename)
		if err != nil {
			fmt.Printf("Error al resolver la ruta del archivo: %v\n", err)
			os.Exit(1)
		}
		fileDir := filepath.Dir(absPath)
		baseFile := filepath.Base(absPath)

		pkgURL := fmt.Sprintf("http://%s:8080/%s", cfg.LocalIP, baseFile)
		targetURL := fmt.Sprintf("http://%s:12800/api/install", cfg.PS4IP)

		// Levantar el servidor web de Go de fondo
		go func() {
			fmt.Printf("[+] Levantando servidor interno en el puerto 8080...\n")
			fmt.Printf("[+] Sirviendo archivos desde: %s\n", fileDir)
			err := http.ListenAndServe(":8080", http.FileServer(http.Dir(fileDir)))
			if err != nil {
				fmt.Printf("[!] Advertencia del servidor web: %v\n", err)
			}
		}()

		// Damos 1 segundo para que el servidor escuche correctamente el puerto
		time.Sleep(1 * time.Second)

		payload := Payload{
			Type:     "direct",
			Packages: []string{pkgURL},
		}

		jsonData, _ := json.Marshal(payload)

		fmt.Printf("\n[+] Enviando orden de instalación a la PS4...\n")
		resp, err := http.Post(targetURL, "application/json", bytes.NewBuffer(jsonData))
		if err != nil {
			fmt.Printf("\n[!] Error de conexión: %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()

		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode == http.StatusOK {
			fmt.Println("\n[✓] ¡Comando enviado con éxito! Revisa la pantalla de tu TV.")

			// Este es el bloqueo crítico para que no se apague el servidor web
			fmt.Println("\n========================================================")
			fmt.Println("⚠️  IMPORTANTE: No cierres esta terminal.")
			fmt.Println("El servidor interno está sirviendo el archivo a la PS4.")
			fmt.Println("Presiona 'Enter' SOLAMENTE cuando la consola termine de instalar el juego.")
			fmt.Println("========================================================")

			bufio.NewReader(os.Stdin).ReadBytes('\n')
			fmt.Println("[+] Cerrando servidor. ¡Disfruta el juego!")
		} else {
			fmt.Printf("\n[x] Error HTTP %d: %s\n", resp.StatusCode, string(body))
		}
	}
}
