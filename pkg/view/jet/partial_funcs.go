package jet

import (
	"fmt"

	"github.com/CloudyKit/jet/v6"

	"go_wp/pkg/view/ui"
)

const (
	badgePartialPath           = "admin/partials/badge.html"
	taskStatusBadgePartialPath = "admin/partials/task_status_badge.html"
	aiJobBadgePartialPath      = "admin/partials/ai_job_badge.html"
	severityBadgePartialPath   = "admin/partials/severity_badge.html"
)

// renderPartial 在当前 Jet 运行时下执行指定片段模板，透传请求级 t 与 lang。
//
// 不把 HTML 拼在 Go 代码里：所有标签与转义仍由 Jet 模板完成，这里只把渲染委托给固定片段。
func renderPartial(set *jet.Set, tplPath string, data any) jet.Renderer {
	return jet.RendererFunc(func(r *jet.Runtime) {
		if set == nil || r == nil || r.Writer == nil {
			return
		}
		tpl, err := set.GetTemplate(tplPath)
		if err != nil {
			panic(fmt.Errorf("jet partial %s: %w", tplPath, err))
		}
		vars := make(jet.VarMap)
		if tv := r.Resolve("t"); tv.IsValid() && tv.CanInterface() {
			vars.Set("t", tv.Interface())
		}
		if lv := r.Resolve("lang"); lv.IsValid() && lv.CanInterface() {
			vars.Set("lang", lv.Interface())
		}
		if err := tpl.Execute(r.Writer, vars, data); err != nil {
			panic(fmt.Errorf("jet partial %s execute: %w", tplPath, err))
		}
	})
}

func badgeGlobal(set *jet.Set) func(tone, label any) jet.Renderer {
	return func(tone, label any) jet.Renderer {
		return renderPartial(set, badgePartialPath, ui.NewBadge(stringify(tone), stringify(label)))
	}
}

func taskBadgeGlobal(set *jet.Set) func(status any) jet.Renderer {
	return func(status any) jet.Renderer {
		return renderPartial(set, taskStatusBadgePartialPath, stringify(status))
	}
}

func aiJobBadgeGlobal(set *jet.Set) func(state any) jet.Renderer {
	return func(state any) jet.Renderer {
		return renderPartial(set, aiJobBadgePartialPath, stringify(state))
	}
}

func severityBadgeGlobal(set *jet.Set) func(severity any) jet.Renderer {
	return func(severity any) jet.Renderer {
		return renderPartial(set, severityBadgePartialPath, stringify(severity))
	}
}
