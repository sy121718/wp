package stepmeter

import (
	"go_wp/pkg/builder/core"
	"testing"
)

func TestMeter(t *testing.T) {
	p := Props{Shape: "cup", SyncTabs: true, SyncBars: true, Unit: "ml", Steps: []Step{{Label: "润湿", Value: 30.5, Fill: "#aabbcc"}, {Label: "注满", Value: 200}}}
	if err := validateExtra(&p, ""); err != nil {
		t.Fatal(err)
	}
	v := BuildView(&p)
	if !v.Bars || !v.Cup || !v.Sync || len(v.Steps) != 2 || v.Steps[0].Fill != "#aabbcc" || v.Steps[0].Value != "30.5" || v.Steps[1].Index != 2 || v.Steps[1].Unit != "ml" {
		t.Fatalf("%+v", v)
	}
	for _, data := range []string{`{"steps":[{"fill":"url(bad)"}]}`, `{}`, `{"steps":[{"value":-1}]}`, `{"steps":[{"value":4},{"value":2}]}`, `{"steps":[{"value":1}],"shape":"bad"}`} {
		if err := Widget.Validate(&core.Node{ID: "m", Type: Type, Props: []byte(data)}, map[string]bool{}); err == nil {
			t.Fatal(data)
		}
	}
}
