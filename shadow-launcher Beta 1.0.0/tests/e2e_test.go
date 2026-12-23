// Pruebas de extremo a extremo con servidores simulados y Java real.
package tests

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"shadowlauncher/internal/accounts"
	"shadowlauncher/internal/core"
	"shadowlauncher/internal/game"
	"shadowlauncher/internal/jvm"
	"shadowlauncher/internal/mods"
	"shadowlauncher/internal/server"
)

func sum(b []byte) string { h := sha1.Sum(b); return hex.EncodeToString(h[:]) }

func javaBin(t *testing.T, name string) string {
	p, err := exec.LookPath(name)
	if err != nil {
		t.Skip("se necesita un JDK para esta prueba")
	}
	return p
}

// buildJar compila una clase Java y la empaqueta.
func buildJar(t *testing.T, class, src, manifest string) []byte {
	javac := javaBin(t, "javac")
	d := t.TempDir()
	file := filepath.Join(d, class+".java")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(javac, "-d", d, file).CombinedOutput(); err != nil {
		t.Fatalf("%s", out)
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	if manifest != "" {
		w, _ := z.Create("META-INF/MANIFEST.MF")
		io.WriteString(w, manifest)
	}
	b, err := os.ReadFile(filepath.Join(d, class+".class"))
	if err != nil {
		t.Fatal(err)
	}
	w, _ := z.Create(class + ".class")
	w.Write(b)
	z.Close()
	return buf.Bytes()
}

func setup(t *testing.T) *core.App {
	client := buildJar(t, "FakeGame", `public class FakeGame { public static void main(String[] a) {
		System.out.println("ARGS " + String.join(" ", a));
		System.out.println("LOADER " + System.getProperty("fake.loader", "none")); } }`, "")
	installer := buildJar(t, "Install", `import java.nio.file.*; public class Install { public static void main(String[] a) throws Exception {
		Path d = Path.of(a[1], "versions", "neoforge-26.4.0.3");
		Files.createDirectories(d);
		Files.writeString(d.resolve("neoforge-26.4.0.3.json"),
		  "{\"id\":\"neoforge-26.4.0.3\",\"inheritsFrom\":\"26.4\",\"mainClass\":\"FakeGame\",\"arguments\":{\"jvm\":[\"-Dfake.loader=neoforge\"],\"game\":[]},\"libraries\":[]}"); } }`,
		"Manifest-Version: 1.0\nMain-Class: Install\n\n")
	asset := []byte("asset")
	lib := []byte("lib")
	modA, modB := []byte("mod-a"), []byte("mod-b")

	files := map[string][]byte{"/client.jar": client, "/a.jar": modA, "/b.jar": modB,
		"/assets/" + sum(asset)[:2] + "/" + sum(asset):  asset,
		"/maven/net/fake/loader/1.0/loader-1.0.jar":     lib,
		"/neo/26.4.0.3/neoforge-26.4.0.3-installer.jar": installer}
	var srv *httptest.Server
	j := func(v any) []byte { b, _ := json.Marshal(v); return b }
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := srv.URL
		index := j(map[string]any{"objects": map[string]any{"x": map[string]string{"hash": sum(asset)}}})
		version := j(map[string]any{"id": "26.4", "type": "release", "mainClass": "FakeGame",
			"javaVersion": map[string]any{"component": "java-runtime-test", "majorVersion": 21},
			"assetIndex":  map[string]string{"id": "1", "url": u + "/index.json", "sha1": sum(index)},
			"downloads":   map[string]any{"client": map[string]string{"url": u + "/client.jar", "sha1": sum(client)}},
			"arguments": map[string]any{"jvm": []any{"-cp", "${classpath}"}, "game": []any{"--username", "${auth_player_name}", "--uuid", "${auth_uuid}",
				map[string]any{"rules": []any{map[string]any{"action": "allow", "features": map[string]bool{"is_demo_user": true}}}, "value": "--demo"}}},
			"libraries": []any{}})
		ver := func(id, project, file string, deps ...map[string]string) map[string]any {
			return map[string]any{"id": id, "project_id": project, "version_number": "1", "version_type": "release", "dependencies": deps,
				"files": []any{map[string]any{"url": u + "/" + file, "filename": file, "primary": true, "hashes": map[string]string{"sha1": sum(files["/"+file])}}}}
		}
		switch p := r.URL.Path; {
		case files[p] != nil:
			w.Write(files[p])
		case p == "/manifest":
			w.Write(j(map[string]any{"versions": []any{map[string]string{"id": "26.4", "type": "release", "url": u + "/26.4.json", "sha1": sum(version)}}}))
		case p == "/26.4.json":
			w.Write(version)
		case p == "/index.json":
			w.Write(index)
		case p == "/fabric/versions/loader/26.4":
			w.Write(j([]any{map[string]any{"loader": map[string]any{"version": "9.9.9", "stable": true}}}))
		case p == "/fabric/versions/loader/26.4/9.9.9/profile/json":
			w.Write(j(map[string]any{"id": "fabric-loader-9.9.9-26.4", "inheritsFrom": "26.4", "mainClass": "FakeGame",
				"arguments": map[string]any{"jvm": []any{"-Dfake.loader=fabric"}, "game": []any{}},
				"libraries": []any{map[string]string{"name": "net.fake:loader:1.0", "url": u + "/maven/"}}}))
		case p == "/neoapi":
			w.Write(j(map[string]any{"versions": []string{"26.3.0.1", "26.4.0.1-beta", "26.4.0.3", "26.4.1.0"}}))
		case p == "/mr/project/mod-a/version" || p == "/mr/project/PA/version":
			w.Write(j([]any{ver("va", "PA", "a.jar", map[string]string{"project_id": "PB", "dependency_type": "required"})}))
		case p == "/mr/project/PB/version":
			w.Write(j([]any{ver("vb", "PB", "b.jar")}))
		case p == "/mr/project/PA":
			w.Write(j(map[string]string{"id": "PA", "slug": "mod-a", "title": "Mod A"}))
		case p == "/mr/project/PB":
			w.Write(j(map[string]string{"id": "PB", "slug": "mod-b", "title": "Mod B"}))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	app, err := core.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	u := srv.URL
	app.EP = core.Endpoints{Manifest: u + "/manifest", Assets: u + "/assets", Fabric: u + "/fabric", NeoForgeAPI: u + "/neoapi", NeoForgeMaven: u + "/neo", Modrinth: u + "/mr"}
	c := app.Config()
	c.MinecraftVersion, c.JavaPath = "26.4", javaBin(t, "java")
	if err := app.SetConfig(c); err != nil {
		t.Fatal(err)
	}
	return app
}

func launch(t *testing.T, app *core.App, loader string) string {
	c := app.Config()
	c.Loader = loader
	if err := app.SetConfig(c); err != nil {
		t.Fatal(err)
	}
	acc := accounts.Account{Type: "offline", Name: "Tester", UUID: accounts.OfflineUUID("Tester")}
	cmd, err := game.Launch(context.Background(), app, acc, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Log(err)
	}
	out, _ := os.ReadFile(app.Path("instances", "26.4-"+loader, "logs", "launcher-output.log"))
	return string(out)
}

func TestLaunchEveryPath(t *testing.T) {
	app := setup(t)
	for loader, want := range map[string]string{"vanilla": "none", "fabric": "fabric", "neoforge": "neoforge"} {
		out := launch(t, app, loader)
		if !strings.Contains(out, "--username Tester --uuid "+accounts.OfflineUUID("Tester")) ||
			!strings.Contains(out, "LOADER "+want) || strings.Contains(out, "--demo") {
			t.Errorf("%s: salida inesperada:\n%s", loader, out)
		}
		dir := app.Path("instances", "26.4-"+loader)
		for _, f := range append(core.InstanceDirs, "config/shadow-companion.json", "options.txt") {
			if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
				t.Errorf("%s: falta %s", loader, f)
			}
		}
	}
}

func TestModsDependenciesConflictsAndRemove(t *testing.T) {
	app := setup(t)
	m := &mods.Manager{App: app}
	plan, err := m.Install(context.Background(), "modrinth", "mod-a")
	if err != nil || len(plan) != 2 {
		t.Fatalf("plan=%v err=%v", plan, err)
	}
	again, err := m.Install(context.Background(), "modrinth", "mod-a")
	if err != nil || len(again) != 0 {
		t.Fatalf("reinstaló: %v %v", again, err)
	}
	dir := app.Path("instances", "26.4-fabric")
	if len(mods.Installed(dir)) != 2 {
		t.Fatal("registro incompleto")
	}
	if err := mods.Remove(dir, "modrinth:PB"); err != nil || len(mods.Installed(dir)) != 1 {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(dir, "mods", "a.jar"))
	os.MkdirAll(app.Path("catalog"), 0o755)
	os.WriteFile(app.Path("catalog/catalog.json"), []byte(`{"conflicts":[["mod-a","mod-b"]]}`), 0o644)
	if _, err := m.Install(context.Background(), "modrinth", "mod-a"); err == nil || !strings.Contains(err.Error(), "conflicto") {
		t.Fatalf("no detectó el conflicto: %v", err)
	}
}

func TestOfflineUUIDMatchesJava(t *testing.T) {
	java := javaBin(t, "java")
	f := filepath.Join(t.TempDir(), "U.java")
	os.WriteFile(f, []byte(`public class U { public static void main(String[] a) { System.out.print(java.util.UUID.nameUUIDFromBytes(("OfflinePlayer:"+a[0]).getBytes()).toString().replace("-","")); } }`), 0o644)
	for _, n := range []string{"Steve", "Alex_99", "Notch"} {
		out, err := exec.Command(java, f, n).Output()
		if err != nil || string(out) != accounts.OfflineUUID(n) {
			t.Errorf("%s: java=%s go=%s", n, out, accounts.OfflineUUID(n))
		}
	}
}

func TestJVMFlagsAcceptedByJava(t *testing.T) {
	java := javaBin(t, "java")
	major, err := game.JavaMajor(java)
	if err != nil {
		t.Fatal(err)
	}
	for _, gc := range []string{"g1", "zgc"} {
		for _, preset := range []string{"fps", "balanced", "low"} {
			r := jvm.Generate(jvm.Input{Java: major, TotalMB: 8192, RequestedMB: 1024, Cores: 8, Preset: preset, GC: gc})
			if out, err := exec.Command(java, append(r.Flags, "-version")...).CombinedOutput(); err != nil {
				t.Errorf("%s/%s: %s", gc, preset, out)
			}
		}
	}
	if h := jvm.Heap(4096, "fps", 16000); h != 2560 {
		t.Errorf("no reservó memoria para el sistema: %d", h)
	}
}

func TestCompanionReadsLauncherKey(t *testing.T) {
	javac, java := javaBin(t, "javac"), javaBin(t, "java")
	app, err := core.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := t.TempDir()
	main := filepath.Join(d, "K.java")
	os.WriteFile(main, []byte(`public class K { public static void main(String[] a) { System.out.print(dev.shadow.companion.KeyConfig.read(java.nio.file.Path.of(a[0]))); } }`), 0o644)
	if out, err := exec.Command(javac, "-d", d, "../companion/common/src/main/java/dev/shadow/companion/KeyConfig.java", main).CombinedOutput(); err != nil {
		t.Fatalf("%s", out)
	}
	for k, name := range core.Keys {
		if err := app.WriteOverlayKey(d, k); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(java, "-cp", d, "K", d).Output()
		if err != nil || string(out) != name {
			t.Fatalf("%s: %q", k, out)
		}
	}
}

func TestCleanKeepsUserData(t *testing.T) {
	app, _ := core.New(t.TempDir())
	dir, err := app.EnsureInstance("26.4", "fabric")
	if err != nil {
		t.Fatal(err)
	}
	world, junk := filepath.Join(dir, "saves", "world.dat"), app.Path("data/cache/x.jar")
	os.MkdirAll(filepath.Dir(junk), 0o755)
	os.WriteFile(world, []byte("w"), 0o644)
	os.WriteFile(junk, []byte("j"), 0o644)
	if _, _, err := app.CleanCache(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(world); err != nil {
		t.Error("borró un mundo")
	}
	if _, err := os.Stat(junk); err == nil {
		t.Error("no limpió la caché")
	}
}

func TestAPIRequiresTokenAndLocalHost(t *testing.T) {
	app, _ := core.New(t.TempDir())
	s := server.New(app)
	h := s.Handler()
	code := func(host, token string) int {
		r := httptest.NewRequest("GET", "/api/state", nil)
		r.Host = host
		r.Header.Set("X-Shadow-Token", token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if code("127.0.0.1:1", s.Token) != 200 || code("127.0.0.1:1", "mal") != 401 || code("evil.example:1", s.Token) != 403 {
		t.Error("la protección de la API no funciona")
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]string{"1.21": "21.0.", "1.21.1": "21.1.", "26.4": "26.4.0.", "26.4.1": "26.4.1."} {
		if got := game.NeoForgePrefix(in); got != want {
			t.Errorf("%s -> %s", in, got)
		}
	}
	if core.SafeName("../x") || core.SafeName(`a\b`) {
		t.Error("aceptó una ruta")
	}
	if _, err := game.MavenPath("a:../b:1"); err == nil {
		t.Error("aceptó una librería maliciosa")
	}
	m := &mods.Manager{}
	m.App, _ = core.New(t.TempDir())
	for _, v := range []string{"26.4.1", "1.21.1", "1.20.1", "1.16.5"} {
		if len(m.Catalog().Suggest(v, "fabric", "balanced")) == 0 {
			t.Errorf("sin catálogo para %s", v)
		}
	}
}
