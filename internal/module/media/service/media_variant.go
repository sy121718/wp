package mediaservice

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"image"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/disintegration/imaging"
	"github.com/gen2brain/webp"
	_ "golang.org/x/image/webp"
	"gorm.io/gorm"

	mediato "go_wp/internal/module/media/dto"
	mediaenums "go_wp/internal/module/media/enums"
	mediamodel "go_wp/internal/module/media/model"
	"go_wp/pkg/logger"
	"go_wp/pkg/queue"
	"go_wp/pkg/storage/upload"
)

var variantExcludedExts = map[string]struct{}{
	".svg":  {},
	".gif":  {},
	".avif": {},
}

func variantEligible(fileType string, fileName string) bool {
	if fileType != "image" {
		return false
	}
	ext := strings.ToLower(filepath.Ext(fileName))
	if _, excluded := variantExcludedExts[ext]; excluded {
		return false
	}
	return true
}

func variantExt(variantType string) string {
	if variantType == mediamodel.VariantTypeWebp {
		return ".webp"
	}
	return ".jpg"
}

func variantObjectKey(sourceKey string, variantType string) string {
	dir, stem := splitVariantSourceKey(sourceKey)
	return joinVariantKey(dir, stem+"_"+variantType+variantExt(variantType))
}

func variantObjectKeyFingerprinted(sourceKey string, variantType string, generation int, hash8 string) string {
	dir, stem := splitVariantSourceKey(sourceKey)
	return joinVariantKey(dir, fmt.Sprintf("%s_%s-%d-%s%s", stem, variantType, generation, hash8, variantExt(variantType)))
}

func splitVariantSourceKey(sourceKey string) (dir string, stem string) {
	slash := strings.TrimPrefix(filepath.ToSlash(sourceKey), "/")
	base := filepath.Base(slash)
	dir = filepath.Dir(slash)
	if dir == "." {
		dir = ""
	}
	return dir, strings.TrimSuffix(base, filepath.Ext(base))
}

func joinVariantKey(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}

func localObjectPath(key string) (string, error) {
	slash := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(key)), "/")
	cleaned := filepath.Clean(filepath.FromSlash(slash))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", errors.New("非法存储路径")
	}
	root, err := filepath.Abs(upload.LocalDir())
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(filepath.Join(root, cleaned))
	if err != nil {
		return "", err
	}
	if abs != root && !strings.HasPrefix(abs, root+string(filepath.Separator)) {
		return "", errors.New("存储路径越界")
	}
	return abs, nil
}

func writeLocalFile(absPath string, data []byte) error {
	dir := filepath.Dir(absPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建变体目录失败: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".variant-*")
	if err != nil {
		return fmt.Errorf("创建变体临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func(cause error) error {
		if rmErr := os.Remove(tmpName); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			logger.Scene("media").With("path", tmpName).Warn("清理变体临时文件失败: " + rmErr.Error())
			return errors.Join(cause, fmt.Errorf("清理变体临时文件失败: %w", rmErr))
		}
		return cause
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return cleanup(fmt.Errorf("写入变体临时文件失败: %w", err))
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return cleanup(fmt.Errorf("设置变体文件权限失败: %w", err))
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return cleanup(fmt.Errorf("同步变体临时文件失败: %w", err))
	}
	if err := tmp.Close(); err != nil {
		return cleanup(fmt.Errorf("关闭变体临时文件失败: %w", err))
	}
	if err := os.Rename(tmpName, absPath); err != nil {
		return cleanup(fmt.Errorf("落盘变体文件失败: %w", err))
	}
	return nil
}

func (s *Service) fillVariants(ctx context.Context, resps []mediato.AttachmentResp) {
	if len(resps) == 0 {
		return
	}
	ids := make([]uint64, 0, len(resps))
	for i := range resps {
		ids = append(ids, resps[i].ID)
	}
	m, err := s.vm.ListByAttachmentIDs(ctx, ids)
	if err != nil {
		return
	}
	for i := range resps {
		if vs := m[resps[i].ID]; len(vs) > 0 {
			resps[i].Variants = variantEntitiesToResp(vs)
		}
	}
}

