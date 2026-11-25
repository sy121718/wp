package container

import (
	_ "embed"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"regexp"
	"strconv"
	"strings"

	"go_wp/pkg/builder/core"
)

const Type = "core.container"

const (
	EngineFlex = "flex"
	EngineGrid = "grid"
)

var (
	nodeIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

var allowedContainerTags = map[string]bool{
	"div": true, "section": true, "article": true, "aside": true,
	"nav": true, "header": true, "footer": true, "main": true,
}

var justifyMap = map[string]string{

	"flex-start": "flex-start", "center": "center", "flex-end": "flex-end",
	"space-between": "space-between", "space-around": "space-around", "space-evenly": "space-evenly",

	"start": "flex-start", "end": "flex-end",
	"between": "space-between", "around": "space-around", "evenly": "space-evenly",
}

var alignMap = map[string]string{
	"stretch": "stretch", "center": "center", "baseline": "baseline",
	"flex-start": "flex-start", "flex-end": "flex-end",
	"start": "flex-start", "end": "flex-end",
}

var allowedFlexDirection = map[string]bool{
	"row": true, "row-reverse": true, "column": true, "column-reverse": true,
}

var allowedOverflow = map[string]bool{
	"visible": true, "hidden": true, "scroll": true, "auto": true,
}

var allowedBorderStyle = map[string]bool{
	"solid": true, "dashed": true, "dotted": true, "double": true,
}

var shadowLevels = map[string]string{
	"sm": "0 1px 3px rgba(0,0,0,0.12)",
	"md": "0 4px 12px rgba(0,0,0,0.12)",
	"lg": "0 10px 28px rgba(0,0,0,0.16)",
	"xl": "0 20px 48px rgba(0,0,0,0.2)",
}

type Responsive struct {
	Desktop string `json:"desktop,omitempty"`
	Tablet  string `json:"tablet,omitempty"`
	Mobile  string `json:"mobile,omitempty"`
}

// UnmarshalJSON 兼容旧文档的三种形状：字符串、对象、以及 wrap 曾经使用的布尔值。
// 新文档一律写三端对象；旧数据不被就地改写，只在反序列化时归一。
func (r *Responsive) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "null" {
		return nil
	}
	switch raw[0] {
	case '{':
		type plain Responsive
		var p plain
		if err := json.Unmarshal(data, &p); err != nil {
			return err
		}
		*r = Responsive(p)
		return nil
	case '"':
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		r.Desktop = s
		return nil
	case 't', 'f':
		// 布尔只出现在 wrap 的旧数据：true 即换行，false 即不换行（空值）。
		var b bool
		if err := json.Unmarshal(data, &b); err != nil {
			return err
		}
		if b {
			r.Desktop = "wrap"
		}
		return nil
	}
	return nil
}

type ResponsiveInt struct {
	Desktop int `json:"desktop,omitempty"`
	Tablet  int `json:"tablet,omitempty"`
	Mobile  int `json:"mobile,omitempty"`
}

// ResponsiveSlides 三端轮播图集。旧文档是裸数组（只有桌面一套），
// 反序列化时归一到 Desktop；某端为空则按 respSlidesPick 继承。
type ResponsiveSlides struct {
	Desktop []string `json:"desktop,omitempty"`
	Tablet  []string `json:"tablet,omitempty"`
	Mobile  []string `json:"mobile,omitempty"`
}

func (r *ResponsiveSlides) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "null" {
		return nil
	}
	if raw[0] == '[' {
		var list []string
		if err := json.Unmarshal(data, &list); err != nil {
			return err
		}
		r.Desktop = list
		return nil
	}
	type plain ResponsiveSlides
	var p plain
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	*r = ResponsiveSlides(p)
	return nil
}

// bgTypes 是背景类型的合法集合。
var bgTypes = map[string]bool{
	"": true, "none": true, "gradient": true, "pattern": true, "image": true, "slides": true, "video": true,
}

// patternOptions 与编辑器里的图案选项保持一致（删掉带标签的展示名）。
var patternOptions = map[string]bool{
	"": true, "dots": true, "grid": true, "overlay": true,
	"diagonal-stripes": true, "diagonal-lines": true,
	"vertical-stripes": true, "horizontal-stripes": true,
	"zigzag": true, "checkerboard": true, "triangles": true, "diamond": true,
	"crosses": true, "plus": true, "squares": true, "circles": true,
	"polka": true, "ripple": true, "bricks": true, "rain": true, "honeycomb": true,
}

// respPick 取某一端的有效值：本端 → 桌面 → 三端里恰好只有一个非空时取它。
func respPick(r Responsive, device string) string {
	var own string
	switch device {
	case "tablet":
		own = r.Tablet
	case "mobile":
		own = r.Mobile
	default:
		own = r.Desktop
	}
	if own != "" {
		return own
	}
	if r.Desktop != "" {
		return r.Desktop
	}
	nonEmpty, only := 0, ""
	for _, v := range []string{r.Desktop, r.Tablet, r.Mobile} {
		if v != "" {
			nonEmpty++
			only = v
		}
	}
	if nonEmpty == 1 {
		return only
	}
	return ""
}

// respSlidesPick 与 respPick 相同，但作用于图集（按长度判断非空）。
func respSlidesPick(r ResponsiveSlides, device string) []string {
	var own []string
	switch device {
	case "tablet":
		own = r.Tablet
	case "mobile":
		own = r.Mobile
	default:
		own = r.Desktop
	}
	if len(own) > 0 {
		return own
	}
	if len(r.Desktop) > 0 {
		return r.Desktop
	}
	nonEmpty, only := 0, []string(nil)
	for _, v := range [][]string{r.Desktop, r.Tablet, r.Mobile} {
		if len(v) > 0 {
			nonEmpty++
			only = v
		}
	}
	if nonEmpty == 1 {
		return only
	}
	return nil
}

// bgTypeOf 返回某端实际生效的背景类型：显式类型优先；否则按旧优先级推断。
func bgTypeOf(p *Props, device string) string {
	if t := respPick(p.Visual.BgType, device); t != "" {
		return t
	}
	if len(respSlidesPick(p.Visual.BgSlides, device)) > 0 {
		return "slides"
	}
	if respPick(p.Visual.BgGradient, device) != "" {
		return "gradient"
	}
	if respPick(p.Visual.BgImage, device) != "" {
		return "image"
	}
	if respPick(p.Visual.Pattern, device) != "" {
		return "pattern"
	}
	return ""
}

