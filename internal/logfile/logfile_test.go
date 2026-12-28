package logfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewCreatesTheFolderAndWritesLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "warden", "warden.log")
	w := New(path)
	if _, err := w.Write([]byte(`{"msg":"hello"}` + "\n")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), "hello") {
		t.Errorf("log = %q, %v", b, err)
	}
	if w.MaxSize != maxMB || w.MaxBackups != backups {
		t.Errorf("rotation = %d MB, %d backups", w.MaxSize, w.MaxBackups)
	}
}

func TestPathIsInTheCacheFolder(t *testing.T) {
	p, err := Path()
	if err != nil {
		t.Skip("no cache folder:", err)
	}
	if filepath.Base(p) != "warden.log" || filepath.Base(filepath.Dir(p)) != "warden" {
		t.Errorf("path = %s", p)
	}
}
