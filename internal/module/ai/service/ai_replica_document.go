package aiservice

import (
	"fmt"
	"html"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/httpclient/reference"
	"go_wp/pkg/httpclient/ssrf"
	json "go_wp/pkg/jsonx"
)

// 仅把采集事实映射到受支持的原生组件，拒绝接收脚本、样式声明、组件名或自定义属性。
type replicaComposer struct {
	id         int
	hasHeading bool
}

func (c *replicaComposer) node(kind string, props map[string]any, children ...*core.Node) *core.Node {
	c.id++
	return &core.Node{ID: fmt.Sprintf("replica-%04d", c.id), Type: "core." + kind, Props: mustRawJSON(props), Children: children}
}

func replicaURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || (u.Port() != "" && u.Port() != "443") ||
		len(raw) > 2048 || strings.ContainsAny(raw, "\\\t\n\r <>\"") || RedactSensitiveText(raw) != raw {
		return ""
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost") {
		return ""
	}
	if ip := net.ParseIP(host); ip != nil && ssrf.IsForbiddenIP(ip) {
		return ""
	}
	for key := range u.Query() {
		switch strings.ToLower(key) {
		case "w", "h", "width", "height", "size", "format", "quality", "q", "fit", "v", "ver", "resize":
		default:
			return ""
		}
	}
	return raw
}

func replicaPlain(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > n {
		s = string([]rune(s)[:n])
	}
	return s
}

func replicaPixels(n int) string { return strconv.Itoa(n) + "px" }

func replicaPair(d, m string) map[string]string {
	return map[string]string{"desktop": d, "mobile": m}
}

var replicaColorRE = regexp.MustCompile(`^(?:#[a-fA-F0-9]{3,8}|rgba?\([0-9 .,/%]+\))$`)

func replicaColor(v string) string {
	if !replicaColorRE.MatchString(v) || core.IsTransparentColor(v) {
		return ""
	}
	return v
}

