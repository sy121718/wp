package mediaservice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
)

func TestVariantBudgetWaitCancelAndRelease(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for range 4 {
			free, err := reserveVariant(t.Context(), 6000, 6000)
			if err != nil {
				t.Fatal(err)
			}
			defer free()
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		result := make(chan error, 1)
		go func() {
			release, err := reserveVariant(ctx, 1280, 1024)
			if release != nil {
				release()
			}
			result <- err
		}()
		synctest.Wait()
		select {
		case <-result:
			t.Fatal("四张最大图应占满预算")
		default:
		}
		cancel()
		if err := <-result; !errors.Is(err, context.Canceled) {
			t.Fatalf("取消等待得到 %v", err)
		}
	})
	a, err := reserveVariant(t.Context(), 1024, 1024)
	if err != nil {
		t.Fatal(err)
	}
	defer a()
	b, err := reserveVariant(t.Context(), 1280, 1280)
	if err != nil {
		t.Fatal(err)
	}
	defer b()
}

func TestVariantFileInspectionAndDecode(t *testing.T) {
	buf := new(bytes.Buffer)
	if err := png.Encode(buf, image.NewNRGBA(image.Rect(0, 0, 16, 10))); err != nil {
		t.Fatal(err)
	}
	// 超过配置解码器的预读长度，验证尾部数据也纳入摘要和大小限制。
	data := append(buf.Bytes(), bytes.Repeat([]byte("ab"), 10000)...)
	sum := sha256.Sum256(data)
	info, err := inspectImage(bytes.NewReader(data), int64(len(data)))
	if err != nil || info.width != 16 || info.height != 10 || info.format != "png" || info.digest != hex.EncodeToString(sum[:]) || info.size != int64(len(data)) {
		t.Fatalf("源文件信息错误 %+v，%v", info, err)
	}
	if _, err := inspectImage(bytes.NewReader(data), int64(len(data)-1)); err == nil {
		t.Fatal("未拒绝超限文件")
	}
	path := filepath.Join(t.TempDir(), "image.png")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, release, err := decodeVariantFile(t.Context(), path, "changed"); !errors.Is(err, errVariantSourceChanged) || release != nil {
		t.Fatalf("未拒绝源文件变更 %v", err)
	}
	for _, digest := range []string{"", info.digest} {
		img, release, err := decodeVariantFile(t.Context(), path, digest)
		if err != nil {
			t.Fatal(err)
		}
		release()
		if img.Bounds() != image.Rect(0, 0, 16, 10) {
			t.Fatal("解码尺寸不一致")
		}
	}
	if err := os.WriteFile(path, data[:33], 0600); err != nil {
		t.Fatal(err)
	}
	if _, release, err := decodeVariantFile(t.Context(), path, ""); !errors.Is(err, errVariantDecode) || release != nil {
		t.Fatalf("错误图片未拒绝 %v", err)
	}
	if !variantSlots.TryAcquire(variantBudget) {
		t.Fatal("解码失败后未归还预算")
	}
	variantSlots.Release(variantBudget)
}
