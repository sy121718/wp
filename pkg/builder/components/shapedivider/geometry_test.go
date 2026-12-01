package shapedivider

import "go_wp/pkg/builder/core"

func testCompileGeometryCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
	a := p.Advanced
	if a.Height.Desktop == "" {
		a.Height.Desktop = "120px"
	}
	if a.Height.Tablet == "" {
		a.Height.Tablet = "90px"
	}
	if a.Height.Mobile == "" {
		a.Height.Mobile = "64px"
	}
	core.CompileAdvanced(id, &a, b)
}
func testValidateGeometry(p *Props, id string) error {
	if err := validateExtra(p, id); err != nil {
		return err
	}
	return core.ValidateAdvanced(&p.Advanced, id, map[string]bool{})
}
