package captcha

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"
)

const (
	defaultImgWidth  = 120
	defaultImgHeight = 40
)

const dataURLPrefix = "data:image/png;base64,"

var digitGlyphs = [10][7]string{
	{"01110", "10001", "10011", "10101", "11001", "10001", "01110"},
	{"00100", "01100", "00100", "00100", "00100", "00100", "01110"},
	{"01110", "10001", "00001", "00010", "00100", "01000", "11111"},
	{"11111", "00010", "00100", "00010", "00001", "10001", "01110"},
	{"00010", "00110", "01010", "10010", "11111", "00010", "00010"},
	{"11111", "10000", "11110", "00001", "00001", "10001", "01110"},
	{"00110", "01000", "10000", "11110", "10001", "10001", "01110"},
	{"11111", "10001", "00001", "00010", "00100", "00100", "00100"},
	{"01110", "10001", "10001", "01110", "10001", "10001", "01110"},
	{"01110", "10001", "10001", "01111", "00001", "00010", "01100"},
}

func (s *CaptchaService) GenerateImage(ctx context.Context) (id, image string, err error) {
	id, code, err := s.IssueDigits(ctx)
	if err != nil {
		return "", "", err
	}
	image, err = renderCodeDataURL(code, s.imgWidth(), s.imgHeight())
	if err != nil {
		return "", "", fmt.Errorf("验证码 PNG 编码失败: %w", err)
	}
	return id, image, nil
}

func (s *CaptchaService) imgWidth() int {
	if s.config.Width > 0 {
		return s.config.Width
	}
	return defaultImgWidth
}

func (s *CaptchaService) imgHeight() int {
	if s.config.Height > 0 {
		return s.config.Height
	}
	return defaultImgHeight
}

// 标准库的 PNG 压缩工作区由编码器自行借还。
type pngBufferPool struct{ buffers sync.Pool }

func (p *pngBufferPool) Get() *png.EncoderBuffer {
	buf, _ := p.buffers.Get().(*png.EncoderBuffer)
	return buf
}
func (p *pngBufferPool) Put(buf *png.EncoderBuffer) {
	p.buffers.Put(buf)
}

var codeEncoder = png.Encoder{BufferPool: &pngBufferPool{}}

// 仅复用定长字节数组。PNG 和 Base64 超出预留空间时正常扩容，扩容结果不入池。
type codeWorkspace struct {
	rgba    [4 * defaultImgWidth * defaultImgHeight]byte
	indices [defaultImgWidth * defaultImgHeight]byte
	raw     [1024]byte
	url     [1536]byte
}

var codeWorkspaces = sync.Pool{New: func() any { return new(codeWorkspace) }}

func (w *codeWorkspace) release() {
	*w = codeWorkspace{}
	codeWorkspaces.Put(w)
}

func renderCodeDataURL(code string, width, height int) (string, error) {
	rect := image.Rect(0, 0, width, height)
	if width != defaultImgWidth || height != defaultImgHeight {
		img := image.NewRGBA(rect)
		drawCode(img, code, width, height)
		return encodeCodeImage(*img)
	}

	w := codeWorkspaces.Get().(*codeWorkspace)
	defer w.release()
	img := image.RGBA{Pix: w.rgba[:], Stride: 4 * width, Rect: rect}
	drawCode(&img, code, width, height)
	indexed := &image.Paletted{Pix: w.indices[:], Stride: width, Rect: rect, Palette: make(color.Palette, 0, 16)}
	return encodeCodePNG(img, fillVisiblePalette(&img, indexed), w.raw[:0], w.url[:0])
}

func drawCode(img *image.RGBA, code string, width, height int) {
	bg := color.RGBA{
		R: uint8(randInt(200, 246)),
		G: uint8(randInt(200, 246)),
		B: uint8(randInt(200, 246)),
		A: 255,
	}
	for x := 0; x < width; x++ {
		img.SetRGBA(x, 0, bg)
	}
	for y := 1; y < height; y++ {
		copy(img.Pix[y*img.Stride:], img.Pix[:img.Stride])
	}

	lineCount := 2 + randInt(0, 2)
	for i := 0; i < lineCount; i++ {
		drawLine(img,
			randInt(0, width), randInt(0, height),
			randInt(0, width), randInt(0, height),
			randDeepColor(180, 220),
		)
	}

	n := len(code)
	if n > 0 {
		cellW := width / n
		glyphW, glyphH := 5.0, 7.0

		scale := int(math.Min(float64(height)*0.6/glyphH, float64(cellW)*0.8/glyphW))
		if scale < 2 {
			scale = 2
		}
		thickness := scale - 1
		if thickness < 1 {
			thickness = 1
		}
		jitter := scale
		if jitter < 1 {
			jitter = 1
		}
		for i := 0; i < n; i++ {
			digit := int(code[i] - '0')
			if digit < 0 || digit > 9 {
				continue
			}
			cx := cellW*i + cellW/2 + randInt(-jitter, jitter+1)
			cy := height/2 + randInt(-jitter, jitter+1)
			angle := float64(randInt(-25, 26)) * math.Pi / 180

			drawGlyph(img, digit, cx, cy, scale, thickness, angle, randDeepColor(0, 60))
		}
	}
}

