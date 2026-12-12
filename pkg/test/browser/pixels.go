package browser

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/chromedp/chromedp"
)

// Screenshot 在字体、动画等场景条件稳定后由调用者采集当前视口。
func (s *Session) Screenshot() ([]byte, error) {
	return chromedp.Run(s.ctx, chromedp.CaptureScreenshot())
}

// PixelDiff 比较解码后的像素，返回实际差异数、最小外接框及透明底差异图。
func PixelDiff(before, after []byte) (int, image.Rectangle, *image.NRGBA, error) {
	a, err := png.Decode(bytes.NewReader(before))
	if err != nil {
		return 0, image.Rectangle{}, nil, fmt.Errorf("基线截图：%w", err)
	}
	if bytes.Equal(before, after) {
		return 0, image.Rectangle{}, nil, nil
	}
	b, err := png.Decode(bytes.NewReader(after))
	if err != nil {
		return 0, image.Rectangle{}, nil, fmt.Errorf("当前截图：%w", err)
	}
	if a.Bounds() != b.Bounds() {
		return 0, image.Rectangle{}, nil, fmt.Errorf("视口大小不同：%v / %v", a.Bounds(), b.Bounds())
	}
	var rect image.Rectangle
	var diff *image.NRGBA
	count := 0
	for y := 0; y < a.Bounds().Dy(); y++ {
		for x := 0; x < a.Bounds().Dx(); x++ {
			ar, ag, ab, aa := a.At(x, y).RGBA()
			br, bg, bb, ba := b.At(x, y).RGBA()
			if ar == br && ag == bg && ab == bb && aa == ba {
				continue
			}
			if diff == nil {
				diff = image.NewNRGBA(a.Bounds())
			}
			diff.SetNRGBA(x, y, color.NRGBA{R: 255, B: 96, A: 255})
			rect = rect.Union(image.Rect(x, y, x+1, y+1))
			count++
		}
	}
	return count, rect, diff, nil
}

// CheckPixels 针对固定环境下的静态场景，失败时分别保存原图、当前图与差异图，不更新历史基线。
func CheckPixels(t testing.TB, name string, before, after []byte) {
	t.Helper()
	count, rect, diff, err := PixelDiff(before, after)
	if err == nil && count == 0 {
		return
	}
	if dir := os.Getenv("GOWP_TEST_EVIDENCE"); dir != "" {
		SavePNG(t, dir, name+"-expected", before)
		SavePNG(t, dir, name+"-actual", after)
		if diff != nil {
			var buf bytes.Buffer
			if e := png.Encode(&buf, diff); e != nil {
				t.Fatal(e)
			}
			SavePNG(t, dir, name+"-diff", buf.Bytes())
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Fatalf("%s 有 %d 个像素变化，区域 %v", name, count, rect)
}

// SavePNG 仅在指定证据目录写入本轮截图。
func SavePNG(t testing.TB, dir, name string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.Base(name)+".png"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}
