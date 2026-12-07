package srccheck

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// v0.79a：自带 go.mod 的子目录（独立模块，例如 caibao/）不属于本模块，源码检查跳过它；仓库根目录本身不算。
func TestNestedModuleSkipped(t *testing.T) {
	root := t.TempDir()
	write := func(rel, s string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module x\n")
	write("a/a.go", "package a\n")
	write("sub/go.mod", "module sub\n")
	write("sub/b.go", "package sub\n")
	write("sub/c_windows.go", "package sub\n")
	if NestedModule(root, root) || !NestedModule(root, filepath.Join(root, "sub")) || NestedModule(root, filepath.Join(root, "a")) {
		t.Fatal("NestedModule 判断错了")
	}
	if got := GoFiles(t, root); !slices.Equal(got, []string{filepath.Join("a", "a.go")}) {
		t.Fatalf("GoFiles 应跳过独立模块：%v", got)
	}
	if got := WindowsOnlyFiles(t, root); len(got) != 0 {
		t.Fatalf("WindowsOnlyFiles 应跳过独立模块：%v", got)
	}
}
