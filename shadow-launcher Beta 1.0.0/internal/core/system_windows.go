package core

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	crypt32  = syscall.NewLazyDLL("crypt32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
)

// TotalRAMMB usa GlobalMemoryStatusEx.
func TotalRAMMB() int {
	var m struct {
		length, load                                                            uint32
		total, avail, totalPage, availPage, totalVirt, availVirt, availExtended uint64
	}
	m.length = uint32(unsafe.Sizeof(m))
	r, _, _ := kernel32.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m)))
	if r == 0 {
		return 0
	}
	return int(m.total >> 20)
}

type blob struct {
	n uint32
	p *byte
}

func dpapi(proc string, in []byte) ([]byte, error) {
	if len(in) == 0 {
		return nil, errors.New("sin datos")
	}
	src := blob{uint32(len(in)), &in[0]}
	var dst blob
	r, _, err := crypt32.NewProc(proc).Call(uintptr(unsafe.Pointer(&src)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&dst)))
	if r == 0 {
		return nil, err
	}
	defer kernel32.NewProc("LocalFree").Call(uintptr(unsafe.Pointer(dst.p)))
	return append([]byte{}, unsafe.Slice(dst.p, dst.n)...), nil
}

// Protect cifra con DPAPI: solo el mismo usuario de Windows puede descifrar.
func Protect(b []byte) ([]byte, error)   { return dpapi("CryptProtectData", b) }
func Unprotect(b []byte) ([]byte, error) { return dpapi("CryptUnprotectData", b) }

// OpenWindow abre la interfaz como ventana de aplicación con Edge o Chrome.
func OpenWindow(url, profileDir string) error {
	w := webview2.NewWithOptions(webview2.WebViewOptions{DataPath: profileDir, AutoFocus: true,
		WindowOptions: webview2.WindowOptions{Title: "Shadow Launcher", Width: 1180, Height: 760, Center: true}})
	if w == nil {
		return errors.New("falta Microsoft Edge WebView2 Runtime: instálalo desde microsoft.com")
	}
	defer w.Destroy()
	w.Navigate(url)
	w.Run() // bloquea hasta cerrar la ventana
	return nil
}

func openBrowser(url, profileDir string) error {
	for _, p := range []string{
		os.Getenv("ProgramFiles(x86)") + `\Microsoft\Edge\Application\msedge.exe`,
		os.Getenv("ProgramFiles") + `\Microsoft\Edge\Application\msedge.exe`,
		os.Getenv("ProgramFiles") + `\Google\Chrome\Application\chrome.exe`,
		os.Getenv("LOCALAPPDATA") + `\Google\Chrome\Application\chrome.exe`,
	} {
		if _, err := os.Stat(p); err == nil {
			return exec.Command(p, "--app="+url, "--user-data-dir="+profileDir,
				"--window-size=1120,740", "--no-first-run", "--no-default-browser-check").Start()
		}
	}
	return OpenURL(url)
}

func OpenURL(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func OpenFolder(path string) error { return exec.Command("explorer", path).Start() }

// Alert muestra errores fatales: el .exe no tiene consola.
func Alert(msg string) {
	t, _ := syscall.UTF16PtrFromString("Shadow Launcher")
	m, _ := syscall.UTF16PtrFromString(msg)
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10)
}

// HideWindow evita que aparezca una consola al lanzar Java.
func HideWindow(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000} }