func encodeCodeImage(img image.RGBA) (string, error) {
	return encodeCodePNG(img, visiblePalette(&img), nil, nil)
}

func encodeCodePNG(img image.RGBA, indexed *image.Paletted, raw, url []byte) (string, error) {
	encoder := &codeEncoder
	// 标准库会保留逐行过滤缓冲。超宽图片单独编码，避免把大行缓冲留在池里。
	if img.Rect.Dx() > 1024 {
		encoder = &png.Encoder{}
	}
	buf := bytes.NewBuffer(raw)
	var err error
	if indexed != nil {
		err = encoder.Encode(buf, indexed)
		indexed.Pix = nil
		indexed.Palette = nil
	} else {
		err = encoder.Encode(buf, &img)
	}
	// 标准库工作区可能持有输入与输出指针。清空局部结构，避免保留上次请求的像素和 PNG。
	raw = buf.Bytes()
	*buf = bytes.Buffer{}
	img.Pix = nil
	if err != nil {
		return "", err
	}
	url = append(url, dataURLPrefix...)
	return string(base64.StdEncoding.AppendEncode(url, raw)), nil
}

func drawGlyph(img *image.RGBA, digit, cx, cy, scale, thickness int, angle float64, col color.RGBA) {
	glyph := digitGlyphs[digit]
	cos, sin := math.Cos(angle), math.Sin(angle)
	halfW, halfH := 2.5, 3.0
	for row := 0; row < 7; row++ {
		for cc := 0; cc < 5; cc++ {
			if glyph[row][cc] != '1' {
				continue
			}
			gx := (float64(cc) + 0.5 - halfW) * float64(scale)
			gy := (float64(row) + 0.5 - halfH) * float64(scale)
			px := cx + int(math.Round(gx*cos-gy*sin))
			py := cy + int(math.Round(gx*sin+gy*cos))
			drawBlock(img, px, py, thickness, col)
		}
	}
}

func drawBlock(img *image.RGBA, x, y, size int, col color.RGBA) {
	half := size / 2
	for dy := -half; dy <= half; dy++ {
		for dx := -half; dx <= half; dx++ {
			px, py := x+dx, y+dy
			if px < 0 || py < 0 || px >= img.Bounds().Dx() || py >= img.Bounds().Dy() {
				continue
			}
			img.SetRGBA(px, py, col)
		}
	}
}

func drawLine(img *image.RGBA, x0, y0, x1, y1 int, col color.RGBA) {
	dx := abs(x1 - x0)
	dy := -abs(y1 - y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx + dy
	bounds := img.Bounds()
	for {
		if x0 >= 0 && y0 >= 0 && x0 < bounds.Dx() && y0 < bounds.Dy() {
			img.SetRGBA(x0, y0, col)
		}
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

func randDeepColor(lo, hi int) color.RGBA {
	return color.RGBA{
		R: uint8(randInt(lo, hi)),
		G: uint8(randInt(lo, hi)),
		B: uint8(randInt(lo, hi)),
		A: 255,
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// 仅按最终可见像素第一次出现的顺序建立调色板，不携带绘制过程。
// 超过 PNG 索引色范围或遇到非不透明像素时，保留原图编码。
func visiblePalette(img *image.RGBA) *image.Paletted {
	return fillVisiblePalette(img, image.NewPaletted(img.Rect, make(color.Palette, 0, 16)))
}

func fillVisiblePalette(img *image.RGBA, out *image.Paletted) *image.Paletted {
	index := make(map[color.RGBA]uint8, 16)
	var previous color.RGBA
	var id uint8
	for y := 0; y < img.Rect.Dy(); y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+img.Rect.Dx()*4]
		dst := out.Pix[y*out.Stride : y*out.Stride+out.Stride]
		for x := range dst {
			p := row[4*x : 4*x+4]
			c := color.RGBA{R: p[0], G: p[1], B: p[2], A: p[3]}
			if c.A != 255 {
				return nil
			}
			if c != previous {
				var ok bool
				id, ok = index[c]
				if !ok {
					if len(out.Palette) == 256 {
						return nil
					}
					id = uint8(len(out.Palette))
					index[c] = id
					out.Palette = append(out.Palette, c)
				}
				previous = c
			}
			dst[x] = id
		}
	}
	return out
}
