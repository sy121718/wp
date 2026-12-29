// Package arcgallery 实现「弧面画廊」——卡片沿大圆弧排开，卡片自身随弧转向，
// 可拖动、松手吸附到最近位置（Motion Prompt #1-226 弧面画廊）。
//
// 排布由 CSS 表达：每张卡以弧心（卡片下方 radius 处）为枢轴旋转，旋转角 =
// （卡序号 - 当前位置）× 每步张角。中心卡在弧顶，两侧卡片沿弧张开并随转角下沉、上角外翻 ——
// 这就是「卡片本身也跟着弧弯」的来源，不需要任何 3D 或逐像素脚本。
//
// 「每步张角」「舞台头部留白」「舞台高度」由构建期算成样式变量；脚本只维护
// 「当前位置」与拖动中的小数偏移，不参与几何换算，因此断点与主题覆盖都不会让两者算岔。
//
// 无 JS（或脚本未就绪）时基态是横向滚动卡片行：内容全部可见、可滚动、逐卡可 Tab；
// 脚本就绪后给根节点加 data-ag-ready，CSS 才切到弧排，脚本再接管拖动与吸附。
package arcgallery

import (
	_ "embed"
	"fmt"
	"math"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.arcgallery"

// arcSpans 是弧面范围（整组卡片允许铺开的最大张角）的可选档位。
// 用固定档位而不是任意角度：检查器给出的是真实角度，构建期换算每步张角不用猜单位。
var arcSpans = map[string]float64{
	"60deg":  60,
	"90deg":  90,
	"120deg": 120,
	"150deg": 150,
	"180deg": 180,
}

const defaultArcSpan = "120deg"

// maxStepDeg 是相邻两张卡的最大张角。
//
// 每步张角取「最大弧度均分」与「按弧半径摊开卡片所需的张角」的较小者，再收到这里：
// 半径越小，相邻卡要在弧上挨着排开就需要越大张角，到 24° 左右已是明显的扇形。
const maxStepDeg = 24

// visibleDeg 是舞台高度估算考虑的可见转角。更远的卡片横向早已甩出舞台，
// 按它以外的角度算高度只会把舞台撑得离谱（裁切与两端淡出会把它们收掉）。
const visibleDeg = 45

// 布局默认值：几项 px 尺寸缺省时按这里换算（作者留空即用默认）。
const (
	defaultCardWidth = 260
	defaultGap       = 16
	defaultRadius    = 1100
)

// presetRatios 把面板选项翻译成 CSS aspect-ratio 值。
// 不提供「原图」：弧排要求卡片等高，图注与舞台高度都按固定比例预算，原图比例会让弧面参差。
var presetRatios = map[string]string{
	"1:1":  "1 / 1",
	"4:3":  "4 / 3",
	"16:9": "16 / 9",
	"3:4":  "3 / 4",
}

// ratioValues 是同一套档位的高 / 宽 比（用于从卡片宽度算卡片高度）。
var ratioValues = map[string]float64{
	"1:1":  1,
	"4:3":  3.0 / 4.0,
	"16:9": 9.0 / 16.0,
	"3:4":  4.0 / 3.0,
}

// Item 与 core.gallery 的图集项同形：URL 走媒体库（ct:"media"），Alt/Caption 是用户内容。
type Item struct {
	ID string `json:"id,omitempty" l10n:"-"`

	URL string `json:"url,omitempty" ct:"media" l10n:"-"`

	Alt string `json:"alt,omitempty" l10n:"plain"`

	Caption string `json:"caption,omitempty" l10n:"plain"`

	Link string `json:"link,omitempty" l10n:"-"`
}

type Props struct {
	// ItemsField 指向当前实体的图集字段（如 product.images）：填了就按字段渲染，
	// 手填 Items 只作编辑器里的占位预览。
	ItemsField string `json:"itemsField,omitempty" ct:"text,maxlen=64,sec=content,label=图集字段,help=填 product.images 这类字段路径时按当前实体图集渲染；留空用手填图片。" l10n:"-"`

	// Items 是用户内容，切片结构体不在 parseControls 的展开范围里，控件由编辑器
	// 的图集面板渲染（与 core.gallery / core.imagecarousel 同一处境）。
	Items []Item `json:"items,omitempty"`

	// Radius 是弧半径（必须 px）：越大弧面越平缓，越小卡片弯得越明显（可能互相叠压）。
	Radius string `json:"radius,omitempty" ct:"dimension,maxlen=30,sec=style,label=弧半径" l10n:"-"`

	// ArcSpan 是整组卡片允许铺开的最大张角。实际张角还受可读上限约束，
	// 因此卡片多时弧面会自然更平，不会硬凑到最大弧度。
	ArcSpan string `json:"arcSpan,omitempty" ct:"select,60deg=60°,90deg=90°,120deg=120°,150deg=150°,180deg=180°,default=120deg,sec=style,label=最大弧度,help=实际弧度还受可读张角限制：卡片越多、半径越小时弧面越平缓。" l10n:"-"`

	CardWidth string `json:"cardWidth,omitempty" ct:"dimension,maxlen=30,sec=style,label=卡片宽度" l10n:"-"`

	Gap string `json:"gap,omitempty" ct:"dimension,maxlen=20,sec=style,label=卡片间距" l10n:"-"`

	CardRadius string `json:"cardRadius,omitempty" ct:"dimension,maxlen=30,sec=style,label=卡片圆角" l10n:"-"`

	AspectRatio string `json:"aspectRatio,omitempty" ct:"select,1:1=1:1,4:3=4:3,16:9=16:9,3:4=3:4,default=4:3,sec=style,label=宽高比" l10n:"-"`

	// Autoplay 单位是秒：0 关闭；脚本读 data-ag-autoplay 后乘 1000 交给 setInterval。
	Autoplay float64 `json:"autoplay,omitempty" ct:"number,sec=content,label=自动播放间隔(秒)"`

	ShowArrows bool `json:"showArrows,omitempty" ct:"bool,sec=content,label=显示左右切换按钮"`

	// Label 是拖动区（可聚焦分组）的无障碍名称，属作者内容，不走界面取词。
	Label string `json:"label,omitempty" ct:"string,maxlen=60,sec=content,label=无障碍名称" l10n:"plain"`

	Advanced core.AdvancedProps `json:"advanced" ct:"group"`
}

var Widget = core.Atom[Props]{
	Spec: core.AtomSpec[Props]{
		TypeName:        Type,
		DisplayName:     "弧面画廊",
		Hint:            "卡片弧形排布，可拖动吸附",
		PaletteCategory: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"items": []any{
				map[string]any{"url": "/static/img/arc-sample-1.svg", "alt": "作品图 1", "caption": "第一件作品"},
				map[string]any{"url": "/static/img/arc-sample-2.svg", "alt": "作品图 2"},
				map[string]any{"url": "/static/img/arc-sample-3.svg", "alt": "作品图 3"},
				map[string]any{"url": "/static/img/arc-sample-4.svg", "alt": "作品图 4"},
				map[string]any{"url": "/static/img/arc-sample-5.svg", "alt": "作品图 5"},
			},
			"radius":      "1100px",
			"arcSpan":     defaultArcSpan,
			"cardWidth":   "260px",
			"gap":         "16px",
			"cardRadius":  "12px",
			"aspectRatio": "4:3",
			"autoplay":    0,
		},
		ContentKeys:   []string{"items"},
		ValidateExtra: validateExtra,
	},
}

