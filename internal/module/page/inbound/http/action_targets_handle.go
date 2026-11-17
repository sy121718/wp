package pagehttp

import (
	"context"
	"errors"
	"sort"

	"go_wp/pkg/builder/source"
)

// actionTargetReferences 把页面 / 区块 / 内容模板 / 自动发布实例四个发布源的
// 显式目标引用读口合并成一份：发布动作改动一个目标时，四类来源里所有引用它的
// 内容都要被标记待重建。
type actionTargetReferences struct {
	readers []source.ActionTargetReferenceReader
}

func (r actionTargetReferences) ListActionTargetReferences(ctx context.Context, projectID, kind, id string) (
	refs []source.ActionTargetReference, err error) {
	seen := map[source.ActionTargetReference]bool{}
	for _, reader := range r.readers {
		found, rerr := reader.ListActionTargetReferences(ctx, projectID, kind, id)
		if rerr != nil {
			return nil, rerr
		}
		for _, ref := range found {
			seen[ref] = true
		}
	}
	out := make([]source.ActionTargetReference, 0, len(seen))
	for ref := range seen {
		out = append(out, ref)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SourceKind != out[j].SourceKind {
			return out[i].SourceKind < out[j].SourceKind
		}
		return out[i].SourceID < out[j].SourceID
	})
	return out, nil
}

// WireActionTargetReferences 把合并后的引用读口与失效端口接到会读取它们的发布源上：
// 页面与自动发布实例各收一份，任一处缺失都不装配（漏了就会把被引用的目标删掉）。
//
// 四个读口（页面 / 区块 / 内容模板 / 自动发布实例）与失效端口都由启动层显式交出：
// 跨模块合并属装配期接线，不留在模块路由里。
func WireActionTargetReferences(pages, blocks, templates, presentations any,
	invalidator source.ActionTargetInvalidator) error {
	all := actionTargetReferences{}
	for _, candidate := range []any{pages, blocks, templates, presentations} {
		reader, ok := candidate.(source.ActionTargetReferenceReader)
		if !ok {
			return errors.New("发布源未提供显式目标引用读取")
		}
		all.readers = append(all.readers, reader)
	}
	for _, candidate := range []any{pages, presentations} {
		setter, ok := candidate.(interface {
			SetActionTargetReferences(source.ActionTargetReferenceReader)
			SetActionTargetInvalidator(source.ActionTargetInvalidator)
		})
		if !ok {
			return errors.New("发布源未提供显式目标保护与失效注入")
		}
		setter.SetActionTargetReferences(all)
		setter.SetActionTargetInvalidator(invalidator)
	}
	return nil
}
