// Package mods busca, resuelve dependencias e instala mods en una instancia.
package mods

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"shadowlauncher/internal/core"
)

type Result struct {
	Source      string `json:"source"`
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Downloads   int64  `json:"downloads"`
	Icon        string `json:"icon"`
}

// Item es un archivo que se va a instalar.
type Item struct {
	Source  string `json:"source"`
	Project string `json:"project"`
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	File    string `json:"file"`
	Version string `json:"version"`
	URL     string `json:"-"`
	Sum     string `json:"-"`
	deps    []dep
	bad     []string // IDs de proyectos declarados incompatibles
}

type dep struct{ project, version string }

type Manager struct {
	App *core.App
}

func key(source, project string) string { return source + ":" + project }

func manifestPath(dir string) string { return filepath.Join(dir, "mods", ".shadow-mods.json") }

// Installed lee el registro y descarta entradas cuyo jar ya no existe.
func Installed(dir string) map[string]Item {
	m := map[string]Item{}
	if b, err := os.ReadFile(manifestPath(dir)); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	for k, it := range m {
		if _, err := os.Stat(filepath.Join(dir, "mods", filepath.Base(it.File))); err != nil {
			delete(m, k)
		}
	}
	return m
}

func Remove(dir, k string) error {
	m := Installed(dir)
	it, ok := m[k]
	if !ok {
		return errors.New("ese mod no está instalado por el launcher")
	}
	if err := os.Remove(filepath.Join(dir, "mods", filepath.Base(it.File))); err != nil {
		return err
	}
	delete(m, k)
	return core.WriteJSON(manifestPath(dir), m)
}

type target struct{ mc, loader string }

func (m *Manager) target() (target, error) {
	c := m.App.Config()
	if c.MinecraftVersion == "" || c.Loader == "vanilla" {
		return target{}, errors.New("elige una versión y un loader (Fabric, Quilt, Forge o NeoForge)")
	}
	return target{c.MinecraftVersion, c.Loader}, nil
}

func (m *Manager) Search(ctx context.Context, source, q string) ([]Result, error) {
	t, err := m.target()
	if err != nil {
		return nil, err
	}
	if source == "curseforge" {
		return m.cfSearch(ctx, t, q)
	}
	return m.mrSearch(ctx, t, q)
}

// resolve recorre las dependencias obligatorias sin repetir proyectos.
func (m *Manager) resolve(ctx context.Context, source, project string, t target, have map[string]Item) ([]Item, error) {
	var plan []Item
	queue := []dep{{project: project}}
	seen := map[string]bool{}
	for len(queue) > 0 {
		d := queue[0]
		queue = queue[1:]
		var it Item
		var err error
		if d.project != "" && (seen[d.project] || have[key(source, d.project)].File != "") {
			continue
		}
		if source == "curseforge" {
			it, err = m.cfFile(ctx, t, d.project)
		} else {
			it, err = m.mrVersion(ctx, t, d)
		}
		if err != nil {
			return nil, err
		}
		if seen[it.Project] || have[key(source, it.Project)].File != "" {
			continue
		}
		seen[it.Project], seen[d.project] = true, true
		plan = append(plan, it)
		queue = append(queue, it.deps...)
		if len(plan) > 40 {
			return nil, errors.New("demasiadas dependencias; instalación cancelada")
		}
	}
	return plan, nil
}

// checkConflicts compara el plan con lo instalado antes de descargar nada.
func (m *Manager) checkConflicts(plan []Item, have map[string]Item) error {
	all := append([]Item{}, plan...)
	for _, it := range have {
		all = append(all, it)
	}
	slugs, ids := map[string]string{}, map[string]string{}
	for _, it := range all {
		slugs[strings.ToLower(it.Slug)] = it.Title
		ids[key(it.Source, it.Project)] = it.Title
	}
	for _, it := range plan {
		for _, b := range it.bad {
			if other := ids[key(it.Source, b)]; other != "" {
				return fmt.Errorf("conflicto: %s es incompatible con %s", it.Title, other)
			}
		}
		for _, group := range m.Catalog().Conflicts {
			if !core.Contains(group, strings.ToLower(it.Slug)) {
				continue
			}
			for _, s := range group {
				if s != strings.ToLower(it.Slug) && slugs[s] != "" {
					return fmt.Errorf("conflicto: %s y %s no pueden usarse juntos", it.Title, slugs[s])
				}
			}
		}
	}
	return nil
}

// Install instala un proyecto y sus dependencias en la instancia activa.
func (m *Manager) Install(ctx context.Context, source, project string) ([]Item, error) {
	t, err := m.target()
	if err != nil {
		return nil, err
	}
	dir, err := m.App.EnsureInstance(t.mc, t.loader)
	if err != nil {
		return nil, err
	}
	have := Installed(dir)
	for _, it := range have { // ya instalado (por ID o por slug)
		if it.Source == source && (it.Project == project || it.Slug == project) {
			return []Item{}, nil
		}
	}
	if off, _ := filepath.Glob(filepath.Join(dir, "mods", project+"*.disabled")); len(off) > 0 {
		return []Item{}, nil
	}
	plan, err := m.resolve(ctx, source, project, t, have)
	if err != nil {
		return nil, err
	}
	if err := m.checkConflicts(plan, have); err != nil {
		return nil, err
	}
	var files []core.File
	for i := range plan {
		name := filepath.Base(strings.ReplaceAll(plan[i].File, `\`, "/"))
		if !core.SafeName(name) || !strings.HasSuffix(strings.ToLower(name), ".jar") {
			return nil, fmt.Errorf("nombre de archivo no válido: %q", plan[i].File)
		}
		plan[i].File = name
		files = append(files, core.File{URL: plan[i].URL, Path: filepath.Join(dir, "mods", name), Sum: plan[i].Sum})
	}
	if err := m.App.DownloadAll(ctx, files, "Mods"); err != nil {
		return nil, err
	}
	for _, it := range plan {
		have[key(it.Source, it.Project)] = it
		m.App.Logf("Mod instalado: %s (%s)", it.Title, it.Version)
	}
	return plan, core.WriteJSON(manifestPath(dir), have)
}
