package mods

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
)

// Quilt también carga mods de Fabric.
func mrLoaders(loader string) []string {
	if loader == "quilt" {
		return []string{"quilt", "fabric"}
	}
	return []string{loader}
}

func js(v any) string { b, _ := json.Marshal(v); return string(b) }

func (m *Manager) mrSearch(ctx context.Context, t target, q string) ([]Result, error) {
	var cats []string
	for _, l := range mrLoaders(t.loader) {
		cats = append(cats, "categories:"+l)
	}
	facets := [][]string{{"project_type:mod"}, cats, {"versions:" + t.mc}}
	var r struct {
		Hits []struct {
			ID    string `json:"project_id"`
			Slug  string
			Title string
			Desc  string `json:"description"`
			Down  int64  `json:"downloads"`
			Icon  string `json:"icon_url"`
		}
	}
	u := m.App.EP.Modrinth + "/search?limit=20&query=" + url.QueryEscape(q) + "&facets=" + url.QueryEscape(js(facets))
	if err := m.App.GetJSON(ctx, u, nil, &r); err != nil {
		return nil, err
	}
	out := []Result{}
	for _, h := range r.Hits {
		out = append(out, Result{"modrinth", h.ID, h.Slug, h.Title, h.Desc, h.Down, h.Icon})
	}
	return out, nil
}

type mrVer struct {
	ID      string `json:"id"`
	Project string `json:"project_id"`
	Number  string `json:"version_number"`
	Type    string `json:"version_type"`
	Files   []struct {
		URL      string
		Filename string
		Primary  bool
		Hashes   map[string]string
	}
	Deps []struct {
		Project string `json:"project_id"`
		Version string `json:"version_id"`
		Kind    string `json:"dependency_type"`
	} `json:"dependencies"`
}

var errNoBuild = errors.New("sin versión compatible")

func (m *Manager) mrVersion(ctx context.Context, t target, d dep) (Item, error) {
	var v mrVer
	if d.version != "" {
		if err := m.App.GetJSON(ctx, m.App.EP.Modrinth+"/version/"+url.PathEscape(d.version), nil, &v); err != nil {
			return Item{}, err
		}
	} else {
		var list []mrVer // Modrinth los devuelve del más nuevo al más antiguo
		u := m.App.EP.Modrinth + "/project/" + url.PathEscape(d.project) + "/version?loaders=" +
			url.QueryEscape(js(mrLoaders(t.loader))) + "&game_versions=" + url.QueryEscape(js([]string{t.mc}))
		if err := m.App.GetJSON(ctx, u, nil, &list); err != nil {
			return Item{}, err
		}
		if len(list) == 0 {
			return Item{}, fmt.Errorf("%s: %w con %s %s", d.project, errNoBuild, t.loader, t.mc)
		}
		v = list[0]
		for _, c := range list {
			if c.Type == "release" {
				v = c
				break
			}
		}
	}
	if len(v.Files) == 0 {
		return Item{}, errNoBuild
	}
	f := v.Files[0]
	for _, c := range v.Files {
		if c.Primary {
			f = c
		}
	}
	var p struct{ ID, Slug, Title string }
	if err := m.App.GetJSON(ctx, m.App.EP.Modrinth+"/project/"+url.PathEscape(v.Project), nil, &p); err != nil {
		return Item{}, err
	}
	sum := f.Hashes["sha512"]
	if sum == "" {
		sum = f.Hashes["sha1"]
	}
	it := Item{Source: "modrinth", Project: v.Project, Slug: p.Slug, Title: p.Title, File: f.Filename, Version: v.Number, URL: f.URL, Sum: sum}
	for _, x := range v.Deps {
		switch {
		case x.Kind == "required" && (x.Project != "" || x.Version != ""):
			it.deps = append(it.deps, dep{x.Project, x.Version})
		case x.Kind == "incompatible" && x.Project != "":
			it.bad = append(it.bad, x.Project)
		}
	}
	return it, nil
}
