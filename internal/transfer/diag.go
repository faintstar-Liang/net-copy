package transfer

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"net-copy/internal/protocol"
)

func Diag(ctx context.Context, addr string) (string, error) {
	hostPort := normalizeHostPort(addr)
	host, port, err := net.SplitHostPort(hostPort)
	if err != nil {
		return "", fmt.Errorf("invalid address %q: %w", addr, err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "target: %s\n", hostPort)

	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		fmt.Fprintf(&b, "dns: failed: %v\n", err)
	} else {
		fmt.Fprintf(&b, "dns: %s ->", host)
		for _, ip := range ips {
			fmt.Fprintf(&b, " %s", ip.IP)
		}
		fmt.Fprintln(&b)
	}

	dialer := net.Dialer{Timeout: 3 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		fmt.Fprintf(&b, "tcp: failed: %v\n", err)
		fmt.Fprintln(&b, "hint: ensure target daemon is running and firewall allows TCP 57291")
		return b.String(), nil
	}
	fmt.Fprintln(&b, "tcp: ok")
	_ = conn.Close()

	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
			MinVersion:         tls.VersionTLS13,
		}},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint(hostPort, "/v1/info"), nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintf(&b, "tls/http: failed: %v\n", err)
		fmt.Fprintln(&b, "hint: the port may be occupied by a non-ncp service, or an old/plain HTTP daemon")
		return b.String(), nil
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		fmt.Fprintf(&b, "http: failed: %s %s\n", resp.Status, readBody(resp))
		return b.String(), nil
	}
	var info protocol.DeviceInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		fmt.Fprintf(&b, "http: invalid /v1/info response: %v\n", err)
		return b.String(), nil
	}
	certInfo := "unknown"
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		certInfo = certificateKeySummary(resp.TLS.PeerCertificates[0])
	}
	fmt.Fprintln(&b, "tls/http: ok")
	fmt.Fprintf(&b, "device: name=%s id=%s fingerprint=%s cert=%s\n", info.Name, info.DeviceID, info.Fingerprint, certInfo)
	return b.String(), nil
}

func normalizeHostPort(addr string) string {
	addr = strings.TrimPrefix(addr, "https://")
	addr = strings.TrimPrefix(addr, "http://")
	return strings.TrimRight(addr, "/")
}

func certificateKeySummary(cert *x509.Certificate) string {
	switch cert.PublicKeyAlgorithm {
	case x509.Ed25519:
		return "ed25519"
	default:
		return cert.PublicKeyAlgorithm.String()
	}
}