func variantEntitiesToResp(list []mediamodel.MediaVariantEntity) []mediato.VariantResp {
	out := make([]mediato.VariantResp, 0, len(list))
	for i := range list {
		out = append(out, variantEntityToResp(&list[i]))
	}
	return out
}

func attachmentStorageKey(att *mediamodel.AttachmentEntity) string {
	if att.StoragePath != nil && strings.TrimSpace(*att.StoragePath) != "" {
		return *att.StoragePath
	}
	return att.FilePath
}

type variantProduceResult struct {
	Digest string
	Key    string
	Width  int
	Height int
	Size   int64
	Mime   string
}

func produceVariant(src image.Image, variantType string, sourceKey string, generation int) (variantProduceResult, error) {
	img, err := buildVariantImage(src, variantType)
	if err != nil {
		return variantProduceResult{}, err
	}
	data, mime, err := encodeVariantBytes(img, variantType)
	if err != nil {
		return variantProduceResult{}, err
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	key := variantObjectKeyFingerprinted(sourceKey, variantType, generation, digest[:8])
	absPath, err := localObjectPath(key)
	if err != nil {
		return variantProduceResult{}, err
	}
	if err := writeLocalFile(absPath, data); err != nil {
		return variantProduceResult{}, err
	}
	return variantProduceResult{
		Key:    key,
		Digest: digest,
		Width:  img.Bounds().Dx(),
		Height: img.Bounds().Dy(),
		Size:   int64(len(data)),
		Mime:   mime,
	}, nil
}

// encodeVariantBytes 按变体类型选择输出格式：WebP 变体走纯 Go libwebp(WASM) 编码，其余输出 JPEG。
func encodeVariantBytes(img image.Image, variantType string) ([]byte, string, error) {
	if variantType == mediamodel.VariantTypeWebp {
		var buf bytes.Buffer
		if err := webp.Encode(&buf, img, webp.Options{Quality: variantJPEGQuality, Method: 4}); err != nil {
			return nil, "", fmt.Errorf("webp 编码失败: %w", err)
		}
		return buf.Bytes(), "image/webp", nil
	}
	data, err := encodeJPEGBytes(img)
	if err != nil {
		return nil, "", err
	}
	return data, "image/jpeg", nil
}

func (s *Service) probeVariantStatus(ctx context.Context, att *mediamodel.AttachmentEntity) string {
	if att == nil {
		return ""
	}
	sourceKey := attachmentStorageKey(att)
	if sourceKey == "" || !variantEligible(att.FileType, att.FileName) {
		return ""
	}
	if srcPath, perr := localObjectPath(sourceKey); perr != nil {
		logger.Scene("media").With("attachment_id", att.ID).Error(perr, "变体源路径非法，跳过生成")
		return mediamodel.VariantStatusFailed
	} else if f, oerr := os.Open(srcPath); oerr != nil {
		logger.Scene("media").With("attachment_id", att.ID).Error(oerr, "打开上传原图失败，变体跳过")
		return mediamodel.VariantStatusFailed
	} else {
		_, _, derr := probeImage(f)
		_ = f.Close()
		if derr != nil {
			logger.Scene("media").With("attachment_id", att.ID).Error(derr, "图片探测未通过，变体跳过")
			return mediamodel.VariantStatusFailed
		}
	}
	return mediamodel.VariantStatusPending
}

func variantRecordsFor(att *mediamodel.AttachmentEntity, status string) []*mediamodel.MediaVariantEntity {
	if att == nil || status == "" {
		return nil
	}
	sourceKey := attachmentStorageKey(att)
	if sourceKey == "" {
		return nil
	}
	records := make([]*mediamodel.MediaVariantEntity, 0, len(mediamodel.VariantTypes()))
	for _, vt := range mediamodel.VariantTypes() {
		records = append(records, &mediamodel.MediaVariantEntity{
			AttachmentID: att.ID,
			VariantType:  vt,
			FilePath:     variantObjectKey(sourceKey, vt),
			Status:       status,
		})
	}
	return records
}

func (s *Service) EnsureVariantRecords(ctx context.Context, att *mediamodel.AttachmentEntity) {
	defer func() {
		if r := recover(); r != nil {
			logger.Scene("media").With("attachment_id", att.ID).Error(fmt.Errorf("panic: %v", r), "变体登记异常（已降级）")
		}
	}()

	records := variantRecordsFor(att, s.probeVariantStatus(ctx, att))
	if len(records) == 0 {
		return
	}
	if err := s.vm.CreateBatch(ctx, records); err != nil {
		logger.Scene("media").With("attachment_id", att.ID).Error(err, "变体记录登记失败（已降级，不回滚上传）")
	}
}

func (s *Service) GenerateVariants(ctx context.Context, attachmentID uint64) (res []mediato.VariantResp, err error) {
	unlock := s.attLocks.Lock(attachmentID)
	defer unlock()
	return s.generateVariantsUnlocked(ctx, attachmentID)
}

func (s *Service) generateVariantsUnlocked(ctx context.Context, attachmentID uint64) (res []mediato.VariantResp, err error) {
	att, err := s.am.GetByID(ctx, attachmentID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, mediaenums.Err(mediaenums.ErrAttachmentNotFound)
		}
		return nil, err
	}
	if !variantEligible(att.FileType, att.FileName) {
		return nil, mediaenums.Err(mediaenums.ErrAttachmentNotImage)
	}
	if att.StorageType != "local" {
		return nil, mediaenums.Err(mediaenums.ErrVariantStorageNotLocal)
	}
	sourceKey := attachmentStorageKey(att)
	srcPath, err := localObjectPath(sourceKey)
	if err != nil {
		return nil, err
	}

	records := make([]*mediamodel.MediaVariantEntity, 0, len(mediamodel.VariantTypes()))
	for _, vt := range mediamodel.VariantTypes() {
		records = append(records, &mediamodel.MediaVariantEntity{
			AttachmentID: attachmentID,
			VariantType:  vt,
			FilePath:     variantObjectKey(sourceKey, vt),
			Status:       mediamodel.VariantStatusProcessing,
		})
	}
	if terr := s.vm.Transaction(ctx, func(tx *gorm.DB) error {
		if lerr := s.vm.LockAttachmentTx(ctx, tx, attachmentID); lerr != nil {
			return lerr
		}
		current, cerr := s.om.LockAttachmentTx(tx, attachmentID)
		if cerr != nil {
			return cerr
		}
		if current.Status != mediamodel.AttachmentStatusEnabled || current.Generation != att.Generation || attachmentStorageKey(current) != sourceKey {
			return facing.WithStatus(mediaenums.Err(mediaenums.MsgBadRequest), 409)
		}
		if derr := s.vm.DeleteByAttachmentTx(ctx, tx, attachmentID); derr != nil {
			return derr
		}
		return s.vm.CreateBatchTx(ctx, tx, records)
	}); terr != nil {
		return nil, terr
	}

	// 先生成所有需要原始透明通道的变体。最后的全尺寸 JPEG 可以独占原图，
	// 对外返回仍按模型声明顺序，同一次事务内登记的记录顺序也不变。
	defer func() {
		res = make([]mediato.VariantResp, 0, len(records))
		for _, record := range records {
			res = append(res, variantEntityToResp(record))
		}
	}()
	pending := variantEncodingOrder(records)
	failRemaining := func(reason error) error {
		// 预算等待期间请求可能取消，已创建的 processing 记录仍需结束。
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		logger.Scene("media").With("attachment_id", attachmentID).Error(reason, "变体生成中止")
		at := time.Now()

		uerr := s.vm.Transaction(ctx, func(tx *gorm.DB) error {
			for _, rec := range pending {
				if xerr := s.vm.MarkFailedTx(ctx, tx, rec.ID, at); xerr != nil {
					return xerr
				}
			}
			return nil
		})
		if uerr != nil {
			logger.Scene("media").With("attachment_id", attachmentID).Error(uerr, "变体中止状态回写失败")
		}
		for _, rec := range pending {
			rec.Status = mediamodel.VariantStatusFailed
		}
		return uerr
	}

	src, release, derr := decodeVariantFile(ctx, srcPath, "")
	if derr != nil {
		finishErr := failRemaining(derr)
		if finishErr != nil {
			return res, errors.Join(derr, finishErr)
		}
		return res, ctx.Err()
	}
	defer release()

	markFailed := func(id uint64) error {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return s.vm.MarkFailed(cleanup, id, time.Now())
	}
	var writeErr error
	for len(pending) != 0 {
		rec := pending[0]
		if cerr := ctx.Err(); cerr != nil {
			finishErr := failRemaining(cerr)
			return res, errors.Join(writeErr, cerr, finishErr)
		}
		vt := rec.VariantType
		produced, gerr := produceVariant(src, vt, sourceKey, att.Generation)
		if cerr := ctx.Err(); cerr != nil {
			finishErr := failRemaining(cerr)
			return res, errors.Join(writeErr, gerr, cerr, finishErr)
		}
		if gerr != nil {
			if ferr := markFailed(rec.ID); ferr != nil {
				logger.Scene("media").With("attachment_id", attachmentID).With("variant", vt).Error(ferr, "变体失败状态回写失败")
				writeErr = errors.Join(writeErr, gerr, ferr)
			}
			logger.Scene("media").With("attachment_id", attachmentID).With("variant", vt).Error(gerr, "变体生成失败")
			rec.Status = mediamodel.VariantStatusFailed
		} else {
			mime := produced.Mime
			if mime == "" {
				mime = "image/jpeg"
			}
			if merr := s.vm.MarkReady(ctx, rec.ID, mediamodel.VariantReady{
				FilePath:  produced.Key,
				Width:     produced.Width,
				Height:    produced.Height,
				FileSize:  produced.Size,
				MimeType:  mime,
				UpdatedAt: time.Now(),
			}); merr != nil {
				logger.Scene("media").With("attachment_id", attachmentID).With("variant", vt).Error(merr, "变体就绪状态回写失败")
				ferr := markFailed(rec.ID)
				if ferr != nil {
					logger.Scene("media").With("attachment_id", attachmentID).With("variant", vt).Error(ferr, "变体回退失败状态回写失败")
				}
				rec.Status = mediamodel.VariantStatusFailed
				writeErr = errors.Join(writeErr, merr, ferr)
			} else {
				w, h := produced.Width, produced.Height
				rec.Status = mediamodel.VariantStatusReady
				rec.FilePath = produced.Key
				rec.Width = &w
				rec.Height = &h
				rec.FileSize = produced.Size
				rec.MimeType = &mime
			}
		}
		pending = pending[1:]
	}
	return res, writeErr
}

