package builder

import (
	"io/fs"
	"strings"
	"sync"

	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
	"go_wp/pkg/view/ui"
)

// 复用后台表单的词条声明。模板跨编译共享，译文和依赖记录只属于本次编译。
var siteWordsTemplate = sync.OnceValues(func() (*jet.Template, error) {
	loader := jet.NewInMemLoader()
	for _, name := range []string{"site_words.html", "form_words.html"} {
		src, err := fs.ReadFile(ui.TemplatesFS(), "partials/"+name)
		if err != nil {
			return nil, err
		}
		loader.Set(name, string(src))
	}
	return jet.NewSet(loader).GetTemplate("site_words.html")
})

func siteWords(ctx *core.RenderContext, page *CompiledPage) (string, error) {
	files, _ := usedUIFiles(page.featureScan().attrs, page.PreviewReadOnly)
	chat := !page.PreviewReadOnly && strings.Contains(page.BodyScripts, "/static/js/ui/site-chat-widget.js")
	if len(files) == 0 && !chat {
		return "", nil
	}
	active := map[string]bool{"preview": page.PreviewReadOnly, "site-chat-widget.js": chat}
	for _, file := range files {
		active[file] = true
	}
	tpl, err := siteWordsTemplate()
	if err != nil {
		return "", err
	}
	vars := make(jet.VarMap)
	vars.Set("t", ctx.Text)
	var buf strings.Builder
	if err := tpl.Execute(&buf, vars, active); err != nil {
		return "", err
	}
	return strings.TrimSpace(buf.String()), nil
}
