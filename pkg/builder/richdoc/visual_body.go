package richdoc

import (
	"strings"

	"go_wp/pkg/builder/components/text"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// BuildVisualBodyDocument 将富文本正文转为区块文档，空正文保留可编辑的空段落。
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
		paragraph, err := newNode(text.Type, text.Props{Mode: text.ModeRichText, Text: "<p><br></p>"})
		if err != nil {
			return nil, err
		}
		nodes = []*core.Node{paragraph}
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
