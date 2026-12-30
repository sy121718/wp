package knowledgeservice

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	knowledgecontract "go_wp/internal/module/knowledge/contract"
)

//go:embed design/*.md
var designDocs embed.FS

// 仅无站点的完整预设键参与覆盖，普通检索仍按原文和短语匹配。
func designPreset(query, siteID string) (*knowledgecontract.Hit, error) {
	if siteID != "" || !strings.HasPrefix(query, "design-") || strings.Contains(query, "/") {
		return nil, nil
	}
	data, err := designDocs.ReadFile("design/" + query + ".md")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	header, body, _ := strings.Cut(string(data), "\n")
	title, ok := strings.CutPrefix(header, "# ")
	title, body = strings.TrimSpace(title), strings.TrimSpace(body)
	if !ok || title == "" || body == "" {
		return nil, fmt.Errorf("设计预设 %s 缺少标题或正文", query)
	}
	return &knowledgecontract.Hit{
		Scope: "platform", SourceType: "preset", DocKey: query, Title: title, Snippet: body,
	}, nil
}
