package mods

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type fabricMeta struct {
	ID      string         `json:"id"`
	Version string         `json:"version"`
	Breaks  map[string]any `json:"breaks"`
}

func readMeta(jar string) (f fabricMeta) {
	z, err := zip.OpenReader(jar)
	if err != nil {
		return
	}
	defer z.Close()
	if r, err := z.Open("fabric.mod.json"); err == nil {
		defer r.Close()
		_ = json.NewDecoder(r).Decode(&f)
	}
	return
}

func cmp(a, b string) int {
	p := func(s string) []string {
		s, _, _ = strings.Cut(s, "+")
		s, _, _ = strings.Cut(s, "-")
		return strings.Split(s, ".")
	}
	x, y := p(a), p(b)
	for i := 0; i < len(x) || i < len(y); i++ {
		var n, m int
		if i < len(x) {
			n, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			m, _ = strconv.Atoi(y[i])
		}
		if n != m {
			if n < m {
				return -1
			}
			return 1
		}
	}
	return 0
}

// matches evalúa un predicado de versión de Fabric (lista = O, espacios = Y).
func matches(v string, pred any) bool {
	if l, ok := pred.([]any); ok {
		for _, p := range l {
			if matches(v, p) {
				return true
			}
		}
		return false
	}
	s, ok := pred.(string)
	if !ok {
		return false
	}
	for _, t := range strings.Fields(s) {
		op := t[:len(t)-len(strings.TrimLeft(t, "<>=~^"))]
		w := t[len(op):]
		c := cmp(v, w)
		var r bool
		switch op {
		case "<":
			r = c < 0
		case "<=":
			r = c <= 0
		case ">":
			r = c > 0
		case ">=":
			r = c >= 0
		case "~", "^":
			n := 1
			if op == "~" {
				n = 2
			}
			a, b := strings.Split(v, "."), strings.Split(w, ".")
			r = c >= 0 && len(a) >= n && len(b) >= n && strings.Join(a[:n], ".") == strings.Join(b[:n], ".")
		default:
			if pre, wild := strings.CutSuffix(strings.ReplaceAll(w, "X", "x"), ".x"); wild {
				r = v == pre || strings.HasPrefix(v, pre+".")
			} else {
				r = w == "*" || c == 0
			}
		}
		if !r {
			return false
		}
	}
	return s != ""
}

// DisableBroken desactiva (.disabled) los mods cuyo "breaks" choca con otro instalado.
func DisableBroken(dir string, logf func(string, ...any)) error {
	files, _ := filepath.Glob(filepath.Join(dir, "mods", "*.jar"))
	metas, vers := map[string]fabricMeta{}, map[string]string{}
	for _, f := range files {
		m := readMeta(f)
		if m.ID != "" {
			metas[f], vers[m.ID] = m, m.Version
		}
	}
	for f, m := range metas {
		for id, pred := range m.Breaks {
			if v, ok := vers[id]; ok && matches(v, pred) {
				logf("Desactivado %s %s: incompatible con %s %s", m.ID, m.Version, id, v)
				if err := os.Rename(f, f+".disabled"); err != nil {
					return err
				}
				break
			}
		}
	}
	return nil
}
