package nav

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

// Panel 与节点 Children 一一对齐。Key 仅在本导航内唯一，不依赖复制或导入时会重写的节点 ID。
type Panel struct {
	Key string `json:"key" l10n:"-"`
}

var panelKeyPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)

func customPanelWidth(value string) bool {
	n, ok := strings.CutSuffix(value, "px")
	if !ok || len(n) > 4 {
		return false
	}
	width, err := strconv.Atoi(n)
	return err == nil && strconv.Itoa(width) == n && width > 0 && width <= 4096
}

func panelIndexes(node *core.Node, p *Props) (map[string]int, error) {
	if len(p.Panels) != len(node.Children) || len(p.Panels) > 50 {
		return nil, fmt.Errorf("节点 %s: 内嵌面板须与子节点一一对应且不超过 50 个", node.ID)
	}
	if len(p.Panels) > 0 && (strings.TrimSpace(p.Menu) != "" || strings.TrimSpace(p.Navigation) != "") {
		return nil, fmt.Errorf("节点 %s: 内嵌面板只能关联自定义菜单", node.ID)
	}
	indexes := make(map[string]int, len(p.Panels))
	for i, panel := range p.Panels {
		if !panelKeyPattern.MatchString(panel.Key) || node.Children[i] == nil {
			return nil, fmt.Errorf("节点 %s: 第 %d 个内嵌面板缺少有效标识或内容", node.ID, i+1)
		}
		if _, ok := indexes[panel.Key]; ok {
			return nil, fmt.Errorf("节点 %s: 内嵌面板标识 %q 重复", node.ID, panel.Key)
		}
		indexes[panel.Key] = i
	}
	used := make(map[string]bool, len(indexes))
	for _, item := range p.Items {
		key := item.PanelKey
		if key == "" {
			continue
		}
		if _, ok := indexes[key]; !ok || used[key] {
			return nil, fmt.Errorf("节点 %s: 菜单项 %q 的内嵌面板 %q 不存在或重复关联", node.ID, item.Label, key)
		}
		if len(item.Children) > 0 || item.PanelBlockID != "" {
			return nil, fmt.Errorf("节点 %s: 菜单项 %q 的内嵌面板与子菜单或全局块互斥", node.ID, item.Label)
		}
		switch item.PanelWidth {
		case "", "auto", "full":
		default:
			if !customPanelWidth(item.PanelWidth) {
				return nil, fmt.Errorf("节点 %s: 内嵌面板 %q 宽度必须为 auto、full 或 1 至 4096 的整数像素值", node.ID, key)
			}
		}
		used[key] = true
	}
	for _, panel := range p.Panels {
		if !used[panel.Key] {
			return nil, fmt.Errorf("节点 %s: 内嵌面板 %q 未关联菜单项", node.ID, panel.Key)
		}
	}
	return indexes, nil
}
