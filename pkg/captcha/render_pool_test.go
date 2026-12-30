package captcha

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func TestCodeEncoderIsolatesConcurrentImages(t *testing.T) {
	for id := range 8 {
		t.Run("独立图片", func(t *testing.T) {
			t.Parallel()
			for step := range 5 {
				w, h := 117+step*7, 37+id
				img := image.NewRGBA(image.Rect(0, 0, w, h))
				for y := range h {
					for x := range w {
						img.SetRGBA(x, y, color.RGBA{R: uint8(id * 10), G: uint8(x), B: uint8(y), A: 255})
					}
				}
				url, err := encodeCodeImage(*img)
				if err != nil {
					t.Fatal(err)
				}
				text, ok := strings.CutPrefix(url, dataURLPrefix)
				if !ok {
					t.Fatal("图片缺少 PNG 前缀")
				}
				encoded, err := base64.StdEncoding.DecodeString(text)
				if err != nil {
					t.Fatal(err)
				}
				got, err := png.Decode(bytes.NewReader(encoded))
				if err != nil {
					t.Fatal(err)
				}
				if got.Bounds() != img.Bounds() {
					t.Fatalf("图片尺寸串用 %v", got.Bounds())
				}
				for y := range h {
					for x := range w {
						want := color.RGBA{R: uint8(id * 10), G: uint8(x), B: uint8(y), A: 255}
						if img.RGBAAt(x, y) != want || color.RGBAModel.Convert(got.At(x, y)) != want {
							t.Fatalf("像素 (%d,%d) 改变或串用", x, y)
						}
					}
				}
			}
		})
	}
}

func TestCodeEncoderReportsInvalidImage(t *testing.T) {
	if url, err := encodeCodeImage(image.RGBA{}); err == nil || url != "" {
		t.Fatalf("无效图片须返回编码错误，得到 %v，长度 %d", err, len(url))
	}
}

func BenchmarkRenderCodePNG(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if data, err := renderCodeDataURL("482617", defaultImgWidth, defaultImgHeight); err != nil || len(data) <= len(dataURLPrefix) {
			b.Fatalf("编码失败 %v", err)
		}
	}
}

func TestCodePaletteContainsOnlyVisibleColors(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 1))
	hidden := color.RGBA{R: 82, A: 255}
	first := color.RGBA{G: 51, A: 255}
	second := color.RGBA{B: 120, A: 255}
	img.SetRGBA(0, 0, hidden)
	img.SetRGBA(1, 0, second)
	img.SetRGBA(0, 0, first)
	img.SetRGBA(2, 0, first)
	indexed := visiblePalette(img)
	if indexed == nil || len(indexed.Palette) != 2 || indexed.Palette[0] != first || indexed.Palette[1] != second || !bytes.Equal(indexed.Pix, []byte{0, 1, 0}) {
		t.Fatal("调色板须仅按可见颜色首次出现顺序构建，不应包含遮挡前的颜色")
	}
	img.SetRGBA(2, 0, color.RGBA{})
	if visiblePalette(img) != nil {
		t.Fatal("透明像素应使用原始 PNG 路径")
	}
}

func TestCodePaletteBitDepthAndFallback(t *testing.T) {
	for _, tc := range []struct{ n, depth, kind int }{{16, 4, 3}, {17, 8, 3}, {256, 8, 3}, {257, 8, 2}} {
		img := image.NewRGBA(image.Rect(0, 0, tc.n, 1))
		for x := range tc.n {
			img.SetRGBA(x, 0, color.RGBA{R: uint8(x), G: uint8(x >> 8), A: 255})
		}
		url, err := encodeCodeImage(*img)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(url, dataURLPrefix))
		if err != nil {
			t.Fatal(err)
		}
		// PNG 首块为 IHDR，宽高后的两个字节分别为位深与颜色类型。
		if len(raw) < 26 || int(raw[24]) != tc.depth || int(raw[25]) != tc.kind {
			t.Fatalf("%d 色图编码类型或位深错误", tc.n)
		}
		got, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		for x := range tc.n {
			if color.RGBAModel.Convert(got.At(x, 0)) != img.RGBAAt(x, 0) {
				t.Fatalf("%d 色图像素 %d 不一致", tc.n, x)
			}
		}
	}
}
