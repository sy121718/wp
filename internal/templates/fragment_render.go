package templates

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"strings"
	"sync"

	"go_wp/pkg/i18n"
	jet "go_wp/pkg/view/engine"
	jetpkg "go_wp/pkg/view/jet"
)

//go:embed fragments/*.html fragments/*.txt
var fragmentsFS embed.FS

// 两种片段按扩展名隔离，纯文本引擎不能加载或导入 HTML，正文不经过实体解码。
var (
	fragmentTemplateSet = sync.OnceValues(func() (*jet.Set, error) {
		return newFragmentSet("*.html")
	})
	textFragmentSet = sync.OnceValues(func() (*jet.Set, error) {
		return newFragmentSet("*.txt", jet.WithSafeWriter(nil))
	})
)

func newFragmentSet(pattern string, opts ...jet.Option) (*jet.Set, error) {
	sub, err := fs.Sub(fragmentsFS, "fragments")
	if err != nil {
		return nil, err
	}
	files, err := fs.Glob(sub, pattern)
	if err != nil {
		return nil, err
	}
	return jetpkg.NewJetSetFromLoader(jetpkg.NewFSLoader(sub, files), opts...), nil
}

// RenderFragment 渲染不依赖请求语言的独立输出。
func RenderFragment(name string, data any) (string, error) {
	return renderFragment(name, data, nil)
}

// RenderFragmentForLang 与 RenderFragment 相同，但注入请求级取词作用域（t 与 lang），
// 供无 HTTP 请求上下文（如后台队列发信）的模板片段取词。语言为空时回退 zh-CN。
func RenderFragmentForLang(name, lang string, data any) (string, error) {
	lang = strings.TrimSpace(lang)
	if lang == "" {
		lang = "zh-CN"
	}
	translate := jetpkg.TranslateFunc(lang)
	vars := jetpkg.RenderScope{
		Lang:      lang,
		Translate: translate,
		TranslateNamed: func(key, fallback string, args map[string]any) string {
			params := make(map[string]string, len(args))
			for name, value := range args {
				params[name] = fmt.Sprint(value)
			}
			return i18n.FillTranslate(translate, key, fallback, params)
		},
	}.VarMap()
	return renderFragment(name, data, vars)
}

func renderFragment(name string, data any, vars jet.VarMap) (string, error) {
	load := fragmentTemplateSet
	if strings.HasSuffix(name, ".txt") {
		load = textFragmentSet
	}
	set, err := load()
	if err != nil {
		return "", err
	}
	t, err := set.GetTemplate(name)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err = t.Execute(&buf, vars, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}
