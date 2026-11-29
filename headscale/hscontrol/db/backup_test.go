package db

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPanelBuildChanged(t *testing.T) {
	dir := t.TempDir()

	if panelBuildChanged(dir) {
		t.Fatal("missing marker should not count as an upgrade")
	}

	raw, err := json.Marshal(currentPanelBuild())
	if err != nil {
		t.Fatalf("marshalling build info: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, panelBuildMarkerName), raw, 0o600); err != nil {
		t.Fatalf("writing marker: %v", err)
	}
	if panelBuildChanged(dir) {
		t.Fatal("same build should not count as an upgrade")
	}

	if err := os.WriteFile(filepath.Join(dir, panelBuildMarkerName), []byte(`{"version":"v0.0.1-hs"}`), 0o600); err != nil {
		t.Fatalf("writing old marker: %v", err)
	}
	if !panelBuildChanged(dir) {
		t.Fatal("different build should count as an upgrade")
	}

	if err := os.WriteFile(filepath.Join(dir, panelBuildMarkerName), []byte(`not json`), 0o600); err != nil {
		t.Fatalf("writing corrupt marker: %v", err)
	}
	if !panelBuildChanged(dir) {
		t.Fatal("corrupt marker should count as an upgrade")
	}
}

func TestPanelBuildMarkerExists(t *testing.T) {
	dir := t.TempDir()
	if panelBuildMarkerExists(dir) {
		t.Fatal("no marker yet, should report false")
	}

	if err := os.WriteFile(filepath.Join(dir, panelBuildMarkerName), []byte(`{}`), 0o600); err != nil {
		t.Fatalf("writing marker: %v", err)
	}
	if !panelBuildMarkerExists(dir) {
		t.Fatal("marker exists, should report true")
	}
}

func TestBackupRootFallsBackToDataDir(t *testing.T) {
	// 临时目录的上级 backup 不是挂载点，应该退回 data/backup，
	// 而不是把备份写到一个容器重建就消失的位置。
	dataDir := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("creating data dir: %v", err)
	}

	got := backupRoot(dataDir)
	want := filepath.Join(dataDir, "backup")
	if got != want {
		t.Fatalf("backupRoot = %q, want %q", got, want)
	}
}

func TestIsMountPoint(t *testing.T) {
	if !isMountPoint("/") {
		t.Fatal("root should be a mount point")
	}

	if isMountPoint(filepath.Join(t.TempDir(), "backup")) {
		t.Fatal("plain directory should not be a mount point")
	}
}

func TestCopyTreeSkipsExcludedTopLevel(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	write := func(rel, content string) {
		t.Helper()

		path := filepath.Join(src, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("creating %s: %v", rel, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("writing %s: %v", rel, err)
		}
	}

	write("keep/a.txt", "a")
	write("backup/b.txt", "b")
	write("backups/c.txt", "c")
	write("db.sqlite", "db")
	write("headscale.log", "log")

	err := copyTree(src, dst, func(rel string) bool {
		switch rel {
		case "backup", "backups", "db.sqlite", "headscale.log":
			return false
		}

		return true
	})
	if err != nil {
		t.Fatalf("copyTree: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dst, "keep", "a.txt")); err != nil {
		t.Errorf("kept file missing: %v", err)
	}

	for _, skipped := range []string{"backup", "backups", "db.sqlite", "headscale.log"} {
		if _, err := os.Stat(filepath.Join(dst, skipped)); !os.IsNotExist(err) {
			t.Errorf("%s should have been skipped, stat err: %v", skipped, err)
		}
	}
}