// bgTypeEffective 在类型之外再核对该类型所需的资源；缺资源视为无。
func bgTypeEffective(p *Props, device string) string {
	switch t := bgTypeOf(p, device); t {
	case "image":
		if respPick(p.Visual.BgImage, device) == "" {
			return ""
		}
		return t
	case "slides":
		if len(respSlidesPick(p.Visual.BgSlides, device)) == 0 {
			return ""
		}
		return t
	case "video":
		if respPick(p.Visual.BgVideo, device) == "" {
			return ""
		}
		return t
	case "gradient":
		if respPick(p.Visual.BgGradient, device) == "" {
			return ""
		}
		return t
	case "pattern":
		if respPick(p.Visual.Pattern, device) == "" {
			return ""
		}
		return t
	}
	return ""
}

// bgDevices 固定三端顺序，避免各处手写 desktop/tablet/mobile。
var bgDevices = []struct {
	Key    string
	Suffix string
}{
	{"desktop", "Desktop"},
	{"tablet", "Tablet"},
	{"mobile", "Mobile"},
}

// bgUsesCSSImage 判断图片类型是否必须走 CSS 背景（平铺/固定附着/自定义尺寸）。
func bgUsesCSSImage(p *Props) bool {
	return p.Visual.BgRepeat != "" && p.Visual.BgRepeat != "default" ||
		p.Visual.BgAttachment == "fixed" ||
		p.Visual.BgSize == "custom"
}

// bgLayerSignature 返回某端背景图层的签名（图片/轮播/视频）；渐变/图案/无返回空。
// 三端签名相同说明是继承同一套素材，只需渲染一层。
func bgLayerSignature(p *Props, device string) string {
	switch bgTypeEffective(p, device) {
	case "image":
		if bgUsesCSSImage(p) {
			return ""
		}
		return "image|" + respPick(p.Visual.BgImage, device)
	case "slides":
		return "slides|" + strings.Join(respSlidesPick(p.Visual.BgSlides, device), "\x00")
	case "video":
		return "video|" + respPick(p.Visual.BgVideo, device) + "|" + respPick(p.Visual.BgVideoPoster, device)
	}
	return ""
}

// bgDeviceHasLayer 判断某端是否需要独立图层：有内容且与桌面签名不同（桌面本身有就渲染）。
func bgDeviceHasLayer(p *Props, device string) bool {
	sig := bgLayerSignature(p, device)
	if sig == "" {
		return false
	}
	if device == "desktop" {
		return true
	}
	return sig != bgLayerSignature(p, "desktop")
}

// bgCSSSignature 是「不需要图层」的背景（渐变/图案/CSS 图片）的签名。
// 平板/手机与桌面签名相同就不必重复输出声明，基础规则已经覆盖。
func bgCSSSignature(p *Props, device string) string {
	switch bgTypeEffective(p, device) {
	case "gradient":
		return "gradient|" + respPick(p.Visual.BgGradient, device)
	case "pattern":
		return "pattern|" + respPick(p.Visual.Pattern, device) + "|" + p.Visual.PatternColor
	case "image":
		if bgUsesCSSImage(p) {
			return "cssimage|" + respPick(p.Visual.BgImage, device)
		}
	}
	return ""
}

type Props struct {
	Tag    string      `json:"tag" ct:"select,div=div（容器）,section=section（区块）,article=article（文章）,aside=aside（侧栏）,nav=nav（导航）,header=header（页头）,footer=footer（页脚）,main=main（主体）,sec=content,label=语义标签"`
	Layout LayoutProps `json:"layout"`

	Box BoxProps `json:"box" ct:"group"`

	Visual      VisualProps           `json:"visual" ct:"group"`
	Interaction core.InteractionProps `json:"interaction"`

	Position PositionProps `json:"position,omitempty" ct:"group"`

	StyleEx StyleExProps `json:"styleEx,omitempty" ct:"group"`
}

type PositionProps struct {
	Type string `json:"type,omitempty" ct:"select,static=默认,relative=相对,absolute=绝对,sticky=粘性,drawer=抽屉,sec=layout,label=定位方式"`

	Top    string `json:"top,omitempty" ct:"dimension,maxlen=20,sec=layout,label=上偏移"`
	Right  string `json:"right,omitempty" ct:"dimension,maxlen=20,sec=layout,label=右偏移"`
	Bottom string `json:"bottom,omitempty" ct:"dimension,maxlen=20,sec=layout,label=下偏移"`
	Left   string `json:"left,omitempty" ct:"dimension,maxlen=20,sec=layout,label=左偏移"`

	DrawerSide string `json:"drawerSide,omitempty" ct:"select,left=左侧,right=右侧,bottom=底部,sec=layout,label=抽屉方向"`

	DrawerOverlay bool `json:"drawerOverlay,omitempty" ct:"bool,sec=layout,label=抽屉遮罩"`

	DrawerTriggerID string `json:"drawerTriggerId,omitempty" ct:"safe,maxlen=64,sec=layout,label=抽屉触发 ID"`

	ZIndex int `json:"zIndex,omitempty" ct:"int,min=-100,max=100,sec=layout,label=层级(z-index)"`
}

type StyleExProps struct {
	BackgroundHover string `json:"backgroundHover,omitempty" ct:"color,maxlen=200,sec=background,label=悬停背景色"`

	Overlay string `json:"overlay,omitempty" ct:"color,maxlen=200,sec=background,label=背景覆盖层"`

	ShapeDivider string `json:"shapeDivider,omitempty" ct:"select,=无,wave=波浪,slope=斜面,curve=弧线,sec=background,label=形状分隔线"`

	ShapeDividerPosition string `json:"shapeDividerPosition,omitempty" ct:"select,top=顶部,bottom=底部,sec=background,label=分隔线位置"`

	ShapeColor string `json:"shapeColor,omitempty" ct:"color,maxlen=200,sec=background,label=分隔线颜色"`

	SafeAreaBottom bool `json:"safeAreaBottom,omitempty" ct:"bool,sec=background,label=底部安全区垫高"`

	Reveal string `json:"reveal,omitempty" ct:"select,=跟随页面,on=子树滚动显现,off=子树直接显示,sec=background,label=滚动显现"`

	CardLayout string `json:"cardLayout,omitempty" ct:"select,=默认,horizontal=卡片横排,sec=layout,label=内部卡片布局"`

	ContainerQuery bool `json:"containerQuery,omitempty" ct:"bool,sec=layout,label=容器查询上下文"`

	ContentVisibility bool `json:"contentVisibility,omitempty" ct:"bool,sec=background,label=视口外跳过渲染"`

	Order int `json:"order,omitempty" ct:"int,min=-1,max=99,sec=layout,label=排序值"`

	GroupParent bool `json:"groupParent,omitempty"`

	Attributes []AttributeKV `json:"attributes,omitempty"`
}

type AttributeKV struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type LayoutProps struct {
	Engine string     `json:"engine"`
	Flex   *FlexProps `json:"flex,omitempty"`
	Grid   *GridProps `json:"grid,omitempty"`
}

