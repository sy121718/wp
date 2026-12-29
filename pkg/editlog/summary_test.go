package editlog

import (
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web/actor"
)

func TestSummary(t *testing.T) {
	cases := []struct {
		name, from, to, mode, before, after string
	}{
		{"title", "旧", "新", "", "旧", "新"},
		{"body", "<p>中文 &amp; A</p>", "<script>不要记录</script><p>📖</p>", "text", "6", "1"},
		{"description", `{"html":"<i>甲</i>","data":"扩展配置"}`, `"乙"`, "text", "1", "1"},
		{"images", `["a","b"]`, `["c"]`, "images", "2", "1"},
		{"images", "[bad data]", "", "changed", "", ""},
		{"defaultImage", "", "https://invalid.test/path?token=1", "images", "0", "1"},
		{"password", "abc", "def", "hidden", "", ""},
		{"custom", "甲", "乙", "changed", "", ""},
		{"title", strings.Repeat("甲", 130), "新", "text", "130", "1"},
		{"bodyCanvas", `{"root":[{"id":"a","type":"row","children":[{"type":"text","id":"n","props":{"text":"原文"}}]}]}`,
			`{"root":[{"id":"a","type":"row","children":[{"type":"text","id":"n","props":{"text":"替换"}}]}]}`, "canvas", "", "text"},
		{"bodyCanvas", `{"root":[]}`, `{"root":[{"type":"<script>","id":"i"}]}`, "canvas", "", ""},
	}
	for _, c := range cases {
		got := Summary(c.name, c.from, c.to)
		if got != (Field{Field: c.name, Mode: c.mode, Before: c.before, After: c.after}) {
			t.Errorf("%s 摘要不正确 %+v", c.name, got)
		}
	}
}

func TestEntry(t *testing.T) {
	for _, pair := range []struct {
		who    actor.Actor
		source string
	}{
		{actor.Actor{}, "system"}, {actor.Actor{ID: 2, Name: "编辑"}, "admin"}, {actor.Actor{ID: 5, Name: "openapi"}, "openapi"},
	} {
		ctx := actor.WithActor(t.Context(), pair.who)
		e := NewEntry(ctx, "update", "", []Field{Summary("body", "", "不能保存原文")})
		if e.Source != pair.source || e.OperatorID != pair.who.ID || e.CreatedAt.IsZero() {
			t.Fatalf("操作人来源错误 %+v", e)
		}
		e.OperatorEdits = 11
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "不能保存原文") || strings.Contains(string(raw), "OperatorEdits") {
			t.Fatal("持久化内容多余", string(raw))
		}
	}
}
