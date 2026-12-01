package icon

import "go_wp/pkg/builder/core"

func testCompileGeometryCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
	a := p.Advanced
	if a.Width.Desktop == "" {
		a.Width.Desktop = "1.5em"
	}
	if a.Height.Desktop == "" {
		a.Height.Desktop = "1.5em"
	}
	core.CompileAdvanced(id, &a, b)
}