type FlexProps struct {
	Direction Responsive `json:"direction,omitempty"`

	Justify Responsive `json:"justify,omitempty"`

	Align Responsive `json:"align,omitempty"`

	Wrap Responsive `json:"wrap,omitempty"`

	Gap Responsive `json:"gap,omitempty"`
}

type GridProps struct {
	Columns ResponsiveInt `json:"columns,omitempty"`

	ColumnGap Responsive `json:"columnGap,omitempty"`

	RowGap Responsive `json:"rowGap,omitempty"`
}

type BoxProps struct {
	Padding Responsive `json:"padding,omitempty" ct:"boxspacing,sec=layout,label=内距"`

	Margin Responsive `json:"margin,omitempty" ct:"boxspacing,sec=layout,label=外距"`

	MinHeight Responsive `json:"minHeight,omitempty" ct:"rsize,min=0,max=1200,step=1,sec=layout,label=最小高度"`

	// 检查器只露出「宽度（版心）+ 最小高度」两项：最大高度、固定宽度、水平居中
	// 打 hidden，字段与 CSS 保留，JSON 里已有的文档照常生效。
	MaxHeight Responsive `json:"maxHeight,omitempty" ct:"rsize,min=0,max=1200,step=1,hidden,sec=layout,label=最大高度"`

	MaxWidth Responsive `json:"maxWidth,omitempty" ct:"rsize,min=0,max=2000,step=1,sec=layout,label=宽度"`

	Width Responsive `json:"width,omitempty" ct:"rsize,min=0,max=2000,step=1,hidden,sec=layout,label=固定宽度"`

	Center bool `json:"center,omitempty" ct:"bool,hidden,sec=layout,label=水平居中"`

	Overflow string `json:"overflow,omitempty" ct:"select,visible=可见,hidden=隐藏,scroll=滚动,auto=自动,sec=layout,label=溢出处理"`
}

type VisualProps struct {
	BgColor string `json:"bgColor,omitempty" ct:"color,maxlen=200,sec=background,label=背景色"`

	// 背景类型按设备配置：""/gradient/pattern/image/slides/video。
	// 素材字段（渐变/图案/图片/轮播/视频）同样三端，未设的一端继承桌面。
	// 这些字段由编辑器的背景面板手写渲染，不登记 ct，避免 schema 重复出控件。
	BgType     Responsive       `json:"bgType,omitempty"`
	BgGradient Responsive       `json:"bgGradient,omitempty"`
	Pattern    Responsive       `json:"pattern,omitempty"`
	BgImage    Responsive       `json:"bgImage,omitempty"`
	BgSlides   ResponsiveSlides `json:"bgSlides,omitempty"`
	BgVideo    Responsive       `json:"bgVideo,omitempty"`

	BgVideoPoster Responsive `json:"bgVideoPoster,omitempty"`

	PatternColor string `json:"patternColor,omitempty" ct:"color,maxlen=200,sec=background,label=图案颜色"`

	BgGradientAnimated bool `json:"bgGradientAnimated,omitempty" ct:"bool,sec=background,label=渐变流动"`

	BgSlideInterval string `json:"bgSlideInterval,omitempty" ct:"number,min=1,max=60,sec=background,label=轮播间隔(s)"`

	BgPosition string `json:"bgPosition,omitempty" ct:"select,default=（默认）,custom=自定义,center=居中,center top=中上,center bottom=中下,left top=左上,left center=左中,left bottom=左下,right top=右上,right center=右中,right bottom=右下,default=default,sec=background,label=背景定位"`

	BgPositionXY string `json:"bgPositionXY,omitempty" ct:"safe,maxlen=40,sec=background,label=自定义定位值"`

	BgAttachment string `json:"bgAttachment,omitempty" ct:"select,default=（默认）,scroll=随页面滚动,fixed=固定（视差）,local=随内容滚动,default=default,sec=background,label=背景附着方式"`

	BgRepeat string `json:"bgRepeat,omitempty" ct:"select,default=（默认）,no-repeat=不重复,repeat=平铺,repeat-x=横向平铺,repeat-y=纵向平铺,default=default,sec=background,label=背景重复"`

	BgSize string `json:"bgSize,omitempty" ct:"select,default=（默认）,auto=原始,contain=完整包含,cover=铺满裁剪,custom=自定义,default=default,sec=background,label=显示尺寸"`

	BgSizeValue string `json:"bgSizeValue,omitempty" ct:"safe,maxlen=40,sec=background,label=自定义尺寸值"`

	BorderWidth string `json:"borderWidth,omitempty" ct:"dimension,maxlen=20,sec=border,label=边框宽度"`
	BorderStyle string `json:"borderStyle,omitempty" ct:"select,solid=实线,dashed=虚线,dotted=点线,double=双线,sec=border,label=边框样式"`
	BorderColor string `json:"borderColor,omitempty" ct:"color,maxlen=200,sec=border,label=边框颜色"`

	Radius string `json:"radius,omitempty" ct:"dimension,maxlen=20,sec=border,label=圆角"`

	RadiusTL string `json:"radiusTL,omitempty" ct:"dimension,maxlen=20,sec=border,label=左上圆角"`
	RadiusTR string `json:"radiusTR,omitempty" ct:"dimension,maxlen=20,sec=border,label=右上圆角"`
	RadiusBR string `json:"radiusBR,omitempty" ct:"dimension,maxlen=20,sec=border,label=右下圆角"`
	RadiusBL string `json:"radiusBL,omitempty" ct:"dimension,maxlen=20,sec=border,label=左下圆角"`

	Shadow string `json:"shadow,omitempty" ct:"select,sm=小,md=中,lg=大,xl=特大,custom=自定义,sec=border,label=阴影"`

	ShadowX      string `json:"shadowX,omitempty" ct:"dimension,maxlen=20,sec=border,label=阴影 X"`
	ShadowY      string `json:"shadowY,omitempty" ct:"dimension,maxlen=20,sec=border,label=阴影 Y"`
	ShadowBlur   string `json:"shadowBlur,omitempty" ct:"dimension,maxlen=20,sec=border,label=阴影模糊"`
	ShadowSpread string `json:"shadowSpread,omitempty" ct:"dimension,maxlen=20,sec=border,label=阴影扩散"`
	ShadowColor  string `json:"shadowColor,omitempty" ct:"color,maxlen=200,sec=border,label=阴影颜色"`
}

type Container struct{}

func (Container) Type() string { return Type }

func (Container) PropsSpec() any { return &Props{} }

