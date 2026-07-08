// SIA DC-09 Panel Simulator — a free tool by ECOTAX.
//
// One binary: starts a localhost-only web UI and pretends to be an alarm
// panel so you can fire test signals at any DC-09 receiver / ARC.
package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/PiMo131/sia-dc09-panel-simulator/internal/server"
)

//go:embed ui
var uiFiles embed.FS

// version is stamped by the release build via -ldflags.
var version = "dev"

func settingsPath() string {
	// Next to the executable, so the whole tool stays one portable folder;
	// fall back to the user config dir when that location isn't writable.
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		p := filepath.Join(dir, "sia-panel-sim-settings.json")
		if f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE, 0o644); err == nil {
			f.Close()
			return p
		}
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "sia-panel-sim", "settings.json")
	}
	return "sia-panel-sim-settings.json"
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		fmt.Printf("Could not open a browser automatically — open %s yourself.\n", url)
	}
}

func main() {
	listen := flag.String("listen", "127.0.0.1:0", "address for the local web UI")
	noBrowser := flag.Bool("no-browser", false, "do not open the browser automatically")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("sia-dc09-panel-simulator", version)
		return
	}

	ui, err := fs.Sub(uiFiles, "ui")
	if err != nil {
		panic(err)
	}
	srv := server.New(settingsPath())

	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		fmt.Println("Cannot start the local web server:", err)
		os.Exit(1)
	}
	url := fmt.Sprintf("http://%s/", ln.Addr())

	fmt.Println("SIA DC-09 Panel Simulator", version, "— free tool by ECOTAX")
	fmt.Println("Web UI:", url)
	fmt.Println("Keep this window open while testing. Press Ctrl+C to quit.")

	if !*noBrowser {
		go func() {
			time.Sleep(300 * time.Millisecond)
			openBrowser(url)
		}()
	}
	if err := http.Serve(ln, srv.Handler(ui)); err != nil {
		fmt.Println("Server stopped:", err)
		os.Exit(1)
	}
}
