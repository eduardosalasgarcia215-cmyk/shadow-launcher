// Package server expone la API local que usa la interfaz.
package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"shadowlauncher/internal/accounts"
	"shadowlauncher/internal/core"
	"shadowlauncher/internal/game"
	"shadowlauncher/internal/jvm"
	"shadowlauncher/internal/mods"
	"shadowlauncher/web"
)

type Server struct {
	App      *core.App
	Accounts *accounts.Store
	Mods     *mods.Manager
	Token    string
	clients  atomic.Int32
	mu       sync.Mutex
	game     *exec.Cmd
	lastErr  string
}

func New(app *core.App) *Server {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return &Server{App: app, Accounts: accounts.Open(app), Mods: &mods.Manager{App: app}, Token: hex.EncodeToString(b)}
}

// Idle indica que no hay ventana, tarea ni juego activos.
func (s *Server) Idle() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.clients.Load() == 0 && s.App.Busy() == "" && s.game == nil
}

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		v = map[string]string{"error": err.Error()}
	} else if v == nil {
		v = map[string]bool{"ok": true}
	}
	_ = json.NewEncoder(w).Encode(v)
}

// background ejecuta una tarea larga; la interfaz sigue su estado.
func (s *Server) background(name string, fn func(context.Context) error) error {
	done, err := s.App.Begin(name)
	if err != nil {
		return err
	}
	s.setErr("")
	go func() {
		defer done()
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
		defer cancel()
		if err := fn(ctx); err != nil {
			s.setErr(err.Error())
			s.App.Logf("ERROR: %v", err)
		}
	}()
	return nil
}

func (s *Server) setErr(e string) { s.mu.Lock(); s.lastErr = e; s.mu.Unlock() }

func (s *Server) instance() (string, error) {
	c := s.App.Config()
	return s.App.EnsureInstance(c.MinecraftVersion, c.Loader)
}

func (s *Server) state() map[string]any {
	c := s.App.Config()
	ram := core.TotalRAMMB()
	st := map[string]any{"config": c, "version": core.Version, "totalRamMB": ram, "busy": s.App.Busy(),
		"logs": s.App.Logs(), "account": nil, "installed": map[string]mods.Item{},
		"suggestions": s.Mods.Catalog().Suggest(c.MinecraftVersion, c.Loader, c.Preset)}
	if a := s.Accounts.Current(); a != nil {
		st["account"] = map[string]string{"type": a.Type, "name": a.Name, "uuid": a.UUID}
	}
	st["accounts"] = s.Accounts.List()
	if dir, err := s.instance(); err == nil {
		st["installed"] = mods.Installed(dir)
		st["instance"] = dir
	}
	s.mu.Lock()
	st["running"], st["error"] = s.game != nil, s.lastErr
	s.mu.Unlock()
	return st
}