func (Container) Palette() core.PaletteMeta {
	return core.PaletteMeta{
		Type:     Type,
		Category: core.PaletteCategoryBasic,
		DefaultProps: map[string]any{
			"tag": "section",
			"layout": map[string]any{
				"engine": "flex",
				"flex": map[string]any{
					"direction": map[string]any{"desktop": "column"},
					"gap":       map[string]any{"desktop": "16px"},
				},
			},
			"box": map[string]any{
				"padding": map[string]any{
					"desktop": "32px",
				},
			},
		},
		DisplayName: "容器",
		Hint:        "布局容器",
	}
}

func IsSafeCSSValue(v string) bool {
	return core.IsSafeCSSValue(v)
}

var shapeDividers = map[string]string{
	"wave":  shapeDividerMarkup(core.ShapeKindWave),
	"slope": shapeDividerMarkup(core.ShapeKindSlope),
	"curve": shapeDividerMarkup(core.ShapeKindCurve),
}

func shapeDividerMarkup(kind string) string {
	return `<path fill="currentColor" d="` + core.ShapePath(kind, 0, false) + `"/>`
}

var attrKeyRe = regexp.MustCompile(`^(data-[a-z0-9-]{1,32}|aria-[a-z0-9-]{1,32}|role|title|tabindex)$`)

func attrValueSafe(v string) bool {
	if len(v) > 200 {
		return false
	}
	for _, r := range v {
		if r == '"' || r == '\'' || r == '<' || r == '>' || r == '\\' || r == '`' {
			return false
		}
	}
	return true
}

func (c Container) Validate(node *core.Node, ids map[string]bool) error {
	if err := c.ValidateSelf(node, ids); err != nil {
		return err
	}
	return core.ValidateChildren(node, ids)
}

func (c Container) ValidateSelf(node *core.Node, ids map[string]bool) (err error) {
	if !nodeIDRe.MatchString(node.ID) {
		return fmt.Errorf("无效的节点 ID: %q", node.ID)
	}
	if err = core.ValidateNodeName(node.Name); err != nil {
		return err
	}
	if ids[node.ID] {
		return fmt.Errorf("节点 ID 重复: %q", node.ID)
	}
	ids[node.ID] = true

	var p Props
	if len(node.Props) > 0 {
		if err = json.Unmarshal(node.Props, &p); err != nil {
			return fmt.Errorf("节点 %s props 反序列化失败: %w", node.ID, err)
		}
	}
	if err = validateProps(&p); err != nil {
		return fmt.Errorf("节点 %s: %w", node.ID, err)
	}
	return nil
}

//go:embed container.css
var containerCSS string

const cssInteractionPoint = "/* @interaction-point */"

func compileCSS(id string, p *Props, b *core.CSSBuckets) {
	sel := "." + core.NodeClass(id)
	head, tail, ok := strings.Cut(containerCSS, cssInteractionPoint)
	if !ok {
		panic("container.css 缺少分段标记 " + cssInteractionPoint)
	}
	if err := core.ApplyComponentCSSTmplLists(b, sel, head, cssVarsHead(p), cssLists(p)); err != nil {
		panic(fmt.Sprintf("container 组件样式解析失败: %v", err))
	}

	core.CompileInteraction(sel, p.Interaction, b)
	if err := core.ApplyComponentCSSTmpl(b, sel, tail, cssVarsTail(p)); err != nil {
		panic(fmt.Sprintf("container 组件样式解析失败: %v", err))
	}
}

