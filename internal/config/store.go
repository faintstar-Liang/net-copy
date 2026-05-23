package config

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	defaultPort = "57291"
)

type Config struct {
	DeviceID      string        `json:"device_id"`
	Name          string        `json:"name"`
	Listen        string        `json:"listen"`
	ReceiveDir    string        `json:"receive_dir"`
	PrivateKey    string        `json:"private_key"`
	PublicKey     string        `json:"public_key"`
	PairingWindow PairingWindow `json:"pairing_window"`
	Devices       []Device      `json:"devices"`
}

type PairingWindow struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expires_at"`
	Attempts  int       `json:"attempts"`
}

type Device struct {
	Alias       string    `json:"alias"`
	Name        string    `json:"name"`
	Addr        string    `json:"addr"`
	DeviceID    string    `json:"device_id"`
	Fingerprint string    `json:"fingerprint"`
	PublicKey   string    `json:"public_key"`
	PairedAt    time.Time `json:"paired_at"`
}

type Store struct {
	Config Config
	path   string
	root   string
}

func LoadStore() (*Store, error) {
	root, err := RootDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}

	path := filepath.Join(root, "config.json")
	store := &Store{path: path, root: root}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if err := store.initDefault(); err != nil {
			return nil, err
		}
		return store, store.Save()
	}
	if err := json.Unmarshal(data, &store.Config); err != nil {
		return nil, err
	}
	if err := store.ensureDefaults(); err != nil {
		return nil, err
	}
	return store, nil
}

func RootDir() (string, error) {
	if v := os.Getenv("NCP_HOME"); v != "" {
		return v, nil
	}
	if runtime.GOOS == "windows" {
		if v := os.Getenv("APPDATA"); v != "" {
			return filepath.Join(v, "net-copy"), nil
		}
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "net-copy"), nil
}

func RuntimeDir() (string, error) {
	if v := os.Getenv("NCP_RUNTIME_DIR"); v != "" {
		return v, nil
	}
	root, err := RootDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "run"), nil
}

func (s *Store) Save() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.Config, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o600)
}

func (s *Store) Root() string { return s.root }

func (s *Store) initDefault() error {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "ncp-device"
	}
	receive, err := defaultReceiveDir()
	if err != nil {
		return err
	}
	idBytes := sha256.Sum256(pub)
	s.Config = Config{
		DeviceID:   hex.EncodeToString(idBytes[:8]),
		Name:       hostname,
		Listen:     ":" + defaultPort,
		ReceiveDir: receive,
		PrivateKey: base64Raw(priv),
		PublicKey:  base64Raw(pub),
		Devices:    []Device{},
	}
	return nil
}

func (s *Store) ensureDefaults() error {
	changed := false
	if s.Config.Listen == "" {
		s.Config.Listen = ":" + defaultPort
		changed = true
	}
	if s.Config.ReceiveDir == "" {
		receive, err := defaultReceiveDir()
		if err != nil {
			return err
		}
		s.Config.ReceiveDir = receive
		changed = true
	}
	if s.Config.PrivateKey == "" || s.Config.PublicKey == "" || s.Config.DeviceID == "" {
		if err := s.initDefault(); err != nil {
			return err
		}
		changed = true
	}
	if changed {
		return s.Save()
	}
	return nil
}

func defaultReceiveDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Downloads", "net-copy"), nil
}

func (s *Store) PrivateKey() (ed25519.PrivateKey, error) {
	raw, err := unbase64Raw(s.Config.PrivateKey)
	if err != nil {
		return nil, err
	}
	if l := len(raw); l != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("invalid private key size %d", l)
	}
	return ed25519.PrivateKey(raw), nil
}

func (s *Store) PublicKey() (ed25519.PublicKey, error) {
	raw, err := unbase64Raw(s.Config.PublicKey)
	if err != nil {
		return nil, err
	}
	if l := len(raw); l != ed25519.PublicKeySize {
		return nil, fmt.Errorf("invalid public key size %d", l)
	}
	return ed25519.PublicKey(raw), nil
}

func (s *Store) Fingerprint() (string, error) {
	pub, err := s.PublicKey()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:]), nil
}

func (s *Store) FindDevice(alias string) (Device, bool) {
	for _, d := range s.Config.Devices {
		if d.Alias == alias || d.Name == alias || d.DeviceID == alias {
			return d, true
		}
	}
	return Device{}, false
}

func (s *Store) FindDeviceByID(id string) (Device, bool) {
	for _, d := range s.Config.Devices {
		if d.DeviceID == id {
			return d, true
		}
	}
	return Device{}, false
}

func (s *Store) UpsertDevice(device Device) error {
	if device.Alias == "" {
		return errors.New("device alias cannot be empty")
	}
	for i := range s.Config.Devices {
		if s.Config.Devices[i].Alias == device.Alias {
			s.Config.Devices[i] = device
			return s.Save()
		}
	}
	s.Config.Devices = append(s.Config.Devices, device)
	return s.Save()
}

func (s *Store) RemoveDevice(alias string) error {
	next := s.Config.Devices[:0]
	removed := false
	for _, d := range s.Config.Devices {
		if d.Alias == alias {
			removed = true
			continue
		}
		next = append(next, d)
	}
	if !removed {
		return fmt.Errorf("unknown device %q", alias)
	}
	s.Config.Devices = next
	return s.Save()
}

func (s *Store) CreatePairingCode(ttl time.Duration) (string, time.Time, error) {
	if ttl <= 0 {
		return "", time.Time{}, errors.New("ttl must be positive")
	}
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	encoded := strings.TrimRight(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw), "=")
	if len(encoded) > 12 {
		encoded = encoded[:12]
	}
	code := encoded[:4] + "-" + encoded[4:8] + "-" + encoded[8:]
	expires := time.Now().Add(ttl)
	s.Config.PairingWindow = PairingWindow{Code: code, ExpiresAt: expires}
	return code, expires, s.Save()
}

func (s *Store) ConsumePairingCode(code string) error {
	window := s.Config.PairingWindow
	if window.Code == "" {
		return errors.New("pairing is not open")
	}
	if time.Now().After(window.ExpiresAt) {
		s.Config.PairingWindow = PairingWindow{}
		_ = s.Save()
		return errors.New("pairing code expired")
	}
	if window.Attempts >= 5 {
		s.Config.PairingWindow = PairingWindow{}
		_ = s.Save()
		return errors.New("too many pairing attempts")
	}
	if normalizeCode(code) != normalizeCode(window.Code) {
		s.Config.PairingWindow.Attempts++
		_ = s.Save()
		return errors.New("invalid pairing code")
	}
	s.Config.PairingWindow = PairingWindow{}
	return s.Save()
}

func normalizeCode(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	return strings.NewReplacer("-", "", " ", "").Replace(code)
}

func (s *Store) Get(key string) (string, bool) {
	switch key {
	case "name":
		return s.Config.Name, true
	case "listen":
		return s.Config.Listen, true
	case "receive-dir":
		return s.Config.ReceiveDir, true
	case "device-id":
		return s.Config.DeviceID, true
	default:
		return "", false
	}
}

func (s *Store) Set(key, value string) error {
	switch key {
	case "name":
		s.Config.Name = value
	case "listen":
		s.Config.Listen = value
	case "receive-dir":
		s.Config.ReceiveDir = value
	default:
		return fmt.Errorf("unknown config key %q", key)
	}
	return s.Save()
}

func base64Raw(data []byte) string {
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(data)
}

func unbase64Raw(data string) ([]byte, error) {
	return base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(data)
}
