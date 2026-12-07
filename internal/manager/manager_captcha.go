package manager

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"auto-up-cskb/internal/captcha"
	"auto-up-cskb/internal/socket"
)

type pendingCaptcha struct {
	req     socket.CaptchaPayload
	savedAt time.Time
}

type captchaGateState struct {
	mu       sync.Mutex
	inFlight map[string]bool
	lastAt   map[string]time.Time
	lastWarn map[string]time.Time
	pending  map[string]pendingCaptcha
}

var globalCaptchaGate = &captchaGateState{
	inFlight: make(map[string]bool),
	lastAt:   make(map[string]time.Time),
	lastWarn: make(map[string]time.Time),
	pending:  make(map[string]pendingCaptcha),
}

// ClearPendingCaptcha xóa ảnh captcha đang treo của 1 tài khoản khi ngắt kết nối.
func ClearPendingCaptcha(accountID string) {
	globalCaptchaGate.mu.Lock()
	delete(globalCaptchaGate.pending, accountID)
	delete(globalCaptchaGate.inFlight, accountID)
	globalCaptchaGate.mu.Unlock()
}

// RetryPendingCaptchas giải ngay mọi ảnh captcha còn đang treo sau khi người dùng vừa lưu/bật API Key.
func (m *Manager) RetryPendingCaptchas() {
	cfg := m.store.GetSettings()
	if !cfg.CaptchaAutoSolve {
		return
	}
	apiKey := strings.TrimSpace(cfg.CaptchaAPIKey)
	apiURL := captcha.EffectiveURL(cfg.CaptchaURL)
	if apiKey == "" && strings.EqualFold(apiURL, captcha.DefaultAPIURL) {
		return
	}

	now := time.Now()
	type item struct {
		accID string
		req   socket.CaptchaPayload
	}
	var list []item
	globalCaptchaGate.mu.Lock()
	for accID, pc := range globalCaptchaGate.pending {
		if now.Sub(pc.savedAt) > 4*time.Minute {
			delete(globalCaptchaGate.pending, accID)
			continue
		}
		if globalCaptchaGate.inFlight[accID] {
			continue
		}
		delete(globalCaptchaGate.lastAt, accID)
		list = append(list, item{accID: accID, req: pc.req})
	}
	globalCaptchaGate.mu.Unlock()

	for _, it := range list {
		if m.hub != nil && m.hub.IsConnected(it.accID) {
			m.handleCaptcha(it.accID, it.req)
		}
	}
}

func (m *Manager) handleCaptcha(accountID string, req socket.CaptchaPayload) {
	acc, hasAcc := m.store.GetAccountByID(accountID)
	if !hasAcc {
		return
	}
	uname := acc.Username
	cfg := m.store.GetSettings()

	// Luôn lưu tạm ảnh captcha mới nhất để tự giải ngay nếu người dùng mới gắn API Key hoặc vừa bật Auto Captcha.
	if strings.TrimSpace(req.ImageB64) != "" {
		globalCaptchaGate.mu.Lock()
		globalCaptchaGate.pending[accountID] = pendingCaptcha{req: req, savedAt: time.Now()}
		globalCaptchaGate.mu.Unlock()
	}

	if !cfg.CaptchaAutoSolve {
		return
	}

	apiKey := strings.TrimSpace(cfg.CaptchaAPIKey)
	apiURL := captcha.EffectiveURL(cfg.CaptchaURL)
	if apiKey == "" && strings.EqualFold(apiURL, captcha.DefaultAPIURL) {
		globalCaptchaGate.mu.Lock()
		shouldWarn := time.Since(globalCaptchaGate.lastWarn[accountID]) >= 15*time.Second
		if shouldWarn {
			globalCaptchaGate.lastWarn[accountID] = time.Now()
		}
		globalCaptchaGate.mu.Unlock()
		if shouldWarn {
			m.addLog("WARN", uname, "Gặp Captcha nhưng chưa nhập API Key Captcha ở tab Cài Đặt! (Dán key & Lưu sẽ tự giải ngay)")
		}
		_ = m.hub.SendTo(accountID, socket.ServerCmd{
			Cmd:  "captcha_answer",
			Data: map[string]string{"request_id": req.RequestID, "error": "Chưa nhập API Key Captcha"},
		})
		return
	}

	globalCaptchaGate.mu.Lock()
	if globalCaptchaGate.inFlight[accountID] || time.Since(globalCaptchaGate.lastAt[accountID]) < 2500*time.Millisecond {
		globalCaptchaGate.mu.Unlock()
		return
	}
	globalCaptchaGate.inFlight[accountID] = true
	globalCaptchaGate.lastAt[accountID] = time.Now()
	globalCaptchaGate.mu.Unlock()

	go func() {
		defer func() {
			globalCaptchaGate.mu.Lock()
			delete(globalCaptchaGate.inFlight, accountID)
			globalCaptchaGate.mu.Unlock()
		}()

		ctx, cancel := context.WithTimeout(m.ctx, 16*time.Second)
		defer cancel()

		ans, ms, err := captcha.SolveBase64(ctx, apiURL, apiKey, req.ImageB64)
		if err != nil {
			m.addLog("WARN", uname, fmt.Sprintf("Giải Captcha lỗi (%dms): %s", ms, err.Error()))
			_ = m.hub.SendTo(accountID, socket.ServerCmd{
				Cmd:  "captcha_answer",
				Data: map[string]string{"request_id": req.RequestID, "error": err.Error()},
			})
			return
		}

		globalCaptchaGate.mu.Lock()
		delete(globalCaptchaGate.pending, accountID)
		globalCaptchaGate.mu.Unlock()

		m.mu.Lock()
		rt := m.getOrCreateRuntimeLocked(accountID)
		appendAccHistoryLocked(rt, fmt.Sprintf("[CAPTCHA] Đã giải %s (%dms)", ans, ms))
		m.mu.Unlock()
		m.addLog("INFO", uname, fmt.Sprintf("Đã giải Captcha: %s (%dms)", ans, ms))

		_ = m.hub.SendTo(accountID, socket.ServerCmd{
			Cmd:  "captcha_answer",
			Data: map[string]string{"request_id": req.RequestID, "answer": ans},
		})
		m.emitAccount(accountID)
	}()
}

// CheckCaptchaKey kiểm tra sống/chết API Key Captcha trực tiếp từ QLTK.
func (m *Manager) CheckCaptchaKey(rawURL, apiKey string) captcha.CheckResult {
	ctx, cancel := context.WithTimeout(m.ctx, 10*time.Second)
	defer cancel()
	return captcha.CheckKey(ctx, rawURL, apiKey)
}
