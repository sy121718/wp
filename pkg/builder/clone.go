package builder

import (
	json "go_wp/pkg/jsonx"
	"maps"

	"go_wp/pkg/builder/core"

	"github.com/google/uuid"
)

func ClonePageWithNewIDs(page *Page) *Page {
	if page == nil {
		return nil
	}
	cloned := *page
	cloned.Editor = cloneEditorMetadata(page.Editor)
	cloned.Root = core.CloneNodes(page.Root, func(string) string { return uuid.NewString() })
	// 副本的 Repeater 元素换新 ID，避免与来源共用译文槽位（AGENTS.md 不变量 5 之外的内容定位约束）。
	ResetRepeaterIDs(&cloned)
	return &cloned
}

// ClonePageWithDefaults 返回补齐节点默认 props 的整页工作副本。
//
// 校验、诊断与编译都只操作副本：settings 的可变成员、root、children、props、
// actions 均不与原对象共享。nil 页面返回 nil，由校验入口按既有空文档错误处理。
func ClonePageWithDefaults(page *Page) (*Page, error) {
	if page == nil {
		return nil, nil
	}
	settingsRaw, err := json.Marshal(page.Settings)
	if err != nil {
		return nil, err
	}
	var settings PageSettings
	if err = json.Unmarshal(settingsRaw, &settings); err != nil {
		return nil, err
	}
	root, err := core.CloneNodesWithDefaults(page.Root)
	if err != nil {
		return nil, err
	}
	return &Page{Settings: settings, Root: root, Editor: cloneEditorMetadata(page.Editor)}, nil
}

func cloneEditorMetadata(source *EditorMetadata) *EditorMetadata {
	if source == nil {
		return nil
	}
	result := &EditorMetadata{DesignOrigins: maps.Clone(source.DesignOrigins), SourceThemeID: source.SourceThemeID, ThemeTemplateIDs: append([]string(nil), source.ThemeTemplateIDs...), Guides: make(map[string][]EditorGuide, len(source.Guides))}
	for device, guides := range source.Guides {
		result.Guides[device] = append([]EditorGuide(nil), guides...)
	}
	return result
}
