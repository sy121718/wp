package core

import "fmt"

type ActionResolver func(node *Node, key string) (ResolvedAction, error)

func (ctx *RenderContext) SetActionResolver(resolve ActionResolver) { ctx.actionResolver = resolve }
func (ctx *RenderContext) ResolveAction(node *Node, key string) (ResolvedAction, error) {
	if ctx == nil || ctx.actionResolver == nil {
		return ResolvedAction{}, fmt.Errorf("%w: 动作%s尚未配置或解析", ErrIncompleteNode, key)
	}
	resolved, err := ctx.actionResolver(node, key)
	if err == nil && node != nil {
		target := node.Actions[key]
		if target.Kind == resolved.Kind {
			switch target.Kind {
			case ActionLocal:
				resolved.InstanceID = ctx.DOMID(resolved.InstanceID)
			case ActionInstance:
				// 同一模板的兄弟动作指向本份，模板外的单例保留原目标。
				for scope := ctx.copy; scope != nil; scope = scope.parent {
					if containsActionNode(scope.roots, resolved.InstanceID) {
						resolved.InstanceID += scope.path
						break
					}
				}
			case ActionPage:
				ctx.UseActionTarget(target.Kind, target.PageID)
			case ActionPresentation:
				ctx.UseActionTarget(target.Kind, target.InstanceID)
			}
		}
	}
	return resolved, err
}

func containsActionNode(nodes []*Node, id string) bool {
	for _, n := range nodes {
		if n != nil && (n.ID == id || containsActionNode(n.Children, id)) {
			return true
		}
	}
	return false
}

type ActionTargetUsageRecorder interface {
	UseActionTarget(kind ActionKind, id string)
}

func (ctx *RenderContext) UseActionTarget(kind ActionKind, id string) {
	if ctx == nil || id == "" || (kind != ActionPage && kind != ActionPresentation) {
		return
	}
	if usage, ok := ctx.usage.(ActionTargetUsageRecorder); ok {
		usage.UseActionTarget(kind, id)
	}
}
