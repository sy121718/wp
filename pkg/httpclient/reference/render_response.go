package reference

import (
	"bytes"
	"errors"
	"image/png"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	json "go_wp/pkg/jsonx"
)

var (
	errRenderResult = errors.New("本机渲染结果无效或超限")
	textLink        = regexp.MustCompile(`(?i)https?://[^\s<>"']+`)
	hexTint         = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	dangerousText   = regexp.MustCompile(`(?i)\b(?:javascript|vbscript|file|data)\s*:|\bbearer\s+\S+|\b(?:refresh[_-]?token|secret[_-]?key|passwd|auth[_-]?token|token|passcode)\s*[:=]\s*\S+|\x00`)
)

// 扩展回传属于不可信输入。先限制响应、集合规模与位图尺寸，再解码像素。
// 页面链接必须来自本次清洗后的原文，媒体只接受服务端已分配的资源编号。
func validateObservation(raw []byte, width, height, limit int, a *archive) (*observation, Viewport, error) {
	var reply struct {
		Observation json.RawMessage `json:"observation"`
		PNG         []byte          `json:"png"`
	}
	var vp Viewport
	strict := json.RejectUnknownMembers(true)
	if len(raw) == 0 || len(raw) > 32<<20 || !json.Valid(raw) || json.Unmarshal(raw, &reply, strict) != nil || len(reply.PNG) > 21<<20 ||
		len(reply.Observation) > 4<<20 || bytes.Count(reply.Observation, []byte(",")) > 120000 ||
		bytes.Count(reply.Observation, []byte("{")) > 20000 || bytes.Count(reply.Observation, []byte("[")) > 10000 {
		return nil, vp, errRenderResult
	}
	var result observation
	if json.Unmarshal(reply.Observation, &result, strict) != nil || !validText(result.Title, 300) ||
		result.Height < height || result.Height > 1000000 || len(result.Sections) == 0 || len(result.Sections) > 64 {
		return nil, vp, errRenderResult
	}
	order := 0
	for _, s := range result.Sections {
		if s.Order <= order || s.Order > 30000 || !a.validSection(s) {
			return nil, vp, errRenderResult
		}
		order = s.Order
	}
	captureHeight := min(limit, result.Height)
	info, err := png.DecodeConfig(bytes.NewReader(reply.PNG))
	if err != nil || info.Width != width || info.Height != captureHeight {
		return nil, vp, errRenderResult
	}
	r := bytes.NewReader(reply.PNG)
	if _, err = png.Decode(r); err != nil || r.Len() != 0 {
		return nil, vp, errRenderResult
	}
	return &result, Viewport{Width: width, Height: result.Height, CapturedHeight: captureHeight, PNG: reply.PNG}, nil
}

func validText(s string, n int) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > n || privateText.MatchString(s) || dangerousText.MatchString(s) {
		return false
	}
	for _, link := range textLink.FindAllString(s, -1) {
		if !publicLink(link) || strings.ContainsAny(link, "?#") {
			return false
		}
	}
	return true
}

func validLayout(l Layout) bool {
	for _, n := range []int{l.X, l.Y, l.HeadingX, l.HeadingY, l.ImageX, l.ImageY} {
		if n < -1000000 || n > 1000000 {
			return false
		}
	}
	for _, n := range []int{l.Width, l.Height, l.ContentWidth, l.ImageWidth, l.ImageHeight} {
		if n < 0 || n > 1000000 {
			return false
		}
	}
	return l.FontSize >= 0 && l.FontSize <= 4096 && l.BodyFontSize >= 0 && l.BodyFontSize <= 4096 && l.Columns >= 1 && l.Columns <= 16 &&
		validText(l.Color, 180) && validText(l.BodyColor, 180) && validText(l.Background, 180) && validText(l.FontFamily, 160)
}

func (a *archive) validRef(id string) bool {
	n, e := strconv.Atoi(id)
	return e == nil && n >= 0 && n < len(a.refs) && strconv.Itoa(n) == id && a.refs[n] != ""
}

func (a *archive) validLink(link string) bool {
	return link == "" || a.links[link] && a.resolveLink(link) == link && !privateText.MatchString(link)
}

func (a *archive) validSection(s Section) bool {
	switch s.Kind {
	case "content", "header", "footer", "hero", "faq", "gallery", "carousel":
	default:
		return false
	}
	if !validLayout(s.Desktop) || s.Mobile != (Layout{}) || len(s.MobileImages) != 0 || len(s.MobileSlides) != 0 ||
		!validText(s.Title, 300) || !validText(s.Text, 5000) || len(s.Headings) > 24 || len(s.Paragraphs) > 24 ||
		len(s.Actions) > 48 || len(s.FAQ) > 20 || len(s.Slides) > 20 || len(s.Images) > 32 || len(s.ImageEffects) > len(s.Images) || len(s.Tracks) > 4 {
		return false
	}
	for _, v := range s.Headings {
		if !validText(v, 300) {
			return false
		}
	}
	for _, v := range s.Paragraphs {
		if !validText(v, 1200) {
			return false
		}
	}
	for _, v := range s.FAQ {
		if !validText(v.Question, 300) || !validText(v.Answer, 1800) {
			return false
		}
	}
	for _, v := range s.Actions {
		if v.URL == "" || !a.validLink(v.URL) || !validText(v.Label, 100) {
			return false
		}
	}
	for _, v := range s.Slides {
		if !validText(v.Title, 300) || !validText(v.Text, 600) || !a.validLink(v.URL) || v.Image != "" && !a.validRef(v.Image) {
			return false
		}
	}
	for _, v := range s.Images {
		if !a.validRef(v) {
			return false
		}
	}
	seen := map[int]bool{}
	for _, v := range s.ImageEffects {
		if v.Index < 0 || v.Index >= len(s.Images) || seen[v.Index] || !(v.Hover || v.Focus) || v.Zoom != 0 && (v.Zoom <= 1 || v.Zoom > 1.5) ||
			(v.Inferred && (!v.Glow || v.Zoom <= 1)) || v.Tint != "" && !hexTint.MatchString(v.Tint) {
			return false
		}
		seen[v.Index] = true
	}
	roles := map[string]bool{}
	for _, v := range s.Tracks {
		if roles[v.Role] || !validTrack(v) {
			return false
		}
		roles[v.Role] = true
	}
	return true
}

func validTrack(t ScrollTrack) bool {
	switch t.Role {
	case "title", "background", "veil", "body":
	default:
		return false
	}
	if len(t.Colors) > 8 || t.Angle <= -360 || t.Angle >= 360 || !validText(t.Text, 120) || len(t.Frames) < 2 || len(t.Frames) > 32 || t.Role != "title" && (len(t.Colors) > 0 || strings.TrimSpace(t.Text) != "") {
		return false
	}
	for _, c := range t.Colors {
		if !hexTint.MatchString(c) {
			return false
		}
	}
	valid := func(v *float64, min, max float64) bool { return v == nil || !math.IsNaN(*v) && *v >= min && *v <= max }
	last := -1.
	for _, f := range t.Frames {
		if f.Offset < 0 || f.Offset > 100 || f.Offset < last || !valid(f.Opacity, 0, 1) || !valid(f.Scale, .05, 16) ||
			!valid(f.Y, -500, 500) || !valid(f.Blur, 0, 32) || !valid(f.Brightness, 0, 3) {
			return false
		}
		last = f.Offset
	}
	return true
}
