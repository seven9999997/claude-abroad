package exitconf

import (
	"encoding/base64"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func oneProxy(t *testing.T, link string) map[string]any {
	t.Helper()
	b, err := ShareLinksToClash(link)
	if err != nil {
		t.Fatalf("%s：%v", link[:10], err)
	}
	var doc struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil || len(doc.Proxies) != 1 {
		t.Fatalf("%s：%v %s", link[:10], err, b)
	}
	return doc.Proxies[0]
}

// 六种分享链接各一条：转成 Clash 节点，并经 ParseClash 校验通过。
func TestShareLinks(t *testing.T) {
	ssUser := base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:S3cretPass"))
	ssOld := base64.StdEncoding.EncodeToString([]byte("chacha20-ietf-poly1305:Pw0ld@ss.example.com:8389"))
	vm := base64.StdEncoding.EncodeToString([]byte(`{"v":"2","ps":"vm1","add":"vm.example.com","port":"443","id":"b831381d-6324-4d53-ad4f-8cda48b30811","aid":"0","net":"ws","path":"/ray","host":"cdn.example.com","tls":"tls"}`))
	cases := []struct {
		link string
		typ  string
		chk  func(p map[string]any) bool
	}{
		{"ss://" + ssUser + "@ss.example.com:8388#my%20ss", "ss", func(p map[string]any) bool {
			return p["cipher"] == "aes-256-gcm" && p["password"] == "S3cretPass" && p["name"] == "my ss"
		}},
		{"ss://" + ssOld + "#old", "ss", func(p map[string]any) bool { return p["server"] == "ss.example.com" && p["port"] == 8389 }},
		{"vmess://" + vm, "vmess", func(p map[string]any) bool {
			return p["network"] == "ws" && p["tls"] == true && p["servername"] == "cdn.example.com"
		}},
		{"vless://b831381d-6324-4d53-ad4f-8cda48b30811@vl.example.com:443?encryption=none&security=reality&sni=www.example.com&fp=chrome&pbk=PUBKEY&sid=ab&type=grpc&serviceName=svc&flow=xtls-rprx-vision#vl", "vless", func(p map[string]any) bool {
			ro, _ := p["reality-opts"].(map[string]any)
			return p["flow"] == "xtls-rprx-vision" && ro["public-key"] == "PUBKEY" && p["network"] == "grpc"
		}},
		{"trojan://TrPass@tr.example.com:443?sni=tr.example.com&allowInsecure=1#tr", "trojan", func(p map[string]any) bool { return p["password"] == "TrPass" && p["skip-cert-verify"] == true }},
		{"hy2://HyPass@hy.example.com:8443?sni=hy.example.com&obfs=salamander&obfs-password=ob#hy", "hysteria2", func(p map[string]any) bool { return p["password"] == "HyPass" && p["obfs"] == "salamander" }},
		{"tuic://b831381d-6324-4d53-ad4f-8cda48b30811:TuPass@tu.example.com:443?sni=tu.example.com&congestion_control=bbr&alpn=h3#tu", "tuic", func(p map[string]any) bool {
			return p["password"] == "TuPass" && p["congestion-controller"] == "bbr"
		}},
	}
	for _, c := range cases {
		p := oneProxy(t, c.link)
		if p["type"] != c.typ || !c.chk(p) {
			t.Errorf("%s：%v", c.typ, p)
		}
	}
	// 多行一起导入：空行和注释跳过
	b, err := ShareLinksToClash("# 我的节点\n" + cases[4].link + "\n\n" + cases[5].link + "\n")
	if err != nil {
		t.Fatal(err)
	}
	c, err := ParseClash(b)
	if err != nil || len(c.Endpoints()) != 2 {
		t.Fatalf("%v %v", c, err)
	}
}

// 不合法的：都拒绝，错误里不回显链接内容（密码）。
func TestShareLinksInvalid(t *testing.T) {
	bad := map[string]string{
		"不认识的种类":    "socks5://u:SecretX1@h.example.com:1080",
		"没有端口":      "trojan://SecretX2@tr.example.com#x",
		"base64 不对": "vmess://@@@@SecretX3",
		"带插件的 SS":   "ss://" + base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:SecretX4")) + "@h.example.com:8388?plugin=obfs-local#x",
		"缺密码":       "trojan://@tr.example.com:443",
		"不是链接":      "SecretX5",
		"空":         "\n\n# 只有注释\n",
		"端口太大":      "trojan://SecretX6@tr.example.com:70000",
	}
	for name, link := range bad {
		_, err := ShareLinksToClash(link)
		if err == nil {
			t.Errorf("%s：应拒绝", name)
			continue
		}
		for _, s := range []string{"SecretX1", "SecretX2", "SecretX3", "SecretX4", "SecretX5", "SecretX6"} {
			if strings.Contains(err.Error(), s) {
				t.Errorf("%s：错误里回显了链接内容：%v", name, err)
			}
		}
	}
}

// M6-6c 补审：不认识的参数（及不认识的取值）一律拒绝，错误里只有参数名、不带值；常见的“等于没写”的取值照常导入。
func TestShareLinksUnknownParams(t *testing.T) {
	vmBad := base64.StdEncoding.EncodeToString([]byte(`{"v":"2","add":"vm.example.com","port":"443","id":"b831381d-6324-4d53-ad4f-8cda48b30811","tls":"tls","alpn":"SecretAL"}`))
	vmTLS := base64.StdEncoding.EncodeToString([]byte(`{"v":"2","add":"vm.example.com","port":"443","id":"b831381d-6324-4d53-ad4f-8cda48b30811","tls":"xtls"}`))
	bad := map[string]string{
		"vless 不认识的参数":        "vless://b831381d-6324-4d53-ad4f-8cda48b30811@vl.example.com:443?security=tls&spx=SecretSP#x",
		"vless 不认识的安全层":       "vless://b831381d-6324-4d53-ad4f-8cda48b30811@vl.example.com:443?security=xtls#x",
		"vless 加密不是 none":     "vless://b831381d-6324-4d53-ad4f-8cda48b30811@vl.example.com:443?encryption=aes#x",
		"grpc 的 mode":         "trojan://P@tr.example.com:443?type=grpc&serviceName=s&mode=multi#x",
		"trojan 头部伪装":         "trojan://P@tr.example.com:443?headerType=http#x",
		"trojan reality":      "trojan://P@tr.example.com:443?security=reality#x",
		"hy2 证书指纹":            "hy2://P@hy.example.com:443?pinSHA256=SecretPin#x",
		"tuic allow_insecure": "tuic://b831381d-6324-4d53-ad4f-8cda48b30811:P@tu.example.com:443?allow_insecure=1#x",
		"ss 别的参数":             "ss://" + base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:pw")) + "@h.example.com:8388?udp-over-tcp=1#x",
		"vmess 不认识的字段":        "vmess://" + vmBad,
		"vmess 不认识的 tls":      "vmess://" + vmTLS,
	}
	for name, link := range bad {
		_, err := ShareLinksToClash(link)
		if err == nil {
			t.Errorf("%s：应拒绝", name)
			continue
		}
		for _, s := range []string{"SecretSP", "SecretPin", "SecretAL"} {
			if strings.Contains(err.Error(), s) {
				t.Errorf("%s：错误里带了参数的值：%v", name, err)
			}
		}
	}
	ok := []string{
		"vless://b831381d-6324-4d53-ad4f-8cda48b30811@vl.example.com:443?encryption=none&security=none&headerType=none&type=tcp#x",
		"trojan://P@tr.example.com:443?security=tls&sni=tr.example.com&headerType=none#x",
		"vless://b831381d-6324-4d53-ad4f-8cda48b30811@vl.example.com:443?spx=#x", // 空值等于没写
	}
	for _, link := range ok {
		if _, err := ShareLinksToClash(link); err != nil {
			t.Errorf("%s：应能导入：%v", link[:20], err)
		}
	}
}

// 手动节点粘贴一行（2026-12-08）：socks5、http、https 链接和“服务器:端口[:用户名:密码]”。
func TestProxyLines(t *testing.T) {
	text := "socks5://u:p%40ss@1.2.3.4:1080#家宽\n" +
		"http://5.6.7.8:3128\n" +
		"https://a:b@proxy.example.com:443\n" +
		"9.9.9.9:2000:user1:pw:x\n"
	if _, err := ProxyLinesToClash(text); err == nil {
		t.Fatal("密码里带冒号的裸写法有 5 段，应当报错（要写成链接）")
	}
	text = strings.Replace(text, "9.9.9.9:2000:user1:pw:x", "9.9.9.9:2000:user1:pw", 1) + "8.8.8.8:1081\n"
	b, err := ProxyLinesToClash(text)
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(b, &c); err != nil || len(c.Proxies) != 5 {
		t.Fatalf("应有 5 个节点：%v %s", err, b)
	}
	p := c.Proxies
	if p[0]["type"] != "socks5" || p[0]["name"] != "家宽" || p[0]["password"] != "p@ss" || p[0]["port"] != 1080 {
		t.Errorf("socks5：%v", p[0])
	}
	if p[1]["type"] != "http" || p[1]["username"] != nil || p[1]["name"] != "5.6.7.8:3128" {
		t.Errorf("http：%v", p[1])
	}
	if p[2]["type"] != "http" || p[2]["tls"] != true || p[2]["username"] != "a" {
		t.Errorf("https：%v", p[2])
	}
	if p[3]["type"] != "socks5" || p[3]["server"] != "9.9.9.9" || p[3]["username"] != "user1" || p[3]["password"] != "pw" {
		t.Errorf("服务器:端口:用户名:密码：%v", p[3])
	}
	if p[4]["type"] != "socks5" || p[4]["port"] != 1081 || p[4]["username"] != nil {
		t.Errorf("服务器:端口：%v", p[4])
	}
	for _, bad := range []string{"socks5://1.2.3.4:1080/x", "socks5://1.2.3.4:1080?foo=1", "1.2.3.4", "abc", "socks5://1.2.3.4:99999"} {
		if _, err := ProxyLinesToClash(bad); err == nil {
			t.Errorf("%q 应当报错", bad)
		}
	}
}
