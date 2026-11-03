//go:build !windows

package browser

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func writeTestExtensionCRX(t *testing.T, version string) (string, string) {
	t.Helper()
	publicKey := []byte("test-public-key-other")
	var archive bytes.Buffer
	zipWriter := zip.NewWriter(&archive)
	manifestWriter, err := zipWriter.Create("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manifestWriter.Write([]byte(`{"name":"Test","manifest_version":3,"version":"` + version + `"}`)); err != nil {
		t.Fatal(err)
	}
	if err := zipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	signature := []byte("test-signature")
	packageData := make([]byte, 16+len(publicKey)+len(signature))
	copy(packageData[:4], []byte("Cr24"))
	binary.LittleEndian.PutUint32(packageData[4:8], 2)
	binary.LittleEndian.PutUint32(packageData[8:12], uint32(len(publicKey)))
	binary.LittleEndian.PutUint32(packageData[12:16], uint32(len(signature)))
	copy(packageData[16:], publicKey)
	copy(packageData[16+len(publicKey):], signature)
	packageData = append(packageData, archive.Bytes()...)
	packagePath := filepath.Join(t.TempDir(), "test.crx")
	if err := os.WriteFile(packagePath, packageData, 0o644); err != nil {
		t.Fatal(err)
	}
	return packagePath, extensionIDFromPublicKey(publicKey)
}

// Chromium ignores --install-extension; the non-Windows install must not depend on launching a browser.
func TestInstallCRXIntoProfileDoesNotLaunchBrowser(t *testing.T) {
	userDataDir := t.TempDir()
	packagePath, extensionID := writeTestExtensionCRX(t, "1.0.5")
	missingBinary := filepath.Join(t.TempDir(), "no-such-browser")

	runtimeID, err := installCRXIntoProfile(userDataDir, missingBinary, packagePath, Extension{ExtensionID: extensionID, Name: "Test", Version: "1.0.5"}, []string{"--remote-debugging-port=1"})
	if err != nil {
		t.Fatalf("installCRXIntoProfile returned error: %v", err)
	}
	if runtimeID != extensionID {
		t.Fatalf("runtime ID = %q, want %q", runtimeID, extensionID)
	}
	if !persistentExtensionArtifactMatches(userDataDir, runtimeID, "1.0.5") || !profileExtensionSettingMatches(userDataDir, runtimeID, "1.0.5") {
		t.Fatal("profile-scoped code or Secure Preferences registration missing")
	}
	if !extensionLoadFromLaunchArgs {
		t.Fatal("non-Windows builds must load persisted extensions from launch args")
	}
}
