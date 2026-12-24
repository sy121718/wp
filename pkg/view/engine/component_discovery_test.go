package engine

import (
	"testing"
	"testing/fstest"
)

func TestDiscoverComponentContract(t *testing.T) {
	discover := func(src string) ([]SugarComponent, error) {
		return DiscoverComponents(fstest.MapFS{"ui/card.jet": &fstest.MapFile{Data: []byte(src)}})
	}
	defs, err := discover(`{* @component x-sample sample finish +attrs +close:footer *}
{{block sample(id, count=2, visible=true, className="")}}{{end}}
{{block finish()}}{{end}}`)
	if err != nil || len(defs) != 1 {
		t.Fatal(defs, err)
	}
	d := defs[0]
	if d.Import != "/ui/card.jet" || d.Required[0] != "id" || d.IntProps[0] != "count" || d.BoolProps[0] != "visible" || d.Aliases["class"] != "className" || !d.ForwardAttrs || d.Slots[0].Placement != SlotBeforeClose {
		t.Fatal(d)
	}
	for _, src := range []string{`{* @component x-bad missing *}`, `{* @component x-bad open +invalid *}`, `{* @component x-bad open close *}
{{block open()}}{{end}}
{{block close(required)}}{{end}}`} {
		if _, err := discover(src); err == nil {
			t.Errorf("应拒绝 %s", src)
		}
	}
}
