// Package core: configuración, rutas, descargas y endpoints compartidos.
package core

import (
	"context"
	"crypto/sha1"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const Version = "0.1.0"
const UserAgent = "ShadowLauncher/" + Version

// Endpoints se pueden sustituir en las pruebas.
type Endpoints struct {
	Manifest, Assets, JavaIndex, Fabric, Quilt, NeoForgeAPI, NeoForgeMaven string
	ForgePromos, ForgeMaven, Modrinth, CurseForge                          string
}

func DefaultEndpoints() Endpoints {
	return Endpoints{
		Manifest:      "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json",
		Assets:        "https://resources.download.minecraft.net",
		JavaIndex:     "https://launchermeta.mojang.com/v1/products/java-runtime/2ec0cc96c44e5a76b9c8b7c39df7210883d12871/all.json",
		Fabric:        "https://meta.fabricmc.net/v2",
		Quilt:         "https://meta.quiltmc.org/v3",
		NeoForgeAPI:   "https://maven.neoforged.net/api/maven/versions/releases/net/neoforged/neoforge",
		NeoForgeMaven: "https://maven.neoforged.net/releases/net/neoforged/neoforge",
		ForgePromos:   "https://files.minecraftforge.net/net/minecraftforge/forge/promotions_slim.json",
		ForgeMaven:    "https://maven.minecraftforge.net/net/minecraftforge/forge",
		Modrinth:      "https://api.modrinth.com/v2",
		CurseForge:    "https://api.curseforge.com/v1",
	}
}

var Loaders = []string{"vanilla", "fabric", "quilt", "forge", "neoforge"}

// Config es el contenido de config/launcher.json.
type Config struct {
	MinecraftVersion string `json:"minecraftVersion"`
	Loader           string `json:"loader"`
	Preset           string `json:"preset"`     // fps | balanced | low
	RAMMB            int    `json:"ramMB"`      // 0 = automático
	OverlayKey       string `json:"overlayKey"` // nombre simbólico, ej. RSHIFT
	GC               string `json:"gc"`         // auto | g1 | zgc
	JavaPath         string `json:"javaPath"`   // vacío = descargar el runtime de Mojang
	MSClientID       string `json:"microsoftClientId"`
	CurseForgeKey    string `json:"curseforgeApiKey"`
	AutoOptimize     bool   `json:"autoInstallOptimization"`
	Width            int    `json:"gameWidth"`
	Height           int    `json:"gameHeight"`
}

func DefaultConfig() Config {
	return Config{Loader: "fabric", Preset: "balanced", OverlayKey: "RSHIFT", GC: "auto", AutoOptimize: true, Width: 1280, Height: 720}
}

// Keys son las teclas que entienden tanto la interfaz como el mod companion.
var Keys = func() map[string]string {
	m := map[string]string{
		"RSHIFT": "key.keyboard.right.shift", "LSHIFT": "key.keyboard.left.shift",
		"RCONTROL": "key.keyboard.right.control", "RALT": "key.keyboard.right.alt",
		"INSERT": "key.keyboard.insert", "HOME": "key.keyboard.home", "END": "key.keyboard.end",
		"DELETE": "key.keyboard.delete", "PAGEUP": "key.keyboard.page.up", "PAGEDOWN": "key.keyboard.page.down",
		"GRAVE": "key.keyboard.grave.accent",
	}
	for i := 1; i <= 12; i++ {
		m[fmt.Sprintf("F%d", i)] = fmt.Sprintf("key.keyboard.f%d", i)
	}
	for c := 'A'; c <= 'Z'; c++ {
		m[string(c)] = "key.keyboard." + strings.ToLower(string(c))
	}
	return m
}()

func (c *Config) Validate() error {
	if _, ok := Keys[c.OverlayKey]; !ok {
		return fmt.Errorf("tecla no admitida: %q", c.OverlayKey)
	}
	if !Contains(Loaders, c.Loader) {
		return fmt.Errorf("loader no admitido: %q", c.Loader)
	}
	if !Contains([]string{"fps", "balanced", "low"}, c.Preset) {
		return fmt.Errorf("perfil no admitido: %q", c.Preset)
	}
	if !Contains([]string{"auto", "g1", "zgc"}, c.GC) {
		return fmt.Errorf("recolector no admitido: %q", c.GC)
	}
	if c.MinecraftVersion != "" && !SafeName(c.MinecraftVersion) {
		return errors.New("versión de Minecraft no válida")
	}
	if c.RAMMB != 0 && (c.RAMMB < 1024 || c.RAMMB > 65536) {
		return errors.New("la RAM debe ser 0 (auto) o estar entre 1024 y 65536 MB")
	}
	return nil
}

// SafeName impide que un identificador externo escape de su carpeta.
func SafeName(s string) bool {
	if s == "" || s == "." || strings.Contains(s, "..") {
		return false
	}
	return !strings.ContainsAny(s, `/\:*?"<>|`)
}

func Contains(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

// App agrupa rutas, configuración y cliente HTTP.
type App struct {
	Root string
	EP   Endpoints
	HTTP *http.Client
	mu   sync.RWMutex
	cfg  Config

	logMu sync.Mutex
	logs  []string
	busy  string
}

func New(root string) (*App, error) {
	a := &App{Root: root, EP: DefaultEndpoints(), cfg: DefaultConfig(),
		HTTP: &http.Client{Transport: http.DefaultTransport}}
	for _, d := range []string{"config", "data/shared", "instances"} {
		if err := os.MkdirAll(a.Path(d), 0o755); err != nil {
			return nil, err
		}
	}
	b, err := os.ReadFile(a.Path("config/launcher.json"))
	if errors.Is(err, os.ErrNotExist) {
		return a, a.SetConfig(a.cfg)
	}
	if err != nil {
		return nil, err
	}
	c := DefaultConfig()
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("config/launcher.json no es un JSON válido: %w", err)
	}
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("config/launcher.json: %w", err)
	}
	a.cfg = c
	return a, nil
}

