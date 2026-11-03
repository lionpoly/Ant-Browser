package backend

import (
	"strings"
	"testing"

	"ant-chrome/backend/internal/config"
)

func TestBrowserUAChromeMajorAndAlign(t *testing.T) {
	mac124 := "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.6367.91 Safari/537.36"
	edge := "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/127.0.0.0 Safari/537.36 Edg/127.0.2651.74"
	cases := []struct {
		ua    string
		major int
		want  string
	}{
		{mac124, 124, strings.Replace(mac124, "Chrome/124.0.6367.91", "Chrome/142.0.0.0", 1)},
		{edge, 127, strings.NewReplacer("Chrome/127.0.0.0", "Chrome/142.0.0.0", "Edg/127.0.2651.74", "Edg/142.0.0.0").Replace(edge)},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 14.5; rv:128.0) Gecko/20100101 Firefox/128.0", 0, ""},
	}
	for _, c := range cases {
		if got := browserUAChromeMajor(c.ua); got != c.major {
			t.Fatalf("major(%q) = %d, want %d", c.ua, got, c.major)
		}
		if c.major == 0 {
			continue
		}
		if got := alignBrowserUAChromeMajor(c.ua, 142); got != c.want {
			t.Fatalf("align = %q\nwant  %q", got, c.want)
		}
	}
	if ua, idx := browserProfileUserAgent([]string{"--disable-sync", "--user-agent=" + mac124}); ua != mac124 || idx != 1 {
		t.Fatalf("profile UA = %q at %d", ua, idx)
	}
}

func TestCheckBrowserStartUACoreSkipsWhenDisabledOrNoUA(t *testing.T) {
	cfg := config.DefaultConfig()
	a := &App{config: cfg}
	profile := &BrowserProfile{LaunchArgs: []string{"--user-agent=Mozilla/5.0 Chrome/124.0.0.0 Safari/537.36"}}
	if err := a.checkBrowserStartUACore(profile); err != nil {
		t.Fatalf("disabled check must not block: %v", err)
	}
	cfg.Browser.CheckUACoreOnStart = true
	if err := a.checkBrowserStartUACore(&BrowserProfile{LaunchArgs: []string{"--disable-sync"}}); err != nil {
		t.Fatalf("profile without UA must not block: %v", err)
	}
}
