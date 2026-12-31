package spacer

import (
	"go_wp/pkg/builder/core"
	"go_wp/pkg/jsonx"
	"testing"
)

func testCompileGeometryCSS(t *testing.T, p *Props, b *core.CSSBuckets) {
	t.Helper()
	raw, err := jsonx.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = nodeViewOf(&core.Node{ID: "t", Type: Type, Props: raw}, true, &core.RenderContext{CSS: b, Features: core.NewFeatureSet()}); err != nil {
		t.Fatal(err)
	}
}
