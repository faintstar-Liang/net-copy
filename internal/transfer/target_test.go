package transfer

import "testing"

func TestSplitRemoteKeepsWindowsDrivePath(t *testing.T) {
	device, path, err := SplitRemote(`win:C:\Users\me\a.txt`)
	if err != nil {
		t.Fatal(err)
	}
	if device != "win" {
		t.Fatalf("device = %q", device)
	}
	if path != `C:\Users\me\a.txt` {
		t.Fatalf("path = %q", path)
	}
}

func TestSplitRemoteRejectsMissingPath(t *testing.T) {
	if _, _, err := SplitRemote("dev:"); err == nil {
		t.Fatal("expected error")
	}
}
