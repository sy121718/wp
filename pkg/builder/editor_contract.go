package builder

import (
	"fmt"
	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

func EditorContractsJS() ([]byte, error) {
	specs := map[string]*core.AlignedRepeaterSpec{}
	for _, name := range core.Types() {
		if spec := core.AlignedRepeaterFor(name); spec != nil {
			specs[name] = spec
		}
	}
	data, err := json.MarshalIndent(specs, "", "    ")
	if err != nil {
		return nil, fmt.Errorf("生成工作台契约: %w", err)
	}
	motion, err := json.MarshalIndent(core.MotionChoices(), "", "    ")
	if err != nil {
		return nil, fmt.Errorf("生成动效选项: %w", err)
	}
	palette, err := PaletteSpecJS()
	if err != nil {
		return nil, err
	}
	return []byte("// 由 go run ./cmd/workbench-contracts 生成，请修改组件 Go 声明。\n" +
		"// 此文件随源码提交；检查：go run ./cmd/workbench-contracts -check\n" +
		"export const motionChoices = " + string(motion) + ";\n\n" +
		"export const alignedRepeaters = " + string(data) + ";\n\n" + string(palette)), nil
}

// PaletteSpec 是生成的组件目录模块实际导出的目录对象。
type PaletteSpec struct {
	Items map[string]core.PaletteMeta `json:"items"`
}

func PaletteSpecJS() ([]byte, error) {
	items, err := ComponentPalette()
	if err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(PaletteSpec{Items: items}, "", "    ")
	if err != nil {
		return nil, fmt.Errorf("生成组件库元数据: %w", err)
	}
	return []byte("export const paletteSpec = " + string(data) + ";\n"), nil
}
