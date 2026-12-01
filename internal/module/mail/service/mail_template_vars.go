package mailservice

import (
	"context"
	"regexp"
	"sort"

	mailmodel "go_wp/internal/module/mail/model"
)

// templateVarRe 匹配 {{.name}} 形式（不含条件/循环等控制结构里的点号路径取首段）。
var templateVarRe = regexp.MustCompile(`\{\{\s*\.([a-zA-Z_][a-zA-Z0-9_]*)`)

// ExtractTemplateVariables 从主题与正文里抽取引用的变量名（去重排序）。
func ExtractTemplateVariables(subject, bodyHTML, bodyText string) []string {
	seen := map[string]struct{}{}
	for _, src := range []string{subject, bodyHTML, bodyText} {
		for _, m := range templateVarRe.FindAllStringSubmatch(src, -1) {
			seen[m[1]] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// TemplateVariableCatalog 是编辑器「插入变量」的变量目录。
type TemplateVariableCatalog struct {
	Contact []string `json:"contact"`
	Attrs   []string `json:"attrs"`
	System  []string `json:"system"`
}

// VariableCatalog 返回可用变量：联系人内置字段、已出现的 attr.* 键、系统变量。
func (s *Service) VariableCatalog(ctx context.Context) (*TemplateVariableCatalog, error) {
	attrs, err := s.m.ListContactAttributeKeys(ctx, 200)
	if err != nil {
		return nil, err
	}
	return &TemplateVariableCatalog{
		Contact: []string{"email", "name", "username"},
		Attrs:   attrs,
		System:  []string{"unsubscribe_url", "preview_url", "site_name"},
	}, nil
}

var _ = mailmodel.JSONMap{}
