package fsmgr

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var (
	ErrTraversal = errors.New("path tidak diizinkan")
	ErrNotFound  = errors.New("berkas tidak ditemukan")
)

// Manager confines all operations to a root directory (one server volume).
type Manager struct {
	root string // absolute, symlink-resolved
}

func New(root string) (*Manager, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		resolved = abs
	}
	return &Manager{root: resolved}, nil
}

func (m *Manager) Root() string { return m.root }

// within reports whether p is inside base (base included).
func within(base, p string) bool {
	if p == base {
		return true
	}
	return strings.HasPrefix(p, base+string(os.PathSeparator))
}

// resolve validates rel and returns a safe absolute path inside root.
func (m *Manager) resolve(rel string, mustExist bool) (string, error) {
	if strings.ContainsRune(rel, 0) {
		return "", ErrTraversal
	}
	rel = strings.ReplaceAll(rel, "\\", "/")
	rel = strings.TrimPrefix(rel, "/")
	// Reject explicit traversal segments outright.
	for _, seg := range strings.Split(rel, "/") {
		if seg == ".." {
			return "", ErrTraversal
		}
	}
	clean := filepath.Clean(rel)
	if clean == "." {
		clean = ""
	}
	abs := filepath.Join(m.root, clean)
	if !within(m.root, abs) {
		return "", ErrTraversal
	}
	// Resolve symlinks of the existing portion to catch escapes.
	check := abs
	if _, err := os.Lstat(check); err != nil {
		check = filepath.Dir(check)
	}
	if resolved, err := filepath.EvalSymlinks(check); err == nil {
		if !within(m.root, resolved) {
			return "", ErrTraversal
		}
	}
	if mustExist {
		if _, err := os.Stat(abs); err != nil {
			if os.IsNotExist(err) {
				return "", ErrNotFound
			}
			return "", err
		}
	}
	return abs, nil
}

// Entry is a directory listing item.
type Entry struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	IsDir   bool      `json:"is_dir"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
}

// List returns the contents of a directory (rel="" means root).
func (m *Manager) List(rel string) ([]Entry, error) {
	abs, err := m.resolve(rel, true)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("bukan direktori")
	}
	des, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(des))
	for _, de := range des {
		fi, err := de.Info()
		if err != nil {
			continue
		}
		p := de.Name()
		if rel != "" && rel != "." {
			p = strings.TrimPrefix(filepath.ToSlash(filepath.Join(rel, de.Name())), "/")
		}
		out = append(out, Entry{
			Name:    de.Name(),
			Path:    p,
			IsDir:   de.IsDir(),
			Size:    fi.Size(),
			ModTime: fi.ModTime(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// Open opens a file for reading.
func (m *Manager) Open(rel string) (*os.File, os.FileInfo, error) {
	abs, err := m.resolve(rel, true)
	if err != nil {
		return nil, nil, err
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	if info.IsDir() {
		f.Close()
		return nil, nil, fmt.Errorf("bukan berkas")
	}
	return f, info, nil
}

// ReadAll reads a text file up to max bytes.
func (m *Manager) ReadAll(rel string, max int64) ([]byte, error) {
	f, info, err := m.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info.Size() > max {
		return nil, fmt.Errorf("berkas terlalu besar (maks %d byte)", max)
	}
	return io.ReadAll(io.LimitReader(f, max+1))
}

// Write replaces (or creates) a file with the given content.
func (m *Manager) Write(rel string, data []byte) error {
	abs, err := m.resolve(rel, false)
	if err != nil {
		return err
	}
	if abs == m.root {
		return fmt.Errorf("target tidak valid")
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	// Refuse to write through a symlink that leaves the root.
	if fi, err := os.Lstat(abs); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		if resolved, err := filepath.EvalSymlinks(abs); err == nil && !within(m.root, resolved) {
			return ErrTraversal
		}
	}
	return os.WriteFile(abs, data, 0o644)
}

// CreateFile streams content from r into a new file.
func (m *Manager) CreateFile(rel string, r io.Reader, max int64) (int64, error) {
	abs, err := m.resolve(rel, false)
	if err != nil {
		return 0, err
	}
	if abs == m.root {
		return 0, fmt.Errorf("target tidak valid")
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return 0, err
	}
	f, err := os.Create(abs)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	n, err := io.Copy(f, io.LimitReader(r, max+1))
	if err != nil {
		return n, err
	}
	if n > max {
		os.Remove(abs)
		return 0, fmt.Errorf("berkas melebihi batas %d byte", max)
	}
	return n, nil
}

// Mkdir creates a directory.
func (m *Manager) Mkdir(rel string) error {
	abs, err := m.resolve(rel, false)
	if err != nil {
		return err
	}
	return os.MkdirAll(abs, 0o755)
}

// Delete removes a file or directory (recursively).
func (m *Manager) Delete(rel string) error {
	abs, err := m.resolve(rel, true)
	if err != nil {
		return err
	}
	if abs == m.root {
		return fmt.Errorf("tidak boleh menghapus akar volume")
	}
	return os.RemoveAll(abs)
}

// Rename moves src to dst within the root.
func (m *Manager) Rename(src, dst string) error {
	a, err := m.resolve(src, true)
	if err != nil {
		return err
	}
	b, err := m.resolve(dst, false)
	if err != nil {
		return err
	}
	return os.Rename(a, b)
}
