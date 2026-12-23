package game

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"shadowlauncher/internal/core"
)

// MavenPath convierte grupo:artefacto:versión[:clasificador][@ext] en ruta.
func MavenPath(name string) (string, error) {
	ext := "jar"
	if i := strings.LastIndex(name, "@"); i > 0 {
		name, ext = name[:i], name[i+1:]
	}
	p := strings.Split(name, ":")
	if len(p) < 3 || strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return "", errors.New("librería no válida: " + name)
	}
	file := p[1] + "-" + p[2]
	if len(p) > 3 {
		file += "-" + p[3]
	}
	return strings.ReplaceAll(p[0], ".", "/") + "/" + p[1] + "/" + p[2] + "/" + file + "." + ext, nil
}

func libFile(app *core.App, rel string) (string, error) {
	if strings.Contains(rel, "..") || strings.HasPrefix(rel, "/") {
		return "", errors.New("ruta de librería no válida")
	}
	return app.Path("data/shared/libraries", filepath.FromSlash(rel)), nil
}

type Installed struct {
	Classpath          []string
	Natives, ClientJar string
	AssetsDir          string
}

// Install descarga cliente, librerías, assets y extrae nativos.
func Install(ctx context.Context, app *core.App, v Version, mc, instanceDir string) (Installed, error) {
	var in Installed
	var files []core.File
	var natives []string
	for _, l := range v.Libraries {
		if !Allowed(l.Rules) {
			continue
		}
		if c, ok := l.Natives[OSName()]; ok && l.Downloads != nil { // formato antiguo
			c = strings.ReplaceAll(c, "${arch}", "64")
			if a, ok := l.Downloads.Classifiers[c]; ok {
				p, err := libFile(app, a.Path)
				if err != nil {
					return in, err
				}
				files = append(files, core.File{URL: a.URL, Path: p, Sum: a.SHA1})
				natives = append(natives, p)
			}
			if l.Downloads.Artifact == nil {
				continue
			}
		}
		var a Artifact
		if l.Downloads != nil && l.Downloads.Artifact != nil {
			a = *l.Downloads.Artifact
		} else {
			rel, err := MavenPath(l.Name)
			if err != nil {
				return in, err
			}
			repo := l.URL
			if repo == "" {
				repo = "https://libraries.minecraft.net/"
			}
			a = Artifact{Path: rel, URL: strings.TrimSuffix(repo, "/") + "/" + rel, SHA1: l.SHA1}
		}
		p, err := libFile(app, a.Path)
		if err != nil {
			return in, err
		}
		if a.URL != "" { // URL vacía: la generó el instalador en disco
			files = append(files, core.File{URL: a.URL, Path: p, Sum: a.SHA1})
		}
		in.Classpath = append(in.Classpath, p)
	}
	baseJar := app.Path("data/shared/versions", mc, mc+".jar")
	files = append(files, core.File{URL: v.Downloads.Client.URL, Path: baseJar, Sum: v.Downloads.Client.SHA1})
	app.Logf("Comprobando %d librerías", len(files))
	if err := app.DownloadAll(ctx, files, "Librerías"); err != nil {
		return in, err
	}
	// Los loaders esperan el jar con el nombre de su propia versión.
	in.ClientJar = app.Path("data/shared/versions", v.ID, v.ID+".jar")
	if v.ID != mc {
		if err := copyFile(baseJar, in.ClientJar); err != nil {
			return in, err
		}
	}
	in.Classpath = append(in.Classpath, in.ClientJar)

	in.Natives = app.Path("data/natives", v.ID)
	if err := os.MkdirAll(in.Natives, 0o755); err != nil {
		return in, err
	}
	for _, n := range natives {
		if err := extractNatives(n, in.Natives); err != nil {
			return in, err
		}
	}
	return in, assets(ctx, app, v, instanceDir, &in)
}

func assets(ctx context.Context, app *core.App, v Version, instanceDir string, in *Installed) error {
	in.AssetsDir = app.Path("data/shared/assets")
	if !core.SafeName(v.AssetIndex.ID) {
		return errors.New("índice de assets no válido")
	}
	idxPath := filepath.Join(in.AssetsDir, "indexes", v.AssetIndex.ID+".json")
	if err := app.Download(ctx, core.File{URL: v.AssetIndex.URL, Path: idxPath, Sum: v.AssetIndex.SHA1}); err != nil {
		return err
	}
	b, err := os.ReadFile(idxPath)
	if err != nil {
		return err
	}
	var idx struct {
		Virtual bool
		Map     bool `json:"map_to_resources"`
		Objects map[string]struct{ Hash string }
	}
	if err := json.Unmarshal(b, &idx); err != nil {
		return err
	}
	var files []core.File
	for _, o := range idx.Objects {
		if len(o.Hash) != 40 || !core.SafeName(o.Hash) {
			return errors.New("asset no válido")
		}
		files = append(files, core.File{URL: app.EP.Assets + "/" + o.Hash[:2] + "/" + o.Hash,
			Path: filepath.Join(in.AssetsDir, "objects", o.Hash[:2], o.Hash), Sum: o.Hash})
	}
	app.Logf("Comprobando %d assets", len(files))
	if err := app.DownloadAll(ctx, files, "Assets"); err != nil {
		return err
	}
	if !idx.Virtual && !idx.Map { // versiones antiguas usan nombres reales
		return nil
	}
	dst := filepath.Join(in.AssetsDir, "virtual", v.AssetIndex.ID)
	if idx.Map {
		dst = filepath.Join(instanceDir, "resources")
	}
	for name, o := range idx.Objects {
		if strings.Contains(name, "..") {
			return errors.New("asset no válido")
		}
		if err := copyFile(filepath.Join(in.AssetsDir, "objects", o.Hash[:2], o.Hash), filepath.Join(dst, filepath.FromSlash(name))); err != nil {
			return err
		}
	}
	in.AssetsDir = dst
	return nil
}

func copyFile(src, dst string) error {
	s, err := os.Stat(src)
	if err != nil {
		return err
	}
	if d, err := os.Stat(dst); err == nil && d.Size() == s.Size() && !d.ModTime().Before(s.ModTime()) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

func extractNatives(jar, dir string) error {
	z, err := zip.OpenReader(jar)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		ext := strings.ToLower(filepath.Ext(f.Name))
		if ext != ".dll" && ext != ".so" && ext != ".dylib" {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(filepath.Join(dir, filepath.Base(f.Name))) // Base evita zip-slip
		if err != nil {
			r.Close()
			return err
		}
		_, err = io.Copy(out, r)
		r.Close()
		if err = errors.Join(err, out.Close()); err != nil {
			return err
		}
	}
	return nil
}
