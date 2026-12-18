package main

// Server lifecycle (v1.2.0). The HTTP handlers, the vMix snapshot logic and the
// web UI are unchanged in main.go / listitems.go. This file only wraps the old
// main() so the Windows tray app can start, restart and stop the same server.

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// options from the command line. The positional arguments are the same as in
// v1.0/v1.1: [port] [vmixHost] [vmixPort].
type options struct {
	port, vmixHost, vmixPort string
	positional               []string // as given, re-used for the autostart entry
	console                  bool     // --console: classic console mode
	tray                     bool     // --tray: force tray mode (Windows)
	quit                     bool     // --quit: ask a running tray instance to exit (Windows)
	autostart                bool     // --autostart: started by Windows logon, no browser
}

func parseArgs(args []string) options {
	o := options{port: "8098", vmixHost: "localhost", vmixPort: "8088"}
	for _, a := range args {
		if strings.HasPrefix(a, "-") || strings.HasPrefix(a, "/") {
			switch strings.ToLower(strings.TrimLeft(a, "-/")) {
			case "console", "c":
				o.console = true
			case "tray":
				o.tray = true
			case "quit":
				o.quit = true
			case "autostart":
				o.autostart = true
			}
			continue
		}
		o.positional = append(o.positional, a)
	}
	if len(o.positional) > 0 {
		o.port = o.positional[0]
	}
	if len(o.positional) > 1 {
		o.vmixHost = o.positional[1]
	}
	if len(o.positional) > 2 {
		o.vmixPort = o.positional[2]
	}
	return o
}

// initServer sets the globals exactly like the old main(): thumbnails/ and
// snapshots/ stay next to the .exe, vMix defaults to localhost:8088.
func initServer(o options) {
	ep, _ := os.Executable()
	exeDir := filepath.Dir(ep)
	thumbDir = filepath.Join(exeDir, "thumbnails")
	snapDir = filepath.Join(exeDir, "snapshots")
	os.MkdirAll(thumbDir, 0755)
	os.MkdirAll(snapDir, 0755)

	serverPort = o.port
	vmixBase = fmt.Sprintf("http://%s:%s", o.vmixHost, o.vmixPort)
	vmixURL = vmixBase + "/api/"
}

// newMux registers the same routes as v1.1.0. A fresh mux per start, so the
// tray "Restart server" can listen again (DefaultServeMux allows only one
// registration per pattern).
func newMux() *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("/", handleIndex)
	m.HandleFunc("/key/", handleKeyThumb)
	m.HandleFunc("/regen", handleRegen)
	m.HandleFunc("/regen/", handleRegen)
	m.HandleFunc("/thumbnails", handleThumbnails)
	m.HandleFunc("/settings", handleSettings)
	m.HandleFunc("/autorefresh", handleAutoRefresh)
	m.HandleFunc("/clear", handleClear)
	return m
}

func serverURL() string { return fmt.Sprintf("http://localhost:%s", serverPort) }

// thumbServer is one running instance of the HTTP server plus its startup run.
type thumbServer struct {
	mu      sync.Mutex
	srv     *http.Server
	stopRun chan struct{}
}

// start binds 0.0.0.0:<port> synchronously (so a busy port is reported to the
// caller) and serves in the background. onReady runs after the startup
// thumbnail run (or right away when vMix is not reachable), like v1.1.0.
func (t *thumbServer) start(onReady func()) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	ln, err := net.Listen("tcp", "0.0.0.0:"+serverPort)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: newMux()}
	t.srv = srv
	t.stopRun = make(chan struct{})

	log.Printf("🎬 DP Thumbnail Server v%s", VERSION)
	log.Printf("   %s", serverURL())
	log.Printf("   vMix: %s", vmixURL)

	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("❌ HTTP server: %v", err)
		}
	}()
	go startupRun(t.stopRun, onReady)
	return nil
}

// stop ends the startup run and the auto-refresh loop and closes the listener.
func (t *thumbServer) stop() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stopRun != nil {
		close(t.stopRun)
		t.stopRun = nil
	}
	if autoRefresh {
		autoRefresh = false
		if autoRefreshStop != nil {
			close(autoRefreshStop)
			autoRefreshStop = nil
		}
		log.Println("⏸  Auto-refresh stopped")
	}
	if t.srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		t.srv.Shutdown(ctx)
		cancel()
		t.srv = nil
		log.Println("⏹  Server stopped")
	}
}

// startupRun is the v1.1.0 startup goroutine: wait for vMix (every 5 s, max.
// 10 min), generate missing thumbnails, then call onReady (open the browser).
func startupRun(stop <-chan struct{}, onReady func()) {
	var once sync.Once
	ready := func() {
		if onReady != nil {
			once.Do(onReady)
		}
	}
	sleep := func(d time.Duration) bool {
		select {
		case <-stop:
			return false
		case <-time.After(d):
			return true
		}
	}
	if !sleep(2 * time.Second) {
		return
	}
	log.Println("🔄 Auto-generating thumbnails from vMix...")
	for try := 0; try < 120; try++ {
		if _, err := fetchVmixInputs(); err == nil {
			break
		}
		if try == 0 {
			log.Println("⏳ vMix not reachable yet — retrying every 5 s")
			ready()
		}
		if !sleep(5 * time.Second) {
			return
		}
	}
	g, s, e, d := regenerateAll(false)
	log.Printf("🏁 %d new, %d cached, %d errors (%s)", g, s, e, d.Round(time.Millisecond))
	ready()
}

// runConsole is the classic mode: log to the console, open the browser after
// the startup run, exit with an error if the port is busy. Ctrl+C quits.
func runConsole(o options) {
	initServer(o)
	var t thumbServer
	if err := t.start(func() { openBrowser(serverURL()) }); err != nil {
		log.Fatal(err)
	}
	select {}
}
