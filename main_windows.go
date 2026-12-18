//go:build windows

package main

// Windows entry point (v1.2.0).
//
// The .exe is built for the GUI subsystem (-H windowsgui), so a double click,
// the Start menu, the installer and the Windows autostart run it as a tray app
// without a console window.
//
// Console mode (behaves like v1.0/v1.1): started from a console — start.bat,
// cmd, PowerShell — the process attaches to that console and logs there;
// Ctrl+C quits. --console forces it (opens a console if there is none),
// --tray forces tray mode even from a console.
//
// --quit asks a running tray instance to exit (used by the installer and
// uninstaller). --autostart is set in the Windows autostart entry: tray mode
// without opening the browser.

import (
	_ "embed"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

//go:embed assets/tray.ico
var trayIcon []byte

const (
	appName       = "DP Thumbnail Server"
	mutexName     = `Local\DPThumbnailServer.SingleInstance`
	quitEventName = `Local\DPThumbnailServer.Quit`
	runKeyPath    = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValueName  = "DP Thumbnail Server"
	logFileName   = "dp-thumbnail-server.log"
	logMaxBytes   = 2 << 20 // rotate to .log.1 at start when larger
)

var (
	kernel32          = windows.NewLazySystemDLL("kernel32.dll")
	procAttachConsole = kernel32.NewProc("AttachConsole")
	procAllocConsole  = kernel32.NewProc("AllocConsole")
)

func main() {
	o := parseArgs(os.Args[1:])

	if o.quit {
		os.Exit(quitRunningInstance())
	}

	if !o.tray {
		attached := attachParentConsole()
		if o.console && !attached {
			procAllocConsole.Call()
			attached = true
		}
		if attached {
			redirectToConsole()
			runConsole(o)
			return
		}
	}

	runTray(o)
}

// ---------------------------------------------------------------- console

func attachParentConsole() bool {
	const attachParentProcess = ^uintptr(0) // (DWORD)-1
	r, _, _ := procAttachConsole.Call(attachParentProcess)
	return r != 0
}

// redirectToConsole points stdout/stderr and the log at the console, unless
// they were redirected to a file or pipe by the caller.
func redirectToConsole() {
	if h, err := windows.GetStdHandle(windows.STD_ERROR_HANDLE); err == nil && h != 0 && h != windows.InvalidHandle {
		if t, _ := windows.GetFileType(h); t != windows.FILE_TYPE_UNKNOWN {
			return // already a valid handle (redirected or inherited)
		}
	}
	name, _ := windows.UTF16PtrFromString("CONOUT$")
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return
	}
	windows.SetStdHandle(windows.STD_OUTPUT_HANDLE, h)
	windows.SetStdHandle(windows.STD_ERROR_HANDLE, h)
	f := os.NewFile(uintptr(h), "CONOUT$") // console kind → WriteConsoleW (Unicode)
	os.Stdout, os.Stderr = f, f
	log.SetOutput(f)
	fmt.Fprintln(f) // the prompt of the parent shell may still be on this line
}

// ---------------------------------------------------------------- single instance / quit

// quitRunningInstance signals the tray instance and waits (max. 10 s) until
// it has exited. Exit code 0 also when no instance was running.
func quitRunningInstance() int {
	ev, _ := windows.UTF16PtrFromString(quitEventName)
	h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, ev)
	if err != nil {
		return 0 // not running
	}
	windows.SetEvent(h)
	windows.CloseHandle(h)
	mn, _ := windows.UTF16PtrFromString(mutexName)
	for i := 0; i < 100; i++ {
		m, err := windows.OpenMutex(windows.SYNCHRONIZE, false, mn)
		if err != nil {
			return 0 // gone
		}
		windows.CloseHandle(m)
		time.Sleep(100 * time.Millisecond)
	}
	return 1
}

// ---------------------------------------------------------------- log file

// dataDir: %LOCALAPPDATA%\DP Thumbnail Server (log file). Thumbnails stay next
// to the .exe as in v1.0/v1.1.
func dataDir() string {
	base, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil || base == "" {
		base = os.Getenv("LOCALAPPDATA")
	}
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, appName)
}

func logPath() string { return filepath.Join(dataDir(), logFileName) }

func openLogFile() *os.File {
	os.MkdirAll(dataDir(), 0755)
	p := logPath()
	if st, err := os.Stat(p); err == nil && st.Size() > logMaxBytes {
		os.Remove(p + ".1")
		os.Rename(p, p+".1")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil
	}
	// Go runtime panics go to the stderr handle: put them into the log too.
	windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(f.Fd()))
	os.Stderr = f
	return f
}

// ---------------------------------------------------------------- autostart (HKCU Run)

func autostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(runValueName)
	return err == nil && strings.TrimSpace(v) != ""
}

func setAutostart(on bool, o options) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		err := k.DeleteValue(runValueName)
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := `"` + exe + `" --autostart`
	for _, a := range o.positional {
		cmd += ` "` + a + `"`
	}
	return k.SetStringValue(runValueName, cmd)
}

// ---------------------------------------------------------------- tray

func messageBox(text string, warn bool) {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString(appName)
	flags := uint32(windows.MB_OK | windows.MB_ICONINFORMATION | windows.MB_SETFOREGROUND)
	if warn {
		flags = windows.MB_OK | windows.MB_ICONWARNING | windows.MB_SETFOREGROUND
	}
	windows.MessageBox(0, t, c, flags)
}

