package main

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func hashOf(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

// 主 token 照旧；另外放行的 token 各自都能用；别的拒绝；哈希格式不对时报错。
func TestTokenHashes(t *testing.T) {
	var err error
	tokenHashes, err = parseTokenHashes(config{TokenSHA256: hashOf("main"), TokenSHA256List: []string{hashOf("mac"), hashOf("win")}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{"main", "mac", "win"} {
		if !tokenOK(tok) {
			t.Errorf("%s 应放行", tok)
		}
	}
	for _, tok := range []string{"", "other", hashOf("main")} {
		if tokenOK(tok) {
			t.Errorf("%q 不应放行", tok)
		}
	}
	// 只有主 token（旧配置）照旧
	if tokenHashes, err = parseTokenHashes(config{TokenSHA256: hashOf("main")}); err != nil || !tokenOK("main") || tokenOK("mac") {
		t.Fatalf("旧配置：%v", err)
	}
	for _, c := range []config{{TokenSHA256: ""}, {TokenSHA256: "zz"}, {TokenSHA256: hashOf("main"), TokenSHA256List: []string{"short"}}} {
		if _, err := parseTokenHashes(c); err == nil {
			t.Errorf("%+v 应报错", c)
		}
	}
}
