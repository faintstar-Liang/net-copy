package config

import (
	"os"
	"testing"
	"time"
)

func TestPairingCodeIsOneTimeAndNormalized(t *testing.T) {
	t.Setenv("NCP_HOME", t.TempDir())
	store, err := LoadStore()
	if err != nil {
		t.Fatal(err)
	}
	code, _, err := store.CreatePairingCode(time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	normalized := ""
	for _, r := range code {
		if r != '-' {
			normalized += string(r)
		}
	}
	if err := store.ConsumePairingCode(normalized); err != nil {
		t.Fatal(err)
	}
	if err := store.ConsumePairingCode(normalized); err == nil {
		t.Fatal("expected consumed code to fail")
	}
}

func TestExpiredPairingCodeFails(t *testing.T) {
	t.Setenv("NCP_HOME", t.TempDir())
	store, err := LoadStore()
	if err != nil {
		t.Fatal(err)
	}
	code, _, err := store.CreatePairingCode(time.Nanosecond)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Millisecond)
	if err := store.ConsumePairingCode(code); err == nil {
		t.Fatal("expected expiry")
	}
}

func TestRootDirUsesNCPHome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NCP_HOME", dir)
	got, err := RootDir()
	if err != nil {
		t.Fatal(err)
	}
	if got != dir {
		t.Fatalf("RootDir = %q want %q", got, dir)
	}
	if _, err := os.Stat(got); err != nil {
		t.Fatal(err)
	}
}