func variantEntityToResp(e *mediamodel.MediaVariantEntity) mediato.VariantResp {
	mime := ""
	if e.MimeType != nil {
		mime = *e.MimeType
	}
	width, height := 0, 0
	if e.Width != nil {
		width = *e.Width
	}
	if e.Height != nil {
		height = *e.Height
	}
	return mediato.VariantResp{
		VariantType: e.VariantType,
		Status:      e.Status,
		FilePath:    e.FilePath,
		URL:         upload.StorageURL(filepath.ToSlash(e.FilePath)),
		FileSize:    e.FileSize,
		Width:       width,
		Height:      height,
		MimeType:    mime,
	}
}

func (s *Service) ProbeImageVariants(ctx context.Context, url string) []mediato.VariantRef {
	rel := localMediaStorageKey(url)
	if rel == "" {
		return nil
	}
	att, err := s.am.GetByFilePath(ctx, rel)
	if err != nil || att == nil {
		return nil
	}
	list, err := s.vm.ListByAttachment(ctx, att.ID)
	if err != nil {
		return nil
	}

	return imageVariantRefs(att, list, false)
}

// ProbeImageVariantsBatch 用两次批量查询取得集合图片的已就绪候选。
// 相对路径、已配置媒体域名和携带版本参数的地址可指向同一附件，返回时仍按调用者的 URL 匹配。
func (s *Service) ProbeImageVariantsBatch(ctx context.Context, urls []string) (map[string][]mediato.VariantRef, error) {
	aliases := make(map[string][]string, len(urls))
	var paths []string
	for _, raw := range urls {
		key := localMediaStorageKey(raw)
		if key == "" {
			continue
		}
		if len(aliases[key]) == 0 {
			paths = append(paths, key)
		}
		aliases[key] = append(aliases[key], raw)
	}
	if len(paths) == 0 {
		return nil, nil
	}
	attachments, err := s.am.ListByFilePaths(ctx, paths)
	if err != nil {
		return nil, fmt.Errorf("批量查询图片附件: %w", err)
	}
	ids := make([]uint64, 0, len(attachments))
	for _, att := range attachments {
		ids = append(ids, att.ID)
	}
	variants, err := s.vm.ListByAttachmentIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("批量查询图片变体: %w", err)
	}
	out := make(map[string][]mediato.VariantRef, len(attachments))
	for i := range attachments {
		att := &attachments[i]
		key := strings.TrimPrefix(att.FilePath, "/")
		if len(aliases[key]) == 0 {
			continue
		}
		refs := imageVariantRefs(att, variants[att.ID], true)
		if len(refs) > 0 {
			for _, raw := range aliases[key] {
				out[raw] = refs
			}
		}
		// 与单条查询一致，同路径取 ID 最小的启用附件。
		delete(aliases, key)
	}
	return out, nil
}

