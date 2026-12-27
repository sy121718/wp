package reference

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"go_wp/pkg/httpclient"
)

// 限制同时在内存中解码的双端截图任务数，和账户的工作台任务数相互独立。
var slots = make(chan struct{}, 2)

// 普通参考页未连接本机扩展时只读原始 HTML，不启动服务端浏览器，也不获取页面脚本。
func inspect(ctx context.Context, client *httpclient.Client, raw string) (*Outline, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	source, err := pageSource(ctx, client, raw)
	if err != nil {
		return nil, err
	}
	out, err := parseOutline(bytes.NewReader(source))
	if err != nil {
		return nil, err
	}
	out.Mode = "static"
	out.Limit = "未获得本机浏览器的布局结果，仅提取静态结构。请按需附上公开页面截图。"
	if renderer(ctx) == nil {
		return out, nil
	}
	base, err := captureBase(raw)
	if err != nil {
		return out, nil
	}
	a, err := openArchive(base, source)
	if err != nil {
		return out, nil
	}
	view, _, err := a.document(ctx, client, "")
	if err != nil {
		return out, nil
	}
	sample, err := measure(ctx, a, a, view, view)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return out, nil
	}
	out.Mode = "browser"
	out.Limit = "本机离线测量，只读取页面结构与已声明的折叠内容。网页脚本、接口、跨域资源和跳转均已禁用。"
	for _, s := range sample.Sections {
		add := func(entries *[]string, l Layout) {
			if l.Width > 0 && len(*entries) < 18 {
				*entries = append(*entries, clipped(fmt.Sprintf("%s %d,%d %dx%d columns=%d %s %dpx %s", s.Kind, l.X, l.Y, l.Width, l.Height, l.Columns, l.Color, l.FontSize, l.FontFamily), 210))
			}
		}
		add(&out.Layout, s.Desktop)
		add(&out.MobileLayout, s.Mobile)
		for _, item := range s.FAQ {
			if len(out.Interactions) >= 6 {
				break
			}
			out.Interactions = append(out.Interactions, clipped(item.Question+" → "+item.Answer, 220))
		}
	}
	return out, nil
}
