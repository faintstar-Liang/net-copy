package transfer

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"net-copy/internal/config"
	"net-copy/internal/protocol"
	"net-copy/internal/security"
)

func pairingClient() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
			MinVersion:         tls.VersionTLS13,
		}},
	}
}

func pinnedClient(device config.Device) (*http.Client, error) {
	if device.PublicKey == "" {
		return nil, security.ErrMissingPublicKey
	}
	tlsConfig := &tls.Config{
		InsecureSkipVerify: true,
		MinVersion:         tls.VersionTLS13,
		VerifyPeerCertificate: func(rawCerts [][]byte, verifiedChains [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return fmt.Errorf("server did not provide a certificate")
			}
			cert, err := x509.ParseCertificate(rawCerts[0])
			if err != nil {
				return err
			}
			ok, err := security.EqualPublicKey(device.PublicKey, cert.PublicKey)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("server public key does not match paired device")
			}
			return nil
		},
	}
	return &http.Client{
		Timeout:   0,
		Transport: &http.Transport{TLSClientConfig: tlsConfig},
	}, nil
}

func verifyRemote(ctx context.Context, client *http.Client, device config.Device) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint(device.Addr, "/v1/info"), nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("remote verification failed: %s", readBody(resp))
	}
	var info protocol.DeviceInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return err
	}
	if info.DeviceID != device.DeviceID {
		return fmt.Errorf("remote device id mismatch: got %s want %s", info.DeviceID, device.DeviceID)
	}
	if info.PublicKey != device.PublicKey {
		return fmt.Errorf("remote public key mismatch")
	}
	return nil
}
