package notify

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const DefaultHeader = "MOD X · H TEAM — Auto Up CSKB 24/7"

type TelegramClient struct {
	mu       sync.Mutex
	lastSent map[string]time.Time
	httpCli  *http.Client
}

func NewTelegramClient() *TelegramClient {
	return &TelegramClient{
		lastSent: make(map[string]time.Time),
		httpCli:  &http.Client{Timeout: 8 * time.Second},
	}
}

// Send gửi tin nhắn HTML tới Telegram Bot, hỗ trợ chống spam theo dedupKey + cooldown.
func (t *TelegramClient) Send(token, chatID, dedupKey string, cooldown time.Duration, htmlMessage string) error {
	token = strings.TrimSpace(token)
	chatID = strings.TrimSpace(chatID)
	if token == "" || chatID == "" {
		return errors.New("chưa cấu hình Bot Token hoặc Chat ID")
	}

	if dedupKey != "" && cooldown > 0 {
		now := time.Now()
		t.mu.Lock()
		if len(t.lastSent) > 256 {
			for k, ts := range t.lastSent {
				if now.Sub(ts) > 24*time.Hour {
					delete(t.lastSent, k)
				}
			}
		}
		if prev, ok := t.lastSent[dedupKey]; ok && now.Sub(prev) < cooldown {
			t.mu.Unlock()
			return nil
		}
		t.lastSent[dedupKey] = now
		t.mu.Unlock()
	}

	rollbackDedup := func() {
		if dedupKey != "" && cooldown > 0 {
			t.mu.Lock()
			delete(t.lastSent, dedupKey)
			t.mu.Unlock()
		}
	}

	payload := map[string]interface{}{
		"chat_id":                  chatID,
		"text":                     htmlMessage,
		"parse_mode":               "HTML",
		"disable_web_page_preview": true,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		rollbackDedup()
		return err
	}

	url := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", token)
	resp, err := t.httpCli.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		rollbackDedup()
		return err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode >= 300 {
		rollbackDedup()
		return fmt.Errorf("telegram trả về mã %d", resp.StatusCode)
	}
	return nil
}

// FormatCSKBTrade tạo nội dung HTML gọn gàng báo chuyến giao CSKB / bơm Máy Dò.
func FormatCSKBTrade(server, kind, giver, receiver string, qty, recvBag, recvBox int) string {
	itemLabel := "CSKB (380)"
	actionLabel := "Giao CSKB"
	if kind == "refill_maydo" {
		itemLabel = "Máy Dò (379)"
		actionLabel = "Bơm Máy Dò"
	}
	return fmt.Sprintf(
		"<b>%s</b>\n%s [%s]\n• %s → %s: <b>%d</b> %s\n• Sau GD (Túi/Rương): <b>%d / %d</b>",
		html.EscapeString(DefaultHeader),
		html.EscapeString(actionLabel),
		html.EscapeString(server),
		html.EscapeString(giver),
		html.EscapeString(receiver),
		qty,
		html.EscapeString(itemLabel),
		recvBag,
		recvBox,
	)
}

// FormatCSKBAlert tạo nội dung HTML cảnh báo (Full Acc Chứa, Cạn Acc Bơm, Proxy die, Lỗi đăng nhập).
func FormatCSKBAlert(server, title, detail string) string {
	return fmt.Sprintf(
		"<b>%s</b>\n⚠ <b>%s</b> [%s]\n%s",
		html.EscapeString(DefaultHeader),
		html.EscapeString(title),
		html.EscapeString(server),
		html.EscapeString(detail),
	)
}
