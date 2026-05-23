package daemon

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"net-copy/internal/config"
	"net-copy/internal/discovery"
	"net-copy/internal/fs"
	"net-copy/internal/protocol"
	"net-copy/internal/security"
)

type Options struct {
	Listen string
}

type Server struct {
	store   *config.Store
	server  *http.Server
	pending map[string]protocol.Manifest
	mu      sync.Mutex
}

func Run(ctx context.Context, opts Options) error {
	store, err := config.LoadStore()
	if err != nil {
		return err
	}
	listen := opts.Listen
	if listen == "" {
		listen = store.Config.Listen
	}
	if listen == "" {
		listen = ":57291"
	}

	srv := NewServer(store)
	mux := http.NewServeMux()
	srv.routes(mux)

	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return err
	}
	cleanupPID, err := writeCurrentPID()
	if err != nil {
		_ = ln.Close()
		return err
	}
	defer cleanupPID()
	actualAddr := normalizeListenAddr(ln.Addr().String())
	discCtx, stopDiscovery := context.WithCancel(ctx)
	defer stopDiscovery()
	go discovery.Serve(discCtx, store, actualAddr)

	tlsConfig, err := tlsConfigForStore(store)
	if err != nil {
		return err
	}
	httpSrv := &http.Server{Handler: mux, TLSConfig: tlsConfig}
	srv.server = httpSrv
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()
	fmt.Printf("ncp daemon listening on %s\n", actualAddr)
	err = httpSrv.ServeTLS(ln, "", "")
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func NewServer(store *config.Store) *Server {
	return &Server{store: store, pending: map[string]protocol.Manifest{}}
}

func (s *Server) routes(mux *http.ServeMux) {
	mux.HandleFunc("/v1/info", s.handleInfo)
	mux.HandleFunc("/v1/pair", s.handlePair)
	mux.HandleFunc("/v1/copy/prepare", s.handlePrepare)
	mux.HandleFunc("/v1/copy/", s.handleArchive)
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	fingerprint, err := s.store.Fingerprint()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, protocol.DeviceInfo{
		Proto:       protocol.Version,
		DeviceID:    s.store.Config.DeviceID,
		Name:        s.store.Config.Name,
		Fingerprint: fingerprint,
		PublicKey:   s.store.Config.PublicKey,
	})
}

func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var req protocol.PairRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := validatePeerKey(req.PublicKey, req.Fingerprint); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.reloadStore(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := s.store.ConsumePairingCode(req.Code); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if req.DeviceID != "" {
		_ = s.store.UpsertDevice(config.Device{
			Alias:       req.Name,
			Name:        req.Name,
			DeviceID:    req.DeviceID,
			Fingerprint: req.Fingerprint,
			PublicKey:   req.PublicKey,
			PairedAt:    time.Now(),
		})
	}
	fingerprint, err := s.store.Fingerprint()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, protocol.PairResponse{
		DeviceID:    s.store.Config.DeviceID,
		Name:        s.store.Config.Name,
		Fingerprint: fingerprint,
		PublicKey:   s.store.Config.PublicKey,
	})
}

func (s *Server) reloadStore() error {
	latest, err := config.LoadStore()
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.store.Config = latest.Config
	s.mu.Unlock()
	return nil
}

func validatePeerKey(publicKey, fingerprint string) error {
	if publicKey == "" {
		return fmt.Errorf("missing public key")
	}
	computed, err := security.Fingerprint(publicKey)
	if err != nil {
		return err
	}
	if fingerprint != "" && subtle.ConstantTimeCompare([]byte(computed), []byte(fingerprint)) != 1 {
		return fmt.Errorf("fingerprint does not match public key")
	}
	return nil
}

func (s *Server) handlePrepare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var req protocol.PrepareRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.SenderID == "" {
		http.Error(w, "missing sender id", http.StatusUnauthorized)
		return
	}
	device, ok := s.store.FindDeviceByID(req.SenderID)
	if !ok {
		http.Error(w, "sender is not paired", http.StatusForbidden)
		return
	}
	if err := verifyPrepare(device, req); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if _, err := fs.Preflight(req.Manifest, s.store.Config.ReceiveDir); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	copyID := randomID()
	s.mu.Lock()
	s.pending[copyID] = req.Manifest
	s.mu.Unlock()
	writeJSON(w, protocol.PrepareResponse{CopyID: copyID})
}

func (s *Server) handleArchive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		methodNotAllowed(w)
		return
	}
	copyID := strings.TrimPrefix(r.URL.Path, "/v1/copy/")
	copyID = strings.TrimSuffix(copyID, "/archive")
	if copyID == "" || strings.Contains(copyID, "/") {
		http.NotFound(w, r)
		return
	}
	s.mu.Lock()
	manifest, ok := s.pending[copyID]
	if ok {
		delete(s.pending, copyID)
	}
	s.mu.Unlock()
	if !ok {
		http.Error(w, "unknown copy id", http.StatusNotFound)
		return
	}
	result, err := fs.ReceiveTar(r.Body, manifest, s.store.Config.ReceiveDir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	writeJSON(w, result)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func methodNotAllowed(w http.ResponseWriter) {
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
}

func randomID() string {
	data := make([]byte, 16)
	if _, err := rand.Read(data); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	const alphabet = "0123456789abcdef"
	out := make([]byte, len(data)*2)
	for i, b := range data {
		out[i*2] = alphabet[b>>4]
		out[i*2+1] = alphabet[b&0xf]
	}
	return string(out)
}

func normalizeListenAddr(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if host == "" || host == "::" || host == "0.0.0.0" || host == "[::]" {
		host = localIP()
	}
	return net.JoinHostPort(host, port)
}

func localIP() string {
	ifaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, addr := range addrs {
				var ip net.IP
				switch v := addr.(type) {
				case *net.IPNet:
					ip = v.IP
				case *net.IPAddr:
					ip = v.IP
				}
				if ip == nil || ip.IsLoopback() {
					continue
				}
				if ipv4 := ip.To4(); ipv4 != nil {
					return ipv4.String()
				}
			}
		}
	}
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err == nil {
		defer conn.Close()
		if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok {
			return addr.IP.String()
		}
	}
	return "127.0.0.1"
}

func PidPath() (string, error) {
	dir, err := config.RuntimeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ncp.pid"), nil
}

func LogPath() (string, error) {
	dir, err := config.RuntimeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ncp.log"), nil
}
