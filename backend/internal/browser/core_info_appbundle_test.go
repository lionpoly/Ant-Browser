package browser

import (
	"os"
	"path/filepath"
	"testing"
)

// macOS cores have no manifest files; the version lives in Chromium.app/Contents/Info.plist.
func TestChromeVersionFromAppBundle(t *testing.T) {
	dir := t.TempDir()
	plist := filepath.Join(dir, "Chromium.app", "Contents", "Info.plist")
	if err := os.MkdirAll(filepath.Dir(plist), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
	<key>CFBundleName</key><string>Chromium</string>
	<key>CFBundleShortVersionString</key>
	<string>142.0.7444.175</string>
</dict></plist>`
	if err := os.WriteFile(plist, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := chromeVersionFromAppBundle(dir); got != "142.0.7444.175" {
		t.Fatalf("version = %q", got)
	}
	if got := chromeVersionFromAppBundle(t.TempDir()); got != "" {
		t.Fatalf("empty dir version = %q", got)
	}
}
