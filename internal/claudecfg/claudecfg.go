// Package claudecfg 是以前版本写过的 Claude Code 托管设置分片的清理（2026-12-03 起 Claude 出国不改 Claude 的任何配置，
// 不再写托管设置）：以前的版本（设计 10.2 第四层，M6-3b）在托管设置分片目录里写过一个我们自己的文件，并在 abroadd 的
// 状态目录里留了记录。这里只按记录删掉那一个文件：
//
//   - 没有记录时什么都不做（同名文件也不碰：可能是别人的）；
//   - 只删内容和记录逐字节一致的普通文件；被改过、不是普通文件的留下并报告；
//   - 主文件和别人的分片一概不碰；分片目录是我们建的、删完空了才一并删掉。
//
// 本包不联网、不执行外部命令（源码检查）。目录由调用方给出：真实路径只在真实模式入口接上。
package claudecfg

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// FileName 是以前写过的分片文件名。
const FileName = "claude-abroad.json"

// RecordFile 是记录文件名（放在 abroadd 的状态目录里）。
const RecordFile = "claude-code-settings.json"

// record 是以前版本写下的记录（落盘格式不变：旧安装升级上来时按它清理）。
type record struct {
	Version    int    `json:"version"`
	Port       uint16 `json:"port"`
	Content    string `json:"content"`
	CreatedDir bool   `json:"created_dir,omitempty"` // 分片目录是我们建的（删完空了就一并删掉）
}

// Settings 是以前写过的托管设置分片的位置。
type Settings struct {
	Dir       string // 分片目录（真实模式：Claude Code 托管设置目录下的 managed-settings.d；测试用临时目录）
	RecordDir string // 记录文件所在目录（abroadd 的状态目录）
}

func (s *Settings) path() string { return filepath.Join(s.Dir, FileName) }

func (s *Settings) readRecord() (*record, error) {
	b, err := os.ReadFile(filepath.Join(s.RecordDir, RecordFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var r record
	if json.Unmarshal(b, &r) != nil || r.Version != 1 {
		return nil, errors.New("托管设置的记录文件损坏")
	}
	return &r, nil
}

// Remove 按记录删除以前写过的分片（abroadd 启动时和卸载时调用；可重入）：内容和记录一致才删，否则留下并返回 left=true。
// 之后删记录（被改过而留下的也不再重试）。没有记录时什么都不做。
func (s *Settings) Remove() (left bool, err error) {
	rec, err := s.readRecord()
	if err != nil || rec == nil {
		return false, err
	}
	info, err := os.Lstat(s.path())
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return false, err
	case !info.Mode().IsRegular():
		left = true
	default:
		cur, err := os.ReadFile(s.path())
		if err != nil {
			return false, err
		}
		if bytes.Equal(cur, []byte(rec.Content)) {
			if err := os.Remove(s.path()); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return false, err
			}
		} else {
			left = true
		}
	}
	if rec.CreatedDir && !left {
		_ = os.Remove(s.Dir) // 我们建的目录：空了才删得掉（非空时 Remove 失败，留下）
	}
	if err := os.Remove(filepath.Join(s.RecordDir, RecordFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return left, err
	}
	return left, nil
}
