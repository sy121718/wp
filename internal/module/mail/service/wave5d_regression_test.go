package mailservice

import (
	"context"
	"strings"
	"testing"

	mailmodel "go_wp/internal/module/mail/model"
)

func TestCompileTemplateSanitizesTextButtonAndSocial(t *testing.T) {
	tree := TemplateTree{Schema: 1, Root: TemplateNode{
		Key: "root", Type: tplBody,
		Children: []TemplateNode{
			{Key: "s1", Type: tplSection, Children: []TemplateNode{
				{Key: "c1", Type: tplColumn, Children: []TemplateNode{
					{Key: "t1", Type: tplText, Text: `<p>你好</p><script>alert(1)</script><img src=x onerror=alert(2)>`},
					{Key: "b1", Type: tplButton, Text: `<b>点我</b><script>bad()</script>`, Attrs: map[string]string{"href": "javascript:alert(3)"}},
					{Key: "i1", Type: tplImage, Attrs: map[string]string{"src": "data:image/svg+xml;base64,PHN2Zz4=", "alt": "bad"}},
					{Key: "so1", Type: tplSocial, Text: `<span>关注</span><iframe src="https://evil.example"></iframe>`},
				}},
			}},
		},
	}}
	html, _, err := CompileTemplate(testRenderer, tree)
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	for _, bad := range []string{"<script", "onerror=", "javascript:", "<iframe", "data:image/svg+xml"} {
		if strings.Contains(strings.ToLower(html), bad) {
			t.Fatalf("编译产物包含未净化内容 %q:\n%s", bad, html)
		}
	}
	for _, want := range []string{"你好", "点我", "关注", `href="#"`} {
		if !strings.Contains(html, want) {
			t.Fatalf("编译产物缺少合法内容 %q:\n%s", want, html)
		}
	}
}

func TestEvalSegmentTreeEmptyAndAttrContains(t *testing.T) {
	s := NewService(nil, "", testRenderer)
	ctx := context.Background()
	contact := &mailmodel.MailContactEntity{
		ID:         1,
		Status:     mailmodel.ContactStatusSubscribed,
		Attributes: mailmodel.JSONMap{"roles": []any{"vip", "beta"}, "tier": "gold"},
	}
	// BUG-409/410：空条件匹配全部联系人，与 CompileSegmentCondition 保持一致。
	for _, empty := range []map[string]any{nil, {}} {
		ok, err := s.EvalSegmentTree(ctx, contact, empty)
		if err != nil || !ok {
			t.Fatalf("空条件应返回 true, nil；实际 ok=%v err=%v", ok, err)
		}
	}
	// attr.* contains 与 SQL JSONB @> 语义一致：数组按元素包含，标量按精确相等。
	cases := []struct {
		name string
		tree map[string]any
		want bool
	}{
		{"array hit", map[string]any{"field": "attr.roles", "cmp": "contains", "value": "vip"}, true},
		{"array miss", map[string]any{"field": "attr.roles", "cmp": "contains", "value": "admin"}, false},
		{"scalar exact", map[string]any{"field": "attr.tier", "cmp": "contains", "value": "gold"}, true},
		{"scalar substr miss", map[string]any{"field": "attr.tier", "cmp": "contains", "value": "gol"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := s.EvalSegmentTree(ctx, contact, tc.tree)
			if err != nil || got != tc.want {
				t.Fatalf("want %v got %v err=%v", tc.want, got, err)
			}
		})
	}
}

func TestABTestRejectsNegativeWeight(t *testing.T) {
	err := parseFromNodes(t, "n1", []map[string]any{
		{"key": "n1", "type": NodeTypeTrigger, "out": map[string]any{"next": "n2"}},
		{"key": "n2", "type": NodeTypeABTest,
			"params": map[string]any{"variants": []any{
				map[string]any{"id": "a", "weight": -20},
				map[string]any{"id": "b", "weight": 120},
			}},
			"out": map[string]any{"a": "n3", "b": "n3"}},
		{"key": "n3", "type": NodeTypeEnd, "out": map[string]any{}},
	})
	if err == nil {
		t.Fatal("负数 A/B 权重即使总和为 100 也必须被拒绝")
	}
}

func TestValidateSESEndpointURL(t *testing.T) {
	for _, okURL := range []string{"", "   ", "https://ses.custom.example.com", "https://email.us-east-1.amazonaws.com/"} {
		if err := validateSESEndpointURL(okURL); err != nil {
			t.Errorf("合法 SES 端点 %q 不应被拒: %v", okURL, err)
		}
	}
	for _, badURL := range []string{"http://ses.custom.example.com", "ftp://ses.example.com", "https://", "https://user:pass@ses.example.com", "not-a-url"} {
		if err := validateSESEndpointURL(badURL); err == nil {
			t.Errorf("非法 SES 端点 %q 必须被拒绝", badURL)
		}
	}
}
