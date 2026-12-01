package main

import (
	"bufio"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gsender/internal/config"
	"gsender/internal/progress"
	"gsender/internal/server"
	"gsender/internal/web"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	cmd := os.Args[1]

	switch cmd {
	case "init":
		handleInit()
	case "ips":
		handleIPs()
	case "clear":
		handleClear()
	case "web":
		port := "8080"
		if len(os.Args) >= 3 {
			port = os.Args[2]
		}
		handleWeb(port)
	default:
		handleSend(cmd)
	}
}

func printUsage() {
	fmt.Println("Uso:")
	fmt.Println("  gsender init             - Configura y guarda las IPs")
	fmt.Println("  gsender ips              - Muestra las IPs guardadas")
	fmt.Println("  gsender clear            - Borra las IPs guardadas")
	fmt.Println("  gsender web [puerto]     - Inicia la interfaz web interactiva (por defecto: 8080)")
	fmt.Println("  gsender <archivo.pkg>    - Envía el juego a la PS4 directamente")
}

func handleInit() {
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

	cfg := config.Config{PS4IP: ps4IP, LocalIP: localIP}
	err := config.Save(cfg)
	if err != nil {
		fmt.Printf("Error al guardar la configuración: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("\n[✓] Configuración guardada exitosamente.")
}

func handleIPs() {
	cfg, err := config.Load()
	if err != nil || cfg.PS4IP == "" {
		fmt.Println("[!] No hay IPs configuradas. Ejecuta 'gsender init' primero.")
	} else {
		fmt.Println("Configuración actual:")
		fmt.Printf("  - IP PS4:   %s\n", cfg.PS4IP)
		fmt.Printf("  - IP Local: %s\n", cfg.LocalIP)
	}
}

func handleClear() {
	err := config.Clear()
	if err != nil {
		fmt.Printf("Error al borrar configuración: %v\n", err)
	} else {
		fmt.Println("[✓] IPs limpiadas de la memoria.")
	}
}

func handleSend(filename string) {
	// Validación estricta del archivo .pkg
	if !strings.HasSuffix(strings.ToLower(filename), ".pkg") {
		fmt.Println("Error: El archivo tiene que ser .pkg")
		os.Exit(1)
	}

	fileInfo, err := os.Stat(filename)
	if err != nil {
		fmt.Printf("Error: No se pudo acceder al archivo '%s': %v\n", filename, err)
		os.Exit(1)
	}
	if fileInfo.IsDir() {
		fmt.Printf("Error: '%s' es un directorio, debe ser un archivo .pkg\n", filename)
		os.Exit(1)
	}
	fileSize := fileInfo.Size()

	cfg, err := config.Load()
	if err != nil || cfg.PS4IP == "" || cfg.LocalIP == "" {
		fmt.Println("Error: IPs no configuradas. Por favor, ejecuta 'gsender init' primero.")
		os.Exit(1)
	}

	absPath, err := filepath.Abs(filename)
	if err != nil {
		fmt.Printf("Error al resolver la ruta del archivo: %v\n", err)
		os.Exit(1)
	}
	fileDir := filepath.Dir(absPath)
	baseFile := filepath.Base(absPath)

	pkgURL := fmt.Sprintf("http://%s:8080/%s", cfg.LocalIP, baseFile)

	tracker := progress.NewProgressTracker(fileSize)
	handler := server.NewFileHandler(fileDir, baseFile, tracker)

	httpServer := &http.Server{
		Addr:    ":8080",
		Handler: handler,
	}

	go func() {
		fmt.Printf("[+] Levantando servidor interno en el puerto 8080...\n")
		fmt.Printf("[+] Sirviendo archivo: %s (%s)\n", baseFile, progress.FormatBytes(fileSize))
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Printf("[!] Error en el servidor web: %v\n", err)
		}
	}()
	defer httpServer.Close()

	time.Sleep(1 * time.Second)

	fmt.Printf("\n[+] Enviando orden de instalación a la PS4...\n")
	taskID, err := server.SendInstallRequest(cfg.PS4IP, pkgURL)
	if err != nil {
		fmt.Printf("\n[!] %v\n", err)
		os.Exit(1)
	}

	if taskID > 0 {
		fmt.Printf("\n[✓] ¡Comando enviado con éxito! (Task ID: %d) Revisa la pantalla de tu TV.\n", taskID)
	} else {
		fmt.Println("\n[✓] ¡Comando enviado con éxito! Revisa la pantalla de tu TV.")
	}
	fmt.Println("\n========================================================")
	fmt.Println("⚠️  IMPORTANTE: No cierres esta terminal.")
	fmt.Println("El servidor interno está transfiriendo el archivo a la PS4.")
	fmt.Println("Presiona 'Enter' SOLAMENTE cuando la consola termine de instalar el juego.")
	fmt.Println("========================================================")

	tracker.StartDisplay()

	bufio.NewReader(os.Stdin).ReadBytes('\n')
	tracker.Stop()
	fmt.Println("\n[+] Cerrando servidor. ¡Disfruta el juego!")
}

func handleWeb(port string) {
	ws := web.NewWebServer(port)

	cfg, _ := config.Load()
	localIP := cfg.LocalIP
	if localIP == "" {
		localIP = config.DetectLocalIP()
	}

	fmt.Println("========================================================")
	fmt.Println("🎮 gsender - Interfaz Web Interactiva")
	fmt.Println("========================================================")
	fmt.Printf("[+] Servidor iniciado en:\n")
	fmt.Printf("    -> Local:   http://localhost:%s\n", port)
	if localIP != "" && localIP != "127.0.0.1" {
		fmt.Printf("    -> Red:     http://%s:%s\n", localIP, port)
	}
	fmt.Println("[+] Abre tu navegador para seleccionar carpetas y enviar juegos a la PS4.")
	fmt.Println("Presiona Ctrl+C para detener el servidor.")
	fmt.Println("========================================================")

	if err := ws.Start(); err != nil {
		fmt.Printf("[!] Error al iniciar el servidor web: %v\n", err)
		os.Exit(1)
	}
}
