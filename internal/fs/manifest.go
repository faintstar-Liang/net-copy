package fs

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"net-copy/internal/protocol"
)

const (
	EntryFile = "file"
	EntryDir  = "dir"
	RootFile  = "file"
	RootDir   = "dir"
)

func BuildManifest(src, target string, force bool) (protocol.Manifest, error) {
	info, err := os.Lstat(src)
	if err != nil {
		return protocol.Manifest{}, err
	}
	if !isSupported(info) {
		return protocol.Manifest{}, fmt.Errorf("unsupported file type: %s", src)
	}

	rootName := filepath.Base(src)
	rootType := RootFile
	if info.IsDir() {
		rootType = RootDir
	}
	manifest := protocol.Manifest{
		Proto:      protocol.Version,
		RootName:   rootName,
		RootType:   rootType,
		TargetPath: target,
		Force:      force,
	}

	if !info.IsDir() {
		manifest.Entries = append(manifest.Entries, manifestEntry(".", info, EntryFile))
		return manifest, nil
	}

	err = filepath.WalkDir(src, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !isSupported(info) {
			return fmt.Errorf("unsupported file type: %s", path)
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		entryType := EntryFile
		if info.IsDir() {
			entryType = EntryDir
		}
		manifest.Entries = append(manifest.Entries, manifestEntry(rel, info, entryType))
		return nil
	})
	if err != nil {
		return protocol.Manifest{}, err
	}
	return manifest, nil
}

