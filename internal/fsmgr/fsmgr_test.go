package fsmgr

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteReadListDelete(t *testing.T) {
	root := t.TempDir()
	m, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Write("sub/dir/hello.txt", []byte("halo dunia")); err != nil {
		t.Fatalf("write: %v", err)
	}
	data, err := m.ReadAll("sub/dir/hello.txt", 1024)
	if err != nil || string(data) != "halo dunia" {
		t.Fatalf("read: %v %q", err, data)
	}
	entries, err := m.List("sub/dir")
	if err != nil || len(entries) != 1 || entries[0].Name != "hello.txt" {
		t.Fatalf("list: %v %+v", err, entries)
	}
	if err := m.Delete("sub/dir/hello.txt"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := m.ReadAll("sub/dir/hello.txt", 1024); err == nil {
		t.Fatal("expected error reading deleted file")
	}
}

func TestPathTraversalRejected(t *testing.T) {
	root := t.TempDir()
	m, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	attacks := []string{
		"../outside.txt",
		"../../etc/passwd",
		"a/../../b",
		`..\..\windows\system32`,
	}
	for _, a := range attacks {
		if err := m.Write(a, []byte("x")); err == nil {
			t.Errorf("write %q should be rejected", a)
		}
		if _, err := m.ReadAll(a, 1024); err == nil {
			t.Errorf("read %q should be rejected", a)
		}
		if err := m.Delete(a); err == nil {
			t.Errorf("delete %q should be rejected", a)
		}
	}
}

func TestTraversalDoesNotEscapeViaClean(t *testing.T) {
	root := t.TempDir()
	m, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	// Absolute-looking input is normalised inside the root, never the host FS.
	if err := m.Write("/etc/passwd", []byte("safe")); err != nil {
		t.Fatalf("absolute path should map inside root: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "etc", "passwd")); err != nil {
		t.Fatalf("expected file inside root: %v", err)
	}
}

func TestSymlinkEscapeRejected(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	m, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.ReadAll("link/secret.txt", 1024); err == nil {
		t.Fatal("symlink escape should be rejected")
	}
}

func TestDeleteRootForbidden(t *testing.T) {
	root := t.TempDir()
	m, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Delete(""); err == nil {
		t.Fatal("deleting root must be forbidden")
	}
}
