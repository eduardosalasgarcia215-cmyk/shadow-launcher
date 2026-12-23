package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"

	"shadowlauncher/internal/core"
)

// NeoForgePrefix: 1.21.1 -> "21.1.", 1.21 -> "21.0.", 26.4 -> "26.4.0.", 26.4.1 -> "26.4.1."
func NeoForgePrefix(mc string) string {
	p := strings.Split(mc, ".")
	if p[0] == "1" {
		if len(p) == 2 {
			return p[1] + ".0."
		}
		return p[1] + "." + p[2] + "."
	}
	if len(p) == 2 {
		return mc + ".0."
	}
	return mc + "."
}

// LoaderVersion devuelve la versión recomendada del loader, o un error claro.
func LoaderVersion(ctx context.Context, app *core.App, mc, loader string) (string, error) {
	none := fmt.Errorf("%s todavía no ofrece una versión para Minecraft %s", loader, mc)
	switch loader {
	case "fabric", "quilt":
		base := app.EP.Fabric
		if loader == "quilt" {
			base = app.EP.Quilt
		}
		var l []struct {
			Loader struct {
				Version string
				Stable  *bool
			}
		}
		if err := app.GetJSON(ctx, base+"/versions/loader/"+url.PathEscape(mc), nil, &l); err != nil {
			return "", err
		}
		for _, e := range l { // primero estables (Quilt no publica el campo)
			v := e.Loader.Version
			if (e.Loader.Stable != nil && *e.Loader.Stable) || (e.Loader.Stable == nil && !strings.Contains(v, "-")) {
				return v, nil
			}
		}
		if len(l) > 0 {
			return l[0].Loader.Version, nil
		}
		return "", none
	case "forge":
		var p struct{ Promos map[string]string }
		if err := app.GetJSON(ctx, app.EP.ForgePromos, nil, &p); err != nil {
			return "", err
		}
		for _, k := range []string{mc + "-recommended", mc + "-latest"} {
			if v := p.Promos[k]; v != "" {
				return v, nil
			}
		}
		return "", none
	case "neoforge":
		var r struct{ Versions []string }
		if err := app.GetJSON(ctx, app.EP.NeoForgeAPI, nil, &r); err != nil {
			return "", err
		}
		prefix, stable, beta := NeoForgePrefix(mc), "", ""
		for _, v := range r.Versions { // lista en orden ascendente
			if strings.HasPrefix(v, prefix) && !strings.Contains(v, "+") {
				if strings.Contains(v, "-") {
					beta = v
				} else {
					stable = v
				}
			}
		}
		if stable != "" {
			return stable, nil
		}
		if beta != "" {
			return beta, nil
		}
		return "", none
	}
	return "", errors.New("loader desconocido")
}

type loaderState struct {
	ID            string `json:"id"`
	LoaderVersion string `json:"loaderVersion"`
}

// Resolve deja instalada la definición completa (vanilla + loader).
// java solo se usa para ejecutar el instalador de Forge/NeoForge.
func Resolve(ctx context.Context, app *core.App, mc, loader string, java func(Version) (string, error)) (Version, error) {
	base, err := Vanilla(ctx, app, mc)
	if err != nil || loader == "vanilla" {
		return base, err
	}
	stateFile := app.Path("instances", core.InstanceID(mc, loader), "loader.json")
	var st loaderState
	if b, err := os.ReadFile(stateFile); err == nil && json.Unmarshal(b, &st) == nil {
		if v, err := readVersion(app, st.ID); err == nil {
			return Merge(base, v), nil // reutiliza lo instalado (funciona sin red)
		}
	}
	lv, err := LoaderVersion(ctx, app, mc, loader)
	if err != nil {
		return Version{}, err
	}
	if !core.SafeName(lv) {
		return Version{}, errors.New("versión de loader no válida")
	}
	app.Logf("Instalando %s %s para %s", loader, lv, mc)
	var id string
	switch loader {
	case "fabric", "quilt":
		ep := app.EP.Fabric
		if loader == "quilt" {
			ep = app.EP.Quilt
		}
		var raw json.RawMessage
		if err := app.GetJSON(ctx, ep+"/versions/loader/"+url.PathEscape(mc)+"/"+url.PathEscape(lv)+"/profile/json", nil, &raw); err != nil {
			return Version{}, err
		}
		var head struct{ ID string }
		if err := json.Unmarshal(raw, &head); err != nil || !core.SafeName(head.ID) {
			return Version{}, errors.New("perfil del loader no válido")
		}
		id = head.ID
		if err := core.WriteJSON(versionPath(app, id), raw); err != nil {
			return Version{}, err
		}
	case "forge", "neoforge":
		bin, err := java(base)
		if err != nil {
			return Version{}, err
		}
		if id, err = runInstaller(ctx, app, mc, loader, lv, bin); err != nil {
			return Version{}, err
		}
	}
	child, err := readVersion(app, id)
	if err != nil {
		return Version{}, err
	}
	if err := core.WriteJSON(stateFile, loaderState{ID: id, LoaderVersion: lv}); err != nil {
		return Version{}, err
	}
	return Merge(base, child), nil
}

func versionDirs(app *core.App) map[string]bool {
	m := map[string]bool{}
	ents, _ := os.ReadDir(app.Path("data/shared/versions"))
	for _, e := range ents {
		m[e.Name()] = true
	}
	return m
}

// runInstaller usa el instalador oficial, que aplica sus propios parches.
func runInstaller(ctx context.Context, app *core.App, mc, loader, lv, java string) (string, error) {
	var u, id string
	if loader == "forge" {
		full := mc + "-" + lv
		u = app.EP.ForgeMaven + "/" + full + "/forge-" + full + "-installer.jar"
		id = mc + "-forge-" + lv
	} else {
		u = app.EP.NeoForgeMaven + "/" + lv + "/neoforge-" + lv + "-installer.jar"
		id = "neoforge-" + lv
	}
	jar := app.Path("data/cache", loader+"-"+lv+"-installer.jar")
	if err := app.Download(ctx, core.File{URL: u, Path: jar}); err != nil {
		return "", err
	}
	shared := app.Path("data/shared")
	profiles := app.Path("data/shared/launcher_profiles.json") // lo exige el instalador
	if _, err := os.Stat(profiles); err != nil {
		if err := core.WriteJSON(profiles, map[string]any{"profiles": map[string]any{}}); err != nil {
			return "", err
		}
	}
	before := versionDirs(app)
	cmd := exec.CommandContext(ctx, java, "-jar", jar, "--installClient", shared)
	cmd.Dir = app.Path("data/cache")
	core.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	_ = os.WriteFile(app.Path("data/installer.log"), out, 0o644)
	if err != nil {
		return "", fmt.Errorf("el instalador de %s falló (ver data/installer.log): %w", loader, err)
	}
	if _, err := os.Stat(versionPath(app, id)); err == nil {
		return id, nil
	}
	for name := range versionDirs(app) { // nombres antiguos distintos
		if !before[name] && strings.Contains(name, "forge") {
			return name, nil
		}
	}
	return "", errors.New("el instalador terminó pero no creó la versión esperada")
}