func WriteTar(w io.Writer, src string, manifest protocol.Manifest) error {
	tw := tar.NewWriter(w)
	defer tw.Close()

	for _, entry := range manifest.Entries {
		localPath := src
		if manifest.RootType == RootDir {
			localPath = filepath.Join(src, filepath.FromSlash(entry.Path))
		}
		info, err := os.Lstat(localPath)
		if err != nil {
			return err
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = entry.Path
		if manifest.RootType == RootFile {
			hdr.Name = "."
		}
		hdr.ModTime = entry.ModTime
		hdr.Mode = int64(entry.Mode)
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if entry.Type != EntryFile {
			continue
		}
		file, err := os.Open(localPath)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(tw, file)
		closeErr := file.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func isSupported(info os.FileInfo) bool {
	mode := info.Mode()
	return mode.IsRegular() || mode.IsDir()
}

func manifestEntry(rel string, info os.FileInfo, entryType string) protocol.ManifestEntry {
	return protocol.ManifestEntry{
		Path:    rel,
		Type:    entryType,
		Size:    info.Size(),
		Mode:    uint32(info.Mode().Perm()),
		ModTime: info.ModTime(),
	}
}

type Plan struct {
	BasePath string
	Entries  map[string]string
}

func PlanReceive(manifest protocol.Manifest, receiveDir string) (Plan, error) {
	if manifest.Proto != protocol.Version {
		return Plan{}, fmt.Errorf("unsupported protocol version %d", manifest.Proto)
	}
	if manifest.RootType != RootFile && manifest.RootType != RootDir {
		return Plan{}, fmt.Errorf("invalid root type %q", manifest.RootType)
	}
	target, err := ResolveRemotePath(manifest.TargetPath, receiveDir)
	if err != nil {
		return Plan{}, err
	}

	base := target
	if manifest.RootType == RootFile {
		if info, err := os.Stat(target); err == nil && info.IsDir() {
			base = filepath.Join(target, manifest.RootName)
		}
	} else {
		if info, err := os.Stat(target); err == nil {
			if !info.IsDir() {
				return Plan{}, fmt.Errorf("target exists and is not a directory: %s", target)
			}
			base = filepath.Join(target, manifest.RootName)
		} else if !errors.Is(err, os.ErrNotExist) {
			return Plan{}, err
		}
	}

	plan := Plan{BasePath: base, Entries: map[string]string{}}
	if manifest.RootType == RootFile {
		if len(manifest.Entries) != 1 {
			return Plan{}, errors.New("file root must contain one file entry")
		}
		plan.Entries["."] = base
		return plan, nil
	}
	for _, entry := range manifest.Entries {
		if err := validateRelative(entry.Path); err != nil {
			return Plan{}, err
		}
		plan.Entries[entry.Path] = filepath.Join(base, filepath.FromSlash(entry.Path))
	}
	return plan, nil
}

func Preflight(manifest protocol.Manifest, receiveDir string) (Plan, error) {
	plan, err := PlanReceive(manifest, receiveDir)
	if err != nil {
		return Plan{}, err
	}
	if manifest.RootType == RootFile {
		if len(manifest.Entries) != 1 {
			return Plan{}, errors.New("file root must contain one file entry")
		}
		entry := manifest.Entries[0]
		if entry.Path != "." || entry.Type != EntryFile {
			return Plan{}, errors.New("file root must contain one file entry")
		}
		info, err := os.Stat(plan.BasePath)
		if err == nil {
			if info.IsDir() {
				return Plan{}, fmt.Errorf("target exists and is a directory: %s", plan.BasePath)
			}
			if !manifest.Force {
				return Plan{}, fmt.Errorf("target exists: %s", plan.BasePath)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return Plan{}, err
		}
		return plan, nil
	}
	if info, err := os.Stat(plan.BasePath); err == nil {
		if !info.IsDir() {
			return Plan{}, fmt.Errorf("target exists and is not a directory: %s", plan.BasePath)
		}
		if !manifest.Force {
			return Plan{}, fmt.Errorf("target exists: %s", plan.BasePath)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return Plan{}, err
	}
	for _, entry := range manifest.Entries {
		target := plan.Entries[entry.Path]
		info, err := os.Stat(target)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return Plan{}, err
		}
		if entry.Type == EntryDir {
			if !info.IsDir() {
				return Plan{}, fmt.Errorf("target exists and is not a directory: %s", target)
			}
			continue
		}
		if info.IsDir() {
			return Plan{}, fmt.Errorf("target exists and is a directory: %s", target)
		}
		if !manifest.Force {
			return Plan{}, fmt.Errorf("target exists: %s", target)
		}
	}
	return plan, nil
}

func ReceiveTar(r io.Reader, manifest protocol.Manifest, receiveDir string) (protocol.CopyResult, error) {
	plan, err := Preflight(manifest, receiveDir)
	if err != nil {
		return protocol.CopyResult{}, err
	}
	if manifest.RootType == RootDir {
		if err := os.MkdirAll(plan.BasePath, 0o755); err != nil {
			return protocol.CopyResult{}, err
		}
	}
	tr := tar.NewReader(r)
	byPath := make(map[string]protocol.ManifestEntry, len(manifest.Entries))
	for _, entry := range manifest.Entries {
		byPath[entry.Path] = entry
	}
	seen := make(map[string]bool, len(manifest.Entries))

	var result protocol.CopyResult
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return result, err
		}
		name := hdr.Name
		if manifest.RootType == RootFile {
			name = "."
		}
		entry, ok := byPath[name]
		if !ok {
			return result, fmt.Errorf("archive contains unexpected entry %q", hdr.Name)
		}
		seen[name] = true
		target := plan.Entries[name]
		switch entry.Type {
		case EntryDir:
			if err := os.MkdirAll(target, os.FileMode(entry.Mode)); err != nil {
				return result, err
			}
			_ = os.Chtimes(target, entry.ModTime, entry.ModTime)
		case EntryFile:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return result, err
			}
			tmp, err := os.CreateTemp(filepath.Dir(target), ".ncp-*")
			if err != nil {
				return result, err
			}
			tmpPath := tmp.Name()
			n, copyErr := io.Copy(tmp, tr)
			chmodErr := tmp.Chmod(os.FileMode(entry.Mode))
			closeErr := tmp.Close()
			if copyErr != nil {
				_ = os.Remove(tmpPath)
				return result, copyErr
			}
			if chmodErr != nil {
				_ = os.Remove(tmpPath)
				return result, chmodErr
			}
			if closeErr != nil {
				_ = os.Remove(tmpPath)
				return result, closeErr
			}
			if n != entry.Size {
				_ = os.Remove(tmpPath)
				return result, fmt.Errorf("size mismatch for %s: got %d want %d", entry.Path, n, entry.Size)
			}
			_ = os.Chtimes(tmpPath, entry.ModTime, entry.ModTime)
			if err := os.Rename(tmpPath, target); err != nil {
				_ = os.Remove(tmpPath)
				return result, err
			}
			result.Files++
			result.Bytes += n
		default:
			return result, fmt.Errorf("invalid manifest entry type %q", entry.Type)
		}
	}
	for _, entry := range manifest.Entries {
		if !seen[entry.Path] {
			return result, fmt.Errorf("archive missing expected entry %q", entry.Path)
		}
	}
	return result, nil
}

func ResolveRemotePath(raw, receiveDir string) (string, error) {
	if raw == "" {
		return "", errors.New("target path cannot be empty")
	}
	if strings.HasPrefix(raw, "~") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if raw == "~" {
			return home, nil
		}
		if strings.HasPrefix(raw, "~/") || strings.HasPrefix(raw, `~\`) {
			return filepath.Join(home, raw[2:]), nil
		}
		return "", fmt.Errorf("unsupported home path %q", raw)
	}
	if filepath.IsAbs(raw) || isWindowsAbs(raw) {
		return filepath.Clean(filepath.FromSlash(raw)), nil
	}
	return filepath.Join(receiveDir, filepath.FromSlash(raw)), nil
}

func validateRelative(path string) error {
	if path == "" || path == "." {
		return nil
	}
	if filepath.IsAbs(path) || isWindowsAbs(path) {
		return fmt.Errorf("archive path must be relative: %s", path)
	}
	clean := filepath.Clean(filepath.FromSlash(path))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("archive path escapes target: %s", path)
	}
	return nil
}

func isWindowsAbs(path string) bool {
	return runtime.GOOS == "windows" && len(path) >= 3 && ((path[0] >= 'a' && path[0] <= 'z') || (path[0] >= 'A' && path[0] <= 'Z')) && path[1] == ':' && (path[2] == '/' || path[2] == '\\')
}
