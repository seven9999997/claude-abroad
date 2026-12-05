package claudecfg

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func newSettings(t *testing.T) *Settings {
	t.Helper()
	base := t.TempDir()
	rec := filepath.Join(base, "st")
	_ = os.Mkdir(rec, 0o700)
	cc := filepath.Join(base, "ClaudeCode")
	_ = os.Mkdir(cc, 0o755)
	return &Settings{Dir: filepath.Join(cc, "managed-settings.d"), RecordDir: rec}
}

const oldContent = "{\n  \"env\": {\n    \"HTTPS_PROXY\": \"http://127.0.0.1:1\"\n  }\n}\n"

// writeOld 模拟以前的版本：写记录和分片（createdDir：分片目录是它建的）。
func writeOld(t *testing.T, s *Settings, createdDir bool) {
	t.Helper()
	b, _ := json.Marshal(record{Version: 1, Port: 1, Content: oldContent, CreatedDir: createdDir})
	if err := os.WriteFile(filepath.Join(s.RecordDir, RecordFile), b, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.path(), []byte(oldContent), 0o644); err != nil {
		t.Fatal(err)
	}
}

// 按记录删：只删自己的；主文件和别人的分片逐字节不变；删完记录也删掉；可重入。
func TestRemoveOwnOnly(t *testing.T) {
	s := newSettings(t)
	writeOld(t, s, false)
	mainPath := filepath.Join(filepath.Dir(s.Dir), "managed-settings.json")
	mainBody := []byte(`{"permissions":{"deny":["Bash(rm:*)"]}}`)
	otherBody := []byte(`{"env":{"HTTPS_PROXY":"http://corp:8080"}}`)
	_ = os.WriteFile(mainPath, mainBody, 0o644)
	_ = os.WriteFile(filepath.Join(s.Dir, "corp.json"), otherBody, 0o644)
	if left, err := s.Remove(); err != nil || left {
		t.Fatalf("%v %v", left, err)
	}
	if _, err := os.Lstat(s.path()); !os.IsNotExist(err) {
		t.Fatal("我们的分片应删掉")
	}
	if _, err := os.Lstat(filepath.Join(s.RecordDir, RecordFile)); !os.IsNotExist(err) {
		t.Fatal("记录应删掉")
	}
	if b, _ := os.ReadFile(mainPath); string(b) != string(mainBody) {
		t.Fatal("主文件不应被改")
	}
	if b, _ := os.ReadFile(filepath.Join(s.Dir, "corp.json")); string(b) != string(otherBody) {
		t.Fatal("别人的分片不应被改")
	}
	if left, err := s.Remove(); err != nil || left {
		t.Fatalf("再删一次应是空操作：%v %v", left, err)
	}
}

// 没有记录：同名文件也不碰（可能是别人的）。
func TestRemoveWithoutRecord(t *testing.T) {
	s := newSettings(t)
	_ = os.MkdirAll(s.Dir, 0o755)
	_ = os.WriteFile(s.path(), []byte(oldContent), 0o644)
	if left, err := s.Remove(); err != nil || left {
		t.Fatalf("%v %v", left, err)
	}
	if _, err := os.Stat(s.path()); err != nil {
		t.Fatal("没有记录时不应删同名文件")
	}
}

// 被改过、不是普通文件：留下并报告；记录损坏：报错，什么都不删。
func TestRemoveLeavesModified(t *testing.T) {
	s := newSettings(t)
	writeOld(t, s, true)
	_ = os.WriteFile(s.path(), []byte(`{"env":{}}`), 0o644)
	if left, err := s.Remove(); err != nil || !left {
		t.Fatalf("被改过应留下：%v %v", left, err)
	}
	if b, _ := os.ReadFile(s.path()); string(b) != `{"env":{}}` {
		t.Fatal("被改过的文件不应动")
	}

	s2 := newSettings(t)
	writeOld(t, s2, false)
	_ = os.Remove(s2.path())
	target := filepath.Join(t.TempDir(), "x.json")
	_ = os.WriteFile(target, []byte(oldContent), 0o644)
	_ = os.Symlink(target, s2.path())
	if left, err := s2.Remove(); err != nil || !left {
		t.Fatalf("符号链接应留下：%v %v", left, err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatal("链接指向的文件不应被删")
	}

	s3 := newSettings(t)
	writeOld(t, s3, false)
	_ = os.WriteFile(filepath.Join(s3.RecordDir, RecordFile), []byte("{"), 0o600)
	if _, err := s3.Remove(); err == nil {
		t.Fatal("记录损坏应报错")
	}
	if _, err := os.Stat(s3.path()); err != nil {
		t.Fatal("记录损坏时不应删")
	}
}

// 不留空目录：分片目录是我们建的、删完空了就一并删掉；原来就有的目录、还有别人文件的目录留下。
func TestRemoveCleansCreatedDir(t *testing.T) {
	s := newSettings(t)
	writeOld(t, s, true)
	if _, err := s.Remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.Dir); !os.IsNotExist(err) {
		t.Fatal("我们建的空目录应删掉")
	}
	s2 := newSettings(t)
	writeOld(t, s2, false) // 原来就有
	_, _ = s2.Remove()
	if _, err := os.Stat(s2.Dir); err != nil {
		t.Fatal("原来就有的目录不应删")
	}
	s3 := newSettings(t)
	writeOld(t, s3, true)
	_ = os.WriteFile(filepath.Join(s3.Dir, "other.txt"), []byte("x"), 0o644)
	_, _ = s3.Remove()
	if _, err := os.Stat(filepath.Join(s3.Dir, "other.txt")); err != nil {
		t.Fatal("目录里还有别人的文件时应留下")
	}
}
