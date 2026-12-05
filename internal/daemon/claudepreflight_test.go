package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cleanRunner 是没有任何冲突的只读查询样本（不开代理、路由干净、没有代理软件）。
type cleanRunner struct{ t *testing.T }

func (r cleanRunner) Run(_ context.Context, p string, args []string, _ []byte) ([]byte, []byte, error) {
	files := map[string]string{
		"netstat -rn -f inet": "netstat-clean.constructed.txt", "scutil --proxy": "proxy-off.txt",
		"scutil --nwi": "nwi-v4.txt", "ps -axo comm": "ps-clean.constructed.txt", "route -n get default": "route-default-en0.txt",
		"route -n get 1.1.1.1": "route-en0.constructed.txt", "route -n get 129.0.0.1": "route-en0.constructed.txt",
		"route -n get 198.18.0.2": "route-en0.constructed.txt",
	}
	key := filepath.Base(p) + " " + strings.Join(args, " ")
	b, err := os.ReadFile(filepath.Join("..", "preflight", "testdata", files[key]))
	if err != nil {
		r.t.Fatalf("%s：%v", key, err)
	}
	return b, nil, nil
}
