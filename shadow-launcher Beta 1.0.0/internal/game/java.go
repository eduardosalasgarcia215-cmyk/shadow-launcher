package game

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"shadowlauncher/internal/core"
)

var javaRe = regexp.MustCompile(`version "(\d+)(?:\.(\d+))?`)

// JavaMajor ejecuta "java -version" (1.8 -> 8).
func JavaMajor(path string) (int, error) {
	cmd := exec.Command(path, "-version")
	core.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("no se pudo ejecutar Java en %q: %w", path, err)
	}
	m := javaRe.FindStringSubmatch(string(out))
	if m == nil {
		return 0, errors.New("no se reconoce la versión de Java")
	}
	n, _ := strconv.Atoi(m[1])
	if n == 1 {
		n, _ = strconv.Atoi(m[2])
	}
	return n, nil
}

func javaPlatform() string {
	switch runtime.GOOS {
	case "windows":
		if runtime.GOARCH == "arm64" {
			return "windows-arm64"
		}
		return "windows-x64"
	case "darwin":
		if runtime.GOARCH == "arm64" {
			return "mac-os-arm64"
		}
		return "mac-os"
	}
	return "linux"
}

// EnsureJava usa javaPath si está definido; si no, baja el runtime de Mojang.
func EnsureJava(ctx context.Context, app *core.App, v Version) (string, error) {
	need := v.Java.Major
	if need == 0 {
		need = 8
	}
	if p := app.Config().JavaPath; p != "" {
		got, err := JavaMajor(p)
		if err != nil {
			return "", err
		}
		if got < need {
			return "", fmt.Errorf("esta versión necesita Java %d y javaPath es Java %d", need, got)
		}
		return p, nil
	}
	comp := v.Java.Component
	if comp == "" {
		comp = "jre-legacy"
	}
	if !core.SafeName(comp) {
		return "", errors.New("componente de Java no válido")
	}
	dir := app.Path("data/runtime", comp)
	exe := filepath.Join(dir, "bin", "java")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	marker := filepath.Join(dir, ".complete")
	if _, err := os.Stat(marker); err == nil {
		return exe, nil
	}
	app.Logf("Descargando Java %d (%s) de Mojang", need, comp)
	var index map[string]map[string][]struct {
		Manifest Artifact
	}
	if err := app.GetJSON(ctx, app.EP.JavaIndex, nil, &index); err != nil {
		return "", err
	}
	list := index[javaPlatform()][comp]
	if len(list) == 0 {
		return "", fmt.Errorf("Mojang no publica %s para este sistema; indica javaPath en Ajustes", comp)
	}
	var man struct {
		Files map[string]struct {
			Type       string
			Executable bool
			Downloads  struct{ Raw Artifact }
		}
	}
	if err := app.GetJSON(ctx, list[0].Manifest.URL, nil, &man); err != nil {
		return "", err
	}
	var files []core.File
	var execs []string
	for name, f := range man.Files {
		if strings.Contains(name, "..") || filepath.IsAbs(name) {
			return "", errors.New("ruta no válida en el runtime de Java")
		}
		if f.Type != "file" {
			continue
		}
		p := filepath.Join(dir, filepath.FromSlash(name))
		files = append(files, core.File{URL: f.Downloads.Raw.URL, Path: p, Sum: f.Downloads.Raw.SHA1})
		if f.Executable {
			execs = append(execs, p)
		}
	}
	if err := app.DownloadAll(ctx, files, "Java"); err != nil {
		return "", err
	}
	for _, p := range execs {
		_ = os.Chmod(p, 0o755)
	}
	return exe, os.WriteFile(marker, []byte("ok"), 0o644)
}
