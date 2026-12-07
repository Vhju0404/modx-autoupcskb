package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sync"

	"auto-up-cskb/internal/model"
)

// Store quản lý toàn bộ dữ liệu bền vững dạng JSON atomic trong thư mục data/.
type Store struct {
	mu      sync.RWMutex
	dataDir string
	aead    cipher.AEAD

	Accounts     []model.Account            `json:"-"`
	Proxies      []model.ProxyItem          `json:"-"`
	Servers      []model.ServerConfig       `json:"-"`
	Settings     model.Settings             `json:"-"`
	TradeHistory []model.TradeHistoryRecord `json:"-"`
}

// New mở hoặc khởi tạo thư mục data/ với khóa mã hóa AES-256-GCM cục bộ (.vault.key).
func New(dataDir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dataDir, "runtime"), 0o755); err != nil {
		return nil, err
	}
	aead, err := loadOrCreateKey(filepath.Join(dataDir, ".vault.key"))
	if err != nil {
		return nil, err
	}

	s := &Store{
		dataDir: dataDir,
		aead:    aead,
	}
	if err := s.LoadAll(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) DataDir() string {
	return s.dataDir
}

func (s *Store) RuntimeDir() string {
	return filepath.Join(s.dataDir, "runtime")
}

func loadOrCreateKey(path string) (cipher.AEAD, error) {
	var rawKey []byte
	if b, err := os.ReadFile(path); err == nil && len(b) == 32 {
		rawKey = b
	} else {
		rawKey = make([]byte, 32)
		if _, err := io.ReadFull(rand.Reader, rawKey); err != nil {
			return nil, err
		}
		if err := atomicWriteFile(path, rawKey); err != nil {
			return nil, err
		}
	}
	block, err := aes.NewCipher(rawKey)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (s *Store) encrypt(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ct := s.aead.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(ct), nil
}

func (s *Store) decrypt(enc string) (string, error) {
	if enc == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	ns := s.aead.NonceSize()
	if len(raw) < ns {
		return "", errors.New("ciphertext quá ngắn")
	}
	pt, err := s.aead.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

// LoadAll nạp dữ liệu từ đĩa và tự khởi tạo các file mặc định nếu chưa có.
func (s *Store) LoadAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := readJSON(filepath.Join(s.dataDir, "servers.json"), &s.Servers); err != nil || len(s.Servers) == 0 {
		s.Servers = DefaultOfficialServers()
		_ = writeJSONAtomic(filepath.Join(s.dataDir, "servers.json"), s.Servers)
	} else if s.syncOfficialServersLocked() {
		_ = writeJSONAtomic(filepath.Join(s.dataDir, "servers.json"), s.Servers)
	}

	settingsPath := filepath.Join(s.dataDir, "settings.json")
	s.Settings = model.DefaultSettings()
	if err := readJSON(settingsPath, &s.Settings); err != nil || s.Settings.SocketPort == 0 {
		s.Settings = model.DefaultSettings()
		_ = writeJSONAtomic(settingsPath, s.Settings)
	} else {
		norm := NormalizeSettings(s.Settings)
		if !reflect.DeepEqual(norm, s.Settings) {
			s.Settings = norm
			_ = writeJSONAtomic(settingsPath, s.Settings)
		}
	}

	_ = readJSON(filepath.Join(s.dataDir, "proxies.json"), &s.Proxies)
	if s.Proxies == nil {
		s.Proxies = []model.ProxyItem{}
	}

	var diskAccounts []model.Account
	_ = readJSON(filepath.Join(s.dataDir, "accounts.json"), &diskAccounts)
	s.Accounts = make([]model.Account, 0, len(diskAccounts))
	for _, a := range diskAccounts {
		if a.PasswordEnc != "" {
			if pw, err := s.decrypt(a.PasswordEnc); err == nil {
				a.Password = pw
			}
		}
		s.Accounts = append(s.Accounts, NormalizeAccount(a))
	}

	_ = readJSON(filepath.Join(s.dataDir, "trade_history.json"), &s.TradeHistory)
	if s.TradeHistory == nil {
		s.TradeHistory = []model.TradeHistoryRecord{}
	}

	s.pruneOrphanDataLocked()
	return nil
}

// pruneOrphanDataLocked dọn sạch file runtime/profile_*.json mồ côi của acc đã xóa.
func (s *Store) pruneOrphanDataLocked() {
	validIDs := make(map[string]bool, len(s.Accounts))
	for _, a := range s.Accounts {
		validIDs[a.ID] = true
	}
	entries, err := os.ReadDir(s.RuntimeDir())
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if len(name) > len("profile_.json") && name[:8] == "profile_" && name[len(name)-5:] == ".json" {
			id := name[8 : len(name)-5]
			if !validIDs[id] {
				_ = os.Remove(filepath.Join(s.RuntimeDir(), name))
			}
		}
	}
}

func readJSON(path string, target interface{}) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, target)
}

func writeJSONAtomic(path string, v interface{}) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return atomicWriteFile(path, b)
}

func atomicWriteFile(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(path)
		if err2 := os.Rename(tmp, path); err2 != nil {
			_ = os.Remove(tmp)
			return fmt.Errorf("atomic rename failed: %w", err2)
		}
	}
	return nil
}
