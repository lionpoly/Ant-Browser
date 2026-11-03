package backend

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestNormalizeClashSubscriptionContentConvertsVlessURIList(t *testing.T) {
	uris := strings.Join([]string{
		"vless://00000000-0000-0000-0000-000000000001@reality.example.com:443?security=reality&sni=sni.example.com&pbk=pk&sid=ab&flow=xtls-rprx-vision#Reality",
		"vless://00000000-0000-0000-0000-000000000002@ws.example.com:443?security=tls&type=ws&path=%2Fray",
		"vless://bad-link-without-port@example.com",
	}, "\n")
	body := []byte(base64.StdEncoding.EncodeToString([]byte(uris)))

	content, payload, err := normalizeClashSubscriptionContent(body)
	if err != nil {
		t.Fatalf("normalizeClashSubscriptionContent returned error: %v", err)
	}
	if got := clashProxyCount(payload); got != 2 {
		t.Fatalf("proxy count = %d, want 2\n%s", got, content)
	}
	for _, want := range []string{"name: Reality", "type: vless", "public-key: pk", "name: 导入代理 2", "network: ws", "path: /ray"} {
		if !strings.Contains(content, want) {
			t.Fatalf("converted YAML missing %q:\n%s", want, content)
		}
	}
}