func imageVariantRefs(att *mediamodel.AttachmentEntity, list []mediamodel.MediaVariantEntity, onlyRecorded bool) []mediato.VariantRef {
	// 批量只读已记录的真实尺寸，避免展开集合时对每张原图打开文件。
	origW, origH := 0, 0
	for _, v := range list {
		if v.VariantType == mediamodel.VariantTypeFull && v.Status == mediamodel.VariantStatusReady {
			if v.Width != nil {
				origW = *v.Width
			}
			if v.Height != nil {
				origH = *v.Height
			}
		}
	}
	// 集合中的 PNG 不能使用铺白的 JPEG 档。只接受同一附件、原始尺寸且更小的透明 WebP。
	if onlyRecorded && (att.MimeType == nil || *att.MimeType != "image/jpeg") {
		if att.MimeType == nil || *att.MimeType != "image/png" || origW <= 0 || origH <= 0 {
			return nil
		}
		for _, v := range list {
			if v.VariantType == mediamodel.VariantTypeWebp && v.Status == mediamodel.VariantStatusReady &&
				v.AttachmentID == att.ID && v.MimeType != nil && *v.MimeType == "image/webp" &&
				v.Width != nil && *v.Width == origW && v.Height != nil && *v.Height == origH &&
				v.FileSize > 0 && v.FileSize < att.FileSize && strings.HasSuffix(v.FilePath, ".webp") && upload.StorageKey(v.FilePath) == v.FilePath {
				return []mediato.VariantRef{{WebPURL: upload.StorageURL(v.FilePath), Width: origW, Height: origH, OriginalWidth: origW, OriginalHeight: origH}}
			}
		}
		return nil
	}
	if !onlyRecorded && (origW <= 0 || origH <= 0) {
		if abs, perr := localObjectPath(att.FilePath); perr == nil {
			if f, oerr := os.Open(abs); oerr == nil {
				origW, origH, _ = probeImage(f)
				_ = f.Close()
			}
		}
	}

	refs := make([]mediato.VariantRef, 0, len(list))
	seen := make(map[int]bool, len(list))
	var largest, webpVariant *mediamodel.MediaVariantEntity
	var maxWidth int
	for i := range list {
		v := &list[i]
		if v.Status != mediamodel.VariantStatusReady || strings.TrimSpace(v.FilePath) == "" {
			continue
		}
		if onlyRecorded && (v.Width == nil || v.Height == nil || *v.Width <= 0 || *v.Height <= 0) {
			continue
		}
		var w, h int
		switch v.VariantType {
		case mediamodel.VariantTypeWebp:
			webpVariant = v
			continue
		case mediamodel.VariantTypeThumb:
			w, h = thumbVariantEdge, thumbVariantEdge
		case mediamodel.VariantTypeSmall:
			w, h = smallVariantEdge, smallVariantEdge
		case mediamodel.VariantTypeMedium:
			w, h = mediumVariantEdge, mediumVariantEdge
		default:
			continue
		}
		if v.Width != nil && *v.Width > 0 {
			w = *v.Width
		}
		if v.Height != nil && *v.Height > 0 {
			h = *v.Height
		}
		if seen[w] {
			continue
		}
		seen[w] = true
		if w > maxWidth {
			largest, maxWidth = v, w
		}
		refs = append(refs, mediato.VariantRef{
			URL: upload.StorageURL(filepath.ToSlash(v.FilePath)), Width: w, Height: h,
			OriginalWidth: origW, OriginalHeight: origH,
		})
	}
	slices.SortFunc(refs, func(a, b mediato.VariantRef) int { return cmp.Compare(a.Width, b.Width) })
	if largest != nil && webpVariant != nil && smallerWebP(att, largest, webpVariant) {
		refs[len(refs)-1].WebPURL = upload.StorageURL(webpVariant.FilePath)
	}
	return refs
}

