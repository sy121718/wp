package templates

import (
	"bytes"
	"embed"
	"io/fs"
	"strings"
	"sync"

	"github.com/CloudyKit/jet/v6"

	jetpkg "go_wp/pkg/view/jet"
)

//go:embed fragments/*.jet
var fragmentsFS embed.FS

var (
	fragmentSetOnce sync.Once
	fragmentSet     *jet.Set
	fragmentSetErr  error
)

func fragmentTemplateSet() (*jet.Set, error) {
	fragmentSetOnce.Do(func() {
		loader, err := newFragmentLoader()
		if err != nil {
			fragmentSetErr = err
			return
		}
		fragmentSet = jetpkg.NewJetSetFromLoader(loader, false, []string{"", ".jet"})
	})
	return fragmentSet, fragmentSetErr
}

func newFragmentLoader() (*jetpkg.FSLoader, error) {
	sub, err := fs.Sub(fragmentsFS, "fragments")
	if err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(sub, ".")
	if err != nil {
		return nil, err
	}
	files := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			files = append(files, e.Name())
		}
	}
	return jetpkg.NewFSLoader(sub, files), nil
}

func RenderFragment(name string, data any) (string, error) {
	set, err := fragmentTemplateSet()
	if err != nil {
		return "", err
	}
	t, err := set.GetTemplate(name)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err = t.Execute(&buf, nil, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// RenderFragmentForLang 与 RenderFragment 相同，但注入请求级取词作用域（t 与 lang），
// 供无 HTTP 请求上下文（如后台队列发信）的模板片段取词。语言为空时回退 zh-CN。
func RenderFragmentForLang(name, lang string, data any) (string, error) {
	set, err := fragmentTemplateSet()
	if err != nil {
		return "", err
	}
	t, err := set.GetTemplate(name)
	if err != nil {
		return "", err
	}
	lang = strings.TrimSpace(lang)
	if lang == "" {
		lang = "zh-CN"
	}
	vars := jetpkg.RenderScope{
		Lang:      lang,
		Translate: jetpkg.TranslateFunc(lang),
	}.VarMap()
	var buf bytes.Buffer
	if err = t.Execute(&buf, vars, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}