func cssVarsHead(p *Props) map[string]string {
	vars := map[string]string{

		"flexEngine": core.BoolVar(p.Layout.Engine == EngineFlex),
		"gridEngine": core.BoolVar(p.Layout.Engine == EngineGrid),

		"flexDirectionDesktop": "", "flexDirectionTablet": "", "flexDirectionMobile": "",
		"flexJustifyDesktop": "", "flexJustifyTablet": "", "flexJustifyMobile": "",
		"flexAlignDesktop": "", "flexAlignTablet": "", "flexAlignMobile": "",
		"flexGapDesktop": "", "flexGapTablet": "", "flexGapMobile": "",
		"wrapDesktop": "", "nowrapDesktop": "",
		"wrapTablet": "", "nowrapTablet": "",
		"wrapMobile": "", "nowrapMobile": "",

		"gridColsDesktop":      "",
		"gridColsTablet":       "",
		"gridColsMobile":       "",
		"gridColumnGapDesktop": "", "gridColumnGapTablet": "", "gridColumnGapMobile": "",
		"gridRowGapDesktop": "", "gridRowGapTablet": "", "gridRowGapMobile": "",

		"padDesktop":    p.Box.Padding.Desktop,
		"padTablet":     p.Box.Padding.Tablet,
		"padMobile":     p.Box.Padding.Mobile,
		"marginDesktop": p.Box.Margin.Desktop,
		"marginTablet":  p.Box.Margin.Tablet,
		"marginMobile":  p.Box.Margin.Mobile,

		"minHeightDesktop": p.Box.MinHeight.Desktop,
		"minHeightTablet":  p.Box.MinHeight.Tablet,
		"minHeightMobile":  p.Box.MinHeight.Mobile,
		"maxHeightDesktop": p.Box.MaxHeight.Desktop,
		"maxHeightTablet":  p.Box.MaxHeight.Tablet,
		"maxHeightMobile":  p.Box.MaxHeight.Mobile,
		"maxWidthDesktop":  p.Box.MaxWidth.Desktop,
		"maxWidthTablet":   p.Box.MaxWidth.Tablet,
		"maxWidthMobile":   p.Box.MaxWidth.Mobile,
		"hasWidthDesktop":  core.BoolVar(p.Box.Width.Desktop != ""),
		"hasWidthTablet":   core.BoolVar(p.Box.Width.Tablet != ""),
		"hasWidthMobile":   core.BoolVar(p.Box.Width.Mobile != ""),
		"widthDesktop":     p.Box.Width.Desktop,
		"widthTablet":      p.Box.Width.Tablet,
		"widthMobile":      p.Box.Width.Mobile,
		// 任一端设了版心就允许居中：只在桌面配版心、手机上按需覆盖的场景同样成立。
		"center": core.BoolVar(p.Box.Center && (p.Box.MaxWidth.Desktop != "" ||
			p.Box.MaxWidth.Tablet != "" || p.Box.MaxWidth.Mobile != "")),
		"overflow": p.Box.Overflow,

		"bgColor": p.Visual.BgColor,
		"bgFlow":  "",

		// 三端背景类型与素材（后缀 Desktop/Tablet/Mobile）。
		"hasGradientDesktop": "", "hasGradientTablet": "", "hasGradientMobile": "",
		"bgGradientDesktop": "", "bgGradientTablet": "", "bgGradientMobile": "",
		"gradientAnimatedDesktop": "", "gradientAnimatedTablet": "", "gradientAnimatedMobile": "",
		"hasPatternDesktop": "", "hasPatternTablet": "", "hasPatternMobile": "",
		"patternDeclsDesktop": "", "patternDeclsTablet": "", "patternDeclsMobile": "",
		"hasCssImageDesktop": "", "hasCssImageTablet": "", "hasCssImageMobile": "",
		"cssImageDesktop": "", "cssImageTablet": "", "cssImageMobile": "",
		"hasSlidesDesktop": "", "hasSlidesTablet": "", "hasSlidesMobile": "",
		"slideCountDesktop": "", "slideCountTablet": "", "slideCountMobile": "",
		"slideTotalDesktop": "", "slideTotalTablet": "", "slideTotalMobile": "",
		"fadeHoldDesktop": "", "fadeHoldTablet": "", "fadeHoldMobile": "",
		"fadeEndDesktop": "", "fadeEndTablet": "", "fadeEndMobile": "",
		"clearBgImageDesktop": "", "clearBgImageTablet": "", "clearBgImageMobile": "",
		"bgPosition":           "",
		"bgAttachment":         "",
		"bgRepeat":             "",
		"bgSize":               "",
		"hasBgLayers":          "",
		"hasAnySlides":         "",
		"desktopDisplay":       "",
		"desktopTabletDisplay": "",
		"desktopMobileDisplay": "",
		"tabletDisplay":        "",
		"mobileDisplay":        "",
		"hasBorder":            "",
		"borderDecl":           "",
		"hasCorners":           "",
		"radiusCorners":        "",
		"hasRadius":            "",
		"radius":               p.Visual.Radius,
		"shadowCustom":         "",
		"shadowCustomDecl":     "",
		"shadowLevel":          "",
		"shadowLevelDecl":      "",
	}

	if f := p.Layout.Flex; f != nil {
		setResp(vars, "flexDirection", f.Direction)
		setRespMapped(vars, "flexJustify", f.Justify, justifyMap)
		setRespMapped(vars, "flexAlign", f.Align, alignMap)
		setRespWrap(vars, f.Wrap)
		setResp(vars, "flexGap", f.Gap)
	}

	if g := p.Layout.Grid; g != nil {
		vars["gridColsDesktop"] = repeatCount(g.Columns.Desktop)
		vars["gridColsTablet"] = repeatCount(g.Columns.Tablet)
		vars["gridColsMobile"] = repeatCount(g.Columns.Mobile)
		setResp(vars, "gridColumnGap", g.ColumnGap)
		setResp(vars, "gridRowGap", g.RowGap)
	}

	vars["bgPosition"] = bgPositionValue(p)
	vars["bgAttachment"] = bgKeywordValue(p.Visual.BgAttachment)
	vars["bgRepeat"] = bgKeywordValue(p.Visual.BgRepeat)
	vars["bgSize"] = bgSizeValue(p)
	cssImage := bgUsesCSSImage(p)
	hasBgLayers := false
	hasAnySlides := false
	anyAnimated := false
	desktopCSS := bgCSSSignature(p, "desktop")
	for _, d := range bgDevices {
		typ := bgTypeEffective(p, d.Key)
		// 与桌面同签名的 CSS 背景由基础规则承担，不再重复输出。
		emitCSS := d.Key == "desktop" || bgCSSSignature(p, d.Key) != desktopCSS
		switch typ {
		case "gradient":
			if emitCSS {
				vars["hasGradient"+d.Suffix] = core.BoolVar(true)
				vars["bgGradient"+d.Suffix] = respPick(p.Visual.BgGradient, d.Key)
				if p.Visual.BgGradientAnimated {
					vars["gradientAnimated"+d.Suffix] = core.BoolVar(true)
					anyAnimated = true
				}
			}
		case "pattern":
			if emitCSS {
				vars["hasPattern"+d.Suffix] = core.BoolVar(true)
				vars["patternDecls"+d.Suffix] = strings.Join(
					core.BackgroundPatternDecls(respPick(p.Visual.Pattern, d.Key), p.Visual.PatternColor), "; ")
			}
		case "image":
			if cssImage {
				if emitCSS {
					vars["hasCssImage"+d.Suffix] = core.BoolVar(true)
					vars["cssImage"+d.Suffix] = respPick(p.Visual.BgImage, d.Key)
				}
			} else if bgDeviceHasLayer(p, d.Key) {
				hasBgLayers = true
			}
		case "slides":
			slides := respSlidesPick(p.Visual.BgSlides, d.Key)
			n := len(slides)
			if n == 0 || !bgDeviceHasLayer(p, d.Key) {
				break
			}
			interval := slideInterval(p.Visual.BgSlideInterval)
			seg := 100 / n
			vars["hasSlides"+d.Suffix] = core.BoolVar(true)
			vars["slideCount"+d.Suffix] = strconv.Itoa(n)
			vars["slideTotal"+d.Suffix] = fmt.Sprintf("%ds", n*interval)
			vars["fadeHold"+d.Suffix] = strconv.Itoa(seg - 4)
			vars["fadeEnd"+d.Suffix] = strconv.Itoa(seg)
			hasBgLayers = true
			hasAnySlides = true
		case "video":
			if bgDeviceHasLayer(p, d.Key) {
				hasBgLayers = true
			}
		}
		// 桌面输出 CSS 背景、而当前端没有自己的 CSS 背景时，显式清掉继承。
		if d.Key != "desktop" && desktopCSS != "" && bgCSSSignature(p, d.Key) == "" {
			vars["clearBgImage"+d.Suffix] = core.BoolVar(true)
		}
	}
	if anyAnimated {
		vars["bgFlow"] = strings.Join(core.BackgroundFlowDecls(), "; ")
	}
	vars["hasBgLayers"] = core.BoolVar(hasBgLayers)
	vars["hasAnySlides"] = core.BoolVar(hasAnySlides)

	// 图层显隐按「该断点实际该显示哪一层」直接算，避免继承规则在 CSS 里绕圈。
	// 桌面层在平板/手机继续显示，当且仅当该端的有效签名与桌面相同。
	desktopSig := bgLayerSignature(p, "desktop")
	tabletSig := bgLayerSignature(p, "tablet")
	mobileSig := bgLayerSignature(p, "mobile")
	display := func(b bool) string {
		if b {
			return "block"
		}
		return "none"
	}
	vars["desktopDisplay"] = display(desktopSig != "")
	vars["desktopTabletDisplay"] = display(tabletSig != "" && tabletSig == desktopSig)
	vars["desktopMobileDisplay"] = display(mobileSig != "" && mobileSig == desktopSig)
	vars["tabletDisplay"] = display(tabletSig != "" && tabletSig != desktopSig)
	vars["mobileDisplay"] = display(mobileSig != "" && mobileSig != desktopSig)

	if p.Visual.BorderWidth != "" || p.Visual.BorderStyle != "" || p.Visual.BorderColor != "" {
		// 未显式指定宽度时跟随站点「边框宽」设置：这是容器的默认边，
		// 属于共享表面语义（与 badge 那种随内容变色的边不同）。
		bw := p.Visual.BorderWidth
		if bw == "" {
			bw = "var(--sky-border-width, 1px)"
		}
		bs := p.Visual.BorderStyle
		if bs == "" {
			bs = "solid"
		}
		bc := p.Visual.BorderColor
		if bc == "" {
			bc = "currentColor"
		}
		vars["hasBorder"] = core.BoolVar(true)
		vars["borderDecl"] = strings.Join([]string{bw, bs, bc}, " ")
	}

	hasCorners := p.Visual.RadiusTL != "" || p.Visual.RadiusTR != "" ||
		p.Visual.RadiusBR != "" || p.Visual.RadiusBL != ""
	vars["hasCorners"] = core.BoolVar(hasCorners)
	if hasCorners {
		fallback := p.Visual.Radius
		if fallback == "" {
			fallback = "0"
		}
		corner := func(v string) string {
			if v == "" {
				return fallback
			}
			return v
		}
		vars["radiusCorners"] = strings.Join([]string{
			corner(p.Visual.RadiusTL), corner(p.Visual.RadiusTR),
			corner(p.Visual.RadiusBR), corner(p.Visual.RadiusBL),
		}, " ")
	}
	vars["hasRadius"] = core.BoolVar(!hasCorners && p.Visual.Radius != "")

	if p.Visual.Shadow == "custom" {
		x, y, blur, spread := p.Visual.ShadowX, p.Visual.ShadowY, p.Visual.ShadowBlur, p.Visual.ShadowSpread
		if x == "" {
			x = "0"
		}
		if y == "" {
			y = "4px"
		}
		if blur == "" {
			blur = "12px"
		}
		if spread == "" {
			spread = "0"
		}
		color := p.Visual.ShadowColor
		if color == "" {
			color = "rgba(0,0,0,.12)"
		}
		vars["shadowCustom"] = core.BoolVar(true)
		vars["shadowCustomDecl"] = strings.Join([]string{x, y, blur, spread, color}, " ")
	}
	if _, ok := shadowLevels[p.Visual.Shadow]; p.Visual.Shadow != "" && ok {
		// 档位值走主题变量：站点设置里换了「默认阴影」档，引用同一档位的容器要一起变。
		// 变量由 builder.ThemeVarsCSS 输出（--sky-shadow-<档>），这里的字面量只是兜底 ——
		// 未配置主题时仍是原来那个值，观感不变。
		vars["shadowLevel"] = core.BoolVar(true)
		vars["shadowLevelDecl"] = "var(--sky-shadow-" + p.Visual.Shadow + ", " + shadowLevels[p.Visual.Shadow] + ")"
	}
	return vars
}