// JPEG 编码会铺白底，WebP 保留透明度，故只替换已知不透明的 JPEG 原图。
// 比较入选的最大档时必须用记录的真实尺寸，不能拿缺失尺寸的估计值配对。
func smallerWebP(source *mediamodel.AttachmentEntity, largest, alt *mediamodel.MediaVariantEntity) bool {
	return source.MimeType != nil && *source.MimeType == "image/jpeg" &&
		source.ID == largest.AttachmentID && source.ID == alt.AttachmentID &&
		largest.MimeType != nil && *largest.MimeType == "image/jpeg" &&
		alt.MimeType != nil && *alt.MimeType == "image/webp" &&
		alt.FileSize > 0 && alt.FileSize < largest.FileSize &&
		largest.Width != nil && alt.Width != nil && *largest.Width > 0 && *largest.Width == *alt.Width &&
		largest.Height != nil && alt.Height != nil && *largest.Height > 0 && *largest.Height == *alt.Height &&
		strings.HasSuffix(alt.FilePath, ".webp") && upload.StorageKey(alt.FilePath) == alt.FilePath
}

const TaskMediaGenerateVariants = "media:generate_variants"

type VariantTaskPayload struct {
	AttachmentID uint64 `json:"attachment_id"`
}

var variantTask = queue.NewTask(TaskMediaGenerateVariants, queue.WithQueue("default"), queue.WithMaxRetry(3))

