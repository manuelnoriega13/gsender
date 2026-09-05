# gsender 🚀

Herramienta de línea de comandos (CLI) ligera y rápida escrita en Go para enviar e instalar paquetes de juegos (`.pkg`) de forma remota en tu PlayStation 4 (con GoldHEN / Remote Package Installer) a través de tu red local.

Incluye servidor HTTP integrado, detección de transferencias, soporte de peticiones por rangos (HTTP Range), cálculo de velocidad en tiempo real y **estimación de tiempo restante (ETA)**.

---

## 📋 Requisitos Previos

1. **PlayStation 4**:
   - Con Jailbreak y **GoldHEN** activo.
   - Aplicación **Remote Package Installer** (RPI) abierta en la consola o el servidor RPI de GoldHEN habilitado (escuchando en el puerto estándar `12800`).
2. **Red Local**:
   - Tu PC y la PS4 deben estar conectados a la misma red local (por cable Ethernet o Wi-Fi).
3. **Go (Opcional, si compilas desde código fuente)**:
   - Go 1.22 o superior instalado.

---

## 📁 Estructura del Proyecto

El proyecto sigue la convención estándar idiomática de Go (**Standard Go Project Layout**):

```text
gsender/
├── cmd/
│   └── gsender/
│       └── main.go             # Punto de entrada de la CLI (orquestador de comandos)
├── internal/
│   ├── config/                 # Gestión de configuración e IPs (~/.gsender.json)
│   │   ├── config.go
│   │   └── config_test.go
│   ├── progress/               # Seguimiento de progreso, cálculo de ETA y formateadores
│   │   ├── format.go
│   │   ├── tracker.go
│   │   └── progress_test.go
│   ├── server/                 # Servidor HTTP local con soporte Range y cliente PS4 RPI
│   │   ├── server.go
│   │   └── server_test.go
│   └── web/                    # Servidor web, APIs REST y frontend interactivo embebido
│       ├── static/index.html
│       ├── web.go
│       └── web_test.go
├── bin/                        # Binarios compilados multiplataforma (generados por make)
├── Makefile                    # Automatización de compilación, pruebas y empaquetado
├── README.md                   # Documentación del proyecto
└── go.mod                      # Definición del módulo Go
```

---

## ⚙️ Automatización con Makefile

El proyecto incluye un archivo `Makefile` para automatizar las tareas más comunes de desarrollo, pruebas y compilación.

### 📋 Comandos Disponibles

| Comando | Descripción |
| :--- | :--- |
| `make` o `make all` | Ejecuta las pruebas unitarias y, si pasan, compila el binario local. |
| `make build` | Compila el binario optimizado para tu sistema operativo y arquitectura actual (`./gsender`). |
| `make test` | Corre todas las pruebas unitarias del proyecto con salida detallada (`-v`). |
| `make cross-compile` | Compila ejecutables para todas las plataformas soportadas en la carpeta `bin/`. |
| `make clean` | Elimina el binario local y la carpeta `bin/` con los archivos compilados. |

---

### 🔍 Detalle de Uso

#### 1. Compilar para uso local
```bash
make build
```
Genera el ejecutable `gsender` en la raíz del proyecto. Aplica automáticamente los flags `-ldflags="-s -w"` para eliminar información de depuración y reducir el tamaño del binario al mínimo.

#### 2. Ejecutar la suite de pruebas
```bash
make test
```
Ejecuta los tests de todos los paquetes (`internal/config`, `internal/progress`, `internal/server`):
```text
==> Ejecutando suite de pruebas unitarias...
go test -v ./...
=== RUN   TestConfigSaveAndLoad ... PASS
=== RUN   TestFormatBytes ... PASS
=== RUN   TestProgressTracker ... PASS
=== RUN   TestNewFileHandlerTracking ... PASS
```

