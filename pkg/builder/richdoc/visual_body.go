package richdoc

import (
	"strings"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// BuildVisualBodyDocument 将文章富文本正文等比转为可视化区块文档 JSON；
// 正文为空时构造一个默认的可编辑段落节点。
func BuildVisualBodyDocument(bodyHTML string) (json.RawMessage, error) {
	var nodes []*core.Node
	if strings.TrimSpace(bodyHTML) != "" {
		res, err := HTMLToNodes(bodyHTML)
		if err != nil {
			return nil, err
		}
		if res != nil && len(res.Nodes) > 0 {
			nodes = res.Nodes
		}
	}
	if len(nodes) == 0 {
		rawProps, _ := json.Marshal(map[string]any{"html": "<p>在此开始编辑文章正文…</p>"})
		nodes = []*core.Node{{
			ID:    "body-text-1",
			Type:  "core.text",
			Name:  "正文段落",
			Props: rawProps,
		}}
	}
	doc := struct {
		Settings struct {
			Layout struct {
				Mode string `json:"mode"`
			} `json:"layout"`
		} `json:"settings"`
		Root []*core.Node `json:"root"`
	}{Root: nodes}
	doc.Settings.Layout.Mode = "full"
	return json.Marshal(doc)
}
