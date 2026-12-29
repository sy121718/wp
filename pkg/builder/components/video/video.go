package video

import (
	_ "embed"
	"fmt"
	"net/url"
	"path"
	"strings"

	"go_wp/pkg/builder/core"
)

//go:embed assets/enhance.js
var enhanceJS string

const Type = "core.video"

func init() {
	core.Register(&Component{}, nodeViewOf, core.MotionParts{"image": "sky-video-poster"})
	core.RegisterTemplate("video", videoTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initVideoFacades", "initVideoLightboxes", "initVideoAmbientToggles"},
		Feats:         []string{"data-video-embed", "data-video-lightbox", "data-video-ambient-toggle"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}

type Component struct{}

func (c *Component) Type() string { return Type }

func (c *Component) PropsSpec() any { return &Props{} }

func (c *Component) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:     Type,
		Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"url":      "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
			"controls": true,
		},
		DisplayName: "视频",
		Hint:        "外链嵌入/本地 MP4",
	}
}

// mediaExtensions 是浏览器能直接播放的视频容器后缀。
var mediaExtensions = map[string]bool{
	".mp4": true, ".webm": true, ".ogv": true, ".ogg": true, ".mov": true, ".m4v": true,
}

type Props struct {
	URL string `json:"url,omitempty" ct:"media,sec=content,label=视频地址" l10n:"-"`

	Poster string `json:"poster,omitempty" ct:"media,sec=content,label=封面图" l10n:"-"`

	LazyFacade bool `json:"lazyFacade,omitempty" ct:"bool,sec=content,label=封面点击加载"`

	Lightbox bool `json:"lightbox,omitempty" ct:"bool,sec=content,label=点击全屏灯箱播放"`

	Autoplay bool `json:"autoplay,omitempty" ct:"bool,sec=content,label=自动播放"`

	Loop bool `json:"loop,omitempty" ct:"bool,sec=content,label=循环播放"`

	Muted bool `json:"muted,omitempty" ct:"bool,sec=content,label=静音"`

	// Controls 是指针：历史文档缺该字段时按开启处理（见 ControlsOrDefault），
	// 不能拿 bool 零值把播放控件关掉。
	Controls *bool `json:"controls,omitempty" ct:"bool,sec=content,label=播放控件"`

	CaptionsSrc string `json:"captionsSrc,omitempty" ct:"media,sec=content,label=字幕文件(VTT)" l10n:"-"`

	CaptionsLabel string `json:"captionsLabel,omitempty" ct:"text,maxlen=40,sec=content,label=字幕名称" l10n:"text"`

	CaptionsLang string `json:"captionsLang,omitempty" ct:"text,maxlen=20,sec=content,label=字幕语言" l10n:"-"`

	Preload string `json:"preload,omitempty" ct:"select,metadata=元数据,auto=全部预加载,none=不预加载,default=metadata,sec=content,label=预加载" l10n:"-"`

	Align string `json:"align,omitempty" ct:"select,left=左对齐,center=居中,right=右对齐,default=center,sec=style,label=对齐" l10n:"-"`

	AspectRatio string `json:"aspectRatio,omitempty" ct:"select,=16:9(默认),9/16=9:16竖屏短视频,4/3=4:3标准,1/1=1:1方形,21/9=21:9超宽银幕,sec=style,label=画面宽高比" l10n:"-"`

	Radius string `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=style,label=画面圆角" l10n:"-"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

// ControlsOrDefault 报告是否输出播放控件：缺省开启，显式 false 才关闭。
//
// 旧文档没有 controls 字段时，早期版本只能靠组件库默认值兜底；构建侧
// 自己必须把这个缺省写死，否则默认值调整或内容键排除都会让视频变成
// 无法播放的静音画面。
func (p *Props) ControlsOrDefault() bool {
	if p == nil || p.Controls == nil {
		return true
	}
	return *p.Controls
}

func (c *Component) Validate(node *core.Node, ids map[string]bool) (err error) {
	if err = core.ValidateNodeID(node.ID, node.Name, ids); err != nil {
		return err
	}
	if len(node.Children) > 0 {
		return fmt.Errorf("节点 %s: 视频为原子组件，不允许子节点", node.ID)
	}
	p, derr := core.DecodeProps[Props](node.Props)
	if derr != nil {
		return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, derr)
	}
	if strings.TrimSpace(p.URL) == "" {
		return fmt.Errorf("节点 %s: 请选择视频文件或填写视频地址", node.ID)
	}
	if !core.IsSafeURL(p.URL) {
		return fmt.Errorf("节点 %s: 视频地址必须以 https:// 或站内路径 / 开头，且不能使用 javascript:/data: 等协议: %q", node.ID, p.URL)
	}
	if err = validateMediaTarget(node.ID, p.URL); err != nil {
		return err
	}
	if poster := strings.TrimSpace(p.Poster); poster != "" && !core.IsSafeURL(poster) {
		return fmt.Errorf("节点 %s: 封面图地址含危险协议: %q", node.ID, p.Poster)
	}
	if src := strings.TrimSpace(p.CaptionsSrc); src != "" && !core.IsSafeURL(src) {
		return fmt.Errorf("节点 %s: 字幕文件地址含危险协议: %q", node.ID, p.CaptionsSrc)
	}
	if p.Radius != "" && !core.IsSafeCSSValue(p.Radius) {
		return fmt.Errorf("节点 %s: 无效的画面圆角: %q", node.ID, p.Radius)
	}
	if adv := core.AdvancedOf(&p); adv != nil {
		if err = core.ValidateAdvanced(adv, node.ID, ids); err != nil {
			return err
		}
	}
	if err = core.ValidateSpec(&p, node.ID); err != nil {
		return err
	}
	return nil
}

// validateMediaTarget 要求地址要么是可归一化的平台视频页，要么是浏览器能播的视频文件。
// 非媒体扩展名的 http(s) 链接不能静默降级成 <video>（页面会得到一块黑色空框）。
func validateMediaTarget(nodeID, raw string) error {
	raw = strings.TrimSpace(raw)
	if _, ok := embedURL(raw); ok {
		return nil
	}
	if host, ok := platformHost(raw); ok {
		return fmt.Errorf("节点 %s: %s 链接必须是 https 且指向单个视频（支持 watch?v=、shorts、live、embed、youtu.be/<id> 与 vimeo.com/<id>、channels/groups/album 视频页）: %q", nodeID, platformName(host), raw)
	}
	if !hasMediaExtension(raw) {
		return fmt.Errorf("节点 %s: 视频地址不是可播放的视频文件（支持 .mp4/.webm/.ogv/.ogg/.mov/.m4v），也不是可嵌入的 YouTube/Vimeo 视频页: %q", nodeID, raw)
	}
	return nil
}

func hasMediaExtension(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return mediaExtensions[strings.ToLower(path.Ext(u.Path))]
}

// embedURL 把平台视频页归一成播放器地址；白名单内的 https 播放器地址原样透传。
func embedURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if id, ok := youtubeEmbedID(raw); ok {
		return "https://www.youtube.com/embed/" + id, true
	}
	if id, ok := vimeoEmbedID(raw); ok {
		return "https://player.vimeo.com/video/" + id, true
	}
	// 只有已经指向播放器/播放列表的地址才透传：普通视频页必须走上方的归一，
	// 否则 vimeo.com/showcase 这类页面会被当成可播放 iframe 塞进页面。
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host == "player.vimeo.com" {
		return raw, true
	}
	if (host == "youtube.com" || strings.HasSuffix(host, ".youtube.com")) && strings.EqualFold(u.Path, "/playlist") {
		return raw, true
	}
	return "", false
}

// embedPlayURL 为嵌入播放器地址追加 autoplay=1，供封面点击激活时直接起播。
func embedPlayURL(embedSrc string) string {
	if embedSrc == "" {
		return ""
	}
	if strings.Contains(embedSrc, "autoplay=") {
		return embedSrc
	}
	if strings.Contains(embedSrc, "?") {
		return embedSrc + "&autoplay=1"
	}
	return embedSrc + "?autoplay=1"
}

// youtubePosterURL 提取 YouTube 默认高清封面地址，未命中时返回空串。
func youtubePosterURL(raw string) string {
	if id, ok := youtubeEmbedID(raw); ok {
		return "https://i.ytimg.com/vi/" + id + "/hqdefault.jpg"
	}
	return ""
}

// youtubeEmbedID 归一单个视频页：watch?v=、embed/、shorts/、live/ 与 youtu.be/<id>。
func youtubeEmbedID(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	segments := pathSegments(u.Path)
	switch {
	case host == "youtu.be" || strings.HasSuffix(host, ".youtu.be"):
		if len(segments) >= 1 && validVideoID(segments[0]) {
			return segments[0], true
		}
	case host == "youtube.com" || strings.HasSuffix(host, ".youtube.com"):
		if len(segments) == 0 {
			return "", false
		}
		switch strings.ToLower(segments[0]) {
		case "watch":
			if id := u.Query().Get("v"); validVideoID(id) {
				return id, true
			}
		case "embed", "shorts", "live":
			if len(segments) >= 2 && validVideoID(segments[1]) {
				return segments[1], true
			}
		}
	}
	return "", false
}

// vimeoEmbedID 归一 vimeo.com 的单视频页：/<id>、video(s)/<id>、channels|groups/<name>/<id>。
// player.vimeo.com 的播放器地址走白名单透传，不在这里改写。
func vimeoEmbedID(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host != "vimeo.com" && !strings.HasSuffix(host, ".vimeo.com") {
		return "", false
	}
	if strings.HasPrefix(host, "player.") {
		return "", false
	}
	segments := pathSegments(u.Path)
	if len(segments) == 0 {
		return "", false
	}
	if len(segments) == 1 && digitsOnly(segments[0]) {
		return segments[0], true
	}
	for i := 0; i+1 < len(segments); i++ {
		if (strings.EqualFold(segments[i], "video") || strings.EqualFold(segments[i], "videos")) && digitsOnly(segments[i+1]) {
			return segments[i+1], true
		}
	}
	if len(segments) >= 3 && isVimeoListing(segments[0]) && digitsOnly(segments[len(segments)-1]) {
		return segments[len(segments)-1], true
	}
	return "", false
}

// platformHost 识别白名单平台上的任意地址，用来把「链接写法不对」与「不是视频地址」区分开。
// isVimeoListing 判断首段是否是「合集/分组/点播」这类带 <id> 尾段的视频列表路径。
func isVimeoListing(segment string) bool {
	switch strings.ToLower(segment) {
	case "channels", "groups", "ondemand", "showcase":
		return true
	}
	return false
}

func platformHost(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || !embedHostAllowed(host) {
		return "", false
	}
	return host, true
}

func platformName(host string) string {
	switch {
	case host == "youtu.be" || strings.HasSuffix(host, "youtu.be") || strings.HasSuffix(host, "youtube.com"):
		return "YouTube"
	case strings.HasSuffix(host, "vimeo.com"):
		return "Vimeo"
	}
	return host
}

func pathSegments(p string) []string {
	parts := strings.Split(p, "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func digitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func validVideoID(id string) bool {
	if len(id) < 6 {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

func embedHostAllowed(host string) bool {
	host = strings.ToLower(host)
	for _, allowed := range []string{"youtube.com", "youtu.be", "vimeo.com", "player.vimeo.com"} {
		if host == allowed || strings.HasSuffix(host, "."+allowed) {
			return true
		}
	}
	return false
}

//go:embed video.css
var videoCSS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)

	alignDecls := "margin-left: auto; margin-right: auto"
	switch p.Align {
	case "left":
		alignDecls = "margin-left: 0; margin-right: auto"
	case "right":
		alignDecls = "margin-left: auto; margin-right: 0"
	}

	customRatio := ""
	switch p.AspectRatio {
	case "9/16":
		customRatio = "9 / 16"
	case "4/3":
		customRatio = "4 / 3"
	case "1/1":
		customRatio = "1 / 1"
	case "21/9":
		customRatio = "21 / 9"
	}

	poster := strings.TrimSpace(p.Poster)
	_, isEmbed := embedURL(p.URL)
	if isEmbed && poster == "" && p.LazyFacade {
		poster = youtubePosterURL(p.URL)
	}

	vars := map[string]string{
		"align_decls":  alignDecls,
		"custom_ratio": customRatio,
		"radius":       strings.TrimSpace(p.Radius),
		"isFacade":     core.BoolVar((isEmbed && poster != "") || p.Lightbox),
		"isLightbox":   core.BoolVar(p.Lightbox),
		"isAmbient":    core.BoolVar(!isEmbed && !p.Lightbox && p.Autoplay && p.Loop && !p.ControlsOrDefault()),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, videoCSS, vars); err != nil {

		core.ReportCSSCompileFailure("video", err)
	}
}

//go:embed video.html
var videoTemplate string