// arcSpanDeg 把弧面档位换成度数；空值与未知值都回默认档（控件层已拒绝非法值）。
func arcSpanDeg(v string) float64 {
	if deg, ok := arcSpans[v]; ok {
		return deg
	}
	s := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(v)), "deg")
	if f, err := strconv.ParseFloat(s, 64); err == nil && f > 0 && f <= 180 {
		return f
	}
	return arcSpans[defaultArcSpan]
}

// pxOf 解析 px 长度用于几何换算；空值或非 px（vw / % 等）按默认值预算 ——
// 样式里仍用作者填的原值，只是构建期算不出精确像素时的兜底口径。
func pxOf(v string, def float64) float64 {
	s := strings.ToLower(strings.TrimSpace(v))
	if s == "" || !strings.HasSuffix(s, "px") {
		return def
	}
	f, err := strconv.ParseFloat(strings.TrimSuffix(s, "px"), 64)
	if err != nil || f <= 0 {
		return def
	}
	return f
}

// cssLength 返回样式里要落的值：空值用默认长度，非空原样保留（单位由作者决定）。
func cssLength(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

// layout 是构建期算出的弧排几何，以 px / 度表达，写进样式变量。
type layout struct {
	// step 是相邻卡片的张角（度）。
	step float64

	// top 是舞台给「小角度时卡片上角外翻」预留的头部空间。
	top float64

	// stage 是就绪态舞台高度：头部留白 + 卡片高 + 两端下沉与投影余量。
	stage float64

	// pitch 是拖动换算基准：相邻卡中心在中线附近的水平距（px / 张）。
	pitch float64
}

// cornerDeltaY 返回卡片绕枢轴旋转 deg 度后，某个角点相对未旋转位置的纵向位移。
//
// 枢轴在卡片中线下方 radius 处（屏幕坐标 y 向下）。卡片宽 w、高 h：
// 四角相对枢轴分别是 (±w/2, -(h+radius)) 与 (±w/2, -radius)，顺时针旋转 deg 后
// y' = x·sinθ + y·cosθ，位移 = y' - y。返回四角中的最小与最大位移 ——
// 最小（负）表示有角点向上翻出，最大表示有角点向下沉。
func cornerDeltaY(deg, cardW, cardH, radius float64) (up, down float64) {
	rad := deg * math.Pi / 180
	cos, sin := math.Cos(rad), math.Sin(rad)
	half := cardW / 2
	deltas := [4]float64{
		(cardH+radius)*(1-cos) - half*sin, // 左上
		(cardH+radius)*(1-cos) + half*sin, // 右上
		radius*(1-cos) - half*sin,         // 左下
		radius*(1-cos) + half*sin,         // 右下
	}
	up, down = deltas[0], deltas[0]
	for _, d := range deltas[1:] {
		up = math.Min(up, d)
		down = math.Max(down, d)
	}
	return up, down
}

func layoutOf(p *Props, n int) layout {
	l := layout{}

	cardW := pxOf(p.CardWidth, defaultCardWidth)
	radius := pxOf(p.Radius, defaultRadius)
	factor, ok := ratioValues[p.AspectRatio]
	if !ok {
		factor = ratioValues["4:3"]
	}
	cardH := math.Round(cardW * factor)

	if n > 1 {
		// 弧上相邻两张卡中心挨着排开所需的张角：弦长 = cardWidth + gap = 2·Rc·sin(θ/2)，
		// Rc 取卡片中线到枢轴的距离（与舞台高度、拖动换算用的是同一个半径口径）。
		chord := cardW + pxOf(p.Gap, defaultGap)
		rc := radius + cardH/2
		needStep := float64(maxStepDeg)
		if rc > 0 && chord < 2*rc {
			needStep = 2 * math.Asin(chord/(2*rc)) * 180 / math.Pi
			if needStep > float64(maxStepDeg) {
				needStep = float64(maxStepDeg)
			}
		}
		l.step = math.Min(arcSpanDeg(p.ArcSpan)/float64(n-1), needStep)
	}

	// 采样 [0, 可见转角]：小角度时上角先外翻到最大，大角度时下角沉到最低。
	half := l.step * float64(n-1) / 2
	if half > visibleDeg {
		half = visibleDeg
	}
	const sample = 0.5
	upMax, downMax := 0.0, 0.0
	for i := 0; i <= int(math.Ceil(half/sample)); i++ {
		deg := math.Min(float64(i)*sample, half)
		up, down := cornerDeltaY(deg, cardW, cardH, radius)
		upMax = math.Max(upMax, -up)
		downMax = math.Max(downMax, down)
	}
	// 头部留白兼顾弧面上角外翻与悬浮跳出放大空间，底部多给投影余量，避免裁切。
	popHeadroom := math.Max(44, math.Ceil(cardH*0.12)+24)
	l.top = math.Ceil(upMax) + popHeadroom
	l.stage = l.top + math.Ceil(cardH+downMax) + 24

	// 相邻卡中心在中线上的水平距 ≈ 弦长 2·(R + h/2)·sin(θ/2)；单卡时退到卡宽 + 间距。
	if l.step > 0 {
		l.pitch = math.Round(2 * (radius + cardH/2) * math.Sin(l.step*math.Pi/360))
	}
	if l.pitch < 24 {
		l.pitch = math.Round(cardW) + pxOf(p.Gap, defaultGap)
	}
	return l
}

func formatNum(f float64) string {
	return strconv.FormatFloat(math.Round(f*1000)/1000, 'f', -1, 64)
}

func validateExtra(p *Props, nodeID string) error {
	if len(p.Items) == 0 {
		return fmt.Errorf("%w: 弧面画廊至少需要一张图片", core.ErrIncompleteNode)
	}
	for i := range p.Items {
		it := &p.Items[i]
		n := i + 1
		// 媒体字段允许存相对路径（/storage/...）：这里只拒绝会破坏 href/src 的值。
		if it.URL == "" || !core.IsSafeURL(it.URL) {
			return fmt.Errorf("第 %d 张图片地址无效: %q", n, it.URL)
		}
		if it.Link != "" && !core.IsSafeURL(it.Link) {
			return fmt.Errorf("第 %d 张图片链接无效: %q", n, it.Link)
		}
		if len([]rune(it.Alt)) > 200 {
			return fmt.Errorf("第 %d 张图片的替代文字过长（上限 200 字符）", n)
		}
		if len([]rune(it.Caption)) > 200 {
			return fmt.Errorf("第 %d 张图片的说明文字过长（上限 200 字符）", n)
		}
	}

	for _, c := range []struct{ name, val string }{
		{"弧半径", p.Radius},
		{"卡片宽度", p.CardWidth},
		{"卡片间距", p.Gap},
		{"卡片圆角", p.CardRadius},
	} {
		if c.val != "" && !core.IsSafeCSSValue(c.val) {
			return fmt.Errorf("无效的%s: %q", c.name, c.val)
		}
	}
	if radius := strings.TrimSpace(p.Radius); radius != "" {
		// 弧半径必须 px：构建期按它算舞台高度与头部留白，vw/% 算不出确定值。
		if !strings.HasSuffix(strings.ToLower(radius), "px") {
			return fmt.Errorf("弧半径必须是 px 长度（构建期按它算弧排几何）: %q", p.Radius)
		}
		if pxOf(radius, 0) <= 0 {
			return fmt.Errorf("弧半径必须是正数: %q", p.Radius)
		}
	}

	if p.AspectRatio != "" {
		if _, ok := presetRatios[p.AspectRatio]; !ok {
			return fmt.Errorf("无效的宽高比: %q", p.AspectRatio)
		}
	}

	if p.Autoplay != 0 && (p.Autoplay < 1 || p.Autoplay > 60) {
		return fmt.Errorf("自动播放间隔需为 0（关闭）或 1~60 秒: %v", p.Autoplay)
	}
	return nil
}

//go:embed arcgallery.css
var arcgalleryCSS string

//go:embed arcgallery.html
var arcgalleryTemplate string

//go:embed assets/enhance.js
var enhanceJS string

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	// 无内容不产出基底：渲染端同样省略，不给一个不输出的节点留样式。
	if len(p.Items) == 0 {
		return
	}
	sel := "." + core.NodeClass(id)
	l := layoutOf(p, len(p.Items))

	ratio := p.AspectRatio
	if _, ok := ratioValues[ratio]; !ok {
		ratio = "4:3"
	}

	// 变量只在 CSS 里以 {{name}} 使用；未在样式源使用的变量会让 ApplyComponentCSSTmpl 直接报错。
	vars := map[string]string{
		"cardWidth":  cssLength(p.CardWidth, "260px"),
		"gap":        cssLength(p.Gap, "16px"),
		"radius":     cssLength(p.Radius, "1100px"),
		"cardRadius": cssLength(p.CardRadius, "12px"),
		"ratio":      presetRatios[ratio],
		"step":       formatNum(l.step),
		"top":        formatNum(l.top) + "px",
		"stageH":     formatNum(l.stage) + "px",
		"pitch":      formatNum(l.pitch) + "px",
		"arrows":     core.BoolVar(p.ShowArrows),
	}
	if err := core.ApplyComponentCSSTmpl(b, sel, arcgalleryCSS, vars); err != nil {
		core.ReportCSSCompileFailure("arcgallery", err)
	}
}

func init() {
	core.Register(Widget, nodeViewOf, core.MotionParts{"image": "sky-ag-img", "caption": "sky-ag-cap"})
	core.RegisterTemplate("arcgallery", arcgalleryTemplate)

	// 自有脚本：Feats 只认 data-arcgallery，页面上不会与其他组件的增强互相命中。
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:           []string{"initArcGalleries"},
		Feats:         []string{"data-arcgallery"},
		Source:        enhanceJS,
		DeferViewport: true,
	})
}
