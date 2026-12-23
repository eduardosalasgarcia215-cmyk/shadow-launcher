package game

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"shadowlauncher/internal/accounts"
	"shadowlauncher/internal/core"
	"shadowlauncher/internal/jvm"
)

func expand(raw []json.RawMessage) []string {
	var out []string
	for _, r := range raw {
		var s string
		if json.Unmarshal(r, &s) == nil {
			out = append(out, s)
			continue
		}
		var c struct {
			Rules []Rule
			Value json.RawMessage
		}
		if json.Unmarshal(r, &c) != nil || !Allowed(c.Rules) {
			continue
		}
		if json.Unmarshal(c.Value, &s) == nil {
			out = append(out, s)
			continue
		}
		var list []string
		if json.Unmarshal(c.Value, &list) == nil {
			out = append(out, list...)
		}
	}
	return out
}

// Command construye la línea de comandos completa.
func Command(app *core.App, v Version, in Installed, acc accounts.Account, gameDir string, flags []string) []string {
	cfg := app.Config()
	userType, token := "legacy", "0"
	if acc.Type == "microsoft" {
		userType, token = "msa", acc.AccessToken
	}
	cp := strings.Join(in.Classpath, string(os.PathListSeparator))
	vars := strings.NewReplacer(
		"${auth_player_name}", acc.Name, "${auth_uuid}", acc.UUID, "${auth_access_token}", token,
		"${auth_session}", token, "${auth_xuid}", "0", "${clientid}", "0", "${user_type}", userType,
		"${user_properties}", "{}", "${version_name}", v.ID, "${version_type}", v.Type,
		"${game_directory}", gameDir, "${assets_root}", in.AssetsDir, "${game_assets}", in.AssetsDir,
		"${assets_index_name}", v.AssetIndex.ID, "${natives_directory}", in.Natives,
		"${launcher_name}", "ShadowLauncher", "${launcher_version}", core.Version,
		"${classpath}", cp, "${classpath_separator}", string(os.PathListSeparator),
		"${library_directory}", app.Path("data/shared/libraries"),
		"${resolution_width}", strconv.Itoa(cfg.Width), "${resolution_height}", strconv.Itoa(cfg.Height))

	args := append([]string{}, flags...)
	jvmArgs := expand(v.Args.JVM)
	if len(v.Args.JVM) == 0 || v.LegacyArgs != "" && !core.Contains(jvmArgs, "-cp") {
		jvmArgs = append([]string{"-Djava.library.path=${natives_directory}", "-cp", "${classpath}"}, jvmArgs...)
	}
	for _, a := range jvmArgs {
		args = append(args, vars.Replace(a))
	}
	args = append(args, v.MainClass)
	gameArgs := expand(v.Args.Game)
	if v.LegacyArgs != "" {
		gameArgs = append(strings.Fields(v.LegacyArgs), gameArgs...)
	}
	for _, a := range gameArgs {
		args = append(args, vars.Replace(a))
	}
	if cfg.Width > 0 && cfg.Height > 0 {
		args = append(args, "--width", strconv.Itoa(cfg.Width), "--height", strconv.Itoa(cfg.Height))
	}
	return args
}

// installCompanion copia el mod del menú si está compilado para esta versión.
func installCompanion(app *core.App, mc, loader, dir string) {
	family := loader
	if loader == "quilt" {
		family = "fabric"
	}
	if family != "fabric" && family != "neoforge" {
		return
	}
	dst := filepath.Join(dir, "mods", "shadow-companion.jar")
	name := "shadow-companion-" + family + "-" + mc + ".jar"
	src := app.Path("companion/dist", name)
	if p := strings.Split(mc, "."); len(p) == 3 && p[0] != "1" { // 26.4.1 usa el jar de 26.4
		if _, err := os.Stat(src); err != nil {
			src = app.Path("companion/dist", "shadow-companion-"+family+"-"+p[0]+"."+p[1]+".jar")
		}
	}
	if _, err := os.Stat(src); err != nil {
		_ = os.Remove(dst)
		app.Logf("Menú en el juego no disponible: falta %s (ver README)", name)
		return
	}
	if err := copyFile(src, dst); err != nil {
		app.Logf("No se pudo copiar el mod companion: %v", err)
	}
}

// Launch instala lo necesario e inicia el juego sin bloquear.
func Launch(ctx context.Context, app *core.App, acc accounts.Account, before func(dir string) error) (*exec.Cmd, error) {
	cfg := app.Config()
	mc, loader := cfg.MinecraftVersion, cfg.Loader
	dir, err := app.EnsureInstance(mc, loader)
	if err != nil {
		return nil, err
	}
	java := func(v Version) (string, error) { return EnsureJava(ctx, app, v) }
	v, err := Resolve(ctx, app, mc, loader, java)
	if err != nil {
		return nil, err
	}
	bin, err := java(v)
	if err != nil {
		return nil, err
	}
	major, err := JavaMajor(bin)
	if err != nil {
		return nil, err
	}
	in, err := Install(ctx, app, v, mc, dir)
	if err != nil {
		return nil, err
	}
	if before != nil {
		if err := before(dir); err != nil {
			app.Logf("Aviso: %v", err) // un mod no disponible no impide jugar
		}
	}
	if err := app.WriteOverlayKey(dir, cfg.OverlayKey); err != nil {
		return nil, err
	}
	if err := core.ApplyPreset(dir, cfg.Preset); err != nil {
		return nil, err
	}
	installCompanion(app, mc, loader, dir)
	r := jvm.Generate(jvm.Input{Java: major, TotalMB: core.TotalRAMMB(), RequestedMB: cfg.RAMMB,
		Cores: runtime.NumCPU(), Preset: cfg.Preset, GC: cfg.GC})
	logPath := filepath.Join(dir, "logs", "launcher-output.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		return nil, err
	}
	// El juego no debe morir si se cancela la petición: sin CommandContext.
	cmd := exec.Command(bin, Command(app, v, in, acc, dir, r.Flags)...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, logFile, logFile
	core.HideWindow(cmd)
	app.Logf("Iniciando %s (%s, %d MB, %s)", v.ID, acc.Name, r.HeapMB, strings.ToUpper(r.GC))
	if err := cmd.Start(); err != nil {
		logFile.Close()
		return nil, fmt.Errorf("no se pudo iniciar Java: %w", err)
	}
	return cmd, nil
}