#### 3. Compilación cruzada para distribución (macOS, Windows, Linux y Raspberry Pi)
```bash
make cross-compile
```
Crea la carpeta `bin/` y compila los siguientes binarios optimizados:
```text
bin/
├── gsender-darwin-arm64       # macOS Apple Silicon (M1/M2/M3/M4)
├── gsender-darwin-amd64       # macOS Intel
├── gsender-windows-amd64.exe  # Windows 64-bit
├── gsender-windows-arm64.exe  # Windows ARM64
├── gsender-linux-amd64        # Linux 64-bit
├── gsender-rpi-arm64          # Raspberry Pi OS 64-bit (RPi 3, 4, 5, Zero 2 W)
└── gsender-rpi-armv7          # Raspberry Pi OS 32-bit (RPi 2, 3, 4 - ARMv7)
```

#### 4. Limpieza de archivos generados
```bash
make clean
```
Borra el ejecutable `gsender` y la carpeta `bin/`.

---

## 🛠️ Compilación Manual con Go (Sin Make)

Si prefieres o no dispones de `make` (por ejemplo, en entornos Windows estándar):

### Compilación básica para tu sistema:
```bash
go build -ldflags="-s -w" -o gsender ./cmd/gsender

# (Opcional en macOS/Linux) Mover a tu ruta de ejecutables:
sudo mv gsender /usr/local/bin/
```

---

### 🌐 Compilación Cruzada Manual (Multiplataforma)

Si prefieres compilar manualmente para un sistema operativo y arquitectura específicos:

#### 🍏 macOS
```bash
# macOS Apple Silicon (M1 / M2 / M3 / M4)
GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w" -o gsender-darwin-arm64 ./cmd/gsender

# macOS Intel (x86_64)
GOOS=darwin GOARCH=amd64 go build -ldflags="-s -w" -o gsender-darwin-amd64 ./cmd/gsender

# (Opcional) Crear un binario universal para macOS:
lipo -create -output gsender-darwin-universal gsender-darwin-arm64 gsender-darwin-amd64
```

#### 🪟 Windows
```bash
# Windows 64-bit (x86_64)
GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o gsender-windows-amd64.exe ./cmd/gsender

# Windows ARM64 (equipos con Snapdragon / Surface Pro X, etc.)
GOOS=windows GOARCH=arm64 go build -ldflags="-s -w" -o gsender-windows-arm64.exe ./cmd/gsender
```

#### 🐧 Linux
```bash
# Linux 64-bit (x86_64 / PC estándar y servidores)
GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o gsender-linux-amd64 ./cmd/gsender

# Linux 32-bit (i386)
GOOS=linux GOARCH=386 go build -ldflags="-s -w" -o gsender-linux-386 ./cmd/gsender
```

#### 🍓 Raspberry Pi OS
```bash
# Raspberry Pi OS 64-bit (Raspberry Pi 3, 4, 5 y Zero 2 W)
GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o gsender-rpi-arm64 ./cmd/gsender

# Raspberry Pi OS 32-bit (Raspberry Pi 2, 3 y 4 - ARMv7)
GOOS=linux GOARCH=arm GOARM=7 go build -ldflags="-s -w" -o gsender-rpi-armv7 ./cmd/gsender

# Raspberry Pi 1 y Zero original (ARMv6)
GOOS=linux GOARCH=arm GOARM=6 go build -ldflags="-s -w" -o gsender-rpi-armv6 ./cmd/gsender
```

> **Nota sobre `-ldflags="-s -w"`**: Este flag elimina información de depuración y símbolos DWARF, reduciendo considerablemente el tamaño del archivo ejecutable resultante sin afectar su funcionamiento.

---

## 📖 Guía de Uso

### 1. Configuración Inicial (`init`)

Configura la dirección IP de tu PS4 y la IP de tu computadora (solo es necesario hacerlo la primera vez):

```bash
./gsender init
```

Te solicitará interactivamente:
- **IP de la PS4** (ejemplo: `192.168.1.60`)
- **Tu IP local** (ejemplo: `192.168.1.100`)

> *Nota: La configuración se guarda automáticamente en el archivo `~/.gsender.json` de tu directorio de usuario.*

---

### 2. Consultar IPs Guardadas (`ips`)

Verifica cuáles son las IPs configuradas actualmente:

```bash
./gsender ips
```

Salida esperada:
```text
Configuración actual:
  - IP PS4:   192.168.1.60
  - IP Local: 192.168.1.100
```

