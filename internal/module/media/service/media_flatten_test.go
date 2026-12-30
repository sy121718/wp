package mediaservice

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math/rand/v2"
	"slices"
	"testing"

	mediamodel "go_wp/internal/module/media/model"
)

// 以原实现的标准库白底合成为逐像素、逐字节对照。
func referenceWhite(src image.Image) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, image.White, image.Point{}, draw.Src)
	draw.Draw(dst, b, src, b.Min, draw.Over)
	return dst
}

func TestFlattenWhiteExact(t *testing.T) {
	for _, kind := range []string{"nrgba", "rgba", "opaque"} {
		t.Run(kind, func(t *testing.T) {
			parent := image.Rect(-5, -3, 263, 265)
			rect := image.Rect(-2, 1, 254, 257)
			canvas := image.NewNRGBA(parent)
			img := canvas.SubImage(rect).(*image.NRGBA)
			rng := rand.New(rand.NewPCG(1234, 5678))
			for a := 0; a < 256; a++ {
				for c := 0; c < 256; c++ {
					p := color.NRGBA{R: byte(c), G: byte(rng.Uint32()), B: byte(rng.Uint32()), A: byte(a)}
					if kind == "opaque" {
						p.A = 255
					}
					img.SetNRGBA(rect.Min.X+c, rect.Min.Y+a, p)
				}
			}
			var src image.Image = img
			if kind == "rgba" {
				premult := &image.RGBA{Rect: rect, Stride: img.Stride, Pix: img.Pix}
				for y := rect.Min.Y; y < rect.Max.Y; y++ {
					for x := rect.Min.X; x < rect.Max.X; x++ {
						premult.Set(x, y, img.At(x, y))
					}
				}
				src = premult
			}
			want := referenceWhite(src)
			got := flattenToOpaque(src).(*image.RGBA)
			if &got.Pix[0] != &img.Pix[0] {
				t.Fatal("整图发生了额外复制")
			}
			for y := parent.Min.Y; y < parent.Max.Y; y++ {
				for x := parent.Min.X; x < parent.Max.X; x++ {
					if !image.Pt(x, y).In(rect) {
						if canvas.NRGBAAt(x, y) != (color.NRGBA{}) {
							t.Fatalf("越界写入 %d,%d", x, y)
						}
						continue
					}
					if got.RGBAAt(x, y) != want.RGBAAt(x, y) {
						t.Fatalf("白底合成错误 (%d,%d) 得到 %v，期望 %v", x, y, got.RGBAAt(x, y), want.RGBAAt(x, y))
					}
				}
			}
			var a, b bytes.Buffer
			opts := &jpeg.Options{Quality: variantJPEGQuality}
			if err := jpeg.Encode(&a, want, opts); err != nil {
				t.Fatal(err)
			}
			if err := jpeg.Encode(&b, got, opts); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(a.Bytes(), b.Bytes()) {
				t.Fatal("JPEG 输出发生变化")
			}
		})
	}
}

func TestVariantOrderKeepsWebPAlpha(t *testing.T) {
	var records []*mediamodel.MediaVariantEntity
	for _, typ := range mediamodel.VariantTypes() {
		records = append(records, &mediamodel.MediaVariantEntity{VariantType: typ})
	}
	old := slices.Clone(records)
	src := image.NewNRGBA(image.Rect(0, 0, 19, 31))
	src.SetNRGBA(1, 1, color.NRGBA{R: 17, G: 41, B: 201, A: 97})
	before := slices.Clone(src.Pix)
	order := variantEncodingOrder(records)
	if !slices.Equal(records, old) || order[len(order)-1].VariantType != mediamodel.VariantTypeFull {
		t.Fatal("返回顺序或原图所有权错误")
	}
	seen := false
	for _, rec := range order {
		if !bytes.Equal(src.Pix, before) {
			t.Fatalf("%s 编码前原图已被改写", rec.VariantType)
		}
		img, err := buildVariantImage(src, rec.VariantType)
		if err != nil {
			t.Fatal(err)
		}
		data, _, err := encodeVariantBytes(img, rec.VariantType)
		if err != nil {
			t.Fatal(err)
		}
		if rec.VariantType == mediamodel.VariantTypeWebp {
			out, format, err := image.Decode(bytes.NewReader(data))
			if err != nil || format != "webp" {
				t.Fatalf("WebP 解码失败 %v %v", format, err)
			}
			_, _, _, a := out.At(1, 1).RGBA()
			if a != 97*0x101 {
				t.Fatalf("WebP 透明度为 %d", a)
			}
			seen = true
		}
	}
	if !seen {
		t.Fatal("没有生成 WebP")
	}
}
