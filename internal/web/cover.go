package web

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	// Clave secreta oficial HMAC-SHA1 de Sony para PlayStation TMDB
	tmdbSecretHex = "F5DE66D2680E255B2DF79E74F890EBF349262F618BCAE2A9ACCDEE5156CE8DF2CDF2D48C71173CDC2594465B87405D197CF1AED3B7E9671EEB56CA6753C2E6B0"
)

var (
	cusaRegex = regexp.MustCompile(`(?i)CUSA[-_]?([0-9]{5})`)
	coverMu   sync.Mutex

	// GenericCoverSVG es el gráfico vectorial de respaldo cuando no se encuentra carátula oficial.
	GenericCoverSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" width="100%" height="100%">
  <defs>
    <linearGradient id="bg" x1="0%" y1="0%" x2="100%" y2="100%">
      <stop offset="0%" stop-color="#152238"/>
      <stop offset="100%" stop-color="#0b0f19"/>
    </linearGradient>
    <linearGradient id="primary" x1="0%" y1="0%" x2="100%" y2="100%">
      <stop offset="0%" stop-color="#0070d1"/>
      <stop offset="100%" stop-color="#00f0ff"/>
    </linearGradient>
  </defs>
  <rect width="512" height="512" rx="48" fill="url(#bg)" stroke="#24324f" stroke-width="8"/>
  <circle cx="256" cy="210" r="100" fill="none" stroke="url(#primary)" stroke-width="10" stroke-dasharray="8 6" opacity="0.4"/>
  <circle cx="256" cy="210" r="34" fill="none" stroke="url(#primary)" stroke-width="8"/>
  <path d="M180 250 C150 250 130 290 150 340 C160 360 185 365 200 350 L225 325 C232 318 240 315 246 315 C252 315 260 318 267 325 L292 350 C307 365 332 360 342 340 C362 290 342 250 312 250 Z" fill="#1e293b" stroke="url(#primary)" stroke-width="8" stroke-linejoin="round"/>
  <path d="M175 285 v20 M165 295 h20" stroke="#f8fafc" stroke-width="5" stroke-linecap="round"/>
  <circle cx="310" cy="285" r="4" fill="#00f0ff"/>
  <circle cx="325" cy="295" r="4" fill="#ef4444"/>
  <circle cx="295" cy="295" r="4" fill="#10b981"/>
  <circle cx="310" cy="305" r="4" fill="#f59e0b"/>
  <rect x="176" y="405" width="160" height="46" rx="23" fill="url(#primary)"/>
  <text x="256" y="436" font-family="-apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif" font-size="22" font-weight="bold" fill="#ffffff" text-anchor="middle" letter-spacing="2">PS4 PKG</text>
</svg>`
)

// ExtractTitleID analiza el nombre de un archivo buscando el código CUSA de PS4.
func ExtractTitleID(filename string) string {
	match := cusaRegex.FindStringSubmatch(filename)
	if len(match) >= 2 {
		return "CUSA" + match[1]
	}
	return ""
}

// GetCoversCacheDir devuelve y crea el directorio persistente de almacenamiento de carátulas (~/.gsender_covers).
func GetCoversCacheDir() string {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		dir := "covers"
		_ = os.MkdirAll(dir, 0755)
		return dir
	}
	dir := filepath.Join(homeDir, ".gsender_covers")
	_ = os.MkdirAll(dir, 0755)
	return dir
}

// ComputeTMDBURL genera la URL oficial de metadatos de Sony TMDB calculando la firma HMAC-SHA1.
func ComputeTMDBURL(cusa string) (string, error) {
	key, err := hex.DecodeString(tmdbSecretHex)
	if err != nil {
		return "", fmt.Errorf("error al decodificar clave secreta TMDB: %w", err)
	}

	seed := fmt.Sprintf("%s_00", strings.ToUpper(cusa))
	mac := hmac.New(sha1.New, key)
	mac.Write([]byte(seed))
	hashHex := strings.ToUpper(hex.EncodeToString(mac.Sum(nil)))

	return fmt.Sprintf("https://tmdb.np.dl.playstation.net/tmdb2/%s_%s/%s.json", seed, hashHex, seed), nil
}

type tmdbResponse struct {
	Names []struct {
		Name string `json:"name"`
	} `json:"names"`
	Icons []struct {
		Icon string `json:"icon"`
		Type string `json:"type"`
	} `json:"icons"`
	BackgroundImage string `json:"backgroundImage"`
}

func fetchSonyTMDBCover(cusa string) ([]byte, string, error) {
	tmdbURL, err := ComputeTMDBURL(cusa)
	if err != nil {
		return nil, "", err
	}

	client := &http.Client{Timeout: 7 * time.Second}
	req, err := http.NewRequest(http.MethodGet, tmdbURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; gsender/1.0)")

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("tmdb returned status %d", resp.StatusCode)
	}

	var payload tmdbResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, "", err
	}

	if len(payload.Icons) == 0 || payload.Icons[0].Icon == "" {
		return nil, "", fmt.Errorf("no icons found in tmdb metadata")
	}

	iconURL := payload.Icons[0].Icon
	imgReq, err := http.NewRequest(http.MethodGet, iconURL, nil)
	if err != nil {
		return nil, "", err
	}
	imgReq.Header.Set("User-Agent", "Mozilla/5.0 (compatible; gsender/1.0)")

	imgResp, err := client.Do(imgReq)
	if err != nil {
		return nil, "", err
	}
	defer imgResp.Body.Close()

	if imgResp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("icon download returned status %d", imgResp.StatusCode)
	}

	imgData, err := io.ReadAll(io.LimitReader(imgResp.Body, 10*1024*1024))
	if err != nil {
		return nil, "", err
	}

	ext := ".png"
	lowerURL := strings.ToLower(iconURL)
	if strings.HasSuffix(lowerURL, ".jpg") || strings.HasSuffix(lowerURL, ".jpeg") {
		ext = ".jpg"
	} else if strings.HasSuffix(lowerURL, ".webp") {
		ext = ".webp"
	}

	return imgData, ext, nil
}

func fetchOrbisPatchesCover(cusa string) ([]byte, string, error) {
	url := fmt.Sprintf("https://orbispatches.com/%s", cusa)
	client := &http.Client{Timeout: 7 * time.Second}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; gsender/1.0)")

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("orbispatches returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return nil, "", err
	}

	re := regexp.MustCompile(`https://cdn\.orbispatches\.com/titles/[^"'\s<>]+/icon0\.webp`)
	match := re.Find(body)
	if len(match) == 0 {
		return nil, "", fmt.Errorf("no icon link found on orbispatches page")
	}

	imgURL := string(match)
	imgReq, err := http.NewRequest(http.MethodGet, imgURL, nil)
	if err != nil {
		return nil, "", err
	}
	imgReq.Header.Set("User-Agent", "Mozilla/5.0 (compatible; gsender/1.0)")

	imgResp, err := client.Do(imgReq)
	if err != nil {
		return nil, "", err
	}
	defer imgResp.Body.Close()

	if imgResp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("icon download returned status %d", imgResp.StatusCode)
	}

	imgData, err := io.ReadAll(io.LimitReader(imgResp.Body, 5*1024*1024))
	if err != nil {
		return nil, "", err
	}

	return imgData, ".webp", nil
}

