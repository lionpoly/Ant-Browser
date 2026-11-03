package proxy

import (
	"reflect"
	"testing"
)

func TestVlessURIToClashNodeReality(t *testing.T) {
	src := "vless://00000000-0000-0000-0000-000000000001@reality.example.com:443?security=reality&sni=sni.example.com&fp=chrome&pbk=public-key-1&sid=abcd&type=tcp&flow=xtls-rprx-vision#%E9%A6%99%E6%B8%AF%2001"

	node, err := VlessURIToClashNode(src)
	if err != nil {
		t.Fatalf("VlessURIToClashNode returned error: %v", err)
	}
	want := map[string]interface{}{
		"name":               "香港 01",
		"type":               "vless",
		"server":             "reality.example.com",
		"port":               443,
		"uuid":               "00000000-0000-0000-0000-000000000001",
		"flow":               "xtls-rprx-vision",
		"tls":                true,
		"servername":         "sni.example.com",
		"client-fingerprint": "chrome",
		"reality-opts": map[string]interface{}{
			"public-key": "public-key-1",
			"short-id":   "abcd",
		},
	}
	if !reflect.DeepEqual(node, want) {
		t.Fatalf("node = %#v\nwant %#v", node, want)
	}
}

func TestVlessURIToClashNodeWSAndGRPC(t *testing.T) {
	ws, err := VlessURIToClashNode("vless://uuid-1@ws.example.com:443?security=tls&type=ws&path=%2Fray&host=cdn.example.com&alpn=h2,http/1.1&allowInsecure=1")
	if err != nil {
		t.Fatalf("ws: %v", err)
	}
	if ws["network"] != "ws" || ws["skip-cert-verify"] != true {
		t.Fatalf("ws node = %#v", ws)
	}
	wantWSOpts := map[string]interface{}{"path": "/ray", "headers": map[string]interface{}{"Host": "cdn.example.com"}}
	if !reflect.DeepEqual(ws["ws-opts"], wantWSOpts) {
		t.Fatalf("ws-opts = %#v, want %#v", ws["ws-opts"], wantWSOpts)
	}
	if !reflect.DeepEqual(ws["alpn"], []string{"h2", "http/1.1"}) {
		t.Fatalf("alpn = %#v", ws["alpn"])
	}

	grpc, err := VlessURIToClashNode("vless://uuid-2@[2001:db8::1]:8443?security=none&type=grpc&serviceName=gun")
	if err != nil {
		t.Fatalf("grpc: %v", err)
	}
	if grpc["server"] != "2001:db8::1" || grpc["name"] != "[2001:db8::1]:8443" || grpc["tls"] != nil {
		t.Fatalf("grpc node = %#v", grpc)
	}
	if !reflect.DeepEqual(grpc["grpc-opts"], map[string]interface{}{"grpc-service-name": "gun"}) {
		t.Fatalf("grpc-opts = %#v", grpc["grpc-opts"])
	}
}

func TestVlessURIToClashNodeRejectsInvalid(t *testing.T) {
	for _, src := range []string{
		"vless://example.com:443",
		"vless://uuid@example.com",
		"vless://uuid@example.com:70000",
		"vless://uuid@example.com:443?type=xhttp",
		"vmess://uuid@example.com:443",
	} {
		if _, err := VlessURIToClashNode(src); err == nil {
			t.Fatalf("VlessURIToClashNode(%q) expected error", src)
		}
	}
}

func TestVlessURIBuildsMihomoNode(t *testing.T) {
	node, err := buildMihomoNode("vless://uuid-1@example.com:443?security=tls&sni=example.com#node-a")
	if err != nil {
		t.Fatalf("buildMihomoNode returned error: %v", err)
	}
	if node["type"] != "vless" || node["uuid"] != "uuid-1" || node["name"] != "node-a" {
		t.Fatalf("mihomo node = %#v", node)
	}
}

func TestVlessURIXrayGRPCAndALPN(t *testing.T) {
	_, outbound, err := ParseProxyNode("vless://uuid-1@example.com:443?security=tls&sni=example.com&alpn=h2&type=grpc&serviceName=gun")
	if err != nil {
		t.Fatalf("ParseProxyNode returned error: %v", err)
	}
	stream := outbound["streamSettings"].(map[string]interface{})
	if stream["network"] != "grpc" {
		t.Fatalf("network = %v, want grpc", stream["network"])
	}
	if !reflect.DeepEqual(stream["grpcSettings"], map[string]interface{}{"serviceName": "gun"}) {
		t.Fatalf("grpcSettings = %#v", stream["grpcSettings"])
	}
	tls := stream["tlsSettings"].(map[string]interface{})
	if !reflect.DeepEqual(tls["alpn"], []string{"h2"}) {
		t.Fatalf("alpn = %#v", tls["alpn"])
	}
}
