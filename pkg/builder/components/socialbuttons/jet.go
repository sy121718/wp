package socialbuttons

import (
	"strings"

	"go_wp/pkg/builder/core"
)

func CompileCSS(id string, p *Props, b *core.CSSBuckets) {
	compileCSS(id, p, b)
}

type ItemView struct {
	Platform string

	// Label 是可访问名称（品牌专有名，按官方写法给大小写）。
	Label string

	URL string

	// HasURL 为假时渲染成不可点的图标：空链接不写成 href=""，
	// 否则点一下会跳回当前页并丢掉未保存草稿。
	HasURL bool

	SVGContent string

	HasIcon bool

	Initial string
}

// platformLabels 是平台的官方写法。缺省时按首字母大写兜底。
var platformLabels = map[string]string{
	"facebook": "Facebook", "x": "X", "instagram": "Instagram",
	"youtube": "YouTube", "tiktok": "TikTok", "telegram": "Telegram",
	"whatsapp": "WhatsApp", "pinterest": "Pinterest", "linkedin": "LinkedIn",
	"threads": "Threads", "vimeo": "Vimeo", "flickr": "Flickr",
	"github": "GitHub", "dribbble": "Dribbble", "behance": "Behance",
	"soundcloud": "SoundCloud", "spotify": "Spotify", "snapchat": "Snapchat",
	"discord": "Discord", "tumblr": "Tumblr", "viber": "Viber",
	"vk": "VK", "bluesky": "Bluesky",
	"reddit": "Reddit", "medium": "Medium", "twitch": "Twitch",
	"mastodon": "Mastodon", "line": "LINE", "email": "Email",
	"wechat": "微信", "weibo": "微博", "xiaohongshu": "小红书",
}

type View struct {
	Color string

	Items []ItemView
}

func BuildView(p *Props) View {
	color := p.Color
	if color == "" {
		color = ColorBrand
	}
	items := make([]ItemView, 0, len(p.Items))
	for _, it := range p.Items {
		iv := ItemView{
			Platform: it.Platform,
			URL:      strings.TrimSpace(it.URL),
			Label:    platformLabels[it.Platform],
		}
		if iv.Label == "" {
			iv.Label = it.Platform
		}
		iv.HasURL = iv.URL != ""
		if svg, ok := platformIcons[it.Platform]; ok {
			iv.HasIcon = true
			iv.SVGContent = svg
		} else if runes := []rune(it.Platform); len(runes) > 0 {
			// 没有 SVG 的平台用首字母兜底：品牌色照常生效，不再把平台判成非法。
			iv.Initial = strings.ToUpper(string(runes[0]))
		}
		items = append(items, iv)
	}
	return View{Color: string(color), Items: items}
}

func nodeViewOf(node *core.Node, topLevel bool, ctx *core.RenderContext) (*core.NodeView, error) {
	return core.AtomViewOf(node, topLevel, ctx, Type, "socialbuttons", CompileCSS, BuildView)
}
