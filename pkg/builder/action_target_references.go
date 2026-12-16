package builder

import (
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// ActionTargetReferences 一次扫描文档，收集所有页面/展示页动作目标 ID。
func ActionTargetReferences(raw json.RawMessage) (pages map[string]struct{}, presentations map[string]struct{}, err error) {
	page, err := ParsePage(raw)
	if err != nil {
		return nil, nil, err
	}
	pages = map[string]struct{}{}
	presentations = map[string]struct{}{}
	var visit func([]*core.Node)
	visit = func(nodes []*core.Node) {
		for _, node := range nodes {
			if node == nil {
				continue
			}
			for _, target := range node.Actions {
				if target.Kind == core.ActionPage && target.PageID != "" {
					pages[target.PageID] = struct{}{}
				}
				if target.Kind == core.ActionPresentation && target.InstanceID != "" {
					presentations[target.InstanceID] = struct{}{}
				}
			}
			visit(node.Children)
		}
	}
	visit(page.Root)
	return pages, presentations, nil
}

// ReferencesActionTarget 判断文档是否引用了指定页面/展示页动作目标。
func ReferencesActionTarget(raw json.RawMessage, kind, id string) (bool, error) {
	pages, presentations, err := ActionTargetReferences(raw)
	if err != nil {
		return false, err
	}
	if kind == string(core.ActionPage) {
		_, ok := pages[id]
		return ok, nil
	}
	if kind == string(core.ActionPresentation) {
		_, ok := presentations[id]
		return ok, nil
	}
	return false, nil
}