func (s *Service) scheduleVariants(ctx context.Context, attachmentID uint64) {
	defer func() {
		if r := recover(); r != nil {
			logger.Scene("media").With("attachment_id", attachmentID).Error(fmt.Errorf("panic: %v", r), "变体任务投递异常（已降级）")
		}
	}()

	if queue.IsInited() {
		if err := variantTask.Enqueue(VariantTaskPayload{AttachmentID: attachmentID}); err == nil {
			return
		}
	}

	if _, err := s.GenerateVariants(ctx, attachmentID); err != nil {
		logger.Scene("media").With("attachment_id", attachmentID).Error(err, "变体同步生成失败（已降级）")
	}
}

func (s *Service) handleVariantTask(ctx context.Context, payload []byte) error {
	{
		var p VariantTaskPayload
		if err := json.Unmarshal(payload, &p); err != nil {
			return err
		}
		if p.AttachmentID == 0 {
			return errors.New("变体任务载荷缺少 attachment_id")
		}
		_, err := s.GenerateVariants(ctx, p.AttachmentID)
		if err != nil {
			switch facing.KeyOf(err) {
			case mediaenums.ErrAttachmentNotFound, mediaenums.ErrAttachmentNotImage, mediaenums.ErrVariantStorageNotLocal:

				logger.Scene("media").With("attachment_id", p.AttachmentID).With("reason", err.Error()).Warn("变体任务终止（不可重试）")
				return nil
			}
			return err
		}
		return nil
	}
}

// RegisterTaskHandler 登记变体生成队列处理器，复用本服务实例。
func (s *Service) RegisterTaskHandler() {
	queue.Register(TaskMediaGenerateVariants, s.handleVariantTask)
}

var (
	errInvalidImageDimensions = errors.New("图片尺寸非法")
	errImageTooLarge          = errors.New("图片尺寸超过变体生成上限")
	errUnknownVariantType     = errors.New("未知变体类型")
)

