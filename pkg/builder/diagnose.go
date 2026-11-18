package builder

import (
	"errors"
	"fmt"

	"go_wp/pkg/builder/core"
)

// 诊断严重级别。incomplete 表示可保存但未完成发布条件，invalid 表示配置非法。
const (
	SeverityInvalid    = "invalid"
	SeverityIncomplete = "incomplete"
)

// NodeIssue 是单个可定位问题的诊断事实：节点身份、文档路径与严重级别。
//
// 页面级问题的 NodeID、NodeType 为空，Path 使用 settings 等明确路径。
type NodeIssue struct {
	NodeID   string
	NodeType string
	Path     string
	Severity string
	Message  string
}

// DiagnosePage 返回整页的节点诊断清单，按文档深度优先顺序排列。
//
// 诊断在补齐默认 props 的工作副本上进行，原对象不被修改。整页共用同一份
// ID / 自定义 ID 状态，因此不同 root、不同子树的冲突都能被发现；每个节点只
// 调用一次仅当前节点的校验入口，不依赖错误文案去重。深度按 root=1 计算，
// 超过 MaxNodeDepth 的节点记一条后剪掉该分支。
func DiagnosePage(p *Page) []NodeIssue {
	if p == nil {
		return nil
	}
	work, err := ClonePageWithDefaults(p)
	effective := func(node *core.Node) *core.Node { return node }
	if err != nil {
		// 整页副本构建失败（某节点 props 不是合法 JSON）时退回原文档，并逐节点
		// 取补齐默认值后的视图：单个坏节点不连累其它节点的缺省值判定，且同样
		// 不写回调用方对象。
		work = p
		effective = func(node *core.Node) *core.Node {
			withDefaults, derr := core.NodeWithDefaults(node)
			if derr != nil {
				return node
			}
			return withDefaults
		}
	}
	issues := make([]NodeIssue, 0, 8)
	if err := validateSettings(&work.Settings); err != nil {
		issues = append(issues, NodeIssue{
			Path:     settingsIssuePath(&work.Settings),
			Severity: SeverityInvalid,
			Message:  err.Error(),
		})
	}
	ids := map[string]bool{}
	walkDiagnoseNodes(work.Root, "root", 1, ids, effective, &issues)
	return issues
}

func settingsIssuePath(s *PageSettings) string {
	switch s.Layout.Mode {
	case LayoutBoxed, LayoutFull:
		return "settings"
	default:
		return "settings.layout.mode"
	}
}

func walkDiagnoseNodes(nodes []*core.Node, parentPath string, depth int, ids map[string]bool,
	effective func(*core.Node) *core.Node, issues *[]NodeIssue) {
	for i, node := range nodes {
		path := fmt.Sprintf("%s[%d]", parentPath, i)
		if node == nil {
			*issues = append(*issues, NodeIssue{
				Path:     path,
				Severity: SeverityInvalid,
				Message:  "节点为空",
			})
			continue
		}
		if depth > MaxNodeDepth {
			*issues = append(*issues, NodeIssue{
				NodeID:   node.ID,
				NodeType: node.Type,
				Path:     path,
				Severity: SeverityInvalid,
				Message:  fmt.Sprintf("组件树深度 %d 超过上限 %d（嵌套失控，请简化结构）", depth, MaxNodeDepth),
			})
			continue
		}
		if err := core.ValidateNodeSelf(effective(node), ids); err != nil {
			severity := SeverityInvalid
			if errors.Is(err, core.ErrIncompleteNode) {
				severity = SeverityIncomplete
			}
			*issues = append(*issues, NodeIssue{
				NodeID:   node.ID,
				NodeType: node.Type,
				Path:     path,
				Severity: severity,
				Message:  err.Error(),
			})
		}
		walkDiagnoseNodes(node.Children, path+".children", depth+1, ids, effective, issues)
	}
}
