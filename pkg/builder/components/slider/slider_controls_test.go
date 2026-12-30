package slider

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func TestSliderPaginationControls(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, c := range controls {
		found[c.Key] = true
	}
	for _, key := range []string{"dotPosition", "dotContainerBg", "dotContainerRadius", "dotContainerPadding", "dotOffset", "hideArrowsMobile"} {
		if !found[key] {
			t.Errorf("缺少原生控件 %s", key)
		}
	}
	for _, tc := range []struct {
		value string
		valid bool
	}{{"", true}, {"outside", true}, {"inside", true}, {"top", false}} {
		props, err := json.Marshal(map[string]any{"dotPosition": tc.value, "dotContainerPadding": "7px 10px"})
		if err != nil {
			t.Fatal(err)
		}
		node := &core.Node{ID: "slider", Type: Type, Props: props, Children: []*core.Node{{ID: "slide"}}}
		if err := (&Component{}).ValidateSelf(node, map[string]bool{}); (err == nil) != tc.valid {
			t.Errorf("dotPosition=%q: %v", tc.value, err)
		}
	}
	var b core.CSSBuckets
	compileCSS("pager", &Props{DotPosition: "inside", DotContainerBg: "#fff", DotContainerRadius: "999px", DotContainerPadding: "7px 10px", DotOffset: "15px", HideArrowsMobile: true}, &b)
	for _, want := range []string{"position: absolute;", "background: #fff;", "border-radius: 999px;", "padding: 7px 10px;", "--sky-slider-dot-offset: 15px;", "@media (max-width: 767px)", ".sky-slider-static > .sky-slider-controls"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("产物缺少 %q", want)
		}
	}
}

func TestSliderPaddingValidationAndRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		value string
		valid bool
	}{{"", true}, {"0", true}, {"7px 10px", true}, {"1rem 2% 3px 0", true}, {"1px 2px 3px 4px 5px", false}, {"-1px", false}, {"auto", false}, {"7 10", false}, {"1px;display:none", false}} {
		raw, err := json.Marshal(map[string]any{"dotContainerPadding": tc.value})
		if err != nil {
			t.Fatal(err)
		}
		node := &core.Node{ID: "pad", Type: Type, Props: raw, Children: []*core.Node{{ID: "slide"}}}
		if err := (&Component{}).ValidateSelf(node, map[string]bool{}); (err == nil) != tc.valid {
			t.Errorf("padding=%q: %v", tc.value, err)
		}
		if tc.valid {
			p, err := core.DecodeProps[Props](raw)
			if err != nil {
				t.Fatal(err)
			}
			exported, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			p2, err := core.DecodeProps[Props](exported)
			if err != nil {
				t.Fatal(err)
			}
			if p2.DotContainerPadding != tc.value {
				t.Fatalf("内距往返被改写: %q", p2.DotContainerPadding)
			}
		}
	}
}
