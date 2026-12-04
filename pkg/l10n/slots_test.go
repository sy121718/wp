package l10n

import (
	"reflect"
	"testing"

	json "go_wp/pkg/jsonx"
)

func rawOf(s string) []byte { return []byte(s) }

type slotsTestItem struct {
	ID    string `json:"id,omitempty" l10n:"-"`
	Title string `json:"title" l10n:"text"`
	Icon  string `json:"icon" l10n:"-"`
}

type slotsTestProps struct {
	Heading string          `json:"heading" l10n:"plain"`
	Price   string          `json:"price" l10n:"-"`
	Items   []slotsTestItem `json:"items" l10n:"-"`
	Tags    []string        `json:"tags" l10n:"plain"`
	Body    slotsTestBody   `json:"body" l10n:"-"`
}

type slotsTestBody struct {
	Intro string `json:"intro" l10n:"html"`
}

func TestSlotsOfUsesStableIDsAndPathSegments(t *testing.T) {
	raw := json.RawMessage(`{"heading":"标题","price":"9.9","items":[{"id":"it-1","title":"甲","icon":"a"},{"id":"it-2","title":"乙","icon":"b"}],"tags":["x","y"],"body":{"intro":"<p>hi</p>"}}`)
	slots, err := SlotsOf("demo", "node/root", reflect.TypeOf(slotsTestProps{}), raw)
	if err != nil {
		t.Fatalf("SlotsOf: %v", err)
	}
	got := map[string]SourceSlot{}
	for _, s := range slots {
		got[s.Path] = s
	}
	want := []string{
		"node/root/heading",
		"node/root/items/it-1/title",
		"node/root/items/it-2/title",
		"node/root/tags/0",
		"node/root/tags/1",
		"node/root/body/intro",
	}
	for _, path := range want {
		if _, ok := got[path]; !ok {
			t.Fatalf("缺少槽位 %s，实际 %v", path, pathsOf(slots))
		}
	}
	if _, ok := got["node/root/price"]; ok {
		t.Fatalf("未声明可译的字段不应生成槽位: %v", pathsOf(slots))
	}
	if got["node/root/body/intro"].Kind != KindHTML {
		t.Fatalf("html 字段 kind 应为 html，实际 %s", got["node/root/body/intro"].Kind)
	}
}

func TestSetSlotValueWritesByStableID(t *testing.T) {
	raw := json.RawMessage(`{"heading":"标题","items":[{"id":"it-1","title":"甲"},{"id":"it-2","title":"乙"}]}`)
	out, changed, err := SetSlotValue(raw, "items/it-2/title", "B")
	if err != nil {
		t.Fatalf("SetSlotValue: %v", err)
	}
	if !changed {
		t.Fatal("期望发生写入")
	}
	var decoded struct {
		Items []slotsTestItem `json:"items"`
	}
	if err := json.Unmarshal(out, &decoded); err != nil {
		t.Fatalf("解析写回结果: %v", err)
	}
	if decoded.Items[0].Title != "甲" || decoded.Items[1].Title != "B" {
		t.Fatalf("按元素 ID 写回错位: %+v", decoded.Items)
	}
}

func TestSetSlotValueNoopWhenSame(t *testing.T) {
	raw := json.RawMessage(`{"heading":"标题"}`)
	out, changed, err := SetSlotValue(raw, "heading", "标题")
	if err != nil {
		t.Fatalf("SetSlotValue: %v", err)
	}
	if changed {
		t.Fatal("同值写入不应标记变化")
	}
	if string(out) != string(raw) {
		t.Fatalf("无变化时不应改写原始 JSON: %s", out)
	}
}

func TestJoinPathTrimsSeparators(t *testing.T) {
	if got := JoinPath("/node/", "", "/root/heading"); got != "node/root/heading" {
		t.Fatalf("JoinPath = %q", got)
	}
}

func pathsOf(slots []SourceSlot) []string {
	out := make([]string, 0, len(slots))
	for _, s := range slots {
		out = append(out, s.Path)
	}
	return out
}