func cssLists(p *Props) map[string][]map[string]string {
	interval := slideInterval(p.Visual.BgSlideInterval)
	build := func(slides []string) []map[string]string {
		items := make([]map[string]string, 0, len(slides))
		for i := range slides {
			items = append(items, map[string]string{
				"index": strconv.Itoa(i + 1),
				"delay": strconv.Itoa(i * interval),
			})
		}
		return items
	}
	// 只有需要独立图层的端才生成列表；继承桌面的端复用桌面图层与关键帧。
	desktop, tablet, mobile := []string(nil), []string(nil), []string(nil)
	if bgDeviceHasLayer(p, "desktop") && bgTypeEffective(p, "desktop") == "slides" {
		desktop = respSlidesPick(p.Visual.BgSlides, "desktop")
	}
	if bgDeviceHasLayer(p, "tablet") && bgTypeEffective(p, "tablet") == "slides" {
		tablet = respSlidesPick(p.Visual.BgSlides, "tablet")
	}
	if bgDeviceHasLayer(p, "mobile") && bgTypeEffective(p, "mobile") == "slides" {
		mobile = respSlidesPick(p.Visual.BgSlides, "mobile")
	}
	return map[string][]map[string]string{
		"slidesDesktop": build(desktop),
		"slidesTablet":  build(tablet),
		"slidesMobile":  build(mobile),
	}
}

func cssVarsTail(p *Props) map[string]string {
	order := ""
	if p.StyleEx.Order != 0 {
		order = strconv.Itoa(p.StyleEx.Order)
	}
	safeArea := ""
	if p.StyleEx.SafeAreaBottom {
		safeArea = strings.Join(core.SafeAreaDecls("bottom"), "; ")
	}

	shapePos := "bottom"
	if p.StyleEx.ShapeDividerPosition == "top" {
		shapePos = "top"
	}
	zIndex := ""
	if p.Position.ZIndex != 0 {
		zIndex = strconv.Itoa(p.Position.ZIndex)
	}
	return map[string]string{
		"posRelative":          core.BoolVar(p.Position.Type == "relative"),
		"posAbsolute":          core.BoolVar(p.Position.Type == "absolute"),
		"posSticky":            core.BoolVar(p.Position.Type == "sticky"),
		"posDrawer":            core.BoolVar(p.Position.Type == "drawer"),
		"posStatic":            core.BoolVar(p.Position.Type == "static"),
		"posTop":               p.Position.Top,
		"posRight":             p.Position.Right,
		"posBottom":            p.Position.Bottom,
		"posLeft":              p.Position.Left,
		"zIndex":               zIndex,
		"drawerLeft":           core.BoolVar(p.Position.DrawerSide == "left"),
		"drawerRight":          core.BoolVar(p.Position.DrawerSide == "right"),
		"drawerBottom":         core.BoolVar(p.Position.DrawerSide == "bottom"),
		"order":                order,
		"hasBgHover":           core.BoolVar(p.StyleEx.BackgroundHover != ""),
		"bgHover":              p.StyleEx.BackgroundHover,
		"containerQuery":       core.BoolVar(p.StyleEx.ContainerQuery),
		"cardLayoutHorizontal": core.BoolVar(p.StyleEx.CardLayout == "horizontal"),
		"contentVisibility":    core.BoolVar(p.StyleEx.ContentVisibility),
		"safeAreaDecls":        safeArea,
		"hasOverlay":           core.BoolVar(p.StyleEx.Overlay != ""),
		"overlay":              p.StyleEx.Overlay,
		"hasShape":             core.BoolVar(p.StyleEx.ShapeDivider != ""),
		"shapePos":             shapePos,
		"shapeColor":           shapeColor(p),
	}
}

// validateResponsive 逐端跑一次校验；空值视为「未设置」跳过。
func validateResponsive(r Responsive, check func(string) error) error {
	for _, item := range []struct{ bp, v string }{
		{"desktop", r.Desktop}, {"tablet", r.Tablet}, {"mobile", r.Mobile},
	} {
		if item.v == "" {
			continue
		}
		if err := check(item.v); err != nil {
			return fmt.Errorf("%s 端: %w", item.bp, err)
		}
	}
	return nil
}

