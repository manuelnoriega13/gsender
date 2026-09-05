BINARY_NAME=gsender
CMD_PATH=./cmd/gsender
OUTPUT_DIR=bin

.PHONY: all build test clean cross-compile run

all: test build

build:
	@echo "==> Compilando binario local..."
	@mkdir -p $(OUTPUT_DIR)
	go build -ldflags="-s -w" -o $(BINARY_NAME) $(CMD_PATH)
	@echo "[✓] Binario generado: $(BINARY_NAME)"

test:
	@echo "==> Ejecutando suite de pruebas unitarias..."
	go test -v ./...

clean:
	@echo "==> Limpiando binarios y archivos temporales..."
	@rm -rf $(BINARY_NAME) $(OUTPUT_DIR)
	@echo "[✓] Limpieza completada."

cross-compile:
	@echo "==> Generando binarios multiplataforma en $(OUTPUT_DIR)/..."
	@mkdir -p $(OUTPUT_DIR)
	# macOS Apple Silicon
	GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w" -o $(OUTPUT_DIR)/$(BINARY_NAME)-darwin-arm64 $(CMD_PATH)
	# macOS Intel
	GOOS=darwin GOARCH=amd64 go build -ldflags="-s -w" -o $(OUTPUT_DIR)/$(BINARY_NAME)-darwin-amd64 $(CMD_PATH)
	# Windows x64
	GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o $(OUTPUT_DIR)/$(BINARY_NAME)-windows-amd64.exe $(CMD_PATH)
	# Windows ARM64
	GOOS=windows GOARCH=arm64 go build -ldflags="-s -w" -o $(OUTPUT_DIR)/$(BINARY_NAME)-windows-arm64.exe $(CMD_PATH)
	# Linux x64
	GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o $(OUTPUT_DIR)/$(BINARY_NAME)-linux-amd64 $(CMD_PATH)
	# Raspberry Pi OS 64-bit
	GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o $(OUTPUT_DIR)/$(BINARY_NAME)-rpi-arm64 $(CMD_PATH)
	# Raspberry Pi OS 32-bit (ARMv7)
	GOOS=linux GOARCH=arm GOARM=7 go build -ldflags="-s -w" -o $(OUTPUT_DIR)/$(BINARY_NAME)-rpi-armv7 $(CMD_PATH)
	@echo "[✓] Todos los binarios multiplataforma fueron generados en $(OUTPUT_DIR)/"
