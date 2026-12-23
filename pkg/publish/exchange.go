package publish

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// PathChange 描述已核实的原入口和目标；零值表示不存在。交换前在根锁内再次比对。
type PathChange struct {
	Path          string
	Before, After Locator
}

// WithRootWrite 将单入口和站点文件的写入与目录交换串行化。回调只做文件操作，不再取业务锁。
func WithRootWrite(root string, fn func() error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return withRootLock(ctx, root, fn)
}

// Switch 将同批变更放入旁路入口树，唯一可见的写入是最后一次同级目录交换。
func (s *LocalPublicationStore) Switch(ctx context.Context, changes []PathChange) error {
	if len(changes) == 0 {
		return nil
	}
	if runtime.GOOS != "linux" {
		return errors.New("当前平台不支持原子目录交换")
	}
	root := filepath.Clean(s.ActiveRoot)
	if root == "." || root == ".." || root == filepath.Dir(root) {
		return errors.New("无效的发布访问根")
	}
	paths := make([]string, len(changes))
	for i, c := range changes {
		paths[i] = c.Path
		if c.After != (Locator{}) && (c.After.Provider != "local" || !strings.HasPrefix(c.After.Key, "artifacts/") || !filepath.IsLocal(c.After.Key) || filepath.Clean(c.After.Key) != c.After.Key) {
			return fmt.Errorf("%s 不是有效的本地产物", c.Path)
		}
	}
	if err := s.ValidateSwitchPaths(paths); err != nil {
		return err
	}
	if err := withRootLock(ctx, root, func() error {
		return s.switchLocked(ctx, root, changes, exchangeActive)
	}); err != nil {
		return err
	}
	s.notifyChanged(paths...)
	return nil
}

// ValidateSwitchPaths 在业务提交前识别物理入口别名、父子冲突和已有的非目录祖先。
func (s *LocalPublicationStore) ValidateSwitchPaths(paths []string) error {
	physical := make(map[string]bool, len(paths))
	for _, path := range paths {
		p, err := NormalizeURL(path)
		if err != nil {
			return err
		}
		rel := relActivePath(p)
		if physical[rel] || !filepath.IsLocal(rel) || filepath.Clean(rel) != rel {
			return fmt.Errorf("入口冲突：%s", p)
		}
		physical[rel] = true
		if err := s.ensureAncestorsAreDirs(rel); err != nil {
			return err
		}
	}
	for rel := range physical {
		for parent := filepath.Dir(rel); parent != "."; parent = filepath.Dir(parent) {
			if physical[parent] {
				return fmt.Errorf("入口与父路径冲突：%s", rel)
			}
		}
	}
	return nil
}

func (s *LocalPublicationStore) switchLocked(ctx context.Context, root string, changes []PathChange, exchange func(string, string, bool) error) (result error) {
	parent := filepath.Dir(root)
	info, err := os.Lstat(root)
	exists := err == nil
	if exists && !info.IsDir() {
		return fmt.Errorf("访问根不是目录：%s", root)
	}
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	// 名单放在访问根之外。交换前中断时指向候选树，交换后中断时只指向退役树。
	journal := filepath.Join(parent, "."+filepath.Base(root)+".exchange")
	if err := retireStage(journal); err != nil {
		return err
	}
	var writes []PathChange
	for _, c := range changes {
		st, err := s.Inspect(c.Path)
		if err != nil {
			return err
		}
		var current Locator
		if st.Locator != nil {
			current = *st.Locator
		}
		if current == c.After {
			continue
		}
		if current != c.Before {
			return fmt.Errorf("入口已被其他写入推进：%s", c.Path)
		}
		writes = append(writes, c)
	}
	if len(writes) == 0 {
		return syncDirectory(parent)
	}
	id := uuid.NewString()
	stage := journal + "-" + id
	if err := os.Symlink(id, journal); err != nil {
		return err
	}
	if err := os.Mkdir(stage, 0o755); err != nil {
		return errors.Join(err, os.Remove(journal))
	}
	defer func() { result = errors.Join(result, retireStage(journal)) }()
	if err := syncDirectory(parent); err != nil {
		return err
	}
	if exists {
		if err := os.Chmod(stage, info.Mode().Perm()); err != nil {
			return err
		}
		if err := cloneEntries(ctx, root, stage); err != nil {
			return err
		}
	}
	next := &LocalPublicationStore{ActiveRoot: stage}
	for _, c := range writes {
		if err := ctx.Err(); err != nil {
			return err
		}
		if c.After == (Locator{}) {
			if err := next.deactivate(c.Path); err != nil {
				return err
			}
		} else {
			if err := next.activate(c.Path, c.After); err != nil {
				return err
			}
			st, err := next.Inspect(c.Path)
			if err != nil {
				return err
			}
			if st.Locator == nil || *st.Locator != c.After {
				return fmt.Errorf("候选入口不匹配：%s", c.Path)
			}
		}
	}
	// 先持久化子目录，再持久化上级目录，最后才能交换访问根。
	var dirs []string
	if err := filepath.WalkDir(stage, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			dirs = append(dirs, path)
		}
		return ctx.Err()
	}); err != nil {
		return err
	}
	for _, dir := range slices.Backward(dirs) {
		if err := syncDirectory(dir); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := exchange(stage, root, exists); err != nil {
		return fmt.Errorf("原子交换访问根失败：%w", err)
	}
	return syncDirectory(parent)
}

func syncDirectory(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

// 只回收上次写入明确登记的同级临时树，不按通配符清理目录。
func retireStage(journal string) error {
	data, err := os.Readlink(journal)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	id, err := uuid.Parse(data)
	if err != nil || id.String() != data {
		return fmt.Errorf("无法识别目录交换记录：%s", journal)
	}
	if err := os.RemoveAll(journal + "-" + id.String()); err != nil {
		return err
	}
	return os.Remove(journal)
}

func cloneEntries(ctx context.Context, root, stage string) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		dest := filepath.Join(stage, rel)
		switch {
		case d.IsDir():
			info, err := d.Info()
			if err != nil {
				return err
			}
			return os.Mkdir(dest, info.Mode().Perm())
		case d.Type()&os.ModeSymlink != 0, d.Type().IsRegular():
			// Linux link 不跟随末级符号链接。替换入口只改变候选目录项，不写原 inode。
			return os.Link(path, dest)
		default:
			return fmt.Errorf("访问根内存在未知文件类型：%s", rel)
		}
	})
}
