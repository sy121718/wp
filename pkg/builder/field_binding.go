package builder

import (
	"fmt"
	"slices"
	"strings"

	"go_wp/pkg/builder/core"
)

// BoundEntityRef 描述节点级绑定中显式指定的具体实体（用于发布依赖追踪）。
type BoundEntityRef struct {
	EntityType string
	EntityID   string
}

func CollectFieldRefs(p *Page) (refs []core.FieldRef, err error) {
	if p == nil {
		return nil, nil
	}
	for _, n := range p.Root {
		sub, cerr := collectFieldRefsOfNode(n, "")
		if cerr != nil {
			return nil, cerr
		}
		refs = append(refs, sub...)
	}
	return refs, nil
}

func collectFieldRefsOfNode(n *core.Node, collectionSource string) (refs []core.FieldRef, err error) {
	if n == nil {
		return nil, nil
	}
	comp, lerr := core.Lookup(n.Type)
	if lerr != nil {

		return nil, nil
	}
	if provider, ok := comp.(core.CollectionProvider); ok {
		if src := core.CollectionSourceOf(n, provider); src != "" {
			collectionSource = src
		}
	}
	if source, ok := comp.(core.CardSource); ok {
		collectionSource = source.CardSource()
	}
	if provider, ok := comp.(core.FieldBindingProvider); ok {
		sub, perr := provider.FieldBindings(n)
		if perr != nil {
			return nil, fmt.Errorf("节点 %s: %w", n.ID, perr)
		}

		if collectionSource != "" {
			for i := range sub {
				if sub[i].CollectionSource == "" {
					sub[i].CollectionSource = collectionSource
				}
			}
		}
		refs = append(refs, sub...)
	}
	if len(n.Bindings) > 0 {
		keys := make([]string, 0, len(n.Bindings))
		for k := range n.Bindings {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			b := n.Bindings[k]
			field := strings.TrimSpace(b.Field)
			if field == "" {
				continue
			}
			entType := strings.TrimSpace(b.EntityType)
			fieldName := field
			if prefix, rest, ok := strings.Cut(field, "."); ok {
				if entType == "" {
					entType = prefix
				}
				fieldName = rest
			}
			if entType == "item" && b.EntityID == "" && collectionSource != "" {
				entType = core.CollectionEntityType(collectionSource)
				// 文章详情链接是由当前条目的 slug 与作者前缀解析出的卡片字段。
				if entType == "article" && fieldName == "url" {
					fieldName = "slug"
				}
			}
			refs = append(refs, core.FieldRef{
				EntityType:       entType,
				EntityID:         strings.TrimSpace(b.EntityID),
				Field:            fieldName,
				CollectionSource: collectionSource,
			})
		}
	}
	for _, c := range n.Children {
		sub, cerr := collectFieldRefsOfNode(c, collectionSource)
		if cerr != nil {
			return nil, cerr
		}
		refs = append(refs, sub...)
	}
	return refs, nil
}

func ValidateFieldRefs(p *Page, entityType string, reg core.EntitySourceRegistry) (err error) {
	refs, err := CollectFieldRefs(p)
	if err != nil {
		return err
	}
	if len(refs) == 0 {
		return nil
	}
	if reg == nil {
		return fmt.Errorf("实体类型注册表未装配，无法校验字段绑定")
	}
	entityType = strings.TrimSpace(entityType)
	for _, ref := range refs {
		if ref.EntityType == "" || ref.Field == "" {
			return fmt.Errorf("字段绑定不完整：%q.%q", ref.EntityType, ref.Field)
		}
		if !reg.IsValidType(ref.EntityType) {
			return fmt.Errorf("未知的实体类型 %q（字段绑定 %s.%s）", ref.EntityType, ref.EntityType, ref.Field)
		}

		target, fromCollection := entityType, false
		if src := core.CollectionEntityType(ref.CollectionSource); src != "" {
			target, fromCollection = src, true
		}
		if ref.EntityID == "" && target == "" {
			return fmt.Errorf("字段绑定 %s.%s 缺少当前实体上下文，请显式指定实体或在集合组件内使用",
				ref.EntityType, ref.Field)
		}
		if ref.EntityID == "" && target != "" && ref.EntityType != target {
			if fromCollection {
				return fmt.Errorf("字段绑定 %s.%s 不属于集合源 %s 的数据源（跨数据源绑定被拒绝）",
					ref.EntityType, ref.Field, target)
			}
			return fmt.Errorf("字段绑定 %s.%s 不属于 %s 数据源（跨数据源绑定被拒绝）",
				ref.EntityType, ref.Field, target)
		}
		if !fieldAllowed(reg.FieldWhitelist(ref.EntityType), ref.Field) {
			return fmt.Errorf("字段 %s.%s 不在数据源字段白名单内", ref.EntityType, ref.Field)
		}
	}
	return nil
}

// CollectBoundEntities 收集页面树中显式指定 EntityID 的节点绑定，供发布依赖追踪。
func CollectBoundEntities(roots []*core.Node) []BoundEntityRef {
	seen := map[[2]string]bool{}
	var out []BoundEntityRef
	var walk func([]*core.Node)
	walk = func(nodes []*core.Node) {
		for _, n := range nodes {
			if n == nil {
				continue
			}
			for _, b := range n.Bindings {
				id := strings.TrimSpace(b.EntityID)
				if id == "" {
					continue
				}
				entType := strings.TrimSpace(b.EntityType)
				if entType == "" {
					if prefix, _, ok := strings.Cut(strings.TrimSpace(b.Field), "."); ok {
						entType = prefix
					}
				}
				if entType == "" {
					continue
				}
				key := [2]string{entType, id}
				if !seen[key] {
					seen[key] = true
					out = append(out, BoundEntityRef{EntityType: entType, EntityID: id})
				}
			}
			walk(n.Children)
		}
	}
	walk(roots)
	slices.SortFunc(out, func(a, b BoundEntityRef) int {
		if a.EntityType != b.EntityType {
			return strings.Compare(a.EntityType, b.EntityType)
		}
		return strings.Compare(a.EntityID, b.EntityID)
	})
	return out
}

func fieldAllowed(whitelist []string, field string) bool {
	for _, f := range whitelist {
		if f == field {
			return true
		}
	}
	return false
}
