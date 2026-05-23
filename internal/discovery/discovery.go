package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"net-copy/internal/config"
	"net-copy/internal/protocol"
)

const (
	magic         = "net-copy-discovery-v1"
	multicastUDP  = "224.0.0.251:57292"
	discoveryWait = 1200 * time.Millisecond
)

type Info struct {
	DeviceID    string
	Name        string
	Addr        string
	Fingerprint string
	PublicKey   string
}

func Resolve(ctx context.Context, store *config.Store, target string) (Info, error) {
	if device, ok := store.FindDevice(target); ok && device.Addr != "" {
		return Info{
			DeviceID:    device.DeviceID,
			Name:        device.Name,
			Addr:        device.Addr,
			Fingerprint: device.Fingerprint,
			PublicKey:   device.PublicKey,
		}, nil
	}
	if looksLikeAddress(target) {
		return Info{Name: target, Addr: target}, nil
	}
	found, err := Query(ctx, target)
	if err == nil {
		return found, nil
	}
	return Info{}, fmt.Errorf("could not resolve %q: %w; use host:port or ncp devices add <alias> <host:port>", target, err)
}

func Query(ctx context.Context, target string) (Info, error) {
	ctx, cancel := context.WithTimeout(ctx, discoveryWait)
	defer cancel()

	conn, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return Info{}, err
	}
	defer conn.Close()
	addr, err := net.ResolveUDPAddr("udp4", multicastUDP)
	if err != nil {
		return Info{}, err
	}
	query := protocol.DiscoveryQuery{Magic: magic}
	data, _ := json.Marshal(query)
	if _, err := conn.WriteTo(data, addr); err != nil {
		return Info{}, err
	}

	buf := make([]byte, 2048)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				select {
				case <-ctx.Done():
					return Info{}, errors.New("device not found")
				default:
					continue
				}
			}
			return Info{}, err
		}
		var resp protocol.DiscoveryResponse
		if err := json.Unmarshal(buf[:n], &resp); err != nil || resp.Magic != magic {
			continue
		}
		if resp.Name == target || resp.DeviceID == target || strings.EqualFold(resp.Name, target) {
			return Info{
				DeviceID:    resp.DeviceID,
				Name:        resp.Name,
				Addr:        resp.Addr,
				Fingerprint: resp.Fingerprint,
				PublicKey:   resp.PublicKey,
			}, nil
		}
	}
}

func Serve(ctx context.Context, store *config.Store, advertisedAddr string) {
	addr, err := net.ResolveUDPAddr("udp4", multicastUDP)
	if err != nil {
		return
	}
	conn, err := net.ListenMulticastUDP("udp4", nil, addr)
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.SetReadBuffer(2048)

	buf := make([]byte, 2048)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(time.Second))
		n, remote, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				select {
				case <-ctx.Done():
					return
				default:
					continue
				}
			}
			return
		}
		var query protocol.DiscoveryQuery
		if err := json.Unmarshal(buf[:n], &query); err != nil || query.Magic != magic {
			continue
		}
		fingerprint, _ := store.Fingerprint()
		resp := protocol.DiscoveryResponse{
			Magic:       magic,
			Proto:       protocol.Version,
			DeviceID:    store.Config.DeviceID,
			Name:        store.Config.Name,
			Addr:        advertisedAddr,
			Fingerprint: fingerprint,
			PublicKey:   store.Config.PublicKey,
		}
		data, _ := json.Marshal(resp)
		_, _ = conn.WriteToUDP(data, remote)
	}
}

func looksLikeAddress(raw string) bool {
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return true
	}
	_, _, err := net.SplitHostPort(raw)
	return err == nil
}
