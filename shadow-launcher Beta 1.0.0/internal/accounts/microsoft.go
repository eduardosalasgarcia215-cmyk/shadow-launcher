package accounts

// Flujo "device code": Microsoft -> Xbox Live -> XSTS -> Minecraft.
import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"shadowlauncher/internal/core"
)

const msBase = "https://login.microsoftonline.com/consumers/oauth2/v2.0"
const scope = "XboxLive.signin offline_access"

type DeviceCode struct {
	DeviceCode string `json:"device_code"`
	UserCode   string `json:"user_code"`
	URI        string `json:"verification_uri"`
	ExpiresIn  int    `json:"expires_in"`
	Interval   int    `json:"interval"`
}

type msToken struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Error   string `json:"error"`
	Desc    string `json:"error_description"`
}

func (s *Store) post(ctx context.Context, u, contentType string, body []byte, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", core.UserAgent)
	res, err := s.app.HTTP.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	err = json.NewDecoder(res.Body).Decode(out)
	return res.StatusCode, err
}

func (s *Store) form(ctx context.Context, u string, v url.Values, out any) error {
	_, err := s.post(ctx, u, "application/x-www-form-urlencoded", []byte(v.Encode()), out)
	return err
}

func (s *Store) StartDevice(ctx context.Context) (DeviceCode, error) {
	id := s.app.Config().MSClientID
	var d struct {
		DeviceCode
		Desc string `json:"error_description"`
	}
	if id == "" {
		return d.DeviceCode, errors.New("falta microsoftClientId en Ajustes (consulta el README)")
	}
	err := s.form(ctx, msBase+"/devicecode", url.Values{"client_id": {id}, "scope": {scope}}, &d)
	if err == nil && d.DeviceCode.DeviceCode == "" {
		err = errors.New("Microsoft rechazó la solicitud: " + d.Desc)
	}
	return d.DeviceCode, err
}

// FinishDevice espera a que el usuario autorice el código en el navegador.
func (s *Store) FinishDevice(ctx context.Context, d DeviceCode) error {
	wait := time.Duration(max(d.Interval, 5)) * time.Second
	ctx, cancel := context.WithTimeout(ctx, time.Duration(max(d.ExpiresIn, 60))*time.Second)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return errors.New("el código caducó")
		case <-time.After(wait):
		}
		var t msToken
		if err := s.form(ctx, msBase+"/token", url.Values{"client_id": {s.app.Config().MSClientID},
			"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {d.DeviceCode}}, &t); err != nil {
			return err
		}
		switch t.Error {
		case "":
			return s.exchange(ctx, t)
		case "authorization_pending":
		case "slow_down":
			wait += 5 * time.Second
		default:
			return errors.New(t.Desc)
		}
	}
}

// Fresh devuelve una cuenta lista para jugar, renovando el token si hace falta.
func (s *Store) Fresh(ctx context.Context) (Account, error) {
	a := s.Current()
	if a == nil {
		return Account{}, errors.New("primero crea un perfil o inicia sesión")
	}
	if a.Type == "offline" || time.Now().Before(a.Expires.Add(-5*time.Minute)) {
		return *a, nil
	}
	if a.Refresh == "" {
		return *a, errors.New("la sesión caducó: vuelve a iniciar sesión")
	}
	var t msToken
	if err := s.form(ctx, msBase+"/token", url.Values{"client_id": {s.app.Config().MSClientID},
		"grant_type": {"refresh_token"}, "refresh_token": {a.Refresh}, "scope": {scope}}, &t); err != nil {
		return *a, err
	}
	if t.Error != "" {
		return *a, errors.New("no se pudo renovar la sesión: " + t.Desc)
	}
	if err := s.exchange(ctx, t); err != nil {
		return *a, err
	}
	return *s.Current(), nil
}

type xbl struct {
	Token  string `json:"Token"`
	XErr   int64  `json:"XErr"`
	Claims struct {
		XUI []struct {
			UHS string `json:"uhs"`
		} `json:"xui"`
	} `json:"DisplayClaims"`
}

func (s *Store) json(ctx context.Context, u string, in, out any) (int, error) {
	b, err := json.Marshal(in)
	if err != nil {
		return 0, err
	}
	return s.post(ctx, u, "application/json", b, out)
}

func (s *Store) exchange(ctx context.Context, t msToken) error {
	var user, xsts xbl
	if _, err := s.json(ctx, "https://user.auth.xboxlive.com/user/authenticate", map[string]any{
		"Properties":   map[string]any{"AuthMethod": "RPS", "SiteName": "user.auth.xboxlive.com", "RpsTicket": "d=" + t.Access},
		"RelyingParty": "http://auth.xboxlive.com", "TokenType": "JWT"}, &user); err != nil {
		return fmt.Errorf("Xbox Live: %w", err)
	}
	if _, err := s.json(ctx, "https://xsts.auth.xboxlive.com/xsts/authorize", map[string]any{
		"Properties":   map[string]any{"SandboxId": "RETAIL", "UserTokens": []string{user.Token}},
		"RelyingParty": "rp://api.minecraftservices.com/", "TokenType": "JWT"}, &xsts); err != nil {
		return fmt.Errorf("XSTS: %w", err)
	}
	if xsts.Token == "" || len(xsts.Claims.XUI) == 0 {
		return fmt.Errorf("Xbox rechazó la cuenta (XErr %d): revisa que tenga perfil Xbox o permiso familiar", xsts.XErr)
	}
	var mc struct {
		Access    string `json:"access_token"`
		ExpiresIn int    `json:"expires_in"`
	}
	code, err := s.json(ctx, "https://api.minecraftservices.com/authentication/login_with_xbox", map[string]string{
		"identityToken": "XBL3.0 x=" + xsts.Claims.XUI[0].UHS + ";" + xsts.Token}, &mc)
	if code == http.StatusForbidden {
		return errors.New("Mojang aún no ha aprobado tu aplicación de Azure (consulta el README)")
	}
	if err != nil || mc.Access == "" {
		return fmt.Errorf("servicios de Minecraft: HTTP %d", code)
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.minecraftservices.com/minecraft/profile", nil)
	req.Header.Set("Authorization", "Bearer "+mc.Access)
	res, err := s.app.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var p struct{ ID, Name string }
	if err := json.NewDecoder(res.Body).Decode(&p); err != nil || p.ID == "" {
		return errors.New("esta cuenta no tiene Minecraft: Java Edition")
	}
	return s.save(Account{Type: "microsoft", Name: p.Name, UUID: strings.ReplaceAll(p.ID, "-", ""),
		AccessToken: mc.Access, Refresh: t.Refresh, Expires: time.Now().Add(time.Duration(mc.ExpiresIn) * time.Second)})
}
