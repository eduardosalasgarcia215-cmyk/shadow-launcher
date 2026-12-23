// Package accounts gestiona perfiles offline y sesiones Microsoft.
package accounts

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"sync"
	"time"

	"shadowlauncher/internal/core"
)

type Account struct {
	Type string `json:"type"` // offline | microsoft
	Name string `json:"name"`
	UUID string `json:"uuid"`
	// Solo en memoria; el refresh token se guarda cifrado.
	AccessToken string    `json:"-"`
	Expires     time.Time `json:"-"`
	Refresh     string    `json:"-"`
	Protected   string    `json:"protectedRefresh,omitempty"`
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9_]{3,16}$`)

// OfflineUUID replica Java: UUID.nameUUIDFromBytes("OfflinePlayer:"+nombre).
func OfflineUUID(name string) string {
	h := md5.Sum([]byte("OfflinePlayer:" + name))
	h[6] = h[6]&0x0f | 0x30
	h[8] = h[8]&0x3f | 0x80
	return hex.EncodeToString(h[:])
}

type Store struct {
	app  *core.App
	mu   sync.Mutex
	cur  *Account
	list []Account
}

type saved struct {
	Current  string    `json:"current"`
	Accounts []Account `json:"accounts"`
}

func decrypt(a *Account) {
	if raw, err := base64.StdEncoding.DecodeString(a.Protected); err == nil && a.Protected != "" {
		if dec, err := core.Unprotect(raw); err == nil {
			a.Refresh = string(dec)
		}
	}
}

func Open(app *core.App) *Store {
	s := &Store{app: app}
	var d saved
	if b, err := os.ReadFile(app.Path("data/accounts.json")); err == nil {
		_ = json.Unmarshal(b, &d)
	} else if b, err := os.ReadFile(app.Path("data/account.json")); err == nil { // formato anterior
		var a Account
		if json.Unmarshal(b, &a) == nil && a.UUID != "" {
			d = saved{a.UUID, []Account{a}}
		}
	}
	for _, a := range d.Accounts {
		decrypt(&a)
		s.list = append(s.list, a)
		if a.UUID == d.Current {
			c := a
			s.cur = &c
		}
	}
	return s
}

func (s *Store) Current() *Account {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur == nil {
		return nil
	}
	c := *s.cur
	return &c
}

func (s *Store) List() []map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []map[string]string{}
	for _, a := range s.list {
		out = append(out, map[string]string{"type": a.Type, "name": a.Name, "uuid": a.UUID})
	}
	return out
}

// write requiere s.mu tomado.
func (s *Store) write() error {
	d := saved{Accounts: s.list}
	if s.cur != nil {
		d.Current = s.cur.UUID
	}
	return core.WriteJSON(s.app.Path("data/accounts.json"), d)
}

func (s *Store) save(a Account) error {
	a.Protected = ""
	if a.Refresh != "" {
		if enc, err := core.Protect([]byte(a.Refresh)); err == nil {
			a.Protected = base64.StdEncoding.EncodeToString(enc)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cur = &a
	for i := range s.list {
		if s.list[i].UUID == a.UUID {
			s.list[i] = a
			return s.write()
		}
	}
	s.list = append(s.list, a)
	return s.write()
}

func (s *Store) Select(uuid string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.list {
		if a.UUID == uuid {
			c := a
			s.cur = &c
			return s.write()
		}
	}
	return errors.New("esa cuenta no existe")
}

func (s *Store) UseOffline(name string) error {
	if !nameRe.MatchString(name) {
		return errors.New("el nombre debe tener 3-16 letras, números o _")
	}
	return s.save(Account{Type: "offline", Name: name, UUID: OfflineUUID(name)})
}

// Logout quita la cuenta activa y pasa a la primera que quede.
func (s *Store) Logout() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur == nil {
		return nil
	}
	rest := []Account{}
	for _, a := range s.list {
		if a.UUID != s.cur.UUID {
			rest = append(rest, a)
		}
	}
	s.list, s.cur = rest, nil
	if len(rest) > 0 {
		c := rest[0]
		s.cur = &c
	}
	_ = os.Remove(s.app.Path("data/account.json"))
	return s.write()
}
