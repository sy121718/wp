package spacer

import (
	_ "embed"

	"go_wp/pkg/builder/core"
)

const Type = "core.spacer"

type Height struct {
	Desktop string `json:"desktop,omitempty"`
	Tablet  string `json:"tablet,omitempty"`
	Mobile  string `json:"mobile,omitempty"`
}

type Props struct {
	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		DisplayName:     "间隔",
		Hint:            "留白空间",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"advanced": map[string]any{"height": map[string]any{
				"desktop": "32px",
			}},
		},
		TypeName: Type,
	},
}

func init() {
	core.Register(Widget, nodeViewOf)
	core.RegisterTemplate("spacer", spacerTemplate)
}

//go:embed spacer.jet
var spacerTemplate string
