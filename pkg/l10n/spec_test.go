package l10n

import (
	"reflect"
	"testing"
)

type specProbe struct {
	Title   string `l10n:"plain,maxRunes=120"`
	Body    string `l10n:"html"`
	Cover   string `l10n:"media"`
	Slug    string `l10n:"slug"`
	Ignored string `l10n:"-"`
	Items   []specProbeItem
}

type specProbeItem struct {
	ID      string
	Caption string `l10n:"text,maxBytes=400,maxRunes=200"`
}

type specProbeMissingTag struct {
	Title string
}

type specProbeItemNoID struct {
	Caption string `l10n:"plain"`
}

type specProbeSliceNoID struct {
	Items []specProbeItemNoID
}

func TestParseTagKindsAndLimits(t *testing.T) {
	cases := []struct {
		raw  string
		want FieldSpec
	}{
		{"plain", FieldSpec{Kind: KindPlain}},
		{"-", FieldSpec{Skip: true}},
		{"text,maxBytes=800,maxRunes=400", FieldSpec{Kind: KindText, MaxBytes: 800, MaxRunes: 400}},
		{" html ", FieldSpec{Kind: KindHTML}},
	}
	for _, c := range cases {
		got, err := ParseTag(c.raw)
		if err != nil {
			t.Fatalf("ParseTag(%q) 报错: %v", c.raw, err)
		}
		if got != c.want {
			t.Fatalf("ParseTag(%q) = %+v，期望 %+v", c.raw, got, c.want)
		}
	}
	for _, bad := range []string{"", "bogus", "plain,maxBytes=x", "plain,nope=1"} {
		if _, err := ParseTag(bad); err == nil {
			t.Fatalf("ParseTag(%q) 应当报错", bad)
		}
	}
}

func TestScanTypeCollectsFieldsAndSlicePaths(t *testing.T) {
	fields, err := ScanType(reflect.TypeOf(specProbe{}), Option{})
	if err != nil {
		t.Fatalf("ScanType 报错: %v", err)
	}
	got := map[string]FieldSpec{}
	for _, f := range fields {
		got[f.Name] = f.Spec
	}
	want := map[string]FieldSpec{
		"Title":         {Kind: KindPlain, MaxRunes: 120},
		"Body":          {Kind: KindHTML},
		"Cover":         {Kind: KindMedia},
		"Slug":          {Kind: KindSlug},
		"Items.Caption": {Kind: KindText, MaxBytes: 400, MaxRunes: 200},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("扫描结果 = %+v，期望 %+v", got, want)
	}
}

func TestScanTypeStrictModeRejectsMissingTagAndSliceWithoutID(t *testing.T) {
	if _, err := ScanType(reflect.TypeOf(specProbeMissingTag{}), RequireTagOption); err == nil {
		t.Fatal("严格模式应拒绝缺少 l10n 标签的 string 字段")
	}
	if _, err := ScanType(reflect.TypeOf(specProbeSliceNoID{}), RequireTagOption); err == nil {
		t.Fatal("严格模式应拒绝含本地化字段却没有 ID 的切片元素")
	}
}

func TestRegistrySlotWhitelist(t *testing.T) {
	r := NewRegistry()
	if err := r.RegisterScan("page", specProbe{}, RequireTagOption); err != nil {
		t.Fatalf("登记失败: %v", err)
	}
	spec, err := r.Slot("page", "Items.Caption")
	if err != nil || spec.Kind != KindText {
		t.Fatalf("Slot = %+v, %v", spec, err)
	}
	if _, err := r.Slot("page", "Nope"); err == nil {
		t.Fatal("未声明的槽位应被拒绝")
	}
	if _, err := r.Slot("unknown", "Title"); err == nil {
		t.Fatal("未登记的实体类型应被拒绝")
	}
	if got := r.Types(); len(got) != 1 || got[0] != "page" {
		t.Fatalf("Types = %v", got)
	}
}
