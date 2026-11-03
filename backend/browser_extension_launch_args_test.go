package backend

import (
	"slices"
	"testing"
)

func TestBuildBrowserLaunchArgsDoesNotLoadExtensionsFromStartupFlags(t *testing.T) {
	args := buildBrowserLaunchArgs("profile-dir", 9222, "direct://", nil, nil, nil, nil, false)
	if slices.Contains(args, "--load-extension") || slices.Contains(args, "--disable-extensions-except") {
		t.Fatalf("args = %#v, production extensions must not be loaded from startup flags", args)
	}
}

func TestBrowserExtensionLoadArgsJoinsPersistedPaths(t *testing.T) {
	if args := browserExtensionLoadArgs(nil); len(args) != 0 {
		t.Fatalf("empty paths produced %#v", args)
	}
	got := browserExtensionLoadArgs([]string{"/data/p1/Default/Extensions/a/1.0_0", " ", "/data/p1/Default/Extensions/b/2.0_0"})
	want := []string{"--load-extension=/data/p1/Default/Extensions/a/1.0_0,/data/p1/Default/Extensions/b/2.0_0"}
	if !slices.Equal(got, want) {
		t.Fatalf("args = %#v, want %#v", got, want)
	}
	// User-supplied --load-extension is still stripped; only app-managed paths are added.
	sanitized, removed := sanitizeManagedLaunchArgs([]string{"--load-extension=/tmp/evil", "--lang=en"})
	if !slices.Equal(sanitized, []string{"--lang=en"}) || !slices.Contains(removed, "--load-extension") {
		t.Fatalf("sanitized = %#v removed = %#v", sanitized, removed)
	}
}
