package mods

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
)

var cfLoader = map[string]string{"forge": "1", "fabric": "4", "quilt": "5", "neoforge": "6"}

func (m *Manager) cf(ctx context.Context, path string, out any) error {
	k := m.App.Config().CurseForgeKey
	if k == "" {
		return errors.New("falta la clave de API de CurseForge en Ajustes")
	}
	return m.App.GetJSON(ctx, m.App.EP.CurseForge+path, map[string]string{"x-api-key": k, "Accept": "application/json"}, out)
}

type cfMod struct {
	ID        int
	Slug      string
	Name      string
	Summary   string
	Downloads float64 `json:"downloadCount"`
}

func (m *Manager) cfSearch(ctx context.Context, t target, q string) ([]Result, error) {
	var r struct{ Data []cfMod }
	v := url.Values{"gameId": {"432"}, "classId": {"6"}, "searchFilter": {q}, "gameVersion": {t.mc},
		"modLoaderType": {cfLoader[t.loader]}, "pageSize": {"20"}, "sortField": {"2"}, "sortOrder": {"desc"}}
	if err := m.cf(ctx, "/mods/search?"+v.Encode(), &r); err != nil {
		return nil, err
	}
	out := []Result{}
	for _, x := range r.Data {
		out = append(out, Result{"curseforge", strconv.Itoa(x.ID), x.Slug, x.Name, x.Summary, int64(x.Downloads), ""})
	}
	return out, nil
}

type cfF struct {
	ID          int
	FileName    string `json:"fileName"`
	DisplayName string `json:"displayName"`
	DownloadURL string `json:"downloadUrl"`
	ReleaseType int    `json:"releaseType"` // 1 = estable
	Date        string `json:"fileDate"`
	Hashes      []struct {
		Value string
		Algo  int
	}
	Deps []struct {
		ModID    int `json:"modId"`
		Relation int `json:"relationType"` // 3 = obligatoria, 5 = incompatible
	} `json:"dependencies"`
}

func (m *Manager) cfFile(ctx context.Context, t target, project string) (Item, error) {
	if _, err := strconv.Atoi(project); err != nil {
		return Item{}, errors.New("ID de CurseForge no válido")
	}
	var mod struct{ Data cfMod }
	if err := m.cf(ctx, "/mods/"+project, &mod); err != nil {
		return Item{}, err
	}
	var files struct{ Data []cfF }
	v := url.Values{"gameVersion": {t.mc}, "modLoaderType": {cfLoader[t.loader]}, "pageSize": {"50"}}
	if err := m.cf(ctx, "/mods/"+project+"/files?"+v.Encode(), &files); err != nil {
		return Item{}, err
	}
	l := files.Data
	if len(l) == 0 {
		return Item{}, fmt.Errorf("%s: %w con %s %s", mod.Data.Name, errNoBuild, t.loader, t.mc)
	}
	sort.SliceStable(l, func(i, j int) bool {
		if (l[i].ReleaseType == 1) != (l[j].ReleaseType == 1) {
			return l[i].ReleaseType == 1
		}
		return l[i].Date > l[j].Date
	})
	f := l[0]
	if f.DownloadURL == "" {
		return Item{}, fmt.Errorf("el autor de %s no permite descargarlo desde otros launchers: bájalo de curseforge.com y ponlo en la carpeta mods", mod.Data.Name)
	}
	it := Item{Source: "curseforge", Project: project, Slug: mod.Data.Slug, Title: mod.Data.Name, File: f.FileName, Version: f.DisplayName, URL: f.DownloadURL}
	for _, h := range f.Hashes {
		if h.Algo == 1 {
			it.Sum = h.Value
		}
	}
	for _, d := range f.Deps {
		switch d.Relation {
		case 3:
			it.deps = append(it.deps, dep{project: strconv.Itoa(d.ModID)})
		case 5:
			it.bad = append(it.bad, strconv.Itoa(d.ModID))
		}
	}
	return it, nil
}
