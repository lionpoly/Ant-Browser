package proxy

import (
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"

	"ant-chrome/backend/internal/config"
)

// Reproduces the packaged-app case: cores are downloaded into ~/Library/Application Support,
// while the saved config path points into an app bundle that no longer exists.
func TestRuntimeResolvesCoresDownloadedToUserStateDir(t *testing.T) {
	if goruntime.GOOS != "darwin" {
		t.Skip("app-bundle detached state is darwin-only")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", "")
	t.Setenv("XRAY_BINARY_PATH", "")
	t.Setenv("SINGBOX_BINARY_PATH", "")
	appRoot := filepath.Join(t.TempDir(), "Ant Browser.app", "Contents", "MacOS")
	if err := os.MkdirAll(appRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	platformDir := goruntime.GOOS + "-" + goruntime.GOARCH
	stateBin := filepath.Join(home, "Library", "Application Support", "ant-browser", "bin", platformDir)
	want := map[string]string{}
	for _, core := range []string{"xray", "sing-box", "mihomo"} {
		path := filepath.Join(stateBin, core, core)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		want[core] = path
	}

	stale := filepath.Join(t.TempDir(), "gone", "Ant Browser.app", "Contents", "MacOS", "bin", platformDir)
	cfg := config.DefaultConfig()
	cfg.Browser.XrayBinaryPath = filepath.Join(stale, "xray", "xray")
	cfg.Browser.SingBoxBinaryPath = filepath.Join(stale, "sing-box", "sing-box")
	cfg.Browser.ClashBinaryPath = filepath.Join(stale, "mihomo", "mihomo")

	if got, err := NewXrayManager(cfg, appRoot).resolveBinary(); err != nil || got != want["xray"] {
		t.Fatalf("xray = %q, %v; want %q", got, err, want["xray"])
	}
	if got, err := NewSingBoxManager(cfg, appRoot).resolveBinary(); err != nil || got != want["sing-box"] {
		t.Fatalf("sing-box = %q, %v; want %q", got, err, want["sing-box"])
	}
	if got, err := NewClashManager(cfg, appRoot).resolveMihomoBinary(); err != nil || got != want["mihomo"] {
		t.Fatalf("mihomo = %q, %v; want %q", got, err, want["mihomo"])
	}
}
