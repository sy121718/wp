package publish

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// 叶页沿用原链接。兼有子页的路径使用目录内的专用链接；# 不能出现在发布路由或访客相对路径中。
const directoryEntry = "#entry"

func localArtifactKey(key string) bool {
	return strings.HasPrefix(key, "artifacts/") && filepath.IsLocal(key) && filepath.Clean(key) == key
}

func activeKey(root, rel, target string) (string, error) {
	key, ok := strings.CutPrefix(target, activeTargetPrefixForRoot(root, rel))
	if !ok || !localArtifactKey(key) {
		return "", fmt.Errorf("路径 %s 不是本地发布激活目标", rel)
	}
	return key, nil
}

// entryLink 逐段检查祖先。读取时遇到已激活的叶页即停止，绝不进入其不可变产物目录。
// 只有持有访问根写锁的激活操作可以将这种叶页转换成目录。返回物理相对路径与原始链接目标。
func entryLink(root, rel string, activate bool) (physical, target string, err error) {
	if root == "" || !filepath.IsLocal(rel) || filepath.Clean(rel) != rel || rel == "." || strings.ContainsAny(rel, "#\\\x00") {
		return "", "", fmt.Errorf("非法发布入口 %q", rel)
	}
	if st, err := os.Lstat(root); os.IsNotExist(err) {
		return rel, "", nil
	} else if err != nil {
		return "", "", err
	} else if !st.IsDir() {
		return "", "", fmt.Errorf("发布访问根不是目录：%s", root)
	}
	for i := 0; i < len(rel); i++ {
		if rel[i] != '/' {
			continue
		}
		parent := rel[:i]
		path := filepath.Join(root, parent)
		fi, err := os.Lstat(path)
		if os.IsNotExist(err) {
			return rel, "", nil
		}
		if err != nil {
			return "", "", err
		}
		if fi.IsDir() {
			continue
		}
		if fi.Mode()&os.ModeSymlink == 0 {
			return "", "", fmt.Errorf("父路径 %s 已被非目录占位", parent)
		}
		target, err := os.Readlink(path)
		if err != nil {
			return "", "", err
		}
		if _, err := activeKey(root, parent, target); err != nil {
			return "", "", err
		}
		if !activate {
			return "", "", nil
		}
		if err := promoteEntry(path, target); err != nil {
			return "", "", fmt.Errorf("保留已激活的父路径 %s 失败: %w", parent, err)
		}
	}
	// 先直接读取叶链接，避免先查类型再读取期间，叶链接已经原子转换成目录。
	link := filepath.Join(root, rel)
	target, err = os.Readlink(link)
	if os.IsNotExist(err) {
		return rel, "", nil
	}
	if err == nil {
		return rel, target, nil
	}
	if fi, statErr := os.Lstat(link); statErr != nil || !fi.IsDir() {
		return "", "", fmt.Errorf("读取激活入口 %s 失败: %w", rel, err)
	}
	physical = rel + "/" + directoryEntry
	target, err = os.Readlink(filepath.Join(link, directoryEntry))
	if os.IsNotExist(err) {
		return physical, "", nil
	}
	return physical, target, err
}

// promoteEntry 先在同级目录准备原入口，再原子互换。原链接和目录内链接都指向同一产物。
func promoteEntry(link, target string) (result error) {
	dir := filepath.Join(filepath.Dir(link), target)
	if fi, err := os.Lstat(dir); err != nil {
		return err
	} else if !fi.IsDir() {
		return fmt.Errorf("父路径的激活目标不是产物目录")
	}
	stage, err := os.MkdirTemp(filepath.Dir(link), "#promote-*")
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, os.RemoveAll(stage)) }()
	if err := os.Chmod(stage, 0o755); err != nil {
		return err
	}
	if err := os.Symlink("../"+target, filepath.Join(stage, directoryEntry)); err != nil {
		return err
	}
	return exchangeActive(stage, link, true)
}

// ActiveEntryDir 固定本次读取的产物目录。站点文件生成器也可读取普通静态目录，
// 访客必须检查 linked 并验证目标位于当前产物根下。
func ActiveEntryDir(root, rel string) (dir string, linked bool, err error) {
	physical, target, err := entryLink(root, rel, false)
	if err != nil {
		return "", false, err
	}
	if physical == "" {
		return "", false, os.ErrNotExist
	}
	if target == "" {
		return filepath.Join(root, rel), false, nil
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(filepath.Join(root, physical)), target)
	}
	return target, true, nil
}

// localEntry 同时核验入口类型和本地产物地址。无激活时 key 为空。
func (s *LocalPublicationStore) localEntry(rel string, activate bool) (physical, key string, err error) {
	physical, target, err := entryLink(s.ActiveRoot, rel, activate)
	if err != nil || target == "" {
		return physical, "", err
	}
	key, err = activeKey(s.ActiveRoot, physical, target)
	return physical, key, err
}
