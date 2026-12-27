package reference

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"time"
)

type renderKey struct{}
type renderFunc func(context.Context, string, int, int, int) ([]byte, error)

var ErrRendererUnavailable = errors.New("未连接本机渲染扩展")

// WithRenderer 只在当前请求范围绑定本机扩展，不保留跨会话的全局渲染器。
func WithRenderer(ctx context.Context, fn func(context.Context, string, int, int, int) ([]byte, error)) context.Context {
	return context.WithValue(ctx, renderKey{}, renderFunc(fn))
}
func renderer(ctx context.Context) renderFunc {
	f, _ := ctx.Value(renderKey{}).(renderFunc)
	return f
}

type observation struct {
	UncertainFrame bool      `json:"uncertainFrame"`
	Title          string    `json:"title"`
	Height         int       `json:"height"`
	Sections       []Section `json:"sections"`
}

func observe(ctx context.Context, source string, width, height, limit int, a *archive) (*observation, Viewport, error) {
	render := renderer(ctx)
	if render == nil {
		return nil, Viewport{}, ErrRendererUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	raw, err := render(ctx, source, width, height, limit)
	if err != nil {
		return nil, Viewport{}, err
	}
	if ctx.Err() != nil {
		return nil, Viewport{}, ctx.Err()
	}
	sample, vp, err := validateObservation(raw, width, height, limit, a)
	if err != nil {
		return nil, Viewport{}, err
	}
	for i := range sample.Sections {
		s := &sample.Sections[i]
		refs := s.Images
		s.Images = nil
		for _, v := range refs {
			if raw := a.lookup(v); raw != "" {
				s.Images = append(s.Images, raw)
			}
		}
		for j := range s.Slides {
			s.Slides[j].Image = a.lookup(s.Slides[j].Image)
		}
	}
	return sample, vp, nil
}

func (a *archive) lookup(token string) string {
	n, e := strconv.Atoi(token)
	if e != nil || n < 0 || n >= len(a.refs) {
		return ""
	}
	return a.refs[n]
}

func measure(ctx context.Context, desktop, mobile *archive, srcDesktop, srcMobile string) (*CaptureResult, error) {
	if renderer(ctx) == nil {
		return nil, ErrRendererUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	d, dv, e := observe(ctx, srcDesktop, 1440, 900, 11000, desktop)
	if e != nil {
		return nil, e
	}
	m, mv, e := observe(ctx, srcMobile, 390, 844, 15000, mobile)
	if e != nil {
		return nil, e
	}
	out := &CaptureResult{URL: desktop.origin.String(), Title: d.Title, Desktop: dv, Mobile: mv, Images: desktop.images, Sections: d.Sections}
	if d.UncertainFrame || m.UncertainFrame {
		out.Warnings = append(out.Warnings, "frameMismatch")
	}
	if dv.Height > dv.CapturedHeight || mv.Height > mv.CapturedHeight {
		out.Warnings = append(out.Warnings, "clipped")
	}
	for k, v := range mobile.images {
		if _, ok := out.Images[k]; !ok {
			out.Images[k] = v
		}
	}
	matched := make(map[int]bool)
	for i := range out.Sections {
		s := &out.Sections[i]
		best, score := -1, 0
		for j, v := range m.Sections {
			if matched[j] {
				continue
			}
			rank := 0
			if v.Order == s.Order && desktop == mobile {
				rank = 20
			} else if v.Kind == s.Kind {
				rank = 1
				if v.Title != "" && s.Title == v.Title {
					rank += 8
				}
				if i == j {
					rank += 2
				}
			}
			if rank > score {
				best, score = j, rank
			}
		}
		if best >= 0 {
			matched[best] = true
			other := m.Sections[best]
			s.Mobile = other.Desktop
			s.MobileImages = other.Images
			s.MobileSlides = other.Slides
		}
	}
	for j, s := range m.Sections {
		if matched[j] {
			continue
		}
		s.Mobile, s.MobileImages, s.MobileSlides = s.Desktop, s.Images, s.Slides
		s.Desktop, s.Images, s.Slides = Layout{}, nil, nil
		out.Sections = append(out.Sections, s)
	}
	slices.SortStableFunc(out.Sections, func(a, b Section) int { return cmp.Compare(a.Order, b.Order) })
	if slices.ContainsFunc(out.Sections, func(s Section) bool {
		return slices.ContainsFunc(s.ImageEffects, func(fx ImageEffect) bool { return fx.Inferred })
	}) {
		out.Warnings = append(out.Warnings, "backgroundZoomInferred")
	}
	for _, s := range out.Sections {
		for _, refs := range [][]string{s.Images, s.MobileImages} {
			for _, key := range refs {
				if _, ok := out.Images[key]; !ok {
					out.Warnings = append(out.Warnings, "imageMissing")
					return out, nil
				}
			}
		}
	}
	return out, nil
}