func runTray(o options) {
	// Single instance: a second start just opens the web interface.
	mn, _ := windows.UTF16PtrFromString(mutexName)
	mutex, err := windows.CreateMutex(nil, false, mn)
	if err == windows.ERROR_ALREADY_EXISTS {
		if !o.autostart {
			shellOpen(fmt.Sprintf("http://localhost:%s", o.port))
		}
		return
	}
	defer windows.CloseHandle(mutex)

	logFile := openLogFile()
	if logFile != nil {
		log.SetOutput(logFile)
		defer logFile.Close()
	} else {
		log.SetOutput(io.Discard)
	}
	log.Printf("──────── start (tray mode%s) ────────", map[bool]string{true: ", autostart"}[o.autostart])

	initServer(o)
	app := &trayApp{opts: o}

	if err := app.srv.start(app.firstReady()); err != nil {
		log.Printf("❌ %v", err)
		messageBox(fmt.Sprintf("Port %s is already in use.\n\nAnother DP Thumbnail Server (for example the portable version in a console window) is probably running. The web interface will open now.\n\nDetails: %v", serverPort, err), true)
		shellOpen(serverURL())
		return
	}

	// --quit from the installer/uninstaller
	ev, _ := windows.UTF16PtrFromString(quitEventName)
	if h, err := windows.CreateEvent(nil, 0, 0, ev); err == nil || err == windows.ERROR_ALREADY_EXISTS {
		go func() {
			windows.WaitForSingleObject(h, windows.INFINITE)
			log.Println("⏻  quit requested (installer/uninstaller)")
			app.quit()
		}()
	}

	systray.Run(app.onReady, func() {
		log.Println("👋 exit")
	})
}

type trayApp struct {
	opts       options
	srv        thumbServer
	quitOnce   sync.Once
	mStatus    *systray.MenuItem
	mAutostart *systray.MenuItem
}

// firstReady: after the first startup run open the browser like v1.1.0 —
// but not when Windows started the app at logon.
func (a *trayApp) firstReady() func() {
	if a.opts.autostart {
		return nil
	}
	return func() { openBrowser(serverURL()) }
}

func (a *trayApp) onReady() {
	systray.SetIcon(trayIcon)
	systray.SetTooltip(appName)
	// left click → web interface, right click → menu
	systray.SetOnTapped(func() { openBrowser(serverURL()) })

	mTitle := systray.AddMenuItem(appName+" v"+VERSION, "")
	mTitle.Disable()
	a.mStatus = systray.AddMenuItem("Port "+serverPort+" · vMix: checking…", "")
	a.mStatus.Disable()
	systray.AddSeparator()
	mOpen := systray.AddMenuItem("Open web interface", "Open http://localhost:"+serverPort+" in the browser")
	mRestart := systray.AddMenuItem("Restart server", "Stop and start the server")
	a.mAutostart = systray.AddMenuItemCheckbox("Start with Windows", "Start DP Thumbnail Server when you sign in to Windows", autostartEnabled())
	mLog := systray.AddMenuItem("Show log", logPath())
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Quit", "Stop the server and quit")

	go a.statusLoop()

	go func() {
		for {
			select {
			case <-mOpen.ClickedCh:
				openBrowser(serverURL())
			case <-mRestart.ClickedCh:
				a.restart()
			case <-a.mAutostart.ClickedCh:
				a.toggleAutostart()
			case <-mLog.ClickedCh:
				a.showLog()
			case <-mQuit.ClickedCh:
				a.quit()
				return
			}
		}
	}()
}

func (a *trayApp) statusLoop() {
	for {
		host := strings.TrimPrefix(vmixBase, "http://")
		var s string
		if inputs, err := fetchVmixInputs(); err == nil {
			s = fmt.Sprintf("Port %s · vMix connected (%d inputs)", serverPort, len(inputs))
		} else {
			s = fmt.Sprintf("Port %s · vMix not reachable (%s)", serverPort, host)
		}
		a.mStatus.SetTitle(s)
		tip := appName + "\n" + s
		if len(tip) > 120 {
			tip = tip[:120]
		}
		systray.SetTooltip(tip)
		time.Sleep(5 * time.Second)
	}
}

func (a *trayApp) restart() {
	log.Println("🔁 restart requested")
	a.mStatus.SetTitle("Port " + serverPort + " · restarting…")
	a.srv.stop()
	if err := a.srv.start(nil); err != nil {
		log.Printf("❌ restart: %v", err)
		messageBox(fmt.Sprintf("The server could not be restarted on port %s.\n\n%v", serverPort, err), true)
	}
}

func (a *trayApp) toggleAutostart() {
	on := !a.mAutostart.Checked()
	if err := setAutostart(on, a.opts); err != nil {
		log.Printf("❌ autostart: %v", err)
		messageBox("Could not change the Windows autostart setting.\n\n"+err.Error(), true)
	}
	if autostartEnabled() {
		a.mAutostart.Check()
		log.Println("✅ Start with Windows: on")
	} else {
		a.mAutostart.Uncheck()
		log.Println("⏹  Start with Windows: off")
	}
}

func (a *trayApp) showLog() {
	p := logPath()
	if _, err := os.Stat(p); err != nil {
		shellOpen(dataDir())
		return
	}
	// Notepad is a GUI program: no console window.
	shellOpenWith("notepad.exe", p)
}

func (a *trayApp) quit() {
	a.quitOnce.Do(func() {
		a.srv.stop()
		systray.Quit()
	})
}

// shellOpenWith starts a GUI program with one argument via ShellExecute.
func shellOpenWith(program, arg string) {
	verb, _ := windows.UTF16PtrFromString("open")
	prog, _ := windows.UTF16PtrFromString(program)
	args, _ := windows.UTF16PtrFromString(`"` + arg + `"`)
	windows.ShellExecute(0, verb, prog, args, nil, windows.SW_SHOWNORMAL)
}
