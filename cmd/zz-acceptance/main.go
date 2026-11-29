// 临时验收命令：把每个组件按组件库默认值编译成一张访客页面（运行后删除）。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func main() {
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		panic(err)
	}
	enhance, err := templates.StaticJS("enhance.js")
	if err != nil {
		panic(err)
	}
	outDir := "/tmp/acceptance"
	_ = os.MkdirAll(outDir, 0o755)

	type entry struct{ Type, Name, File, Err string }
	var entries []entry

	types := core.Types()
	sort.Strings(types)
	for _, t := range types {
		meta, ok := core.PaletteOf(t)
		if !ok || meta.DisplayName == "" {
			continue
		}
		props := map[string]any{}
		for k, v := range meta.DefaultProps {
			props[k] = v
		}
		doc := map[string]any{
			"settings": map[string]any{"layout": map[string]any{"mode": "full"}},
			"root": []any{map[string]any{
				"id": strings.ReplaceAll(strings.TrimPrefix(t, "core."), ".", "-"),
				"type": t, "props": props,
			}},
		}
		raw, _ := json.Marshal(doc)
		page, perr := builder.ParsePage(raw)
		if perr != nil {
			entries = append(entries, entry{Type: t, Name: meta.DisplayName, Err: "parse: " + perr.Error()})
			continue
		}
		compiled, cerr := builder.Compile(page,
			builder.WithComponentSet(set),
			builder.WithEnhanceSource(enhance),
			builder.WithCompileMode(builder.CompileModePreview))
		if cerr != nil {
			entries = append(entries, entry{Type: t, Name: meta.DisplayName, Err: "compile: " + cerr.Error()})
			continue
		}
		html, herr := builder.RenderDocument(compiled)
		if herr != nil {
			entries = append(entries, entry{Type: t, Name: meta.DisplayName, Err: "render: " + herr.Error()})
			continue
		}
		file := strings.ReplaceAll(strings.TrimPrefix(t, "core."), ".", "-") + ".html"
		if werr := os.WriteFile(filepath.Join(outDir, file), []byte(html), 0o644); werr != nil {
			entries = append(entries, entry{Type: t, Name: meta.DisplayName, Err: "write: " + werr.Error()})
			continue
		}
		entries = append(entries, entry{Type: t, Name: meta.DisplayName, File: file})
	}

	// 合并页：全部组件按顺序堆叠，便于一次性看视觉与跑交互。
	var nodes []any
	i := 0
	for _, t := range types {
		meta, ok := core.PaletteOf(t)
		if !ok || meta.DisplayName == "" {
			continue
		}
		i++
		nodes = append(nodes, map[string]any{
			"id": "label-" + fmt.Sprint(i), "type": "core.heading",
			"props": map[string]any{"text": meta.DisplayName + " · " + t, "tag": "h3"},
		})
		props := map[string]any{}
		for k, v := range meta.DefaultProps {
			props[k] = v
		}
		nodes = append(nodes, map[string]any{
			"id": strings.ReplaceAll(strings.TrimPrefix(t, "core."), ".", "-") + "-all",
			"type": t, "props": props,
		})
	}
	combined := map[string]any{
		"settings": map[string]any{"layout": map[string]any{"mode": "full"}},
		"root":     nodes,
	}
	craw, _ := json.Marshal(combined)
	if cpage, perr := builder.ParsePage(craw); perr == nil {
		if ccompiled, cerr := builder.Compile(cpage,
			builder.WithComponentSet(set), builder.WithEnhanceSource(enhance),
			builder.WithCompileMode(builder.CompileModePreview)); cerr == nil {
			if chtml, herr := builder.RenderDocument(ccompiled); herr == nil {
				_ = os.WriteFile(filepath.Join(outDir, "all.html"), []byte(chtml), 0o644)
			}
		}
	}

	var b strings.Builder
	b.WriteString("<!doctype html><meta charset=\"utf-8\"><title>组件验收</title>")
	b.WriteString("<style>body{font:14px/1.6 system-ui;margin:24px}li{margin:4px 0}a{color:#2563eb}code{color:#6b7280}</style>")
	b.WriteString("<h1>组件访客页验收</h1><ul>")
	for _, e := range entries {
		if e.Err != "" {
			b.WriteString("<li>❌ <code>" + e.Type + "</code> " + e.Name + " — " + htmlEscape(e.Err) + "</li>")
			continue
		}
		b.WriteString("<li>✅ <a href=\"" + e.File + "\" target=\"_blank\">" + e.Name + "</a> <code>" + e.Type + "</code></li>")
	}
	b.WriteString("</ul>")
	_ = os.WriteFile(filepath.Join(outDir, "index.html"), []byte(b.String()), 0o644)
	fmt.Printf("wrote %d entries to %s\n", len(entries), outDir)
}

func htmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;")
	return r.Replace(s)
}