// validateResponsiveCSS 校验三端都是安全 CSS 值。
func validateResponsiveCSS(r Responsive, name string) error {
	return validateResponsive(r, func(v string) error {
		if !IsSafeCSSValue(v) {
			return fmt.Errorf("无效的%s: %q", name, v)
		}
		return nil
	})
}

func repeatCount(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// setResp 把三端值写进对应变量（<name>Desktop / Tablet / Mobile）。
func setResp(vars map[string]string, name string, r Responsive) {
	vars[name+"Desktop"] = r.Desktop
	vars[name+"Tablet"] = r.Tablet
	vars[name+"Mobile"] = r.Mobile
}

// setRespMapped 与 setResp 相同，但值先过一张枚举映射表（未知值归空）。
func setRespMapped(vars map[string]string, name string, r Responsive, m map[string]string) {
	vars[name+"Desktop"] = m[r.Desktop]
	vars[name+"Tablet"] = m[r.Tablet]
	vars[name+"Mobile"] = m[r.Mobile]
}

// setRespWrap 把三端换行值拆成两个布尔变量：模板据此分别输出 wrap / nowrap，
// 空值两端都不输出（继承外层）。
func setRespWrap(vars map[string]string, r Responsive) {
	for _, d := range []struct{ key, val string }{
		{"Desktop", r.Desktop}, {"Tablet", r.Tablet}, {"Mobile", r.Mobile},
	} {
		switch d.val {
		case "wrap":
			vars["wrap"+d.key] = core.BoolVar(true)
		case "nowrap":
			vars["nowrap"+d.key] = core.BoolVar(true)
		}
	}
}

func slideInterval(raw string) int {
	v, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(raw), "s"))
	if err != nil || v <= 0 || v > 60 {
		return 6
	}
	return v
}

func bgPositionValue(p *Props) string {
	switch v := p.Visual.BgPosition; {
	case v == "" || v == "default":
		return ""
	case v == "custom":
		return p.Visual.BgPositionXY
	default:
		return v
	}
}

func bgKeywordValue(v string) string {
	if v == "default" {
		return ""
	}
	return v
}

func bgSizeValue(p *Props) string {
	v := p.Visual.BgSize
	if v == "" || v == "default" {
		return ""
	}
	if v == "custom" {
		return p.Visual.BgSizeValue
	}
	return v
}

func shapeColor(p *Props) string {
	if p.StyleEx.ShapeColor != "" {
		return p.StyleEx.ShapeColor
	}
	if p.Visual.BgColor != "" {
		return p.Visual.BgColor
	}
	return "currentColor"
}

