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

func TestCodeWorkspacePNG(t *testing.T) {
	for _, colors := range []int{1, 16, 17, 256, 257} {
		img := image.NewRGBA(image.Rect(0, 0, defaultImgWidth, defaultImgHeight))
		for i := range defaultImgWidth * defaultImgHeight {
			n := i % colors
			img.SetRGBA(i%defaultImgWidth, i/defaultImgWidth, color.RGBA{R: uint8(n), G: uint8(n >> 8), A: 255})
		}
		var original image.Image = img
		if indexed := visiblePalette(img); indexed != nil {
			original = indexed
		}
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, original); err != nil {
			t.Fatal(err)
		}
		want := dataURLPrefix + base64.StdEncoding.EncodeToString(encoded.Bytes())
		w := codeWorkspaces.Get().(*codeWorkspace)
		if *w != (codeWorkspace{}) {
			t.Fatal("借出的工作区有残留内容")
		}
		indexed := &image.Paletted{Pix: w.indices[:], Stride: defaultImgWidth, Rect: img.Rect}
		// 缩小可用容量，验证临时扩容不会截断结果，回收后返回值仍然有效。
		got, err := encodeCodePNG(*img, fillVisiblePalette(img, indexed), w.raw[:0:32], w.url[:0:32])
		w.release()
		if err != nil || got != want {
			t.Fatalf("%d 色图编码不一致，错误 %v", colors, err)
		}
	}
}

func TestCodeRenderConcurrent(t *testing.T) {
	for range 8 {
		t.Run("并发绘制", func(t *testing.T) {
			t.Parallel()
			for _, width := range []int{defaultImgWidth, defaultImgWidth + 1, defaultImgWidth, 1025} {
				url, err := renderCodeDataURL("482617", width, defaultImgHeight)
				if err != nil {
					t.Fatal(err)
				}
				raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(url, dataURLPrefix))
				if err != nil {
					t.Fatal(err)
				}
				img, err := png.Decode(bytes.NewReader(raw))
				if err != nil {
					t.Fatal(err)
				}
				if img.Bounds() != image.Rect(0, 0, width, defaultImgHeight) {
					t.Fatalf("并发绘制串用图片，宽度 %d，得到 %v", width, img.Bounds())
				}
			}
		})
	}
}
