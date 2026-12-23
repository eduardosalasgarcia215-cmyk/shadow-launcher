//go:build !windows

package core

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// Soporte mínimo para desarrollo y pruebas en Linux/macOS.
func TotalRAMMB() int {
	b, _ := os.ReadFile("/proc/meminfo")
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 1 && f[0] == "MemTotal:" {
			kb, _ := strconv.Atoi(f[1])
			return kb / 1024
		}
	}
	return 0
}

// Sin DPAPI no se guardan tokens: la sesión Premium dura hasta cerrar.
func Protect([]byte) ([]byte, error)   { return nil, fmt.Errorf("cifrado no disponible") }
func Unprotect([]byte) ([]byte, error) { return nil, fmt.Errorf("cifrado no disponible") }

func OpenURL(url string) error       { fmt.Println("Abre:", url); return nil }
func OpenWindow(url, _ string) error { return OpenURL(url) }
func OpenFolder(path string) error   { return OpenURL(path) }
func Alert(msg string)               { fmt.Fprintln(os.Stderr, msg) }
func HideWindow(*exec.Cmd)           {}
