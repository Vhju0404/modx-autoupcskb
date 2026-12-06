package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"auto-up-cskb/internal/manager"
	"auto-up-cskb/internal/model"
	"auto-up-cskb/internal/store"
)

type sseFrame struct {
	Event string
	Data  []byte
}

// App kết nối tầng lưu trữ Store, Manager đa tab, Trade Hub 3 vai và máy chủ HTTP/SSE Web UI.
type App struct {
	store         *store.Store
	mgr           *manager.Manager
	activeWebPort int

	started     atomic.Bool
	emitMu      sync.Mutex
	emitPending bool

	sseMu   sync.Mutex
	sseSubs map[chan sseFrame]struct{}
}

func NewApp() *App {
	return &App{
		sseSubs: make(map[chan sseFrame]struct{}),
	}
}

func NewAppWithDataDir(dataDir string) (*App, error) {
	a := NewApp()
	if err := a.startupDir(dataDir); err != nil {
		return nil, err
	}
	return a, nil
}

func resolveBaseDir() string {
	baseDir := "."
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		if _, err2 := os.Stat(filepath.Join(exeDir, "game")); err2 == nil {
			baseDir = exeDir
		} else if _, err3 := os.Stat(filepath.Join(exeDir, "data")); err3 == nil {
			baseDir = exeDir
		}
	}
	return baseDir
}

func (a *App) startup() error {
	baseDir := resolveBaseDir()
	return a.startupDir(filepath.Join(baseDir, "data"))
}

func (a *App) startupDir(dataDir string) error {
	st, err := store.New(dataDir)
	if err != nil {
		return err
	}
	a.store = st
	a.mgr = manager.New(st, a.onManagerEvent)
	a.started.Store(true)
	return a.mgr.Start()
}

func (a *App) shutdown() {
	a.started.Store(false)
	a.sseMu.Lock()
	for ch := range a.sseSubs {
		delete(a.sseSubs, ch)
		close(ch)
	}
	a.sseMu.Unlock()
	if a.mgr != nil {
		a.mgr.Stop()
	}
}

func (a *App) onManagerEvent(event string, data interface{}) {
	if !a.started.Load() {
		return
	}
	if event == "state_dirty" {
		a.scheduleStateEmit()
		return
	}
	a.broadcastSSE(event, data)
}

func (a *App) SubscribeSSE() (chan sseFrame, func()) {
	ch := make(chan sseFrame, 32)
	a.sseMu.Lock()
	a.sseSubs[ch] = struct{}{}
	a.sseMu.Unlock()
	unsub := func() {
		a.sseMu.Lock()
		if _, ok := a.sseSubs[ch]; ok {
			delete(a.sseSubs, ch)
			close(ch)
		}
		a.sseMu.Unlock()
	}
	return ch, unsub
}

func (a *App) broadcastSSE(event string, data interface{}) {
	a.sseMu.Lock()
	subCount := len(a.sseSubs)
	a.sseMu.Unlock()
	if subCount == 0 {
		return
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return
	}
	frame := sseFrame{Event: event, Data: payload}
	a.sseMu.Lock()
	for ch := range a.sseSubs {
		select {
		case ch <- frame:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- frame:
			default:
			}
		}
	}
	a.sseMu.Unlock()
}

func (a *App) scheduleStateEmit() {
	if !a.started.Load() {
		return
	}
	a.emitMu.Lock()
	if a.emitPending {
		a.emitMu.Unlock()
		return
	}
	a.emitPending = true
	a.emitMu.Unlock()

	go func() {
		time.Sleep(250 * time.Millisecond)
		a.emitMu.Lock()
		a.emitPending = false
		a.emitMu.Unlock()
		if a.started.Load() {
			a.broadcastSSE("state", a.GetStateSnapshot())
		}
	}()
}

// StateSnapshot gói snapshot đầy đủ cho GET /api/state khớp 1-1 docs/PROTOCOL.md.
type StateSnapshot struct {
	Brand    store.LayoutMeta          `json:"brand"`
	Settings model.Settings            `json:"settings"`
	Servers  []model.ServerConfig      `json:"servers"`
	Accounts []model.AccountRow        `json:"accounts"`
	Trade    model.TradeStatusSnapshot `json:"trade"`
	Proxies  []model.ProxyItem         `json:"proxies"`
	Summary  manager.DashboardSummary  `json:"summary"`
}

func (a *App) cskbBrandMeta() store.LayoutMeta {
	meta := store.GetLayoutMeta()
	// Giữ nguyên byte-for-byte layout_cache.go cho chữ ký SHA-256 & handshake, chỉ gán nhãn hiển thị riêng CSKB trên bản copy.
	meta.Subtitle = "Auto Up CSKB 24/7"
	meta.PageTitle = "MOD X · H TEAM — Auto Up CSKB 24/7"
	return meta
}

func (a *App) GetStateSnapshot() StateSnapshot {
	return StateSnapshot{
		Brand:    a.cskbBrandMeta(),
		Settings: a.store.GetSettings(),
		Servers:  a.store.GetServers(),
		Accounts: a.mgr.GetAccountRows("", ""),
		Trade:    a.mgr.GetTradeSnapshot(),
		Proxies:  a.store.GetProxies(),
		Summary:  a.mgr.GetSummary(a.activeWebPort),
	}
}

func newID(prefix string) string {
	b := make([]byte, 5)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(b))
}
