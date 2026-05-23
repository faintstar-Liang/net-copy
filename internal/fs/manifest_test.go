package fs

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"net-copy/internal/protocol"
)

func TestBuildManifestForFileUsesDotEntry(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest, err := BuildManifest(src, "~/a.txt", false)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.RootType != RootFile {
		t.Fatalf("RootType = %q", manifest.RootType)
	}
	if len(manifest.Entries) != 1 || manifest.Entries[0].Path != "." {
		t.Fatalf("entries = %#v", manifest.Entries)
	}
}

func TestDirectoryCpRSemantics(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "existing")
	if err := os.Mkdir(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := protocol.Manifest{
		Proto:      protocol.Version,
		RootName:   "srcdir",
		RootType:   RootDir,
		TargetPath: "existing",
		Entries: []protocol.ManifestEntry{
			{Path: "a.txt", Type: EntryFile, Size: 1, Mode: 0o644},
		},
	}
	plan, err := PlanReceive(manifest, dir)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(existing, "srcdir")
	if plan.BasePath != want {
		t.Fatalf("BasePath = %q want %q", plan.BasePath, want)
	}
}

func TestDirectoryTargetMissingCreatesTargetAsDirectory(t *testing.T) {
	dir := t.TempDir()
	manifest := protocol.Manifest{
		Proto:      protocol.Version,
		RootName:   "srcdir",
		RootType:   RootDir,
		TargetPath: "newdir",
		Entries: []protocol.ManifestEntry{
			{Path: "a.txt", Type: EntryFile, Size: 1, Mode: 0o644},
		},
	}
	plan, err := PlanReceive(manifest, dir)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "newdir")
	if plan.BasePath != want {
		t.Fatalf("BasePath = %q want %q", plan.BasePath, want)
	}
}

func TestPreflightRejectsExistingFileWithoutForce(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(target, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := protocol.Manifest{
		Proto:      protocol.Version,
		RootName:   "a.txt",
		RootType:   RootFile,
		TargetPath: "a.txt",
		Entries: []protocol.ManifestEntry{
			{Path: ".", Type: EntryFile, Size: 1, Mode: 0o644},
		},
	}
	if _, err := Preflight(manifest, dir); err == nil {
		t.Fatal("expected conflict")
	}
	manifest.Force = true
	if _, err := Preflight(manifest, dir); err != nil {
		t.Fatal(err)
	}
}

func TestReceiveTarCopiesDirectory(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest, err := BuildManifest(src, "out", false)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteTar(&buf, src, manifest); err != nil {
		t.Fatal(err)
	}
	result, err := ReceiveTar(&buf, manifest, dir)
	if err != nil {
		t.Fatal(err)
	}
	if result.Files != 1 || result.Bytes != 5 {
		t.Fatalf("result = %#v", result)
	}
	got, err := os.ReadFile(filepath.Join(dir, "out", "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello" {
		t.Fatalf("copied content = %q", got)
	}
}

func TestReceiveTarCopiesEmptyDirectory(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "empty")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest, err := BuildManifest(src, "out", false)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteTar(&buf, src, manifest); err != nil {
		t.Fatal(err)
	}
	if _, err := ReceiveTar(&buf, manifest, dir); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "out"))
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() {
		t.Fatal("expected copied empty directory")
	}
}

func TestResolveRemotePathRejectsUnsupportedHomeUser(t *testing.T) {
	if _, err := ResolveRemotePath("~other/file", t.TempDir()); err == nil {
		t.Fatal("expected error")
	}
}
