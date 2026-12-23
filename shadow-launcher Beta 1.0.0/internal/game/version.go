// Package game resuelve, instala y lanza versiones de Minecraft.
package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"shadowlauncher/internal/core"
)

type Artifact struct {
	Path string `json:"path"`
	URL  string `json:"url"`
	SHA1 string `json:"sha1"`
}

type Rule struct {
	Action string `json:"action"`
	OS     *struct {
		Name string `json:"name"`
		Arch string `json:"arch"`
	} `json:"os"`
	Features map[string]bool `json:"features"`
}

type Library struct {
	Name      string `json:"name"`
	URL       string `json:"url"` // repositorio Maven (Fabric/Quilt)
	SHA1      string `json:"sha1"`
	Downloads *struct {
		Artifact    *Artifact           `json:"artifact"`
		Classifiers map[string]Artifact `json:"classifiers"`
	} `json:"downloads"`
	Rules   []Rule            `json:"rules"`
	Natives map[string]string `json:"natives"`
}

type Version struct {
	ID           string    `json:"id"`
	InheritsFrom string    `json:"inheritsFrom"`
	Type         string    `json:"type"`
	MainClass    string    `json:"mainClass"`
	Libraries    []Library `json:"libraries"`
	Args         struct {
		Game []json.RawMessage `json:"game"`
		JVM  []json.RawMessage `json:"jvm"`
	} `json:"arguments"`
	LegacyArgs string `json:"minecraftArguments"`
	AssetIndex struct {
		ID, URL, SHA1 string
	} `json:"assetIndex"`
	Downloads struct {
		Client Artifact `json:"client"`
	} `json:"downloads"`
	Java struct {
		Component string `json:"component"`
		Major     int    `json:"majorVersion"`
	} `json:"javaVersion"`
}

// OSName es el nombre que usa Mojang en las reglas.
func OSName() string {
	switch runtime.GOOS {
	case "windows":
		return "windows"
	case "darwin":
		return "osx"
	}
	return "linux"
}

// Allowed evalúa reglas; las opciones especiales (demo, quickPlay) se omiten.
func Allowed(rules []Rule) bool {
	if len(rules) == 0 {
		return true
	}
	ok := false
	for _, r := range rules {
		if len(r.Features) > 0 {
			continue
		}
		if r.OS != nil {
			if r.OS.Name != "" && r.OS.Name != OSName() {
				continue
			}
			if r.OS.Arch == "x86" && runtime.GOARCH != "386" {
				continue
			}
			if r.OS.Arch == "arm64" && runtime.GOARCH != "arm64" {
				continue
			}
		}
		ok = r.Action == "allow"
	}
	return ok
}

// libKey identifica grupo:artefacto[:clasificador] sin versión.
func libKey(name string) string {
	p := strings.Split(name, ":")
	if len(p) < 3 {
		return name
	}
	return strings.Join(append(p[:2:2], p[3:]...), ":")
}

// Merge combina un perfil de loader (hijo) con su versión base.
func Merge(parent, child Version) Version {
	m := parent
	m.ID = child.ID
	if child.MainClass != "" {
		m.MainClass = child.MainClass
	}
	if child.LegacyArgs != "" {
		m.LegacyArgs = child.LegacyArgs
	}
	m.Args.Game = append(append([]json.RawMessage{}, parent.Args.Game...), child.Args.Game...)
	m.Args.JVM = append(append([]json.RawMessage{}, parent.Args.JVM...), child.Args.JVM...)
	seen := map[string]bool{}
	m.Libraries = nil
	for _, l := range child.Libraries {
		seen[libKey(l.Name)] = true
		m.Libraries = append(m.Libraries, l)
	}
	for _, l := range parent.Libraries {
		if !seen[libKey(l.Name)] {
			m.Libraries = append(m.Libraries, l)
		}
	}
	return m
}

type ManifestEntry struct {
	ID, Type, URL, SHA1 string
}

func Releases(ctx context.Context, app *core.App) ([]ManifestEntry, error) {
	var m struct{ Versions []ManifestEntry }
	cache := app.Path("data/shared/version_manifest.json")
	err := app.GetJSON(ctx, app.EP.Manifest, nil, &m)
	if err != nil {
		// Sin conexión: usar la última copia.
		b, rerr := os.ReadFile(cache)
		if rerr != nil || json.Unmarshal(b, &m) != nil {
			return nil, fmt.Errorf("no se pudo obtener la lista de versiones: %w", err)
		}
	} else {
		_ = core.WriteJSON(cache, m)
	}
	var out []ManifestEntry
	for _, v := range m.Versions {
		if v.Type == "release" {
			out = append(out, v)
		}
	}
	return out, nil
}

func versionPath(app *core.App, id string) string {
	return app.Path("data/shared/versions", id, id+".json")
}

func readVersion(app *core.App, id string) (v Version, err error) {
	if !core.SafeName(id) {
		return v, errors.New("identificador de versión no válido")
	}
	b, err := os.ReadFile(versionPath(app, id))
	if err != nil {
		return v, err
	}
	err = json.Unmarshal(b, &v)
	return
}

// Vanilla descarga (o reutiliza) el JSON oficial de una versión.
func Vanilla(ctx context.Context, app *core.App, mc string) (Version, error) {
	if v, err := readVersion(app, mc); err == nil {
		return v, nil
	}
	list, err := Releases(ctx, app)
	if err != nil {
		return Version{}, err
	}
	for _, e := range list {
		if e.ID == mc {
			if err := app.Download(ctx, core.File{URL: e.URL, Path: versionPath(app, mc), Sum: e.SHA1}); err != nil {
				return Version{}, err
			}
			return readVersion(app, mc)
		}
	}
	return Version{}, fmt.Errorf("Minecraft %s no está en el manifiesto de versiones estables", mc)
}
