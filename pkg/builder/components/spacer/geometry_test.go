package spacer

import "go_wp/pkg/builder/core"

func testCompileGeometryCSS(id string, p *Props, b *core.CSSBuckets) {
	CompileCSS(id, p, b)
	core.CompileAdvanced(id, &p.Advanced, b)
}
