package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"auto-up-cskb/internal/desktop"
	"auto-up-cskb/internal/model"
)

func readSavedWebPort() int {
	baseDir := resolveBaseDir()
	b, err := os.ReadFile(filepath.Join(baseDir, "data", "settings.json"))
	if err != nil {
		return model.DefaultWebPort
	}
	var partial struct {
		WebPort int `json:"web_port"`
	}
	if err := json.Unmarshal(b, &partial); err == nil && partial.WebPort >= 1024 && partial.WebPort <= 65535 {
		return partial.WebPort
	}
	return model.DefaultWebPort
}

func main() {
	minimized := false
	for _, arg := range os.Args[1:] {
		a := strings.ToLower(strings.TrimSpace(arg))
		if a == "--minimized" || a == "-minimized" || a == "--tray" {
			minimized = true
		}
	}

	preferredPort := readSavedWebPort()

	// Single-Instance Mutex: nếu QLTK đang chạy ngầm ở khay hệ thống -> mở lại bảng Web UI thay vì chạy trùng 2 bản.
	hMutex, acquired := desktop.AcquireSingleInstance("Local\\ModXHTeamAutoUpCSKB_Instance")
	if !acquired {
		if !minimized {
			desktop.OpenAppWindow(fmt.Sprintf("http://127.0.0.1:%d", preferredPort))
		}
		return
	}
	defer desktop.ReleaseSingleInstance(hMutex)

	app := NewApp()
	if err := app.startup(); err != nil {
		log.Fatalf("khởi động QLTK CSKB thất bại: %v", err)
	}

	iconPath := filepath.Join(app.store.RuntimeDir(), "app.ico")
	if len(appIconBytes) > 0 {
		_ = os.WriteFile(iconPath, appIconBytes, 0o600)
	}

	subFS, err := embeddedFrontendFS()
	if err != nil {
		app.shutdown()
		log.Fatal(err)
	}

	webPort := app.store.GetSettings().WebPort
	if webPort < 1024 || webPort > 65535 {
		webPort = model.DefaultWebPort
	}

	var ln net.Listener
	actualPort := webPort
	for p := webPort; p <= webPort+20; p++ {
		l, lerr := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if lerr == nil {
			ln = l
			actualPort = p
			break
		}
	}
	if ln == nil {
		app.shutdown()
		log.Fatalf("không thể mở cổng Web UI quanh 127.0.0.1:%d", webPort)
	}
	app.activeWebPort = actualPort
	uiURL := fmt.Sprintf("http://127.0.0.1:%d", actualPort)

	httpSrv := &http.Server{
		Handler:           app.HTTPHandler(subFS, appIconBytes),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("HTTP UI server dừng: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		desktop.RequestTrayQuit()
	}()

	if !minimized {
		go func() {
			time.Sleep(220 * time.Millisecond)
			desktop.OpenAppWindow(uiURL)
		}()
	}

	desktop.RunTrayLoop(desktop.TrayCallbacks{
		Tooltip:     fmt.Sprintf("MOD X · H TEAM — Auto Up CSKB 24/7 · :%d", actualPort),
		OpenUILabel: "Mở bảng QLTK (Auto Up CSKB 24/7)",
		IconPath:    iconPath,
		OnOpenUI:    func() { desktop.OpenAppWindow(uiURL) },
		OnStopAll:   func() { app.StopAll() },
		OnQuit: func() {
			_ = httpSrv.Close()
			app.shutdown()
		},
	})
}
