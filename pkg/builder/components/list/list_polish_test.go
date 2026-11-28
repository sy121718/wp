package list

import (
	"errors"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func TestListLinkedTextCompleteness(t *testing.T) {
	for _, tc := range []struct {
		name       string
		props      Props
		incomplete bool
	}{
		{name: "空列表合法", props: Props{}},
		{name: "空白无链接合法", props: Props{Items: []Item{{Text: " \t "}}}},
		{name: "空链接不产生交互", props: Props{Items: []Item{{Text: "", Link: " \t "}}}},
		{name: "空文本链接不完整", props: Props{Items: []Item{{Link: "#destination"}}}, incomplete: true},
		{name: "空白文本链接不完整", props: Props{Items: []Item{{Text: " \t\n　", Link: "#destination"}}}, incomplete: true},
		{name: "425字符链接完整", props: Props{Items: []Item{{Text: strings.Repeat("LongUnbrokenToken", 25), Link: "#destination"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.props)
			if err != nil {
				t.Fatal(err)
			}
			err = (&Component{}).Validate(&core.Node{ID: "list", Type: Type, Props: raw}, map[string]bool{})
			if tc.incomplete {
				if !errors.Is(err, core.ErrIncompleteNode) {
					t.Fatalf("链接缺少文本应报不完整错误，actual=%v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestListWholeRowAlignmentAndWrapping(t *testing.T) {
	for _, tc := range []struct{ align, want string }{{"", "flex-start"}, {"left", "flex-start"}, {"center", "center"}, {"right", "flex-end"}} {
		t.Run(tc.align, func(t *testing.T) {
			var b core.CSSBuckets
			compileCSS("polish", &Props{Align: tc.align}, &b)
			css := b.String()
			root := rootDeclarationMap(css, ".sky-c-polish")
			for key, want := range map[string]string{"display": "flex", "flex-direction": "column", "align-items": tc.want} {
				if root[key] != want {
					t.Errorf("根%s=%q，期望%q", key, root[key], want)
				}
			}
			for _, want := range []string{"width: max-content;", "max-width: 100%;", "overflow-wrap: anywhere;", "flex: 0 1 auto;"} {
				if !strings.Contains(css, want) {
					t.Errorf("缺少完整行对齐/换行约束 %q", want)
				}
			}
		})
	}
}

func TestListInvalidConfigurationPrecedesIncompleteText(t *testing.T) {
	for _, props := range []string{
		`{"items":[{"link":"#destination"}],"advanced":{"alignSelf":"invalid"}}`,
		`{"items":[{"link":"#destination"}],"align":"invalid"}`,
		`{"items":[{"link":"#destination"},{"link":"javascript:alert(1)"}]}`,
	} {
		err := (&Component{}).Validate(&core.Node{ID: "invalid", Type: Type, Props: []byte(props)}, map[string]bool{})
		if err == nil || errors.Is(err, core.ErrIncompleteNode) {
			t.Fatalf("非法配置须优先于空链接文本，props=%s actual=%v", props, err)
		}
	}
}