func (c *replicaComposer) carousel(s reference.Section) *core.Node {
	images := s.Images
	if len(images) == 0 {
		images = s.MobileImages
	}
	var items []map[string]string
	for i, src := range images {
		if replicaURL(src) == "" {
			continue
		}
		item := map[string]string{"url": src, "id": fmt.Sprintf("slide-%d", len(items)+1)}
		if i < len(s.MobileImages) {
			item["mobileUrl"] = replicaURL(s.MobileImages[i])
		}
		for _, slide := range s.Slides {
			if slide.Image == src {
				item["title"] = replicaPlain(slide.Title, 120)
				item["subtitle"] = replicaPlain(slide.Text, 200)
				item["link"] = replicaURL(slide.URL)
				break
			}
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return nil
	}
	return c.node("imagecarousel", map[string]any{
		"items": items, "perView": map[string]int{"desktop": 1, "mobile": 1}, "aspectRatio": "original",
		"objectFit": "cover", "captionMode": "overlay", "overlayColor": "rgba(0,0,0,0)", "gap": "0px",
		"showArrows": false, "showDots": len(items) > 1, "loop": len(items) > 1, "autoplay": 6,
		"advanced": map[string]any{"width": replicaPair("100%", "100%"), "height": replicaPair(replicaSize(s.Desktop.Height), replicaSize(s.Mobile.Height))},
	})
}

func replicaSize(n int) string {
	if n <= 0 {
		return ""
	}
	return replicaPixels(min(n, 3000))
}

func (c *replicaComposer) navigation(s reference.Section) *core.Node {
	seen := map[string]int{}
	var items []map[string]string
	for _, a := range s.Actions {
		if replicaURL(a.URL) == "" || len(a.URL) > 300 || strings.TrimSpace(a.Label) == "" {
			continue
		}
		if index, exists := seen[a.URL]; exists {
			// 带标识的首页链接往往比同址的页签先出现。
			if strings.EqualFold(a.Label, "Home") || a.Label == "首页" {
				items[index]["label"] = a.Label
			}
			continue
		}
		seen[a.URL] = len(items)
		items = append(items, map[string]string{"id": fmt.Sprintf("link-%d", len(items)+1), "label": replicaPlain(a.Label, 60), "url": a.URL})
		if len(items) == 50 {
			break
		}
	}
	if len(items) == 0 {
		return nil
	}
	fg := replicaColor(s.Desktop.Color)
	if s.Desktop.Background == "#000000" {
		fg = "#ffffff"
	}
	return c.node("nav", map[string]any{
		"items": items, "orientation": "horizontal", "mobileCollapse": s.Kind == "header", "collapseAt": "tablet", "mobileMode": "drawer",
		"color": fg, "gap": replicaPair("18px", "12px"), "fontSize": replicaPair("13px", "15px"), "itemPadding": replicaPair("4px", "4px"),
		"align": replicaPair("right", "right"), "fontWeight": "500", "submenuBg": replicaColor(s.Desktop.Background),
	})
}

func replicaBackground(s reference.Section) map[string]any {
	if len(s.Images) == 0 || replicaURL(s.Images[0]) == "" {
		return nil
	}
	mobile := ""
	if len(s.MobileImages) > 0 {
		mobile = replicaURL(s.MobileImages[0])
	}
	return map[string]any{"bgType": replicaPair("image", "image"), "bgImage": replicaPair(s.Images[0], mobile), "bgSize": "cover", "bgPosition": "center"}
}

func replicaInsets(px string) map[string]string {
	return map[string]string{"top": px, "bottom": px, "left": px, "right": px}
}

// 只使用与当前图片关联的证据。背景图放大推断已由取证层单独标记，编辑器可退回纯光影。
func replicaImageInteraction(s reference.Section, index int, card bool) map[string]any {
	for _, fx := range s.ImageEffects {
		if fx.Index != index || !(fx.Hover || fx.Focus) {
			continue
		}
		if card && fx.Glow {
			effect := "card-light"
			if fx.Zoom > 1 {
				effect = "card-glow"
			}
			interaction := map[string]any{"hoverEffect": effect}
			if len(fx.Tint) == 7 && strings.HasPrefix(fx.Tint, "#") && replicaColorRE.MatchString(fx.Tint) {
				interaction["hoverTint"] = fx.Tint
			}
			return interaction
		}
		if fx.Zoom > 1 && !fx.Inferred {
			return map[string]any{"hoverEffect": "img-zoom"}
		}
	}
	return nil
}

func replicaMotionTrack(s reference.Section, role string) *core.AnimationTrack {
	format := func(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }
	for _, t := range s.Tracks {
		if t.Role != role || len(t.Frames) < 2 || len(t.Frames) > 32 {
			continue
		}
		track := core.AnimationTrack{Name: role, Easing: "linear", Scroll: &core.AnimationScroll{Trigger: "section", Scrub: true}}
		for _, f := range t.Frames {
			k := core.AnimationFrame{Offset: f.Offset}
			if f.Opacity != nil {
				k.Opacity = format(*f.Opacity)
			}
			if f.Scale != nil {
				k.Transform = "scale(" + format(*f.Scale) + ")"
			}
			if f.Y != nil {
				k.Transform = "translateY(" + format(*f.Y) + "px)"
			}
			if f.Blur != nil {
				k.Filter = "blur(" + format(*f.Blur) + "px)"
			}
			if f.Brightness != nil {
				k.Filter = strings.TrimSpace(k.Filter + " brightness(" + format(*f.Brightness) + ")")
			}
			track.Frames = append(track.Frames, k)
		}
		if core.ValidateInteraction(core.InteractionProps{AnimationTracks: []core.AnimationTrack{track}}) == nil {
			return &track
		}
	}
	return nil
}

func replicaStory(s reference.Section) bool {
	return s.Kind == "content" && len(s.Images) == 1 && replicaURL(s.Images[0]) != "" &&
		replicaMotionTrack(s, "background") != nil && replicaMotionTrack(s, "body") != nil
}

// 一层只对应一条命中的轨道。正文保持正常文档流，浏览器支持滚动动画时由构建器切到重叠布局。
func (c *replicaComposer) story(s reference.Section) []*core.Node {
	layer := func(role string) map[string]any {
		props := map[string]any{"width": replicaPair("100%", "100%"), "padding": map[string]any{"desktop": replicaInsets("0px")}}
		if track := replicaMotionTrack(s, role); track != nil {
			props["interaction"] = map[string]any{"animationTracks": []core.AnimationTrack{*track}}
		}
		return props
	}
	var layers []*core.Node
	for _, role := range []string{"background", "veil"} {
		if role == "veil" && replicaMotionTrack(s, role) == nil {
			continue
		}
		adv := layer(role)
		adv["position"] = replicaPair("absolute", "absolute")
		adv["offsetY"] = replicaPair("0px", "0px")
		adv["offsetX"] = replicaPair("0px", "0px")
		adv["height"] = replicaPair("100%", "100%")
		props := map[string]any{"tag": "div", "advanced": adv}
		if role == "background" {
			props["visual"] = replicaBackground(s)
		} else {
			adv["backgroundColor"] = replicaPair("rgba(0,0,0,0.76)", "rgba(0,0,0,0.76)")
		}
		layers = append(layers, c.node("container", props))
	}
	prefix := ""
	if v, _, ok := strings.Cut(s.Text, s.Title); ok && s.Title != "" {
		prefix = strings.TrimSpace(v)
	}
	for _, track := range s.Tracks {
		if track.Role != "title" || track.Text == "" || replicaMotionTrack(s, "title") == nil {
			continue
		}
		adv := layer("title")
		adv["position"] = replicaPair("relative", "relative")
		adv["zIndex"] = 1
		if len(track.Colors) >= 2 && len(track.Colors) <= 8 && track.Angle > -360 && track.Angle < 360 &&
			!slices.ContainsFunc(track.Colors, func(v string) bool { return len(v) != 7 || v[0] != '#' || !replicaColorRE.MatchString(v) }) {
			adv["textGradient"] = fmt.Sprintf("linear-gradient(%ddeg, %s)", track.Angle, strings.Join(track.Colors, ", "))
		}
		adv["fontSize"] = replicaPair("12vw", "14vw")
		layers = append(layers, c.node("heading", map[string]any{"text": replicaPlain(track.Text, 120), "tag": "div", "color": "#ad84fa", "weight": "700", "align": replicaPair("center", "center"), "advanced": adv}))
		prefix = strings.TrimSpace(strings.TrimPrefix(prefix, track.Text))
		break
	}
	copySection := s
	copySection.Images, copySection.MobileImages, copySection.Tracks = nil, nil, nil
	body := c.sectionContent(copySection)
	if prefix != "" {
		subtitle := c.node("text", map[string]any{"mode": "plaintext", "text": replicaPlain(prefix, 300), "color": replicaColor(s.Desktop.Color), "align": replicaPair("center", "center")})
		body = append([]*core.Node{subtitle}, body...)
	}
	adv := layer("body")
	adv["maxWidth"] = replicaPair("1040px", "100%")
	adv["padding"] = map[string]any{"desktop": replicaInsets("32px"), "mobile": replicaInsets("16px")}
	adv["position"] = replicaPair("relative", "relative")
	adv["zIndex"] = 2
	col := map[string]any{"engine": "flex", "flex": map[string]any{"direction": replicaPair("column", "column"), "align": replicaPair("center", "center"), "gap": replicaPair("14px", "10px"), "justify": replicaPair("center", "center")}}
	layers = append(layers, c.node("container", map[string]any{"tag": "article", "layout": col, "advanced": adv}, body...))
	return []*core.Node{c.node("container", map[string]any{"tag": "div", "layout": col, "advanced": map[string]any{"width": replicaPair("100%", "100%"), "padding": map[string]any{"desktop": replicaInsets("0px")}}}, layers...)}
}

func (c *replicaComposer) productCards(s reference.Section) *core.Node {
	n := len(s.Images)
	if s.Kind != "gallery" || n < 2 || n > 6 || len(s.Headings) != n || len(s.Paragraphs)%n != 0 || len(s.Actions) != n || len(s.FAQ) > 0 {
		return nil
	}
	var cards []*core.Node
	size := len(s.Paragraphs) / n
	for i, url := range s.Images {
		part := reference.Section{Kind: "content", Title: s.Headings[i], Desktop: s.Desktop, Mobile: s.Mobile, Actions: s.Actions[i : i+1], Paragraphs: s.Paragraphs[i*size : (i+1)*size]}
		content := c.sectionContent(part)
		part.Images = []string{url}
		if i < len(s.MobileImages) {
			part.MobileImages = s.MobileImages[i : i+1]
		}
		adv := map[string]any{"minHeight": replicaPair(replicaSize(s.Desktop.ImageHeight), replicaSize(s.Mobile.ImageHeight)), "padding": map[string]any{"desktop": replicaInsets("32px"), "mobile": replicaInsets("20px")}}
		if fx := replicaImageInteraction(s, i, true); fx != nil {
			adv["interaction"] = fx
		}
		cards = append(cards, c.node("container", map[string]any{"tag": "article", "visual": replicaBackground(part), "styleEx": map[string]string{"overlay": "rgba(0,0,0,0.36)"},
			"layout":   map[string]any{"engine": "flex", "flex": map[string]any{"direction": replicaPair("column", "column"), "gap": replicaPair("14px", "10px"), "justify": replicaPair("flex-end", "flex-end")}},
			"advanced": adv}, content...))
	}
	return c.node("container", map[string]any{"tag": "div", "layout": map[string]any{"engine": "grid", "grid": map[string]any{
		"columns": map[string]int{"desktop": n, "mobile": 1}, "columnGap": replicaPair("32px", "0px"), "rowGap": replicaPair("20px", "20px")}},
		"advanced": map[string]any{"padding": map[string]any{"desktop": replicaInsets("0px")}}}, cards...)
}

// 长滚动区常把品牌字与引言排在标题之前，底图比单个视口大。保留图层和真实文字，避免拿它当普通行内图片撑长整页。
func replicaBackdrop(s reference.Section) bool {
	return s.Kind == "content" && len(s.Images) == 1 && s.Desktop.ImageWidth > s.Desktop.ContentWidth && s.Desktop.Height > 2*s.Desktop.ImageHeight && s.Desktop.ImageHeight > 0
}

func (c *replicaComposer) sectionContent(s reference.Section) []*core.Node {
	var children []*core.Node
	if s.Kind == "carousel" {
		if slide := c.carousel(s); slide != nil {
			return []*core.Node{slide}
		}
	}
	if cards := c.productCards(s); cards != nil {
		return []*core.Node{cards}
	}
	if replicaStory(s) {
		return c.story(s)
	}
	backdrop := replicaBackdrop(s)
	if backdrop {
		var intro []*core.Node
		if prefix, _, ok := strings.Cut(s.Text, s.Title); ok && s.Title != "" {
			name, subtitle, _ := strings.Cut(strings.TrimSpace(prefix), " ")
			if name != "" && utf8.RuneCountInString(name) <= 20 {
				intro = append(intro, c.node("heading", map[string]any{"text": name, "tag": "div", "color": "#ad84fa", "weight": "700", "align": replicaPair("center", "center"), "advanced": map[string]any{"fontSize": replicaPair("12vw", "14vw")}}))
				if subtitle != "" {
					intro = append(intro, c.node("text", map[string]any{"mode": "plaintext", "text": replicaPlain(subtitle, 300), "color": replicaColor(s.Desktop.Color), "align": replicaPair("center", "center")}))
				}
			}
		}
		hero := c.node("container", map[string]any{"tag": "div", "visual": replicaBackground(s), "layout": map[string]any{"engine": "flex", "flex": map[string]any{"direction": replicaPair("column", "column"), "justify": replicaPair("center", "center")}},
			"advanced": map[string]any{"minHeight": replicaPair(replicaSize(min(s.Desktop.ImageHeight, 900)), replicaSize(min(s.Mobile.ImageHeight, 844)))}}, intro...)
		children = append(children, hero)
		s.Images = nil
	}
	headings := s.Headings
	if len(headings) == 0 && s.Title != "" {
		headings = []string{s.Title}
	}
	bodySize := func(l reference.Layout) int {
		if l.BodyFontSize > 0 {
			return min(28, max(11, l.BodyFontSize))
		}
		return 16
	}
	d, m := bodySize(s.Desktop), bodySize(s.Mobile)
	textStyle := func(d, m int, heading bool) map[string]any {
		color, mc := s.Desktop.BodyColor, s.Mobile.BodyColor
		if heading {
			color, mc = s.Desktop.Color, s.Mobile.Color
		}
		return map[string]any{"fontSize": replicaPair(replicaPixels(d), replicaPixels(m)), "color": replicaPair(replicaColor(color), replicaColor(mc))}
	}
	for index, heading := range headings {
		if strings.TrimSpace(heading) == "" {
			continue
		}
		tag := "h2"
		if !c.hasHeading {
			tag = "h1"
			c.hasHeading = true
		}
		desktopFont, mobileFont := min(96, max(12, s.Desktop.FontSize)), min(54, max(12, s.Mobile.FontSize))
		if index > 0 && len(headings) > 1 && len(s.Images) > 1 {
			desktopFont = min(22, desktopFont)
			mobileFont = min(20, mobileFont)
		}
		children = append(children, c.node("heading", map[string]any{"text": replicaPlain(heading, 500), "tag": tag, "advanced": textStyle(desktopFont, mobileFont, true)}))
	}
	paragraphs := s.Paragraphs
	if len(paragraphs) == 0 && s.Text != "" && len(s.FAQ) == 0 && len(s.Actions) == 0 && len(headings) == 0 {
		paragraphs = []string{s.Text}
	}
	for _, text := range paragraphs {
		if strings.TrimSpace(text) == "" || slices.Contains(headings, text) {
			continue
		}
		children = append(children, c.node("text", map[string]any{"mode": "plaintext", "text": replicaPlain(text, 30000), "advanced": textStyle(d, m, false)}))
	}
	var pictures []*core.Node
	for i, img := range s.Images {
		if replicaURL(img) == "" {
			continue
		}
		mobile := ""
		if i < len(s.MobileImages) {
			mobile = replicaURL(s.MobileImages[i])
		}
		adv := map[string]any{"width": replicaPair("100%", "100%")}
		if fx := replicaImageInteraction(s, i, false); fx != nil {
			adv["interaction"] = fx
		}
		if len(s.Images) == 1 {
			adv["maxWidth"] = replicaPair(replicaSize(s.Desktop.ImageWidth), replicaSize(s.Mobile.ImageWidth))
			adv["maxHeight"] = replicaPair(replicaSize(s.Desktop.ImageHeight), replicaSize(s.Mobile.ImageHeight))
			if s.Kind == "header" {
				adv["width"] = adv["maxWidth"]
			}
		}
		pictures = append(pictures, c.node("image", map[string]any{"src": replicaPair(img, mobile), "objectFit": "contain", "alt": replicaPlain(s.Title, 180), "advanced": adv}))
	}
	if len(pictures) > 1 && len(children) > 0 && splitReplica(s) {
		column := replicaPair("column", "column")
		copyBox := c.node("container", map[string]any{"tag": "div", "layout": map[string]any{"engine": "flex", "flex": map[string]any{"direction": column, "gap": replicaPair("8px", "8px")}},
			"advanced": map[string]any{"width": replicaPair("48%", "100%"), "padding": map[string]any{"desktop": replicaInsets("0px")}}}, children...)
		stack := c.node("container", map[string]any{"tag": "div", "layout": map[string]any{"engine": "flex", "flex": map[string]any{"direction": column, "gap": replicaPair("8px", "8px")}},
			"advanced": map[string]any{"width": replicaPair("100%", "100%"), "padding": map[string]any{"desktop": replicaInsets("0px")}}}, pictures[1:]...)
		grid := c.node("container", map[string]any{"tag": "div", "layout": map[string]any{"engine": "grid", "grid": map[string]any{"columns": map[string]int{"desktop": 2, "mobile": 1}, "columnGap": replicaPair("12px", "12px")}},
			"advanced": map[string]any{"width": replicaPair("48%", "100%"), "padding": map[string]any{"desktop": replicaInsets("0px")}}}, pictures[0], stack)
		children = []*core.Node{grid, copyBox}
	} else if len(pictures) == 1 && len(children) > 0 && splitReplica(s) {
		copyBox := c.node("container", map[string]any{"tag": "div", "layout": map[string]any{"engine": "flex", "flex": map[string]any{"direction": replicaPair("column", "column"), "gap": replicaPair("12px", "10px")}},
			"advanced": map[string]any{"width": replicaPair("48%", "100%"), "padding": map[string]any{"desktop": map[string]string{"top": "0px", "bottom": "0px", "left": "0px", "right": "0px"}}}}, children...)
		children = []*core.Node{pictures[0], copyBox}
	} else if len(pictures) > 1 {
		props := map[string]any{"tag": "div", "layout": map[string]any{"engine": "grid", "grid": map[string]any{
			"columns":   map[string]int{"desktop": min(6, len(pictures), max(1, s.Desktop.Columns)), "mobile": min(3, len(pictures), max(1, s.Mobile.Columns))},
			"columnGap": replicaPair("16px", "8px"), "rowGap": replicaPair("16px", "8px"),
		}}}
		children = append(children, c.node("container", props, pictures...))
	} else {
		children = append(children, pictures...)
	}
	items := make([]map[string]string, 0, len(s.FAQ))
	for _, qa := range s.FAQ {
		answer := html.EscapeString(strings.TrimSpace(qa.Answer))
		if strings.TrimSpace(qa.Question) == "" || answer == "" {
			continue
		}
		if len(qa.Question) > 200 || len(answer) > 2000 {
			children = append(children, c.node("text", map[string]any{"mode": "plaintext", "text": replicaPlain(qa.Question+" "+qa.Answer, 30000)}))
			continue
		}
		items = append(items, map[string]string{"id": fmt.Sprintf("question-%d", len(items)+1), "question": qa.Question, "answer": answer})
	}
	for batch := range slices.Chunk(items, 50) {
		children = append(children, c.node("faq", map[string]any{"items": batch, "oneOpen": true, "variant": "divider", "gap": "4px", "itemBg": replicaColor(s.Desktop.Background), "questionColor": replicaColor(s.Desktop.BodyColor), "answerColor": replicaColor(s.Desktop.BodyColor)}))
	}
	if splitReplica(s) && len(pictures) > 0 && len(children) == 2 && children[1].Type == "core.container" {
		copyBox := children[1]
		for _, a := range s.Actions {
			if url := replicaURL(a.URL); url != "" && a.Label != "" {
				adv := map[string]any{"alignSelf": "start"}
				if bg := replicaColor(s.Desktop.Color); bg != "" {
					adv["backgroundColor"] = map[string]string{"desktop": bg}
				}
				if fg := replicaColor(s.Desktop.Background); fg != "" {
					adv["color"] = map[string]string{"desktop": fg}
				}
				copyBox.Children = append(copyBox.Children, c.node("button", map[string]any{"text": replicaPlain(a.Label, 150), "action": "external", "value": url, "advanced": adv}))
			}
		}
		return children
	}
	if s.Kind == "header" || s.Kind == "footer" {
		if nav := c.navigation(s); nav != nil {
			children = append(children, nav)
		}
		return children
	}
	var links []*core.Node
	for _, action := range s.Actions {
		if strings.TrimSpace(action.Label) == "" {
			continue
		}
		if raw := replicaURL(action.URL); raw != "" {
			adv := map[string]any{"alignSelf": "start", "backgroundColor": map[string]string{"desktop": "transparent"}}
			if fg := replicaColor(s.Desktop.Color); fg != "" {
				adv["color"] = map[string]string{"desktop": fg}
			}
			links = append(links, c.node("button", map[string]any{"text": replicaPlain(action.Label, 150), "action": "external", "value": raw, "size": "sm", "variant": "outline", "advanced": adv}))
		} else {
			links = append(links, c.node("text", map[string]any{"mode": "plaintext", "text": replicaPlain(action.Label, 150)}))
		}
	}
	// 图片链接在缺少图像时常只剩较长的替代文本。保留每个目标，同时给标签留足换行空间。
	if len(links) > 3 {
		cols := max(1, min(4, s.Desktop.ContentWidth/260))
		children = append(children, c.node("container", map[string]any{"tag": "div",
			"layout": map[string]any{"engine": "grid", "grid": map[string]any{"columns": map[string]int{"desktop": cols, "tablet": min(cols, 2), "mobile": 1},
				"columnGap": replicaPair("16px", "0px"), "rowGap": replicaPair("12px", "8px")}},
			"advanced": map[string]any{"width": replicaPair("100%", "100%"), "padding": map[string]any{"desktop": replicaInsets("0px")}}}, links...))
	} else {
		children = append(children, links...)
	}
	if backdrop && len(children) > 1 {
		// 让正文在长滚动区内随屏停留，缺失背景也不会出现一整屏空白。
		body := c.node("container", map[string]any{"tag": "article",
			"layout": map[string]any{"engine": "flex", "flex": map[string]any{"direction": replicaPair("column", "column"), "gap": replicaPair("14px", "10px"), "justify": replicaPair("center", "center")}},
			"advanced": map[string]any{"position": replicaPair("sticky", "sticky"), "offsetY": replicaPair("0px", "0px"),
				"minHeight": replicaPair("85vh", "85vh"), "maxWidth": replicaPair("1040px", "100%"), "alignSelf": "center",
				"padding": map[string]any{"desktop": replicaInsets("32px"), "mobile": replicaInsets("16px")}}}, children[1:]...)
		children = []*core.Node{children[0], body}
	}
	return children
}

// 修正仅根据同一分区两次实际测量的偏差，限制一次变化量，避免误配导致过度修正。
func replicaDimensions(l, actual reference.Layout, flat bool) (width, height, gap, pad string) {
	w, h := l.ContentWidth, l.Height
	if w <= 0 {
		w = l.Width
	}
	g, p := 12, 20
	if flat {
		g, p = 0, 0
	}
	if h < 140 || flat {
		p = 0
	}
	if actual.Height > 0 && h > 0 && !flat {
		delta := min(48, max(-48, h-actual.Height))
		p = max(0, p+delta/2)
		g = max(0, g+min(6, delta/4))
		if actual.ContentWidth > 0 && w > 0 {
			w += min(80, max(-80, w-actual.ContentWidth))
		}
	}
	width = "100%"
	if w > 0 {
		width = replicaPixels(min(w, 4096))
	}
	if h > 0 {
		height = replicaPixels(min(h, 3000))
	}
	return width, height, replicaPixels(g), replicaPixels(p)
}

func splitReplica(s reference.Section) bool {
	return len(s.Actions) <= 3 && (len(s.Images) == 1 || len(s.Images) == 3 && len(s.Headings) > 3) && s.Desktop.ImageWidth > 0 && s.Desktop.ImageWidth*10 <= s.Desktop.ContentWidth*6 && len(s.Headings) > 0
}

func replicaDocument(src *reference.CaptureResult, measured *reference.Comparison) ([]byte, int, error) {
	var c replicaComposer
	var roots []*core.Node
	for i, s := range src.Sections {
		children := c.sectionContent(s)
		if len(children) == 0 {
			continue
		}
		var observed reference.Section
		if measured != nil && i < len(measured.Sections) {
			observed = measured.Sections[i]
		}
		flat := s.Kind == "carousel" || s.Kind == "header"
		w, h, g, p := replicaDimensions(s.Desktop, observed.Desktop, flat)
		mw, mh, mg, mp := replicaDimensions(s.Mobile, observed.Mobile, flat)
		dir, mdir, tag := "column", "column", "section"
		padding := func(v string) map[string]string {
			return map[string]string{"top": v, "bottom": v, "left": "0px", "right": "0px"}
		}
		flex := map[string]any{"gap": replicaPair(g, mg), "wrap": replicaPair("nowrap", "nowrap"), "justify": replicaPair("center", "center")}
		adv := map[string]any{"width": replicaPair("100%", "100%"), "maxWidth": replicaPair(w, mw), "minHeight": replicaPair(h, mh),
			"margin":          map[string]any{"desktop": map[string]string{"left": "auto", "right": "auto"}},
			"padding":         map[string]any{"desktop": padding(p), "mobile": padding(mp)},
			"backgroundColor": replicaPair(replicaColor(s.Desktop.Background), replicaColor(s.Mobile.Background)),
		}
		switch {
		case s.Kind == "header":
			tag, dir, mdir = "header", "row", "row"
			flex["align"] = replicaPair("center", "center")
			flex["justify"] = replicaPair("space-between", "space-between")
			headerPad := func(l reference.Layout) map[string]string {
				v := replicaPixels(min(160, max(0, l.ImageX-l.X)))
				return map[string]string{"left": v, "right": v, "top": "0px", "bottom": "0px"}
			}
			adv["padding"] = map[string]any{"desktop": headerPad(s.Desktop), "mobile": headerPad(s.Mobile)}
			if i+1 < len(src.Sections) && src.Sections[i+1].Desktop.Y < s.Desktop.Y+s.Desktop.Height {
				adv["position"] = replicaPair("absolute", "absolute")
				adv["offsetY"] = replicaPair("0px", "0px")
				adv["zIndex"] = 10
				delete(adv, "backgroundColor")
			}
		case s.Kind == "footer":
			tag = "footer"
		case s.Kind == "carousel":
			adv["maxWidth"] = replicaPair("100%", "100%")
		case replicaStory(s):
			flex["justify"] = replicaPair("flex-start", "flex-start")
			adv["padding"] = map[string]any{"desktop": padding("0px")}
			adv["interaction"] = map[string]any{"scrollStory": "stage"}
			height := func(n, vh int) string { return strconv.Itoa(min(600, max(150, (100*n+vh/2)/vh))) + "vh" }
			adv["minHeight"] = replicaPair(height(s.Desktop.Height, 900), height(s.Mobile.Height, 844))
		case replicaBackdrop(s):
			flex["justify"] = replicaPair("flex-start", "flex-start")
			adv["padding"] = map[string]any{"desktop": padding("0px")}
		case splitReplica(s) && len(children) == 2 && children[1].Type == "core.container":
			dir = "row"
			if s.Desktop.ImageX > s.Desktop.HeadingX {
				dir = "row-reverse"
			}
			if s.Mobile.HeadingY > 0 && s.Mobile.ImageY > s.Mobile.HeadingY {
				mdir = "column-reverse"
			}
			flex["align"] = replicaPair("center", "center")
			flex["justify"] = replicaPair("space-between", "center")
		case len(s.Headings) > 1 && len(s.Paragraphs) == 0 && len(s.Images) == 0 && s.Desktop.Height < 160:
			dir, mdir = "row", "row"
			flex["align"] = replicaPair("center", "center")
			flex["justify"] = replicaPair("space-between", "space-between")
			flex["wrap"] = replicaPair("wrap", "wrap")
		}
		flex["direction"] = replicaPair(dir, mdir)
		props := map[string]any{"tag": tag, "layout": map[string]any{"engine": "flex", "flex": flex}, "advanced": adv}
		n := c.node("container", props, children...)
		n.Name = replicaPlain(s.Title, 80)
		roots = append(roots, n)
	}
	if len(roots) == 0 || c.id > 1500 {
		return nil, 0, aienums.Err(aienums.ErrReplicaDraft)
	}
	out, err := json.MarshalSign(map[string]any{"root": roots, "settings": map[string]any{"layout": map[string]string{"mode": "full"},
		"base": map[string]string{"backgroundColor": replicaColor(src.Sections[0].Desktop.Background)}, "seo": map[string]string{"title": replicaPlain(src.Title, 120), "description": replicaPlain(src.Description, 300)},
	}})
	if err != nil || len(out) > 2<<20 {
		return nil, 0, aienums.Err(aienums.ErrReplicaDraft)
	}
	return out, len(roots), nil
}

func betterReplica(initial, next *reference.Comparison) bool {
	return next.Desktop.MeanError <= initial.Desktop.MeanError && next.Mobile.MeanError <= initial.Mobile.MeanError &&
		(next.Desktop.MeanError+next.Mobile.MeanError < initial.Desktop.MeanError+initial.Mobile.MeanError ||
			(next.Desktop.ChangedPct+next.Mobile.ChangedPct < initial.Desktop.ChangedPct+initial.Mobile.ChangedPct))
}
