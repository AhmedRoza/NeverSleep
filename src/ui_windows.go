//go:build windows

package main

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

//go:embed ui.html
var uiHTML string

//go:embed assets/photo.jpg
var photoJPG []byte

var contactURLs = map[string]string{
	"whatsapp":  "https://wa.me/201095064150",
	"instagram": "https://www.instagram.com/ahmed_roza_",
}

// runUI is the separate window process. When it exits, the whole WebView2 stack goes with it.
func runUI(port, token string) {
	defer func() {
		if r := recover(); r != nil {
			logf("PANIC in window process: %v\n%s", r, debug.Stack())
		}
	}()
	runtime.LockOSThread()
	logf("window process starting")
	base := "http://127.0.0.1:" + port
	cli := &http.Client{Timeout: 4 * time.Second}
	lastStatus := 0
	call := func(path string) (string, error) {
		req, _ := http.NewRequest("GET", base+path, nil)
		req.Header.Set("X-NS", token)
		resp, err := cli.Do(req)
		if err != nil {
			logf("call %s failed: %v", path, err)
			return "", err
		}
		defer resp.Body.Close()
		lastStatus = resp.StatusCode
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
		return string(b), nil
	}
	if !webview2Installed() {
		msgBox("Never Sleep", "مش لاقي مكوّن WebView2 على الجهاز. نزّله من موقع مايكروسوفت (Microsoft Edge WebView2 Runtime) وجرّب تاني.\n\nWebView2 Runtime was not found. Install it from Microsoft and try again.")
		return
	}
	data := webviewDir()
	// Keep the WebView2 helper processes as small as possible (one renderer, no background network work).
	os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", "--renderer-process-limit=1 --disable-background-networking --disable-component-update --disable-sync --disable-breakpad --disable-extensions")
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:      data,
		WindowOptions: webview2.WindowOptions{Title: "Never Sleep", IconId: 1, Width: 430, Height: 790, Center: true},
	})
	if w == nil {
		msgBox("Never Sleep", "مش لاقي مكوّن WebView2 على الجهاز. نزّله من موقع مايكروسوفت (Microsoft Edge WebView2 Runtime) وجرّب تاني.")
		return
	}
	defer w.Destroy()
	defer windowHwnd.Store(0)
	setWindowIcon(uintptr(w.Window()))
	w.SetSize(430, 790, webview2.HintNone)
	stateFails := 0
	w.Bind("nsState", func() (map[string]interface{}, error) {
		s, err := call("/state")
		if err != nil {
			stateFails++
			if stateFails >= 3 {
				recoverEngine()
			}
			return nil, err
		}
		stateFails = 0
		var m map[string]interface{}
		err = json.Unmarshal([]byte(s), &m)
		return m, err
	})
	w.Bind("nsToggle", func() { call("/toggle") })
	w.Bind("nsDuration", func(m int) { call(fmt.Sprintf("/duration?m=%d", m)) })
	w.Bind("nsUntil", func(t string) { call("/until?t=" + url.QueryEscape(t)) })
	w.Bind("nsRescan", func() ([]Device, error) {
		s, err := call("/devices?fresh=1")
		if err != nil {
			return []Device{}, err
		}
		var d []Device
		if json.Unmarshal([]byte(s), &d) != nil {
			return []Device{}, nil
		}
		return d, nil
	})
	w.Bind("nsWatch", func(name string) string {
		s, err := call("/watch?name=" + url.QueryEscape(name))
		if err != nil {
			return "مقدرتش أكلّم البرنامج"
		}
		if lastStatus != 200 {
			return strings.TrimSpace(s)
		}
		return ""
	})
	w.Bind("nsProcs", func() ([]string, error) {
		s, err := call("/procs")
		if err != nil {
			return []string{}, err
		}
		var l []string
		if json.Unmarshal([]byte(s), &l) != nil {
			return []string{}, nil
		}
		return l, nil
	})
	w.Bind("nsAddHour", func() { call("/addhour") })
	w.Bind("nsDevices", func() ([]Device, error) {
		s, err := call("/devices")
		if err != nil {
			return []Device{}, err
		}
		var l []Device
		if err = json.Unmarshal([]byte(s), &l); err != nil {
			return []Device{}, err
		}
		if l == nil {
			l = []Device{}
		}
		return l, nil
	})
	w.Bind("nsIcons", func() map[string]string { return iconDataURIs() })
	w.Bind("nsUpdateCheck", func() { call("/updatecheck") })
	w.Bind("nsSet", func(k string, v bool) {
		n := "0"
		if v {
			n = "1"
		}
		call("/flag?k=" + k + "&v=" + n)
	})
	w.Bind("nsPref", func(k, v string) {
		call("/pref?k=" + url.QueryEscape(k) + "&v=" + url.QueryEscape(v))
	})
	w.Bind("nsUninstall", func(pw string) bool {
		_, err := call("/uninstall?pw=" + url.QueryEscape(pw))
		return err == nil && lastStatus == 200
	})
	w.Bind("nsHide", func() { w.Dispatch(func() { w.Destroy() }) })
	w.Bind("nsQuit", func() { call("/quit"); w.Dispatch(func() { w.Destroy() }) })
	w.Bind("nsOpen", func(k string) {
		if u, ok := contactURLs[k]; ok {
			exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
		}
	})
	html := strings.Replace(uiHTML, "{{PHOTO}}", "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(photoJPG), 1)
	w.SetHtml(html)
	logf("window ready, running")
	w.Run()
	logf("window closed")
}

