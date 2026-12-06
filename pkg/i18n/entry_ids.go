package i18n

import (
	"errors"
	"strings"

	"go_wp/pkg/web/bulkids"
)

const entryRefSeparator = "|"

// ErrEntryRefShape 表示批量删除提交的标识不是 key|lang 二元组。
var ErrEntryRefShape = errors.New("词条标识必须是 key|lang")

// ParseEntryRefs 把页面提交的原始 key|lang 标识归一成可执行删除的复合键。
//
// 数量上限沿用 bulkids.Normalize；但形状校验必须遍历原始 ids：Normalize 会
// 静默滤掉空项，只依赖它等于把「空项」变成一次成功删除。空项与非二元组
// 同属「请求本身不可执行」，整批拒绝，一条都不写。
func ParseEntryRefs(rawIDs []string) ([]EntryRef, error) {
	if _, err := bulkids.Normalize(rawIDs); err != nil {
		return nil, err
	}
	refs := make([]EntryRef, 0, len(rawIDs))
	seen := make(map[EntryRef]struct{}, len(rawIDs))
	for _, raw := range rawIDs {
		item := strings.TrimSpace(raw)
		key, lang, ok := strings.Cut(item, entryRefSeparator)
		key, lang = strings.TrimSpace(key), strings.TrimSpace(lang)
		if item == "" || !ok || key == "" || lang == "" || strings.Contains(lang, entryRefSeparator) {
			return nil, ErrEntryRefShape
		}
		ref := EntryRef{Key: key, Lang: lang}
		if _, dup := seen[ref]; dup {
			continue
		}
		seen[ref] = struct{}{}
		refs = append(refs, ref)
	}
	if len(refs) == 0 {
		return nil, ErrI18nSelectionEmpty
	}
	return refs, nil
}
