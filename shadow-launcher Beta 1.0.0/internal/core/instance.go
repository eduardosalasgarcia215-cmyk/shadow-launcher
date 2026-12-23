package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var InstanceDirs = []string{"mods", "config", "saves", "resourcepacks", "shaderpacks", "logs"}

func InstanceID(mc, loader string) string { return mc + "-" + loader }

// EnsureInstance crea la carpeta aislada de una versión + loader.
func (a *App) EnsureInstance(mc, loader string) (string, error) {
	if !SafeName(mc) || !Contains(Loaders, loader) {
		return "", errors.New("elige una versión y un loader válidos")
	}
	dir := a.Path("instances", InstanceID(mc, loader))
	for _, d := range InstanceDirs {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// WriteOverlayKey deja la tecla donde el mod companion la lee al iniciar.
func (a *App) WriteOverlayKey(dir, key string) error {
	return WriteJSON(filepath.Join(dir, "config", "shadow-companion.json"),
		map[string]string{"overlayKey": key, "keyName": Keys[key]})
}

var presetOptions = map[string]map[string]string{
	"fps":      {"renderDistance": "8", "simulationDistance": "6", "maxFps": "260", "enableVsync": "false", "entityShadows": "false", "biomeBlendRadius": "0"},
	"balanced": {"renderDistance": "12", "simulationDistance": "8", "maxFps": "144", "enableVsync": "false", "entityShadows": "true", "biomeBlendRadius": "2"},
	"low":      {"renderDistance": "6", "simulationDistance": "5", "maxFps": "60", "enableVsync": "false", "entityShadows": "false", "biomeBlendRadius": "0"},
}

// ApplyPreset ajusta options.txt solo cuando cambia el perfil, para respetar
// lo que el jugador modifique después dentro del juego.
func ApplyPreset(dir, preset string) error {
	marker := filepath.Join(dir, "instance.json")
	var st struct {
		AppliedPreset string `json:"appliedPreset"`
	}
	if b, err := os.ReadFile(marker); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	if st.AppliedPreset == preset {
		return nil
	}
	path := filepath.Join(dir, "options.txt")
	opts := map[string]string{}
	if b, err := os.ReadFile(path); err == nil {
		for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
			if k, v, ok := strings.Cut(l, ":"); ok {
				opts[k] = v
			}
		}
	}
	for k, v := range presetOptions[preset] {
		opts[k] = v
	}
	keys := make([]string, 0, len(opts))
	for k := range opts {
		keys = append(keys, k)
	}
	// "version" debe ir primero para que Minecraft interprete bien el resto.
	sort.Slice(keys, func(i, j int) bool {
		if (keys[i] == "version") != (keys[j] == "version") {
			return keys[i] == "version"
		}
		return keys[i] < keys[j]
	})
	var sb strings.Builder
	for _, k := range keys {
		sb.WriteString(k + ":" + opts[k] + "\n")
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0o644); err != nil {
		return err
	}
	st.AppliedPreset = preset
	return WriteJSON(marker, st)
}

// CleanCache borra solo datos regenerables. Nunca mundos, mods ni ajustes.
func (a *App) CleanCache() (files int, bytes int64, err error) {
	targets := []string{a.Path("data/cache"), a.Path("data/natives")}
	ents, _ := os.ReadDir(a.Path("instances"))
	for _, e := range ents {
		targets = append(targets, a.Path("instances", e.Name(), "crash-reports"), a.Path("instances", e.Name(), ".fabric", "processedMods"))
		logs, _ := os.ReadDir(a.Path("instances", e.Name(), "logs"))
		for _, l := range logs {
			info, ierr := l.Info()
			if ierr == nil && strings.HasSuffix(l.Name(), ".log.gz") && time.Since(info.ModTime()) > 72*time.Hour {
				files++
				bytes += info.Size()
				err = errors.Join(err, os.Remove(a.Path("instances", e.Name(), "logs", l.Name())))
			}
		}
	}
	for _, t := range targets {
		filepath.Walk(t, func(_ string, i os.FileInfo, werr error) error {
			if werr == nil && !i.IsDir() {
				files++
				bytes += i.Size()
			}
			return nil
		})
		err = errors.Join(err, os.RemoveAll(t))
	}
	return
}
