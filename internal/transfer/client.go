package transfer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"net-copy/internal/config"
	"net-copy/internal/fs"
	"net-copy/internal/protocol"
	"net-copy/internal/security"
)

type PairResult struct {
	DeviceID    string
	Name        string
	Fingerprint string
	PublicKey   string
}

func Pair(ctx context.Context, addr, code string) (PairResult, error) {
	store, err := config.LoadStore()
	if err != nil {
		return PairResult{}, err
	}
	fingerprint, err := store.Fingerprint()
	if err != nil {
		return PairResult{}, err
	}
	req := protocol.PairRequest{
		Code:        code,
		DeviceID:    store.Config.DeviceID,
		Name:        store.Config.Name,
		Fingerprint: fingerprint,
		PublicKey:   store.Config.PublicKey,
	}
	var resp protocol.PairResponse
	if err := postJSON(ctx, pairingClient(), endpoint(addr, "/v1/pair"), req, &resp); err != nil {
		return PairResult{}, explainConnectError("pair", addr, err)
	}
	if err := validatePairResponse(resp); err != nil {
		return PairResult{}, err
	}
	return PairResult{DeviceID: resp.DeviceID, Name: resp.Name, Fingerprint: resp.Fingerprint, PublicKey: resp.PublicKey}, nil
}

func Copy(ctx context.Context, device config.Device, src, remotePath string, force bool) (protocol.CopyResult, error) {
	store, err := config.LoadStore()
	if err != nil {
		return protocol.CopyResult{}, err
	}
	manifest, err := fs.BuildManifest(src, remotePath, force)
	if err != nil {
		return protocol.CopyResult{}, err
	}
	client, err := pinnedClient(device)
	if err != nil {
		return protocol.CopyResult{}, err
	}
	if err := verifyRemote(ctx, client, device); err != nil {
		return protocol.CopyResult{}, err
	}
	signature, err := signManifest(store, manifest)
	if err != nil {
		return protocol.CopyResult{}, err
	}
	prepare := protocol.PrepareRequest{SenderID: store.Config.DeviceID, Manifest: manifest, Signature: signature}
	var prepareResp protocol.PrepareResponse
	if err := postJSON(ctx, client, endpoint(device.Addr, "/v1/copy/prepare"), prepare, &prepareResp); err != nil {
		return protocol.CopyResult{}, explainConnectError("copy prepare", device.Addr, err)
	}

	pr, pw := io.Pipe()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, endpoint(device.Addr, "/v1/copy/"+prepareResp.CopyID+"/archive"), pr)
	if err != nil {
		_ = pr.CloseWithError(err)
		_ = pw.CloseWithError(err)
		return protocol.CopyResult{}, err
	}
	req.Header.Set("Content-Type", "application/x-tar")
	errCh := make(chan error, 1)
	go func() {
		err := fs.WriteTar(pw, src, manifest)
		errCh <- pw.CloseWithError(err)
	}()
	resp, err := client.Do(req)
	if err != nil {
		_ = pr.CloseWithError(err)
		<-errCh
		return protocol.CopyResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		_ = pr.CloseWithError(fmt.Errorf("copy failed"))
		<-errCh
		return protocol.CopyResult{}, fmt.Errorf("copy failed: %s", readBody(resp))
	}
	if pipeErr := <-errCh; pipeErr != nil {
		return protocol.CopyResult{}, pipeErr
	}
	var result protocol.CopyResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return protocol.CopyResult{}, err
	}
	return result, nil
}

func postJSON(ctx context.Context, client *http.Client, url string, reqBody any, out any) error {
	data, err := json.Marshal(reqBody)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s: %s", resp.Status, readBody(resp))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func readBody(resp *http.Response) string {
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return err.Error()
	}
	return strings.TrimSpace(string(data))
}

func endpoint(addr, path string) string {
	if strings.HasPrefix(addr, "https://") {
		return strings.TrimRight(addr, "/") + path
	}
	if strings.HasPrefix(addr, "http://") {
		addr = strings.TrimPrefix(addr, "http://")
	}
	return "https://" + addr + path
}

func validatePairResponse(resp protocol.PairResponse) error {
	if resp.DeviceID == "" {
		return fmt.Errorf("pair response missing device id")
	}
	if resp.PublicKey == "" {
		return fmt.Errorf("pair response missing public key")
	}
	computed, err := security.Fingerprint(resp.PublicKey)
	if err != nil {
		return err
	}
	if resp.Fingerprint != "" && resp.Fingerprint != computed {
		return fmt.Errorf("pair response fingerprint does not match public key")
	}
	return nil
}

func explainConnectError(action, addr string, err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	hint := "check that `ncp daemon run` or `ncp daemon start --background` is running on the target, that it listens on 0.0.0.0 or the target LAN IP, and that the OS firewall allows TCP 57291"
	if strings.Contains(msg, "127.") {
		return fmt.Errorf("%s failed for %s: %w; resolved to a loopback address, so use the target LAN IP instead of the hostname; %s", action, addr, err, hint)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("%s timed out for %s: %w; %s", action, addr, err, hint)
	}
	if strings.Contains(msg, "connection refused") {
		return fmt.Errorf("%s was refused by %s: %w; the target host is reachable but ncp is not listening on that address/port, or a local firewall rejected it; %s", action, addr, err, hint)
	}
	return err
}
