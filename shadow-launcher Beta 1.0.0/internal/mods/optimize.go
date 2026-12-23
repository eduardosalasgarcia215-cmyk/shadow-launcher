package mods

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"shadowlauncher/catalog"
)

type Catalog struct {
	Mods map[string]struct {
		Tier string `json:"tier"` // core | extra | lowend
		Why  string `json:"why"`
	} `json:"mods"`
	Conflicts [][]string `json:"conflicts"`
	Families  []struct {
		Name    string              `json:"name"`
		Match   []string            `json:"match"`
		Loaders map[string][]string `json:"loaders"`
	} `json:"families"`
}

// Catalog usa catalog/catalog.json del disco (editable) o el incrustado.
func (m *Manager) Catalog() Catalog {
	var c Catalog
	if b, err := os.ReadFile(m.App.Path("catalog/catalog.json")); err == nil {
		if json.Unmarshal(b, &c) == nil {
			return c
		}
		m.App.Logf("catalog/catalog.json no es válido; se usa el incluido")
		c = Catalog{}
	}
	_ = json.Unmarshal(catalog.Default, &c)
	return c
}

type Suggestion struct {
	Slug string `json:"slug"`
	Why  string `json:"why"`
}

func tierIn(tier, preset string) bool {
	switch tier {
	case "core":
		return true
	case "extra":
		return preset != "low"
	}
	return preset == "low" || preset == "balanced"
}

// Suggest lista los mods para una versión, loader y perfil.
func (c Catalog) Suggest(mc, loader, preset string) []Suggestion {
	if loader == "quilt" {
		loader = "fabric"
	}
	out := []Suggestion{}
	for _, f := range c.Families {
		for _, p := range f.Match {
			// "1.21" debe cubrir 1.21 y 1.21.x, pero no 1.210.
			p = strings.TrimSuffix(p, ".")
			if mc != p && !strings.HasPrefix(mc, p+".") {
				continue
			}
			for _, s := range f.Loaders[loader] {
				if tierIn(c.Mods[s].Tier, preset) {
					out = append(out, Suggestion{s, c.Mods[s].Why})
				}
			}
			return out
		}
	}
	return out
}

// Optimize instala el catálogo; lo que no exista para la versión se omite.
func (m *Manager) Optimize(ctx context.Context) error {
	t, err := m.target()
	if err != nil {
		return err
	}
	list := m.Catalog().Suggest(t.mc, t.loader, m.App.Config().Preset)
	if len(list) == 0 {
		return errors.New("el catálogo no tiene mods para esta versión y loader")
	}
	if t.loader == "fabric" || t.loader == "quilt" { // necesaria para el menú del juego
		list = append(list, Suggestion{Slug: "fabric-api"})
	}
	var skipped []string
	ok := 0
	for _, s := range list {
		if _, err := m.Install(ctx, "modrinth", s.Slug); err != nil {
			skipped = append(skipped, s.Slug)
			m.App.Logf("Omitido %s: %v", s.Slug, err)
			continue
		}
		ok++
	}
	m.App.Logf("Optimización lista: %d correctos, %d omitidos %s", ok, len(skipped), strings.Join(skipped, ", "))
	if ok == 0 {
		return errors.New("no se pudo instalar ningún mod del catálogo")
	}
	return nil
}
