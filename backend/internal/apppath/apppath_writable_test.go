package apppath

import (
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"
)

// Downloaded proxy cores must never be written inside a macOS .app bundle (it breaks codesign).
func TestResolveWritableKeepsDownloadsOutOfAppBundle(t *testing.T) {
	if goruntime.GOOS != "darwin" {
		t.Skip("app-bundle detection is darwin-only")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	installRoot := filepath.Join(t.TempDir(), "Ant Browser.app", "Contents", "MacOS")
	if err := os.MkdirAll(installRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	rel := filepath.Join("bin", "darwin-arm64", "mihomo")

	want := filepath.Join(home, "Library", "Application Support", appStateDirName, rel)
	if got := ResolveWritable(installRoot, rel); got != want {
		t.Fatalf("ResolveWritable = %q, want %q", got, want)
	}
	// Bundled runtimes are still read from the app itself.
	if got := Resolve(installRoot, rel); got != filepath.Join(installRoot, rel) {
		t.Fatalf("Resolve = %q, want bundle path", got)
	}

	devRoot := t.TempDir()
	if got := ResolveWritable(devRoot, rel); got != filepath.Join(devRoot, rel) {
		t.Fatalf("non-bundle ResolveWritable = %q, want %q", got, filepath.Join(devRoot, rel))
	}
}
