package security

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"

	"net-copy/internal/protocol"
)

func TestSignAndVerifyManifest(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	manifest := protocol.Manifest{
		Proto:      protocol.Version,
		RootName:   "a.txt",
		RootType:   "file",
		TargetPath: "~/a.txt",
		Entries: []protocol.ManifestEntry{
			{Path: ".", Type: "file", Size: 5, Mode: 0o644},
		},
	}
	signature, err := SignManifest(priv, manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyManifest(pub, manifest, signature); err != nil {
		t.Fatal(err)
	}
	manifest.TargetPath = "~/b.txt"
	if err := VerifyManifest(pub, manifest, signature); err == nil {
		t.Fatal("expected modified manifest to fail verification")
	}
}
