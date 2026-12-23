package publish

import (
	"fmt"
	"path/filepath"
	"strings"
)

// SpaceRoot 按不可变空间标识返回独立发布子目录（baseDir/spaces/<spaceID>）。
//
// 本包保持业务无关，不认识站点或域名；调用方传入不可变 ID（如 SiteID），禁止传入可变域名或路径分隔符。
func SpaceRoot(baseDir, spaceID string) (string, error) {
	base := strings.TrimSpace(baseDir)
	id := strings.TrimSpace(spaceID)
	if base == "" {
		return "", fmt.Errorf("发布根目录不能为空")
	}
	if id == "" {
		return "", fmt.Errorf("发布空间标识不能为空")
	}
	if strings.ContainsAny(id, "/\\") || id == "." || id == ".." || strings.Contains(id, "..") {
		return "", fmt.Errorf("发布空间标识非法: %q", spaceID)
	}
	absBase, err := filepath.Abs(base)
	if err != nil {
		return "", fmt.Errorf("解析发布根目录失败: %w", err)
	}
	target := filepath.Join(absBase, "spaces", id)
	rel, err := filepath.Rel(absBase, target)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("发布空间目录越界: %q", spaceID)
	}
	return target, nil
}

// PublicationStoreForSpace 返回限定在不可变空间目录（baseDir/spaces/<spaceID>）下的 PublicationStore。
// 发布写入侧与访客读取侧必须共同使用本入口，保证同一空间标识映射到完全一致的物理目录。
func PublicationStoreForSpace(baseDir, spaceID string) (*LocalPublicationStore, error) {
	dir, err := SpaceRoot(baseDir, spaceID)
	if err != nil {
		return nil, err
	}
	return &LocalPublicationStore{ActiveRoot: dir, SpaceID: strings.TrimSpace(spaceID)}, nil
}
