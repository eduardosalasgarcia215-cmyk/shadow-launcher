// Shadow Launcher: servidor interno + ventana nativa de escritorio.
package main

import (
	"flag"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	"shadowlauncher/internal/core"
	"shadowlauncher/internal/server"
)

func main() {
	noWindow := flag.Bool("no-window", false, "no abrir la ventana")
	root := flag.String("root", "", "carpeta de datos (por defecto, la del ejecutable)")
	flag.Parse()
	if *root == "" {
		exe, err := os.Executable()
		if err != nil {
			fail(err)
		}
		*root = filepath.Dir(exe)
	}
	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	app, err := core.New(abs)
	if err != nil {
		fail(err)
	}
	s := server.New(app)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fail(err)
	}
	url := "http://" + l.Addr().String() + "/#" + s.Token
	app.Logf("Shadow Launcher %s listo", core.Version)
	if *noWindow {
		os.Stdout.WriteString("URL " + url + "\n")
		fail(http.Serve(l, s.Handler()))
	}
	runtime.LockOSThread() // la ventana debe vivir en el hilo principal
	go func() { fail(http.Serve(l, s.Handler())) }()
	if err := core.OpenWindow(url, app.Path("data/window-profile")); err != nil {
		fail(err)
	}
}

func fail(err error) {
	core.Alert("No se pudo iniciar Shadow Launcher:\n" + err.Error())
	os.Exit(1)
}
