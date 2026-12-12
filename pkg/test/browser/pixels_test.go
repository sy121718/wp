package browser

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestPixelDiff(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 7, 5))
	encode := func() []byte {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	base := encode()
	if n, _, diff, err := PixelDiff(base, base); err != nil || n != 0 || diff != nil {
		t.Fatal("相同图片误报")
	}
	img.Set(1, 1, color.White)
	img.Set(6, 3, color.Black)
	n, box, diff, err := PixelDiff(base, encode())
	if err != nil || n != 2 || box != image.Rect(1, 1, 7, 4) || diff.NRGBAAt(1, 1).A == 0 || diff.NRGBAAt(2, 2).A != 0 {
		t.Fatalf("差异像素或范围错误 %d %v %v", n, box, err)
	}
	img = image.NewNRGBA(image.Rect(0, 0, 8, 5))
	for _, bad := range [][]byte{nil, encode()} {
		if _, _, _, err := PixelDiff(base, bad); err == nil {
			t.Fatal("损坏或尺寸不同的截图不能通过")
		}
	}
}