func validateProps(p *Props) (err error) {
	if !allowedContainerTags[p.Tag] {
		return fmt.Errorf("无效的语义标签: %q", p.Tag)
	}

	switch p.Layout.Engine {
	case EngineFlex:
		if p.Layout.Flex == nil {
			return errors.New("flex 引擎必须提供 flex 参数")
		}
		f := p.Layout.Flex
		if err = validateResponsive(f.Direction, func(v string) error {
			if !allowedFlexDirection[v] {
				return fmt.Errorf("无效的主轴方向: %q", v)
			}
			return nil
		}); err != nil {
			return err
		}
		if err = validateResponsive(f.Justify, func(v string) error {
			if _, ok := justifyMap[v]; !ok {
				return fmt.Errorf("无效的主轴对齐: %q", v)
			}
			return nil
		}); err != nil {
			return err
		}
		if err = validateResponsive(f.Align, func(v string) error {
			if _, ok := alignMap[v]; !ok {
				return fmt.Errorf("无效的交叉轴对齐: %q", v)
			}
			return nil
		}); err != nil {
			return err
		}
		if err = validateResponsive(f.Wrap, func(v string) error {
			if v != "wrap" && v != "nowrap" {
				return fmt.Errorf("无效的换行方式: %q（仅 wrap/nowrap）", v)
			}
			return nil
		}); err != nil {
			return err
		}
		if err = validateResponsiveCSS(f.Gap, "子元素间距"); err != nil {
			return err
		}
	case EngineGrid:
		if p.Layout.Grid == nil {
			return errors.New("grid 引擎必须提供 grid 参数")
		}
		g := p.Layout.Grid
		if g.Columns.Desktop < 1 || g.Columns.Desktop > 12 {
			return fmt.Errorf("桌面端栅格列数必须在 1~12 之间: %d", g.Columns.Desktop)
		}
		for bp, n := range map[string]int{"tablet": g.Columns.Tablet, "mobile": g.Columns.Mobile} {
			if n != 0 && (n < 1 || n > 12) {
				return fmt.Errorf("%s 端栅格列数必须在 1~12 之间: %d", bp, n)
			}
		}
		if err = validateResponsiveCSS(g.ColumnGap, "列间距"); err != nil {
			return err
		}
		if err = validateResponsiveCSS(g.RowGap, "行间距"); err != nil {
			return err
		}
	default:
		return fmt.Errorf("无效的排版引擎: %q", p.Layout.Engine)
	}

	for name, v := range map[string]string{
		"desktop 内边距": p.Box.Padding.Desktop,
		"tablet 内边距":  p.Box.Padding.Tablet,
		"mobile 内边距":  p.Box.Padding.Mobile,
		"desktop 外边距": p.Box.Margin.Desktop,
		"tablet 外边距":  p.Box.Margin.Tablet,
		"mobile 外边距":  p.Box.Margin.Mobile,
	} {
		if v != "" && !IsSafeCSSValue(v) {
			return fmt.Errorf("无效的%s: %q", name, v)
		}
	}
	for _, item := range []struct {
		name string
		r    Responsive
	}{
		{"最小高度", p.Box.MinHeight},
		{"最大高度", p.Box.MaxHeight},
		{"最大宽度", p.Box.MaxWidth},
		{"宽度", p.Box.Width},
	} {
		if err = validateResponsiveCSS(item.r, item.name); err != nil {
			return err
		}
	}
	if p.Box.Overflow != "" && !allowedOverflow[p.Box.Overflow] {
		return fmt.Errorf("无效的溢出处理: %q", p.Box.Overflow)
	}

	for _, item := range []struct{ name, v string }{
		{"背景颜色", p.Visual.BgColor},
		{"图案颜色", p.Visual.PatternColor},
		{"背景自定义定位", p.Visual.BgPositionXY},
		{"阴影 X", p.Visual.ShadowX},
		{"阴影 Y", p.Visual.ShadowY},
		{"阴影模糊", p.Visual.ShadowBlur},
		{"阴影扩散", p.Visual.ShadowSpread},
		{"阴影颜色", p.Visual.ShadowColor},
		{"背景自定义尺寸", p.Visual.BgSizeValue},
		{"边框粗细", p.Visual.BorderWidth},
		{"边框颜色", p.Visual.BorderColor},
		{"圆角", p.Visual.Radius},
	} {
		if item.v != "" && !IsSafeCSSValue(item.v) {
			return fmt.Errorf("无效的%s: %q", item.name, item.v)
		}
	}

	// 背景按设备逐端校验：类型、素材、视频与轮播图。
	for _, d := range bgDevices {
		if typ := respPick(p.Visual.BgType, d.Key); !bgTypes[typ] {
			return fmt.Errorf("%s 端无效的背景类型: %q", d.Key, typ)
		}
		if g := respPick(p.Visual.BgGradient, d.Key); g != "" && !IsSafeCSSValue(g) {
			return fmt.Errorf("无效的%s端背景渐变: %q", d.Key, g)
		}
		if img := respPick(p.Visual.BgImage, d.Key); img != "" && !IsSafeCSSValue(img) {
			return fmt.Errorf("无效的%s端背景图: %q", d.Key, img)
		}
		if pat := respPick(p.Visual.Pattern, d.Key); pat != "" && !patternOptions[pat] {
			return fmt.Errorf("无效的%s端图案背景: %q", d.Key, pat)
		}
		if v := respPick(p.Visual.BgVideo, d.Key); v != "" && !core.IsSafeURL(v) {
			return fmt.Errorf("无效的%s端背景视频地址: %q", d.Key, v)
		}
		if v := respPick(p.Visual.BgVideoPoster, d.Key); v != "" && !core.IsSafeURL(v) {
			return fmt.Errorf("无效的%s端视频封面地址: %q", d.Key, v)
		}
		for _, u := range respSlidesPick(p.Visual.BgSlides, d.Key) {
			if u != "" && !core.IsSafeURL(u) {
				return fmt.Errorf("无效的%s端轮播图地址: %q", d.Key, u)
			}
		}
	}

	if p.Visual.BorderStyle != "" && !allowedBorderStyle[p.Visual.BorderStyle] {
		return fmt.Errorf("无效的边框线型: %q", p.Visual.BorderStyle)
	}
	if p.Visual.Shadow != "" && p.Visual.Shadow != "custom" {
		if _, ok := shadowLevels[p.Visual.Shadow]; !ok {
			return fmt.Errorf("无效的阴影级别: %q", p.Visual.Shadow)
		}
	}
	if err := core.ValidateInteraction(p.Interaction); err != nil {
		return err
	}

	if p.StyleEx.ContentVisibility && p.Interaction.Sticky {
		return fmt.Errorf("视口外跳过渲染与滚动吸顶不可同时开启")
	}

	switch p.Position.Type {
	case "", "static":
	case "relative":
	case "absolute":

		if p.Position.Top == "" && p.Position.Right == "" && p.Position.Bottom == "" && p.Position.Left == "" {
			return fmt.Errorf("绝对定位必须提供至少一个坐标（top/right/bottom/left）")
		}
	case "sticky":

	case "drawer":
		if p.Position.DrawerSide == "" {
			return fmt.Errorf("drawer 定位必须提供滑出方向（left/right/bottom）")
		}
		if p.Position.DrawerSide != "left" && p.Position.DrawerSide != "right" && p.Position.DrawerSide != "bottom" {
			return fmt.Errorf("无效的抽屉方向: %q", p.Position.DrawerSide)
		}
		if !nodeIDRe.MatchString(p.Position.DrawerTriggerID) {
			return fmt.Errorf("抽屉必须提供唯一触发 ID")
		}
	default:
		return fmt.Errorf("无效的定位类型: %q", p.Position.Type)
	}
	for name, v := range map[string]string{
		"top 坐标": p.Position.Top, "right 坐标": p.Position.Right,
		"bottom 坐标": p.Position.Bottom, "left 坐标": p.Position.Left,
	} {
		if v != "" && !IsSafeCSSValue(v) {
			return fmt.Errorf("无效的%s: %q", name, v)
		}
	}

	if p.StyleEx.BackgroundHover != "" && !IsSafeCSSValue(p.StyleEx.BackgroundHover) {
		return fmt.Errorf("无效的悬停背景: %q", p.StyleEx.BackgroundHover)
	}
	if p.StyleEx.Overlay != "" && !IsSafeCSSValue(p.StyleEx.Overlay) {
		return fmt.Errorf("无效的背景覆盖层: %q", p.StyleEx.Overlay)
	}
	if p.StyleEx.ShapeDivider != "" {
		if _, ok := shapeDividers[p.StyleEx.ShapeDivider]; !ok {
			return fmt.Errorf("无效的形状分隔线: %q（仅 wave/slope/curve）", p.StyleEx.ShapeDivider)
		}
	}
	if p.StyleEx.ShapeDividerPosition != "" && p.StyleEx.ShapeDividerPosition != "top" && p.StyleEx.ShapeDividerPosition != "bottom" {
		return fmt.Errorf("形状分隔线位置仅支持 top/bottom: %q", p.StyleEx.ShapeDividerPosition)
	}
	if p.StyleEx.ShapeColor != "" && !IsSafeCSSValue(p.StyleEx.ShapeColor) {
		return fmt.Errorf("无效的分隔线颜色: %q", p.StyleEx.ShapeColor)
	}
	if p.Position.ZIndex < -100 || p.Position.ZIndex > 100 {
		return fmt.Errorf("层级值必须在 -100~100 之间: %d", p.Position.ZIndex)
	}
	if p.StyleEx.Order < -1 || p.StyleEx.Order > 99 {
		if v := p.StyleEx.Reveal; v != "" && v != "on" && v != "off" {
			return fmt.Errorf("无效的滚动显现覆盖: %q（on/off）", v)
		}
		return fmt.Errorf("顺序值必须在 -1~99 之间: %d", p.StyleEx.Order)
	}
	for _, kv := range p.StyleEx.Attributes {
		if !attrKeyRe.MatchString(kv.Key) {
			return fmt.Errorf("无效的自定义属性 key: %q（仅 data-*/aria-*/role/title/tabindex）", kv.Key)
		}
		if !attrValueSafe(kv.Value) {
			return fmt.Errorf("无效的自定义属性 value: %q", kv.Value)
		}
	}
	return nil
}

func init() {
	core.Register(Container{}, nodeViewOf)
	core.RegisterTemplate("container", containerTemplate)
	core.RegisterEnhanceBlock(core.EnhanceBlock{
		Fns:    []string{"initBgLayers"},
		Feats:  []string{"data-bg-layers"},
		Source: enhanceBgJS,
	})
}

//go:embed container.jet
var containerTemplate string

//go:embed assets/enhance-bg.js
var enhanceBgJS string
