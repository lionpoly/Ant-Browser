package backend

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeAdsPowerTemplateXLSX(t *testing.T, rows string) string {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	files := map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Sheet1" r:id="rId3"/><sheet name="Sheet2" r:id="rId4"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId3" Target="worksheets/sheet1.xml"/><Relationship Id="rId4" Target="worksheets/sheet2.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml":   `<worksheet><sheetData>` + rows + `</sheetData></worksheet>`,
		"xl/worksheets/sheet2.xml":   `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>noproxy</t></is></c></row></sheetData></worksheet>`,
	}
	for n, s := range files {
		w, _ := z.Create(n)
		w.Write([]byte(s))
	}
	z.Close()
	p := filepath.Join(t.TempDir(), "template.xlsx")
	if err := os.WriteFile(p, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func adsPowerInlineCell(ref, value string) string {
	var escaped bytes.Buffer
	_ = xmlEscapeForTest(&escaped, value)
	return `<c r="` + ref + `" t="inlineStr"><is><t>` + escaped.String() + `</t></is></c>`
}

func TestAdsPowerAccountTemplateXLSX(t *testing.T) {
	header := `<row r="1">` + adsPowerInlineCell("A1", "name") + adsPowerInlineCell("D1", "platform") + adsPowerInlineCell("H1", "cookie") + adsPowerInlineCell("I1", "proxytype") + adsPowerInlineCell("K1", "proxy") + adsPowerInlineCell("O1", "countrycode") + adsPowerInlineCell("R1", "ua") + adsPowerInlineCell("S1", "resolution") + `</row>`
	hint := `<row r="2">` + adsPowerInlineCell("A2", "选填，填写浏览器环境的名称") + adsPowerInlineCell("I2", "必填，填写代理类型") + adsPowerInlineCell("K2", "条件必填。") + `</row>`
	cookie := `[{"path":"/","session":false,"domain":"example.invalid","hostOnly":false,"sameSite":"no_restriction","name":"sid","httpOnly":null,"secure":true,"value":"synthetic"}]`
	rows := header + hint +
		`<row r="3">` + adsPowerInlineCell("H3", cookie) + adsPowerInlineCell("K3", "192.0.2.10:8080:user:pass") + adsPowerInlineCell("O3", "US") + adsPowerInlineCell("R3", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Chrome/124.0.0.0") + `</row>` +
		`<row r="4">` + adsPowerInlineCell("A4", "账号二") + adsPowerInlineCell("D4", "example.invalid") + adsPowerInlineCell("H4", "a=1; b=2") + adsPowerInlineCell("I4", "socks5") + adsPowerInlineCell("K4", "user:pass@[2001:db8::1]:1080") + adsPowerInlineCell("S4", "1920x1080") + `</row>` +
		`<row r="5">` + adsPowerInlineCell("A5", "直连") + adsPowerInlineCell("I5", "noproxy") + `</row>`

	c, err := openAdsPowerContents(writeAdsPowerTemplateXLSX(t, rows))
	if err != nil {
		t.Fatalf("template import: %v", err)
	}
	defer c.Close()
	if len(c.Profiles) != 3 {
		t.Fatalf("profiles = %d, want 3 (hint row skipped)", len(c.Profiles))
	}
	first, second, third := c.Profiles[0], c.Profiles[1], c.Profiles[2]
	if first.ProfileName != "AdsPower 第 3 行" || first.ProxyConfig != "http://user:pass@192.0.2.10:8080" {
		t.Fatalf("first profile = %q %q", first.ProfileName, first.ProxyConfig)
	}
	if second.ProfileName != "账号二" || second.ProxyConfig != "socks5://user:pass@[2001:db8::1]:1080" {
		t.Fatalf("second profile = %q %q", second.ProfileName, second.ProxyConfig)
	}
	if third.ProxyConfig != "" {
		t.Fatalf("noproxy row got proxy %q", third.ProxyConfig)
	}
	if first.ProfileId == second.ProfileId {
		t.Fatal("template rows must get distinct IDs")
	}
	warnings := strings.Join(c.DatabaseSnapshot.Warnings, " ")
	if !strings.Contains(warnings, "第 1 条记录未填写 proxytype") {
		t.Fatalf("missing proxytype warning: %s", warnings)
	}

	again, err := openAdsPowerContents(writeAdsPowerTemplateXLSX(t, rows))
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if again.Profiles[0].ProfileId != first.ProfileId {
		t.Fatal("template IDs must be stable across re-imports")
	}
}

func TestAdsPowerTemplateCookieFormats(t *testing.T) {
	kv, err := adsPowerCookiesWithDomain("a=1; b=2", "example.invalid")
	if err != nil || len(kv) != 2 || kv[1]["name"] != "b" || kv[1]["value"] != "2" || kv[0]["domain"] != ".example.invalid" {
		t.Fatalf("name=value cookies = %#v, %v", kv, err)
	}
	if _, err := adsPowerCookiesWithDomain("a=1", ""); err == nil {
		t.Fatal("name=value cookie without platform domain accepted")
	}
	netscape := "# Netscape HTTP Cookie File\n.example.invalid\tTRUE\t/\tTRUE\t2000000000\tsid\tv1\n#HttpOnly_example.invalid\tFALSE\t/app\tFALSE\t0\ttok\tv2\n"
	ns, err := adsPowerCookiesWithDomain(netscape, "")
	if err != nil || len(ns) != 2 {
		t.Fatalf("netscape cookies = %#v, %v", ns, err)
	}
	if ns[0]["expires"] != float64(2000000000) || ns[0]["secure"] != true || ns[1]["httpOnly"] != true || ns[1]["path"] != "/app" || ns[1]["expires"] != nil {
		t.Fatalf("netscape mapping = %#v", ns)
	}
}

func TestAdsPowerTemplateRejectsProprietaryProxies(t *testing.T) {
	for _, row := range []map[string]string{
		{"id": "a", "proxytype": "adspowerauto"},
		{"id": "b", "proxytype": "ssh", "proxy": "192.0.2.1:22:u:p"},
		{"id": "c", "proxyid": "random"},
	} {
		if _, err := buildAdsPowerContents([]map[string]string{row}); err == nil {
			t.Fatalf("row %v silently accepted", row)
		}
	}
	got, err := adsPowerProxy(map[string]string{"proxytype": "brightdata", "proxy": "192.0.2.1:22225:u:p"})
	if err != nil || got != "http://u:p@192.0.2.1:22225" {
		t.Fatalf("brightdata = %q, %v", got, err)
	}
}

func xmlEscapeForTest(w *bytes.Buffer, s string) error {
	return xml.EscapeText(w, []byte(s))
}

// CDP treats a domain without a leading dot as host-only; J2TEAM (chrome.cookies.set) creates domain cookies.
func TestAdsPowerCookiesKeepDomainScope(t *testing.T) {
	got, err := adsPowerCookies(`[{"name":"a","value":"1","domain":"facebook.com","hostOnly":false},{"name":"b","value":"2","domain":"www.facebook.com","hostOnly":true},{"name":"c","value":"3","domain":"example.invalid"},{"name":"d","value":"4","domain":"127.0.0.1"}]`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".facebook.com", "www.facebook.com", ".example.invalid", "127.0.0.1"}
	for i, w := range want {
		if got[i]["domain"] != w {
			t.Fatalf("cookie %d domain = %v, want %s", i, got[i]["domain"], w)
		}
	}
	if got[1]["hostOnly"] != true {
		t.Fatal("host-only marker must survive the pending round trip")
	}
	again, err := adsPowerCookies(mustJSON(t, got))
	if err != nil || again[0]["domain"] != ".facebook.com" || again[1]["domain"] != "www.facebook.com" {
		t.Fatalf("revalidation changed scope: %#v %v", again, err)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
