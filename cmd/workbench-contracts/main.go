package main

import (
	"bytes"
	"flag"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"

	workbenchdto "go_wp/internal/module/workbench/dto"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
)

const (
	actionDeclarationsPath  = "pkg/view/ui/src/js/ui/action.generated.d.ts"
	wireDeclarationsPath    = "pkg/builder/editor/src/js/editor/contracts.generated.d.ts"
	catalogDeclarationsPath = "internal/templates/src/js/editor-app/generated-contracts.d.ts"
	catalogJSPath           = "internal/templates/static/js/editor-app/generated-contracts.js"
	browserDeclarationsPath = "internal/templates/src/js/ui/browser-contracts.generated.d.ts"
	appJSONDeclarationsPath = "internal/templates/src/js/ui/application-json.generated.d.ts"
)

func main() {
	check := flag.Bool("check", false, "仅检查浏览器声明和编辑器组件目录是否与 Go 契约一致")
	flag.Parse()
	if err := run(*check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(check bool) error {
	js, err := builder.EditorContractsJS()
	if err != nil {
		return err
	}
	ts, err := jsonDeclarations(wireJSONX,
		typeSource{typ: reflect.TypeFor[workbenchdto.CanvasMeta]()},
		typeSource{typ: reflect.TypeFor[builder.Page](), name: "PageJSON"},
		typeSource{typ: reflect.TypeFor[core.Node](), name: "NodeJSON"},
		typeSource{typ: reflect.TypeFor[core.WorkflowRule]()},
		typeSource{typ: reflect.TypeFor[core.AnimationTrack]()},
		typeSource{typ: reflect.TypeFor[core.ControlSchema]()},
		typeSource{typ: reflect.TypeFor[builder.PaletteSpec]()},
		typeSource{typ: reflect.TypeFor[core.AlignedRepeaterSpec]()},
	)
	if err != nil {
		return err
	}
	// 让缺项、多项、拼写错误在编辑器类型检查时直接失败。
	choices := core.MotionChoices()
	var motion bytes.Buffer
	motion.WriteString("\nexport interface MotionChoices {\n")
	for _, field := range slices.Sorted(maps.Keys(choices)) {
		fmt.Fprintf(&motion, "  %s: ", field)
		for i, name := range choices[field] {
			if i > 0 {
				motion.WriteString(" | ")
			}
			fmt.Fprintf(&motion, "%q", name)
		}
		motion.WriteString(";\n")
	}
	motion.WriteString("}\n")
	ts = append(ts, motion.Bytes()...)
	action, err := actionDeclarations()
	if err != nil {
		return err
	}
	browser, err := browserJSONDeclarations()
	if err != nil {
		return err
	}
	application, err := applicationJSONDeclarations()
	if err != nil {
		return err
	}
	// 应用目录模块只声明生成 JS 的导出，结构从公共线上声明导入。
	catalog := []byte(`// 由 go run ./cmd/workbench-contracts 生成，请勿手改。
import type { PaletteSpec, AlignedRepeaterSpec, MotionChoices } from '../../../../../pkg/builder/editor/src/js/editor/contracts.generated.d.ts';

export declare const motionChoices: { [K in keyof MotionChoices]: MotionChoices[K][] };
export declare const paletteSpec: PaletteSpec;
export declare const alignedRepeaters: Record<string, AlignedRepeaterSpec>;
`)
	for _, file := range []struct {
		path string
		data []byte
	}{
		{catalogJSPath, js},
		{wireDeclarationsPath, ts},
		{catalogDeclarationsPath, catalog},
		{browserDeclarationsPath, browser},
		{actionDeclarationsPath, action},
		{appJSONDeclarationsPath, application},
	} {
		if !check {
			if err := os.WriteFile(file.path, file.data, 0644); err != nil {
				return err
			}
			continue
		}
		current, err := os.ReadFile(file.path)
		if err != nil {
			return fmt.Errorf("读取编辑器契约 %s 失败，请运行 go run ./cmd/workbench-contracts：%w", file.path, err)
		}
		if !bytes.Equal(current, file.data) {
			return fmt.Errorf("编辑器契约 %s 已过期，请运行 go run ./cmd/workbench-contracts", file.path)
		}
	}
	return nil
}