const (
	maxVariantSourceEdge = 6000

	thumbVariantEdge = 320

	mediumVariantEdge = 1280

	smallVariantEdge = 768

	variantJPEGQuality = 82
)

func probeImage(r io.Reader) (int, int, error) {
	cfg, _, err := image.DecodeConfig(r)
	if err != nil {
		return 0, 0, err
	}
	return validatedDimensions(cfg)
}

func validatedDimensions(cfg image.Config) (int, int, error) {
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0, errInvalidImageDimensions
	}
	if cfg.Width > maxVariantSourceEdge || cfg.Height > maxVariantSourceEdge {
		return cfg.Width, cfg.Height, errImageTooLarge
	}
	return cfg.Width, cfg.Height, nil
}

func decodeImage(r io.Reader) (image.Image, error) {
	return imaging.Decode(r, imaging.AutoOrientation(true))
}

func variantEncodingOrder(records []*mediamodel.MediaVariantEntity) []*mediamodel.MediaVariantEntity {
	order := slices.Clone(records)
	for i, record := range order {
		if record.VariantType == mediamodel.VariantTypeFull {
			copy(order[i:], order[i+1:])
			order[len(order)-1] = record
			break
		}
	}
	return order
}

// flattenToOpaque 原地消费独占的 JPEG 输入。缩放图由 imaging.Fit 单独分配，
// 原尺寸图只有在最后一次使用时才能传入，以保留 WebP 与缩放图的透明度。
func flattenToOpaque(img image.Image) image.Image {
	switch src := img.(type) {
	case *image.YCbCr, *image.Gray:
		return img
	case *image.NRGBA:
		dst := &image.RGBA{Pix: src.Pix, Stride: src.Stride, Rect: src.Rect}
		flattenWhite(dst, false)
		return dst
	case *image.RGBA:
		flattenWhite(src, true)
		return src
	}
	b := img.Bounds()
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, image.White, image.Point{}, draw.Src)
	draw.Draw(dst, b, img, b.Min, draw.Over)
	return dst
}

// 白底合成与 image/draw 的 drawNRGBAOver、drawCopyOver 保持相同的 16 位舍入。
// 白底各分量为 0xffff，背景贡献可直接化简成 0xffff - alpha。
func flattenWhite(dst *image.RGBA, premultiplied bool) {
	width := dst.Rect.Dx() * 4
	for y := 0; y < dst.Rect.Dy(); y++ {
		row := dst.Pix[y*dst.Stride:][:width]
		for len(row) > 0 {
			p := row[:4:4]
			row = row[4:]
			if p[3] == 255 {
				continue
			}
			alpha := uint32(p[3]) * 0x101
			bg := 0xffff - alpha
			if premultiplied {
				p[0] = uint8((bg + uint32(p[0])*0x101) >> 8)
				p[1] = uint8((bg + uint32(p[1])*0x101) >> 8)
				p[2] = uint8((bg + uint32(p[2])*0x101) >> 8)
			} else {
				p[0] = uint8((bg + uint32(p[0])*alpha/255) >> 8)
				p[1] = uint8((bg + uint32(p[1])*alpha/255) >> 8)
				p[2] = uint8((bg + uint32(p[2])*alpha/255) >> 8)
			}
			p[3] = 255
		}
	}
}

func encodeJPEGBytes(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, flattenToOpaque(img), &jpeg.Options{Quality: variantJPEGQuality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func buildVariantImage(src image.Image, variantType string) (image.Image, error) {
	switch variantType {
	case mediamodel.VariantTypeThumb:
		return imaging.Fit(src, thumbVariantEdge, thumbVariantEdge, imaging.Lanczos), nil
	case mediamodel.VariantTypeSmall:
		return imaging.Fit(src, smallVariantEdge, smallVariantEdge, imaging.Lanczos), nil
	case mediamodel.VariantTypeMedium:
		return imaging.Fit(src, mediumVariantEdge, mediumVariantEdge, imaging.Lanczos), nil
	case mediamodel.VariantTypeFull, mediamodel.VariantTypeWebp:
		return src, nil
	default:
		return nil, errUnknownVariantType
	}
}