func (a *App) Path(parts ...string) string {
	return filepath.Join(append([]string{a.Root}, parts...)...)
}

func (a *App) Config() Config { a.mu.RLock(); defer a.mu.RUnlock(); return a.cfg }

func (a *App) SetConfig(c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := WriteJSON(a.Path("config/launcher.json"), c); err != nil {
		return err
	}
	a.cfg = c
	return nil
}

func (a *App) Logf(format string, args ...any) {
	a.logMu.Lock()
	defer a.logMu.Unlock()
	line := time.Now().Format("15:04:05 ") + fmt.Sprintf(format, args...)
	a.logs = append(a.logs, line)
	if len(a.logs) > 300 {
		a.logs = a.logs[len(a.logs)-300:]
	}
	fmt.Println(line)
}

func (a *App) Logs() []string {
	a.logMu.Lock()
	defer a.logMu.Unlock()
	return append([]string{}, a.logs...)
}

// Begin evita que dos tareas pesadas escriban los mismos archivos a la vez.
func (a *App) Begin(task string) (func(), error) {
	a.logMu.Lock()
	defer a.logMu.Unlock()
	if a.busy != "" {
		return nil, fmt.Errorf("espera a que termine: %s", a.busy)
	}
	a.busy = task
	return func() { a.logMu.Lock(); a.busy = ""; a.logMu.Unlock() }, nil
}

func (a *App) Busy() string { a.logMu.Lock(); defer a.logMu.Unlock(); return a.busy }

func WriteJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (a *App) request(ctx context.Context, url string, headers map[string]string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := a.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("HTTP %d al pedir %s", res.StatusCode, req.URL.Host+req.URL.Path)
	}
	return res, nil
}

func (a *App) GetJSON(ctx context.Context, url string, headers map[string]string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	res, err := a.request(ctx, url, headers)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return json.NewDecoder(res.Body).Decode(out)
}

// File describe una descarga; Sum puede ser SHA-1 (40) o SHA-512 (128).
type File struct {
	URL, Path, Sum string
}

func hashFor(sum string) hash.Hash {
	switch len(sum) {
	case 40:
		return sha1.New()
	case 128:
		return sha512.New()
	}
	return nil
}

func valid(path, sum string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := hashFor(sum)
	if h == nil {
		st, err := f.Stat()
		return err == nil && st.Size() > 0
	}
	if _, err := io.Copy(h, f); err != nil {
		return false
	}
	return strings.EqualFold(hex.EncodeToString(h.Sum(nil)), sum)
}

// Download omite archivos ya correctos y escribe de forma atómica.
func (a *App) Download(ctx context.Context, f File) error {
	if valid(f.Path, f.Sum) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	res, err := a.request(ctx, f.URL, nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if err := os.MkdirAll(filepath.Dir(f.Path), 0o755); err != nil {
		return err
	}
	tmp := f.Path + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, res.Body)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && f.Sum != "" && !valid(tmp, f.Sum) {
		err = fmt.Errorf("suma de verificación incorrecta: %s", filepath.Base(f.Path))
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, f.Path)
}

// DownloadAll descarga en paralelo y se detiene al primer error.
func (a *App) DownloadAll(ctx context.Context, files []File, label string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	var once sync.Once
	var first error
	var mu sync.Mutex
	done := 0
	seen := map[string]bool{}
	sem := make(chan struct{}, 8)
	for _, f := range files {
		if seen[f.Path] {
			continue
		}
		seen[f.Path] = true
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(f File) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := a.Download(ctx, f); err != nil {
				once.Do(func() { first = fmt.Errorf("%s: %w", label, err); cancel() })
				return
			}
			mu.Lock()
			done++
			if done%250 == 0 {
				a.Logf("%s: %d archivos", label, done)
			}
			mu.Unlock()
		}(f)
	}
	wg.Wait()
	return first
}