// GetOrFetchCover busca la carátula en la caché local en disco; si no existe, la descarga desde Sony TMDB u OrbisPatches.
func GetOrFetchCover(cusa string) (string, error) {
	cusa = strings.ToUpper(strings.TrimSpace(cusa))
	if cusa == "" {
		return "", fmt.Errorf("cusa no proporcionado")
	}

	cacheDir := GetCoversCacheDir()
	extensions := []string{".png", ".webp", ".jpg"}

	// 1. Revisar si ya existe en disco
	for _, ext := range extensions {
		p := filepath.Join(cacheDir, cusa+ext)
		if fi, err := os.Stat(p); err == nil && fi.Size() > 0 {
			return p, nil
		}
	}

	coverMu.Lock()
	defer coverMu.Unlock()

	// Doble verificación dentro del mutex
	for _, ext := range extensions {
		p := filepath.Join(cacheDir, cusa+ext)
		if fi, err := os.Stat(p); err == nil && fi.Size() > 0 {
			return p, nil
		}
	}

	// 2. Intentar Sony TMDB oficial
	data, ext, err := fetchSonyTMDBCover(cusa)
	if err == nil && len(data) > 0 {
		targetFile := filepath.Join(cacheDir, cusa+ext)
		if writeErr := os.WriteFile(targetFile, data, 0644); writeErr == nil {
			return targetFile, nil
		}
	}

	// 3. Fallback: OrbisPatches
	data, ext, err = fetchOrbisPatchesCover(cusa)
	if err == nil && len(data) > 0 {
		targetFile := filepath.Join(cacheDir, cusa+ext)
		if writeErr := os.WriteFile(targetFile, data, 0644); writeErr == nil {
			return targetFile, nil
		}
	}

	return "", fmt.Errorf("no se pudo obtener carátula para %s", cusa)
}
