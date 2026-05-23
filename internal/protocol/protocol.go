package protocol

import "time"

const Version = 1

type DeviceInfo struct {
	Proto       int    `json:"proto"`
	DeviceID    string `json:"device_id"`
	Name        string `json:"name"`
	Fingerprint string `json:"fingerprint"`
	PublicKey   string `json:"public_key"`
}

type PairRequest struct {
	Code        string `json:"code"`
	DeviceID    string `json:"device_id"`
	Name        string `json:"name"`
	Fingerprint string `json:"fingerprint"`
	PublicKey   string `json:"public_key"`
}

type PairResponse struct {
	DeviceID    string `json:"device_id"`
	Name        string `json:"name"`
	Fingerprint string `json:"fingerprint"`
	PublicKey   string `json:"public_key"`
}

type Manifest struct {
	Proto      int             `json:"proto"`
	RootName   string          `json:"root_name"`
	RootType   string          `json:"root_type"`
	TargetPath string          `json:"target_path"`
	Force      bool            `json:"force"`
	Entries    []ManifestEntry `json:"entries"`
}

type ManifestEntry struct {
	Path    string    `json:"path"`
	Type    string    `json:"type"`
	Size    int64     `json:"size"`
	Mode    uint32    `json:"mode"`
	ModTime time.Time `json:"mod_time"`
}

type PrepareRequest struct {
	SenderID  string   `json:"sender_id"`
	Manifest  Manifest `json:"manifest"`
	Signature string   `json:"signature"`
}

type PrepareResponse struct {
	CopyID string `json:"copy_id"`
}

type CopyResult struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

type DiscoveryQuery struct {
	Magic string `json:"magic"`
}

type DiscoveryResponse struct {
	Magic       string `json:"magic"`
	Proto       int    `json:"proto"`
	DeviceID    string `json:"device_id"`
	Name        string `json:"name"`
	Addr        string `json:"addr"`
	Fingerprint string `json:"fingerprint"`
	PublicKey   string `json:"public_key"`
}
