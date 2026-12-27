package reference

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"maps"
	"slices"

	"go_wp/pkg/httpclient"
)

// Capture 的离线分支从不创建网络请求。缺失样式或位图不会退回联网模式。
func Capture(ctx context.Context, rawURL string, snapshot []byte) (*CaptureResult, error) {
	return CapturePair(ctx, rawURL, snapshot, nil)
}

// CapturePair 仅合并同一公开页面的两份归档。每端仍使用各自保存的页面和 CSS。
func CapturePair(ctx context.Context, rawURL string, snapshot, mobile []byte) (*CaptureResult, error) {
	base, e := captureBase(rawURL)
	if e != nil {
		return nil, e
	}
	if len(snapshot) > snapshotLimit || len(mobile) > snapshotLimit-len(snapshot) || len(snapshot) == 0 && len(mobile) > 0 {
		return nil, errArchive
	}
	if len(snapshot) == 0 && renderer(ctx) == nil {
		return nil, ErrRendererUnavailable
	}
	var client *httpclient.Client
	mode := "html"
	if len(snapshot) == 0 {
		snapshot, e = pageSource(ctx, pageClient, rawURL)
		if e != nil {
			return nil, e
		}
		client = assetClient
		mode = "https"
	} else if !bytes.HasPrefix(bytes.TrimSpace(bytes.TrimPrefix(snapshot, []byte("\xef\xbb\xbf"))), []byte("<")) {
		mode = "mhtml"
	}
	a, e := openArchive(base, snapshot)
	if e != nil {
		return nil, e
	}
	b := a
	if len(mobile) > 0 {
		if mode != "mhtml" || bytes.HasPrefix(bytes.TrimSpace(bytes.TrimPrefix(mobile, []byte("\xef\xbb\xbf"))), []byte("<")) {
			return nil, errArchive
		}
		b, e = openArchive(base, mobile)
		if e != nil {
			return nil, e
		}
		mode = "mhtml-pair"
	}
	first, desc, e := a.document(ctx, client, "")
	if e != nil {
		return nil, e
	}
	second := first
	if b != a {
		second, _, e = b.document(ctx, nil, "")
		if e != nil {
			return nil, e
		}
	}
	result, e := measure(ctx, a, b, first, second)
	if e != nil {
		return nil, e
	}
	result.Mode = mode
	result.Description = desc
	return result, nil
}

// Compare 只读内存中已有的位图。候选页面的脚本、表单和外部资源不能参与执行。
func Compare(ctx context.Context, original *CaptureResult, html, css string) (*Comparison, error) {
	if original == nil || len(html) == 0 || len(html) > htmlLimit || len(css) > cssLimit {
		return nil, errArchive
	}
	if renderer(ctx) == nil {
		return nil, ErrRendererUnavailable
	}
	base, e := captureBase(original.URL)
	if e != nil {
		return nil, e
	}
	a, e := openArchive(base, []byte(html))
	if e != nil {
		return nil, e
	}
	a.candidate = true
	for _, key := range slices.Sorted(maps.Keys(original.Images)) {
		img := original.Images[key]
		a.addAsset(a.asset(base, key, false), img.MIME, img.Data)
	}
	src, _, e := a.document(ctx, nil, css)
	if e != nil {
		return nil, e
	}
	candidate, e := measure(ctx, a, a, src, src)
	if e != nil {
		return nil, e
	}
	d, e := difference(ctx, original.Desktop, candidate.Desktop)
	if e != nil {
		return nil, e
	}
	m, e := difference(ctx, original.Mobile, candidate.Mobile)
	if e != nil {
		return nil, e
	}
	return &Comparison{Desktop: d, Mobile: m, Sections: candidate.Sections}, nil
}

func decodeView(view Viewport) (*image.RGBA, error) {
	info, e := png.DecodeConfig(bytes.NewReader(view.PNG))
	if e != nil || info.Width != view.Width || info.Height != view.CapturedHeight || info.Width > 1440 || info.Height > 15000 {
		return nil, errors.New("截图尺寸无效")
	}
	img, e := png.Decode(bytes.NewReader(view.PNG))
	if e != nil {
		return nil, e
	}
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba, nil
	}
	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Bounds(), img, image.Point{}, draw.Src)
	return rgba, nil
}

// 对齐左上角，逐像素计算 RGB 平均绝对误差和任一通道相差超过 12 的像素占比。
// 不拉伸，不对齐内容，不忽略高度差，超出较短画面的区域计作完全不符。
func difference(ctx context.Context, original, candidate Viewport) (Difference, error) {
	out := Difference{Candidate: candidate}
	if original.Width != candidate.Width {
		return out, errors.New("截图宽度不一致")
	}
	src, e := decodeView(original)
	if e != nil {
		return out, e
	}
	dst, e := decodeView(candidate)
	if e != nil {
		return out, e
	}
	width, height := original.Width, max(original.CapturedHeight, candidate.CapturedHeight)
	common := width * min(original.CapturedHeight, candidate.CapturedHeight)
	img := image.NewGray(image.Rect(0, 0, width, height))
	var changed, total int64
	for i := range img.Pix {
		if i%65536 == 0 && ctx.Err() != nil {
			return out, ctx.Err()
		}
		peak := 0
		if i >= common {
			peak = 255
			total += 765
		} else {
			for c := range 3 {
				delta := int(src.Pix[4*i+c]) - int(dst.Pix[4*i+c])
				if delta < 0 {
					delta = -delta
				}
				peak = max(peak, delta)
				total += int64(delta)
			}
		}
		if peak > 12 {
			changed++
		}
		img.Pix[i] = uint8(peak)
	}
	n := float64(width * height)
	out.ChangedPct = float64(changed) * 100 / n
	out.MeanError = float64(total) * 100 / (765 * n)
	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if e = encoder.Encode(&buf, img); e != nil {
		return out, e
	}
	out.DiffPNG = buf.Bytes()
	return out, nil
}
