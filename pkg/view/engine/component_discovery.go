package engine

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

// 只有显式导出的块能作为组件。只编译签名，不加载正文的依赖，允许组件相互组合。
var componentComment = regexp.MustCompile(`(?m)^[ \t]*\{\*\s*@component\s+([^*]*)\*\}`)
var blockSignature = regexp.MustCompile(`(?m)^[ \t]*\{\{block\s+([a-zA-Z_][a-zA-Z_0-9]*)\([^\n]*?\)\s*\}\}`)

// DiscoverComponents 从模板中的 {* @component x-name openBlock [closeBlock] *}
// 声明读取标签。参数、默认类型和必填性均来自 Jet 自己解析出的块参数。
func DiscoverComponents(source fs.FS) ([]SugarComponent, error) {
	set := NewSet(NewInMemLoader())
	var defs []SugarComponent
	err := fs.WalkDir(source, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || (path.Ext(name) != ".html" && path.Ext(name) != ".jet") {
			return nil
		}
		src, err := fs.ReadFile(source, name)
		if err != nil {
			return err
		}
		if !strings.Contains(string(src), "@component") {
			return nil
		}
		decls := componentComment.FindAllSubmatch(src, -1)
		if len(decls) == 0 {
			return fmt.Errorf("%s: 组件声明必须单独起行", name)
		}
		blocks := map[string]string{}
		for _, b := range blockSignature.FindAllSubmatch(src, -1) {
			blocks[string(b[1])] = string(b[0])
		}
		for _, decl := range decls {
			fields := strings.Fields(string(decl[1]))
			var slots []SugarSlotSpec
			forward, content := false, false
			var element, fixedAttr, fixedValue string
			for len(fields) > 0 && strings.HasPrefix(fields[len(fields)-1], "+") {
				option := fields[len(fields)-1]
				fields = fields[:len(fields)-1]
				if option == "+content" {
					content = true
					continue
				}
				if option == "+attrs" {
					forward = true
					continue
				}
				phase, slot, ok := strings.Cut(option, ":")
				if ok && slot != "" && phase == "+on" {
					element = slot
					continue
				}
				if ok && slot != "" && (phase == "+type" || phase == "+method") {
					fixedAttr = phase[1:]
					fixedValue = slot
					continue
				}
				if !ok || slot == "" || (phase != "+open" && phase != "+close") {
					return fmt.Errorf("%s: 无效组件选项 %q", name, option)
				}
				where := SlotBeforeOpen
				if phase == "+close" {
					where = SlotBeforeClose
				}
				slots = append(slots, SugarSlotSpec{Name: slot, Placement: where})
			}
			if len(fields) < 2 || len(fields) > 3 {
				return fmt.Errorf("%s: 组件声明格式错误 %s", name, decl[0])
			}
			def := SugarComponent{Content: content, Element: element, FixedAttr: fixedAttr, FixedValue: fixedValue, Slots: slots, ForwardAttrs: forward, Tag: fields[0], Import: "/" + name, Block: fields[1]}
			var signatures strings.Builder
			for _, id := range fields[1:] {
				if blocks[id] == "" {
					return fmt.Errorf("%s: %s 缺少单行块签名 %s", name, def.Tag, id)
				}
				signatures.WriteString(blocks[id])
				signatures.WriteString("{{end}}")
			}
			t, err := set.Parse(name, signatures.String())
			if err != nil {
				return err
			}
			if len(fields) == 3 {
				def.Kind = SugarPair
				def.CloseBlock = fields[2]
				if len(t.passedBlocks[def.CloseBlock].Parameters.List) != 0 {
					return fmt.Errorf("%s: %s 结束块不可声明参数", name, def.Tag)
				}
			}
			for _, p := range t.passedBlocks[def.Block].Parameters.List {
				def.Props = append(def.Props, p.Identifier)
				switch v := p.Expression.(type) {
				case nil:
					def.Required = append(def.Required, p.Identifier)
				case *NumberNode:
					if v.IsInt {
						def.IntProps = append(def.IntProps, p.Identifier)
					}
				case *BoolNode:
					def.BoolProps = append(def.BoolProps, p.Identifier)
				}
				if p.Identifier == "className" {
					def.Aliases = map[string]string{"class": "className"}
				}
				if p.Identifier == "label" && def.Kind == SugarLeaf {
					def.AllowBodyT = true
				}
			}
			defs = append(defs, def)
		}
		return nil
	})
	return defs, err
}
