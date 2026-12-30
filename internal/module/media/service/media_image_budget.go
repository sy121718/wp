package mediaservice

import (
	"context"
	"errors"
	"image"
	"io"
	"os"

	"golang.org/x/sync/semaphore"
)

// 进程内所有上传、队列和优化任务共享解码像素预算。四张最大图可同时处理，
// 额外的大图等待，不限制正常批量上传。编码器的工作内存不计入此估算。
const variantBudget = 4 * maxVariantSourceEdge * maxVariantSourceEdge

var (
	variantSlots            = semaphore.NewWeighted(variantBudget)
	errVariantSourceChanged = errors.New("变体源文件已变化")
	errVariantDecode        = errors.New("图片解码失败")
)

func reserveVariant(ctx context.Context, width, height int) (func(), error) {
	weight := int64(width) * int64(height)
	if err := variantSlots.Acquire(ctx, weight); err != nil {
		return nil, err
	}
	return func() { variantSlots.Release(weight) }, nil
}

// 同一文件句柄完成尺寸预检、可选的优化任务摘要校验及解码。额度保留到编码结束。
func decodeVariantFile(ctx context.Context, path, expectedDigest string) (img image.Image, release func(), err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
		if (img == nil || err != nil) && release != nil {
			release()
			release = nil
		}
	}()
	var width, height int
	if expectedDigest != "" {
		info, err := inspectImage(f, optimizationMaxSourceBytes)
		if err != nil {
			return nil, nil, err
		}
		if info.digest != expectedDigest {
			return nil, nil, errVariantSourceChanged
		}
		width, height = info.width, info.height
	} else {
		width, height, err = probeImage(f)
		if err != nil {
			return nil, nil, err
		}
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return nil, nil, err
	}
	release, err = reserveVariant(ctx, width, height)
	if err != nil {
		return nil, nil, err
	}
	img, err = decodeImage(f)
	if err != nil {
		err = errors.Join(errVariantDecode, err)
	}
	return img, release, err
}
