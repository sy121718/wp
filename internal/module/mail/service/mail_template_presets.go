package mailservice

import (
	"context"

	json "go_wp/pkg/jsonx"

	maildto "go_wp/internal/module/mail/dto"
)

// TemplatePreset 是一套内置模板预设：名称 key 与可直接编译的 body_json。
type TemplatePreset struct {
	Key      string       `json:"key"`
	NameKey  string       `json:"nameKey"`
	Category string       `json:"category"`
	Body     TemplateTree `json:"body"`
}

// templatePresets 是内置的 8 套预设（作为代码资产，不进词库表；名称由模板侧取词）。
func templatePresets() []TemplatePreset {
	text := func(key, content string) TemplateNode {
		return TemplateNode{Key: key, Type: tplText, Text: content}
	}
	btn := func(key, label, href string) TemplateNode {
		return TemplateNode{Key: key, Type: tplButton, Text: label, Attrs: map[string]string{"href": href}}
	}
	tree := func(children ...TemplateNode) TemplateTree {
		return TemplateTree{Schema: 1, Root: TemplateNode{
			Key: "root", Type: tplBody, Children: []TemplateNode{{
				Key: "s1", Type: tplSection, Children: []TemplateNode{{
					Key: "c1", Type: tplColumn, Children: children,
				}},
			}},
		}}
	}
	return []TemplatePreset{
		{Key: "welcome", NameKey: "mailPresetHi", Category: "lifecycle",
			Body: tree(text("t1", "欢迎加入 {{.site_name}}！"), text("t2", "{{.name}}，你好：你的账号已准备好。"),
				btn("b1", "开始使用", "https://example.com"))},
		{Key: "promotion", NameKey: "mailPresetSale", Category: "marketing",
			Body: tree(text("t1", "限时特惠"), text("t2", "全场好物，错过再等一年。"),
				btn("b1", "立即选购", "https://example.com/sale"))},
		{Key: "new_arrival", NameKey: "mailPresetNew", Category: "marketing",
			Body: tree(text("t1", "新品上架"), text("t2", "本季新品已经到店，先到先得。"),
				btn("b1", "查看新品", "https://example.com/new"))},
		{Key: "order_confirm", NameKey: "mailPresetOrder", Category: "transactional",
			Body: tree(text("t1", "订单已确认"), text("t2", "{{.name}}，你的订单已收到，我们会尽快发货。"))},
		{Key: "abandon_cart", NameKey: "mailPresetCart", Category: "marketing",
			Body: tree(text("t1", "购物车还在等你"), text("t2", "你挑选的商品还未结算，别让它溜走。"),
				btn("b1", "继续结算", "https://example.com/cart"))},
		{Key: "monthly_report", NameKey: "mailPresetMon", Category: "lifecycle",
			Body: tree(text("t1", "本月精选"), text("t2", "这是为你整理的月度摘要。"))},
		{Key: "event_invite", NameKey: "mailPresetInv", Category: "marketing",
			Body: tree(text("t1", "诚邀参加"), text("t2", "我们为你保留了一个席位。"),
				btn("b1", "确认参加", "https://example.com/rsvp"))},
		{Key: "simple_notice", NameKey: "mailPresetNote", Category: "transactional",
			Body: tree(text("t1", "通知"), text("t2", "{{.name}}，这里有一条新的通知。"))},
	}
}

// ListTemplatePresets 列出内置预设（含可直接渲染的 body_json），供新建模板时选择。
func (s *Service) ListTemplatePresets(ctx context.Context) ([]maildto.TemplatePresetItem, error) {
	presets := templatePresets()
	out := make([]maildto.TemplatePresetItem, 0, len(presets))
	for _, p := range presets {
		body, err := json.Marshal(p.Body)
		if err != nil {
			return nil, err
		}
		out = append(out, maildto.TemplatePresetItem{
			Key: p.Key, NameKey: p.NameKey, Category: p.Category, BodyJSON: body,
		})
	}
	return out, nil
}
