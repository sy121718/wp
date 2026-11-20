package jet

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
)

// Loader 是 Jet 模板查找的最小接口。
type Loader interface {
	Exists(templatePath string) bool
	Open(templatePath string) (io.ReadCloser, error)
}

// FSLoader 按逻辑键在给定的 fs.FS 上查找模板。
//
// inline 用于框架/应用在装配时提供的进程内模板源（例如组件自带模板），
// 与磁盘/embed 源合并；同一个逻辑键只能有一个属主。
type FSLoader struct {
	fsys   fs.FS
	paths  map[string]bool
	inline map[string][]byte
}

// NewFSLoader 基于文件清单构造 loader；files 是相对 fsys 的逻辑键。
func NewFSLoader(fsys fs.FS, files []string) *FSLoader {
	paths := make(map[string]bool, len(files))
	for _, f := range files {
		paths[f] = true
	}
	return &FSLoader{fsys: fsys, paths: paths, inline: map[string][]byte{}}
}

// AddInline 在装配期登记模板；拒绝覆盖文件源或另一个已登记的逻辑键。
func (l *FSLoader) AddInline(name string, src []byte) error {
	name = l.normalize(name)
	if l.Exists(name) {
		return fmt.Errorf("模板逻辑键 %q 冲突（每个逻辑键只能有一个属主）", name)
	}
	l.inline[name] = src
	return nil
}

func (l *FSLoader) normalize(templatePath string) string {
	return strings.TrimPrefix(path.Clean(path.Join("/", templatePath)), "/")
}

func (l *FSLoader) Exists(templatePath string) bool {
	name := l.normalize(templatePath)
	if _, ok := l.inline[name]; ok {
		return true
	}
	return l.paths[name]
}

func (l *FSLoader) Open(templatePath string) (io.ReadCloser, error) {
	name := l.normalize(templatePath)
	if src, ok := l.inline[name]; ok {
		return io.NopCloser(bytes.NewReader(src)), nil
	}
	return l.fsys.Open(name)
}