---

### 3. Borrar la Configuración (`clear`)

Elimina las IPs guardadas en memoria si cambias de red o consola:

```bash
./gsender clear
```

---

### 4. Enviar un Juego a la PS4 (`<archivo.pkg>`)

Para transferir e instalar un juego, simplemente pasa la ruta del archivo `.pkg`:

```bash
./gsender /ruta/a/mi_juego.pkg
```

#### ¿Qué sucede durante este comando?
1. **Valida** que el archivo exista y tenga extensión `.pkg`.
2. **Inicia un servidor HTTP local** en el puerto `8080` sirviendo el archivo a la consola.
3. **Envía la orden de instalación** a la API de la PS4 (`http://<PS4_IP>:12800/api/install`).
4. **Muestra una barra de progreso en vivo**:
   ```text
   [████████████░░░░░░░░░░░░]  48.2% | 1.15 GB / 2.38 GB | 32.4 MB/s | Restante: 38s
   ```
   - **Porcentaje completado**.
   - **Bytes transferidos vs. tamaño total**.
   - **Velocidad de subida** en tiempo real (con suavizado para evitar fluctuaciones).
   - **Tiempo restante estimado (ETA)**.
5. **Aviso al 100%**:
   ```text
   [✓] ¡Transferencia completada al 100% (2.38 GB)!
   [i] La consola está finalizando la instalación. Revisa tu TV.
       Presiona 'Enter' para apagar el servidor y salir.
   ```
6. Presiona <kbd>Enter</kbd> una vez confirmada la instalación en tu pantalla para apagar el servidor web y finalizar el proceso.

---

### 5. Interfaz Web Interactiva (`web`)

Si prefieres una interfaz gráfica en tu navegador para explorar carpetas y subir juegos visualmente sin usar la consola:

```bash
# Iniciar en el puerto por defecto (8080)
./gsender web

# O en un puerto personalizado:
./gsender web 9090
```

Salida esperada:
```text
========================================================
🎮 gsender - Interfaz Web Interactiva
========================================================
[+] Servidor iniciado en:
    -> Local:   http://localhost:8080
    -> Red:     http://192.168.1.100:8080
[+] Abre tu navegador para seleccionar carpetas y enviar juegos a la PS4.
Presiona Ctrl+C para detener el servidor.
========================================================
```

#### ✨ Funciones de la Interfaz Web:
- **Configuración visual de IPs**: Modifica las IPs de la PS4 y de tu PC con un clic o usa el botón **"Auto"** para autodetectar la IP local.
- **Explorador y selector de carpetas**:
  - Escribe o pega la ruta donde guardas tus juegos `.pkg`.
  - Accesos directos rápidos a **Directorio Actual**, **Carpeta de Usuario** y **Descargas**.
  - Navegación interactiva por subcarpetas (`📁 Subcarpeta`, `⬆️ Subir nivel`).
- **Listado y filtrado de juegos**: Muestra todos los paquetes `.pkg` encontrados con su tamaño formateado y un buscador en tiempo real.
- **Monitoreo en vivo**: Al presionar **"🚀 Instalar en PS4"**, se envía la orden y se abre un panel interactivo con:
  - Barra de progreso animada.
  - Velocidad de transferencia en MB/s.
  - Bytes transferidos vs. tamaño total.
  - Tiempo restante estimado (ETA).
  - Confirmación cuando la consola termina la transferencia.

---

## ⚠️ Consejos y Solución de Problemas

- **Mantén la app RPI abierta en la consola**: En algunas versiones de PS4, la aplicación Remote Package Installer debe mantenerse en primer plano para recibir el comando inicial de instalación.
- **Firewall / Cortafuegos**: Asegúrate de que el firewall de tu sistema operativo permita conexiones entrantes en el puerto `8080`.
- **Puerto 8080 en uso**: Si otra aplicación está utilizando el puerto 8080 en tu PC, ciérrala antes de ejecutar `gsender`.
- **Conexión por cable recomendada**: Para archivos grandes (de más de 20 GB), usar cable Ethernet tanto en la PC como en la PS4 mejora drásticamente la velocidad de transferencia.
