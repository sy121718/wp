package engine

import (
	"context"
	"io"
	"path"
	"strings"
	"time"
)

// RenderTarget 描述生命周期解析阶段产出的最终渲染目标。
//
//   - TemplateName 为空时沿用调用方传入的模板名；
//   - BlockName 非空时改为单文件块直出（ExecuteBlockContext），用于同一模板
//     在整页渲染与局部 HTMX 片段渲染之间动态切换。
type RenderTarget struct {
	TemplateName string
	BlockName    string
}

// RenderHooks 定义模板渲染的三段生命周期钩子（全部可选）。
//
// 未注册钩子时零开销；已注册时由 Set.RenderContext 统一按
// Resolve → GetTemplate → BeforeRender → Execute → AfterRender 顺序驱动。
type RenderHooks struct {
	// Resolve 在加载模板前调用，可按请求上下文（主题/皮肤/租户/局部请求）
	// 动态切换目标模板名或指定直出某个具名 block。返回错误将中止渲染。
	Resolve func(ctx context.Context, name string) (RenderTarget, error)

	// BeforeRender 在模板执行前调用（类似 Laravel View Composer），
	// 可按模板名向 vars 注入公共视图事实。vars 保证非 nil 且与调用方传入的 map 隔离。
	BeforeRender func(ctx context.Context, templateName string, vars VarMap, data any) error

	// AfterRender 在模板执行结束后调用（无论成功或失败），
	// 用于统一记录慢渲染耗时、失败统计或接入诊断面板。
	AfterRender func(ctx context.Context, templateName string, duration time.Duration, err error)
}

// WithRenderHooks 为 Set 注册渲染生命周期钩子。
func WithRenderHooks(h RenderHooks) Option {
	return func(s *Set) {
		copied := h
		s.hooks = &copied
	}
}

// RenderContext 按完整生命周期渲染指定模板：
// Resolve（动态切模板/选块）→ 加载模板 → BeforeRender（注入共享视图变量）→ 执行 → AfterRender（耗时与错误观测）。
func (s *Set) RenderContext(ctx context.Context, w io.Writer, name string, vars VarMap, data any) (err error) {
	return s.renderContext(ctx, w, name, nil, vars, data)
}

// RenderBlocksContext 按完整生命周期直出模板里的一个或多个具名 block。
func (s *Set) RenderBlocksContext(ctx context.Context, w io.Writer, name string, blockNames []string, vars VarMap, data any) (err error) {
	return s.renderContext(ctx, w, name, blockNames, vars, data)
}

func (s *Set) renderContext(ctx context.Context, w io.Writer, name string, blockNames []string, vars VarMap, data any) (err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	hooks := s.hooks
	resolvedName := name
	blockName := ""

	var start time.Time
	if hooks != nil && hooks.AfterRender != nil {
		start = time.Now()
		defer func() {
			hooks.AfterRender(ctx, resolvedName, time.Since(start), err)
		}()
	}

	if hooks != nil && hooks.Resolve != nil {
		target, rerr := hooks.Resolve(ctx, name)
		if rerr != nil {
			return rerr
		}
		if target.TemplateName != "" {
			resolvedName = target.TemplateName
		}
		blockName = target.BlockName
	}

	tpl, err := s.GetTemplate(resolvedName)
	if err != nil {
		return err
	}

	if hooks != nil && hooks.BeforeRender != nil {
		// 浅拷贝 vars 避免 BeforeRender 污染调用方复用的 VarMap。
		scopedVars := make(VarMap, len(vars)+4)
		for k, v := range vars {
			scopedVars[k] = v
		}
		if berr := hooks.BeforeRender(ctx, resolvedName, scopedVars, data); berr != nil {
			return berr
		}
		vars = scopedVars
	}

	if len(blockNames) > 0 {
		return tpl.ExecuteBlocksContext(ctx, w, blockNames, vars, data)
	}
	if blockName != "" {
		return tpl.ExecuteBlockContext(ctx, w, blockName, vars, data)
	}
	return tpl.ExecuteContext(ctx, w, vars, data)
}

// ThemeFallbackResolver 构造一个「主题覆盖优先、缺失自动回退默认模板」的 Resolve 钩子。
//
// 例：prefix="themes"，themeOf(ctx) 返回 "dark"，请求 "admin/card.html" 时，
// 若 Set 中存在 "themes/dark/admin/card.html" 则动态切换过去，否则自动回退 "admin/card.html"。
func (s *Set) ThemeFallbackResolver(prefix string, themeOf func(context.Context) string) func(context.Context, string) (RenderTarget, error) {
	cleanPrefix := strings.Trim(strings.TrimSpace(prefix), "/")
	return func(ctx context.Context, name string) (RenderTarget, error) {
		if themeOf == nil {
			return RenderTarget{TemplateName: name}, nil
		}
		theme := strings.Trim(strings.TrimSpace(themeOf(ctx)), "/")
		if theme == "" || strings.Contains(theme, "..") {
			return RenderTarget{TemplateName: name}, nil
		}
		cleanName := strings.TrimPrefix(path.Clean("/"+name), "/")
		var candidate string
		if cleanPrefix != "" {
			candidate = cleanPrefix + "/" + theme + "/" + cleanName
		} else {
			candidate = theme + "/" + cleanName
		}
		if _, err := s.GetTemplate(candidate); err == nil {
			return RenderTarget{TemplateName: candidate}, nil
		}
		return RenderTarget{TemplateName: name}, nil
	}
}

// ChainResolvers 按顺序串联多个 Resolve 钩子：后一个钩子接收前一个钩子产出的模板名，
// BlockName 由最后一次非空设置决定。
func ChainResolvers(resolvers ...func(context.Context, string) (RenderTarget, error)) func(context.Context, string) (RenderTarget, error) {
	return func(ctx context.Context, name string) (RenderTarget, error) {
		cur := RenderTarget{TemplateName: name}
		for _, fn := range resolvers {
			if fn == nil {
				continue
			}
			next, err := fn(ctx, cur.TemplateName)
			if err != nil {
				return RenderTarget{}, err
			}
			if next.TemplateName != "" {
				cur.TemplateName = next.TemplateName
			}
			if next.BlockName != "" {
				cur.BlockName = next.BlockName
			}
		}
		return cur, nil
	}
}
