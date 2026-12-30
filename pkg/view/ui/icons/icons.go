package icons

import (
	"embed"
	"fmt"
	"sort"
	"strings"
	"sync"
)

//go:embed svg/*.svg
var iconsFS embed.FS

type icon struct {
	once sync.Once
	svg  string
}

// 首次使用时只建立文件名索引。索引不可变，未知名称既不访问文件，也不占用缓存。
var builtinIcons = sync.OnceValue(func() map[string]*icon {
	entries, err := iconsFS.ReadDir("svg")
	if err != nil {
		panic(fmt.Errorf("读取内嵌图标目录: %w", err))
	}
	set := make(map[string]*icon, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".svg") {
			set[strings.TrimSuffix(e.Name(), ".svg")] = &icon{}
		}
	}
	return set
})

func IconSVG(name string) (string, bool) {
	i, ok := builtinIcons()[name]
	if !ok {
		return "", false
	}
	i.once.Do(func() {
		data, err := iconsFS.ReadFile("svg/" + name + ".svg")
		if err != nil {
			panic(fmt.Errorf("读取内嵌图标 %q: %w", name, err))
		}
		i.svg = strings.TrimSpace(string(data))
	})
	return i.svg, true
}

func IconSVGClass(name, class string) (string, bool) {
	svg, ok := IconSVG(name)
	if !ok {
		return "", false
	}
	if class == "" {
		return svg, true
	}

	return `<svg class="` + class + `" aria-hidden="true"` + strings.TrimPrefix(svg, "<svg"), true
}

func IconInner(name string) (string, bool) {
	svg, ok := IconSVG(name)
	if !ok {
		return "", false
	}
	start := strings.Index(svg, ">")
	end := strings.LastIndex(svg, "</svg>")
	if start < 0 || end <= start {
		return "", false
	}
	return strings.TrimSpace(svg[start+1 : end]), true
}

// IconNames 返回全部图标名（已排序）。
func IconNames() []string {
	set := builtinIcons()
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
