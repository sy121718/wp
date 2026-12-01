package divider

import "go_wp/pkg/builder/core"

func testCompileGeometryCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
	core.CompileAdvanced(id, &p.Advanced, b)
}
func testValidateGeometry(p *Props, id string) error {
	if err := validateExtra(p, id); err != nil {
		return err
	}
	return core.ValidateAdvanced(&p.Advanced, id, map[string]bool{})
}