func (s *Server) launch(ctx context.Context) error {
	s.mu.Lock()
	running := s.game != nil
	s.mu.Unlock()
	if running {
		return errors.New("el juego ya está abierto")
	}
	acc, err := s.Accounts.Fresh(ctx)
	if err != nil {
		return err
	}
	cfg := s.App.Config()
	cmd, err := game.Launch(ctx, s.App, acc, func(string) error {
		if cfg.Loader == "vanilla" {
			return nil
		}
		if cfg.AutoOptimize {
			if err := s.Mods.Optimize(ctx); err != nil {
				return err
			}
		}
		dir, err := s.instance()
		if err != nil {
			return err
		}
		return mods.DisableBroken(dir, s.App.Logf)
	})
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.game = cmd
	s.mu.Unlock()
	go func() {
		err := cmd.Wait()
		if c, ok := cmd.Stdout.(interface{ Close() error }); ok {
			c.Close()
		}
		s.mu.Lock()
		s.game = nil
		if err != nil {
			s.lastErr = "El juego se cerró con un error: revisa logs/launcher-output.log en la instancia"
		}
		s.mu.Unlock()
		s.App.Logf("Juego cerrado (%v)", err)
	}()
	return nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	get := func(p string, fn func(r *http.Request) (any, error)) {
		mux.HandleFunc("GET /api/"+p, func(w http.ResponseWriter, r *http.Request) { v, err := fn(r); reply(w, v, err) })
	}
	post := func(p string, fn func(r *http.Request, body map[string]string) (any, error)) {
		mux.HandleFunc("POST /api/"+p, func(w http.ResponseWriter, r *http.Request) {
			body := map[string]string{}
			_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body)
			v, err := fn(r, body)
			reply(w, v, err)
		})
	}
	get("state", func(*http.Request) (any, error) { return s.state(), nil })
	get("versions", func(r *http.Request) (any, error) {
		l, err := game.Releases(r.Context(), s.App)
		ids := []string{}
		for _, v := range l {
			ids = append(ids, v.ID)
		}
		return ids, err
	})
	get("loader-version", func(r *http.Request) (any, error) {
		c := s.App.Config()
		if c.Loader == "vanilla" || c.MinecraftVersion == "" {
			return map[string]string{"version": ""}, nil
		}
		v, err := game.LoaderVersion(r.Context(), s.App, c.MinecraftVersion, c.Loader)
		return map[string]string{"version": v}, err
	})
	get("jvm", func(*http.Request) (any, error) {
		c := s.App.Config()
		java := 25
		if strings.HasPrefix(c.MinecraftVersion, "1.") {
			java = 21
		}
		return jvm.Generate(jvm.Input{Java: java, TotalMB: core.TotalRAMMB(), RequestedMB: c.RAMMB,
			Cores: runtime.NumCPU(), Preset: c.Preset, GC: c.GC}), nil
	})
	mux.HandleFunc("POST /api/config", func(w http.ResponseWriter, r *http.Request) {
		c := s.App.Config() // los campos ausentes conservan su valor
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c); err != nil {
			reply(w, nil, err)
			return
		}
		err := s.App.SetConfig(c)
		if err == nil {
			if dir, ierr := s.instance(); ierr == nil {
				err = s.App.WriteOverlayKey(dir, c.OverlayKey)
			}
		}
		reply(w, nil, err)
	})
	post("account/offline", func(_ *http.Request, b map[string]string) (any, error) {
		return nil, s.Accounts.UseOffline(b["name"])
	})
	post("account/select", func(_ *http.Request, b map[string]string) (any, error) { return nil, s.Accounts.Select(b["uuid"]) })
	post("account/logout", func(*http.Request, map[string]string) (any, error) { return nil, s.Accounts.Logout() })
	post("account/microsoft", func(r *http.Request, _ map[string]string) (any, error) {
		d, err := s.Accounts.StartDevice(r.Context())
		if err != nil {
			return nil, err
		}
		go func() {
			if err := s.Accounts.FinishDevice(context.Background(), d); err != nil {
				s.setErr(err.Error())
				s.App.Logf("ERROR de inicio de sesión: %v", err)
				return
			}
			s.App.Logf("Sesión Microsoft iniciada")
		}()
		_ = core.OpenURL("https://www.microsoft.com/link")
		return map[string]string{"code": d.UserCode, "url": d.URI}, nil
	})
	get("mods/search", func(r *http.Request) (any, error) {
		return s.Mods.Search(r.Context(), r.URL.Query().Get("source"), r.URL.Query().Get("q"))
	})
	post("mods/install", func(_ *http.Request, b map[string]string) (any, error) {
		return nil, s.background("instalando mod", func(ctx context.Context) error {
			_, err := s.Mods.Install(ctx, b["source"], b["id"])
			return err
		})
	})
	post("mods/remove", func(_ *http.Request, b map[string]string) (any, error) {
		done, err := s.App.Begin("quitando mod")
		if err != nil {
			return nil, err
		}
		defer done()
		dir, err := s.instance()
		if err != nil {
			return nil, err
		}
		return nil, mods.Remove(dir, b["key"])
	})
	post("optimize", func(*http.Request, map[string]string) (any, error) {
		return nil, s.background("instalando optimización", s.Mods.Optimize)
	})
	post("launch", func(*http.Request, map[string]string) (any, error) {
		return nil, s.background("preparando el juego", s.launch)
	})
	post("clean", func(*http.Request, map[string]string) (any, error) {
		done, err := s.App.Begin("limpiando caché")
		if err != nil {
			return nil, err
		}
		defer done()
		s.mu.Lock()
		running := s.game != nil
		s.mu.Unlock()
		if running {
			return nil, errors.New("cierra el juego antes de limpiar")
		}
		n, size, err := s.App.CleanCache()
		s.App.Logf("Caché limpiada: %d archivos, %.1f MB", n, float64(size)/1e6)
		return map[string]any{"files": n, "bytes": size}, err
	})
	post("open-folder", func(*http.Request, map[string]string) (any, error) {
		dir, err := s.instance()
		if err != nil {
			return nil, err
		}
		return nil, core.OpenFolder(dir)
	})
	// La ventana mantiene esta conexión abierta; al cerrarse, el proceso termina.
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		s.clients.Add(1)
		defer s.clients.Add(-1)
		w.Header().Set("Content-Type", "text/event-stream")
		f, _ := w.(http.Flusher)
		for {
			if _, err := w.Write([]byte(": ok\n\n")); err != nil {
				return
			}
			if f != nil {
				f.Flush()
			}
			select {
			case <-r.Context().Done():
				return
			case <-time.After(10 * time.Second):
			}
		}
	})
	mux.Handle("GET /", http.FileServerFS(web.FS))
	return s.guard(mux)
}

// guard bloquea otras webs: exige Host local (anti DNS rebinding) y token.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil || host != "127.0.0.1" {
			http.Error(w, "host no permitido", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			t := r.Header.Get("X-Shadow-Token")
			if r.URL.Path == "/api/events" {
				t = r.URL.Query().Get("t")
			}
			if subtle.ConstantTimeCompare([]byte(t), []byte(s.Token)) != 1 {
				http.Error(w, "no autorizado", http.StatusUnauthorized)
				return
			}
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