// recoverEngine runs in the window process when the background process cannot be reached
// (it crashed, hung, or was stopped by security software). It stops any leftover copy and
// starts a fresh one, which opens a new window. Only tried once per chain of restarts.
func recoverEngine() {
	self, err := os.Executable()
	if err != nil {
		return
	}
	if hasArg("--recovered") {
		logf("engine still unreachable after one restart")
		msgBox("Never Sleep", "البرنامج مش قادر يشتغل في الخلفية. لو الأيقونة مش ظاهرة جنب الساعة، ابعت الملف ده لأحمد:\n"+logPath())
		os.Exit(1)
	}
	logf("engine unreachable: restarting it")
	_ = hidden("taskkill", "/F", "/IM", filepath.Base(self), "/FI", fmt.Sprintf("PID ne %d", os.Getpid())).Run()
	time.Sleep(700 * time.Millisecond)
	_ = exec.Command(self, "--recovered").Start()
	os.Exit(0)
}

// runDiag writes a short report next to the log and shows where it is.
func runDiag() {
	self, _ := os.Executable()
	logf("DIAG v%s exe=%s", Version, self)
	logf("DIAG dataDir=%s", dataDir())
	logf("DIAG settings=%s exists=%v", settingsPath(), fileExists(settingsPath()))
	logf("DIAG webview2=%v", webview2Installed())
	logf("DIAG runKeyOn=%v", runKeyOn())
	logf("DIAG trayWindowPresent=%v", func() bool { h, _, _ := pFindWindow.Call(uintptr(unsafe.Pointer(u16(trayCls))), 0); return h != 0 }())
	logf("DIAG power selftest=%v", powerSelfTest())
	logf("DIAG devices=%d", len(rescanDevices()))
	msgBox("Never Sleep", "اتكتب تقرير التشخيص في:\n"+logPath())
}

// webview2Installed checks the documented Evergreen runtime registration before loading it,
// so a missing runtime gives a clear message instead of a crash.
func webview2Installed() bool {
	const guid = `{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	paths := []struct {
		root windows.Handle
		key  string
	}{
		{windows.Handle(registry.LOCAL_MACHINE), `SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\` + guid},
		{windows.Handle(registry.LOCAL_MACHINE), `SOFTWARE\Microsoft\EdgeUpdate\Clients\` + guid},
		{windows.Handle(registry.CURRENT_USER), `Software\Microsoft\EdgeUpdate\Clients\` + guid},
	}
	for _, p := range paths {
		k, err := registry.OpenKey(registry.Key(p.root), p.key, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		v, _, err := k.GetStringValue("pv")
		k.Close()
		if err == nil && v != "" && v != "0.0.0.0" {
			return true
		}
	}
	return false
}

var pSendMessage = user32.NewProc("SendMessageW")
var pMessageBox = user32.NewProc("MessageBoxW")

func setWindowIcon(hwnd uintptr) {
	windowHwnd.Store(hwnd)
	sel := DefaultIcon
	if eng != nil {
		sel = eng.Snapshot().Icon
	}
	if !ValidIcon(sel) {
		sel = DefaultIcon
	}
	big := loadPNGIcon(iconBytesAt(sel, true, 48), 48)
	small := loadPNGIcon(iconBytesAt(sel, true, 16), 16)
	pSendMessage.Call(hwnd, 0x80, 1, uintptr(big))   // WM_SETICON ICON_BIG
	pSendMessage.Call(hwnd, 0x80, 0, uintptr(small)) // ICON_SMALL
}

func msgBox(title, text string) {
	pMessageBox.Call(0, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(title))), 0x40|0x00100000) // info + RTL reading
}

var _ = syscall.Errno(0)
var _ = windows.Handle(0)
