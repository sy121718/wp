package mediaservice

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	mediacontract "go_wp/internal/module/media/contract"
	mediadto "go_wp/internal/module/media/dto"
	mediaenums "go_wp/internal/module/media/enums"
	mediamodel "go_wp/internal/module/media/model"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/tree"
	"go_wp/pkg/database"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/storage/upload"
)

func (s *Service) compensateDelete(ctx context.Context, id uint64) {
	if err := s.am.HardDelete(ctx, id); err != nil {
		logger.Scene("media").With("attachmentId", id).
			Error(err, "上传失败补偿删除附件记录失败（可能留下孤儿记录）")
	}
}

func (s *Service) removeLocalObjectBestEffort(key string, attachmentID uint64) {
	if strings.TrimSpace(key) == "" {
		return
	}
	abs, err := localObjectPath(key)
	if err != nil || abs == "" {
		return
	}
	if rerr := os.Remove(abs); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
		logger.Scene("media").With("attachmentId", attachmentID).With("path", key).
			Error(rerr, "上传事务回滚后清理已落盘文件失败")
	}
}

func removeLocalAbsBestEffort(absPath string, attachmentID uint64, reason string) {
	if strings.TrimSpace(absPath) == "" {
		return
	}
	if err := os.Remove(absPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		logger.Scene("media").With("attachment_id", attachmentID).With("path", absPath).
			Warn(reason + ": " + err.Error())
	}
}

const maxMIMETypeLen = 100

func normalizeContentMIME(raw string) string {
	v := strings.TrimSpace(raw)
	if i := strings.IndexByte(v, ';'); i >= 0 {
		v = strings.TrimSpace(v[:i])
	}
	v = strings.ToLower(v)
	if len(v) > maxMIMETypeLen {
		v = v[:maxMIMETypeLen]
	}
	return v
}

func detectContentMIME(src multipart.File, declared string) string {
	head := make([]byte, 512)
	n, _ := src.Read(head)
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return normalizeContentMIME(declared)
	}
	if detected := upload.DetectMIME(head[:n]); detected != "" {
		return normalizeContentMIME(detected)
	}
	return normalizeContentMIME(declared)
}

func classifyUploadError(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "上传文件大小超限"):
		return mediaenums.ErrDetail(mediaenums.ErrUploadTooLarge, msg)
	case strings.Contains(msg, "上传文件为空"):
		return mediaenums.Err(mediaenums.ErrUploadEmpty)
	case strings.Contains(msg, "上传扩展名不允许"),
		strings.Contains(msg, "上传 MIME 类型"),
		strings.Contains(msg, "上传内容被拒绝"):
		return mediaenums.ErrDetail(mediaenums.ErrUploadRejected, msg)
	default:
		return mediaenums.ErrDetail(mediaenums.ErrUploadFailed, msg)
	}
}

func (s *Service) Upload(ctx context.Context, file *multipart.FileHeader, categoryID *uint64) (*mediadto.AttachmentResp, error) {
	if file == nil {
		return nil, mediaenums.Err(mediaenums.ErrUploadEmpty)
	}
	if categoryID != nil && *categoryID > 0 {
		if _, err := s.cm.GetCategory(ctx, *categoryID); err != nil {
			return nil, mediaenums.Err(mediaenums.ErrFileCategoryNotFound)
		}
	}

	ext := strings.ToLower(filepath.Ext(file.Filename))
	fileType := classifyType(ext, file.Header.Get("Content-Type"))

	md5hex, err := fileMD5(file)
	if err != nil {
		return nil, mediaenums.ErrDetail(mediaenums.ErrUploadFailed, err.Error())
	}

	if existing, derr := s.am.GetByMD5AndType(ctx, md5hex, fileType); derr == nil && existing != nil {
		resp := entityToResp(existing)
		resp.Duplicate = true
		list := []mediadto.AttachmentResp{*resp}
		s.fillVariants(ctx, list)
		return &list[0], nil
	}

	src, err := file.Open()
	if err != nil {
		return nil, mediaenums.ErrDetail(mediaenums.ErrUploadFailed, err.Error())
	}
	defer src.Close()

	mimeType := detectContentMIME(src, file.Header.Get("Content-Type"))

	entity := &mediamodel.AttachmentEntity{
		CategoryID:  categoryID,
		FileName:    file.Filename,
		FilePath:    "",
		FileSize:    file.Size,
		FileType:    fileType,
		MimeType:    &mimeType,
		StorageType: "local",
		MD5:         &md5hex,
		Status:      mediamodel.AttachmentStatusDisabled,
		CreateTime:  time.Now(),
	}
	if err := s.am.Create(ctx, entity); err != nil {
		return nil, mediaenums.ErrDetail(mediaenums.ErrUploadFailed, err.Error())
	}
	if entity.ID == 0 {
		s.compensateDelete(ctx, entity.ID)
		return nil, mediaenums.ErrDetail(mediaenums.ErrUploadFailed, "附件主键未回填")
	}

	objectKey := fmt.Sprintf("%d%s", entity.ID, ext)
	result, err := upload.Upload(ctx, upload.File{
		Filename:    file.Filename,
		Reader:      src,
		Size:        file.Size,
		ContentType: file.Header.Get("Content-Type"),
	}, upload.Request{ObjectKey: objectKey})
	if err != nil {
		s.compensateDelete(ctx, entity.ID)
		return nil, classifyUploadError(err)
	}

	entity.FilePath = result.Key
	entity.StoragePath = &result.Key
	entity.URL = &result.URL
	entity.FileSize = result.Size
	entity.StorageType = result.Provider
	entity.Status = mediamodel.AttachmentStatusEnabled
	if entity.Generation == 0 {
		entity.Generation = 1
	}

	variantStatus := s.probeVariantStatus(ctx, entity)

	updatedAt := time.Now()
	if terr := s.am.Transaction(ctx, func(tx *gorm.DB) error {
		if uerr := s.am.CompleteUploadTx(ctx, tx, entity.ID, mediamodel.AttachmentUpload{
			FilePath:    result.Key,
			StoragePath: result.Key,
			URL:         result.URL,
			FileSize:    result.Size,
			StorageType: result.Provider,
			Status:      mediamodel.AttachmentStatusEnabled,
			UpdatedAt:   updatedAt,
		}); uerr != nil {
			return uerr
		}
		return s.vm.CreateBatchTx(ctx, tx, variantRecordsFor(entity, variantStatus))
	}); terr != nil {
		if result.Provider == "local" || result.Provider == "" {
			s.removeLocalObjectBestEffort(result.Key, entity.ID)
		}
		s.compensateDelete(ctx, entity.ID)
		if database.IsUniqueViolation(terr) {
			if existing, derr := s.am.GetByMD5AndType(ctx, md5hex, fileType); derr == nil && existing != nil {
				resp := entityToResp(existing)
				resp.Duplicate = true
				list := []mediadto.AttachmentResp{*resp}
				s.fillVariants(ctx, list)
				return &list[0], nil
			}
		}
		return nil, mediaenums.ErrDetail(mediaenums.ErrUploadFailed, terr.Error())
	}

	s.scheduleVariants(ctx, entity.ID)

	return entityToResp(entity), nil
}

func fileMD5(file *multipart.FileHeader) (string, error) {
	src, err := file.Open()
	if err != nil {
		return "", err
	}
	defer src.Close()
	h := md5.New()
	if _, err := io.Copy(h, src); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s *Service) List(ctx context.Context, req *mediadto.ListReq) (*mediadto.ListResp, error) {
	page, limit := pagination.NormalizePageOrDefault(req.Page, req.Limit, 20, 100)
	resolve := pagination.ByPage(page, limit)
	var after *time.Time
	var afterID uint64
	if req.Cursor != "" {
		t, id, err := decodeMediaCursor(req.Cursor)
		if err != nil {
			return nil, err
		}
		after, afterID = &t, id
		resolve = pagination.ByOffset(0, limit)
	}
	list, total, err := s.am.List(ctx, req.FileType, req.CategoryID, req.Uncategorized, req.Search, resolve, after, afterID)
	if err != nil {
		return nil, err
	}
	pg := pagination.NewPage(total, page, limit)
	resps := make([]mediadto.AttachmentResp, 0, len(list))
	for _, e := range list {
		resps = append(resps, *entityToResp(&e))
	}

	s.fillVariants(ctx, resps)

	res := &mediadto.ListResp{Pagination: pg, Total: total, Page: pg.Page, Limit: limit, List: resps}
	if len(resps) == limit && len(resps) > 0 {
		last := list[len(list)-1]
		res.NextCursor = encodeMediaCursor(last.CreateTime, last.ID)
	}
	return res, nil
}

func encodeMediaCursor(created time.Time, id uint64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%s|%d", created.UTC().Format(time.RFC3339Nano), id)))
}

func decodeMediaCursor(cursor string) (time.Time, uint64, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, 0, mediaenums.Err(mediaenums.ErrMediaCursorInvalid)
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 2 {
		return time.Time{}, 0, mediaenums.Err(mediaenums.ErrMediaCursorInvalid)
	}
	created, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, 0, mediaenums.Err(mediaenums.ErrMediaCursorInvalid)
	}
	var id uint64
	if _, err = fmt.Sscan(parts[1], &id); err != nil || id == 0 {
		return time.Time{}, 0, mediaenums.Err(mediaenums.ErrMediaCursorInvalid)
	}
	return created, id, nil
}

func (s *Service) Detail(ctx context.Context, req *mediadto.DetailReq) (*mediadto.AttachmentResp, error) {
	if req == nil || req.ID == 0 {
		return nil, mediaenums.Err(mediaenums.MsgBadRequest)
	}
	e, err := s.am.GetByID(ctx, req.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, mediaenums.Err(mediaenums.ErrAttachmentNotFound)
		}
		return nil, err
	}
	resp := entityToResp(e)

	list := []mediadto.AttachmentResp{*resp}
	s.fillVariants(ctx, list)
	return &list[0], nil
}

// ListByIDs 批量读取启用附件及其派生变体（单次查询 + 一次 fillVariants）。
func (s *Service) ListByIDs(ctx context.Context, ids []uint64) ([]*mediadto.AttachmentResp, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	entities, err := s.am.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	if len(entities) == 0 {
		return []*mediadto.AttachmentResp{}, nil
	}
	flat := make([]mediadto.AttachmentResp, 0, len(entities))
	for i := range entities {
		flat = append(flat, *entityToResp(&entities[i]))
	}
	s.fillVariants(ctx, flat)
	out := make([]*mediadto.AttachmentResp, len(flat))
	for i := range flat {
		out[i] = &flat[i]
	}
	return out, nil
}

func (s *Service) Delete(ctx context.Context, req *mediadto.DeleteReq) error {
	ids, err := req.AttachmentIDs()
	if err != nil {
		return err
	}
	// 进程内换图、变体锁与数据库行锁都按 ID 升序获取。入锁前已拒绝重复 ID。
	slices.Sort(ids)
	for _, id := range ids {
		defer s.lockAttachment(id)()
	}
	return s.am.Transaction(ctx, func(tx *gorm.DB) error {
		rows, err := s.am.LockEnabledByIDsTx(ctx, tx, ids)
		if err != nil {
			return err
		}
		enabled := make(map[uint64]mediamodel.AttachmentDeleteRow, len(rows))
		for _, row := range rows {
			enabled[row.ID] = row
		}
		var blocked []facing.BlockedItem
		for _, id := range ids {
			row, found := enabled[id]
			if found && !row.Referenced {
				continue
			}
			key := mediaenums.ErrAttachmentNotFound
			if found {
				key = mediaenums.ErrAttachmentReferenced
			}
			blocked = append(blocked, facing.BlockedItem{
				ID: strconv.FormatUint(id, 10), Name: row.FileName, ReasonKey: key,
			})
		}
		if len(blocked) != 0 {
			return facing.WithBlockedItems(mediaenums.Err(blocked[0].ReasonKey), blocked)
		}
		n, err := s.am.DeleteBatchTx(ctx, tx, ids)
		if err != nil {
			return err
		}
		if n != int64(len(ids)) {
			return mediaenums.Err(mediaenums.ErrAttachmentNotFound)
		}
		return nil
	})
}

func (s *Service) CategoryTree(ctx context.Context) ([]mediadto.CategoryTreeNode, error) {
	categories, err := s.cm.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	return buildCategoryTree(categories), nil
}

func entityToResp(e *mediamodel.AttachmentEntity) *mediadto.AttachmentResp {

	key := strings.TrimSpace(e.FilePath)
	if e.StorageType != "local" && e.URL != nil {
		key = strings.TrimSpace(*e.URL)
	} else if key == "" && e.URL != nil {

		if old, err := url.Parse(strings.TrimSpace(*e.URL)); err == nil {
			key = old.Path
		}
	}
	mediaURL := upload.StorageURL(key)
	mime := ""
	if e.MimeType != nil {
		mime = *e.MimeType
	}
	md5 := ""
	if e.MD5 != nil {
		md5 = *e.MD5
	}
	extra := ""
	if e.ExtraInfo != nil {
		extra = *e.ExtraInfo
	}
	return &mediadto.AttachmentResp{
		ID:          e.ID,
		CategoryID:  e.CategoryID,
		FileName:    e.FileName,
		FileSize:    e.FileSize,
		FileType:    e.FileType,
		MimeType:    mime,
		StorageType: e.StorageType,
		URL:         mediaURL,
		MD5:         md5,
		ExtraInfo:   extra,
		CreateTime:  e.CreateTime.Format("2006-01-02 15:04:05"),
		Generation:  e.Generation,
	}
}

func classifyType(ext string, mimeType string) string {
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg", ".bmp", ".ico":
		return "image"
	case ".mp4", ".webm", ".avi", ".mov", ".mkv":
		return "video"
	case ".mp3", ".wav", ".ogg", ".flac", ".aac":
		return "audio"
	case ".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".txt", ".csv":
		return "document"
	case ".woff2", ".woff":
		return "other"
	default:
		if strings.HasPrefix(mimeType, "image/") {
			return "image"
		}
		if strings.HasPrefix(mimeType, "video/") {
			return "video"
		}
		if strings.HasPrefix(mimeType, "audio/") {
			return "audio"
		}
		return "other"
	}
}

type mediaCategoryTreeItem struct {
	node     mediadto.CategoryTreeNode
	children []tree.Node[uint64]
}

func (n *mediaCategoryTreeItem) TreeID() uint64                     { return n.node.ID }
func (n *mediaCategoryTreeItem) TreeParentID() uint64               { return n.node.ParentID }
func (n *mediaCategoryTreeItem) SetTreeChildren(c []tree.Node[uint64]) { n.children = c }

func buildCategoryTree(categories []mediamodel.FileCategoryEntity) []mediadto.CategoryTreeNode {
	if len(categories) == 0 {
		return []mediadto.CategoryTreeNode{}
	}
	items := make([]*mediaCategoryTreeItem, 0, len(categories))
	for _, c := range categories {
		items = append(items, &mediaCategoryTreeItem{
			node: mediadto.CategoryTreeNode{
				ID:           c.ID,
				CategoryName: c.CategoryName,
				CategoryCode: c.CategoryCode,
				ParentID:     c.ParentID,
				SortOrder:    c.SortOrder,
			},
		})
	}
	roots := tree.Build(items)
	var convert func(item *mediaCategoryTreeItem) mediadto.CategoryTreeNode
	convert = func(item *mediaCategoryTreeItem) mediadto.CategoryTreeNode {
		node := item.node
		if len(item.children) == 0 {
			node.Children = []mediadto.CategoryTreeNode{}
			return node
		}
		node.Children = make([]mediadto.CategoryTreeNode, 0, len(item.children))
		for _, child := range item.children {
			node.Children = append(node.Children, convert(child.(*mediaCategoryTreeItem)))
		}
		return node
	}
	out := make([]mediadto.CategoryTreeNode, 0, len(roots))
	for _, root := range roots {
		out = append(out, convert(root))
	}
	return out
}

func (s *Service) CreateCategory(ctx context.Context, req *mediadto.CategoryCreateReq) (*mediadto.CategoryTreeNode, error) {
	name := strings.TrimSpace(req.CategoryName)
	if name == "" {
		return nil, mediaenums.Err(mediaenums.ErrFileCategoryNameRequired)
	}
	var entity *mediamodel.FileCategoryEntity
	if err := s.cm.Transaction(ctx, func(tx *gorm.DB) error {
		if lerr := s.cm.LockTreeTx(ctx, tx); lerr != nil {
			return lerr
		}
		if req.ParentID > 0 {
			if _, err := s.cm.GetCategoryTx(ctx, tx, req.ParentID); err != nil {
				return mediaenums.Err(mediaenums.ErrFileCategoryParentNotFound)
			}
		}
		siblings, err := s.cm.ListAllTx(ctx, tx)
		if err != nil {
			return err
		}
		for _, c := range siblings {
			if c.ParentID == req.ParentID && strings.EqualFold(c.CategoryName, name) {
				return mediaenums.Err(mediaenums.ErrFileCategoryNameDuplicated)
			}
		}
		now := time.Now()
		entity = &mediamodel.FileCategoryEntity{
			CategoryName: name,
			CategoryCode: fmt.Sprintf("cat_%d", now.UnixNano()),
			ParentID:     req.ParentID,
			SortOrder:    req.SortOrder,
			Status:       1,
			CreateTime:   &now,
			UpdateTime:   &now,
		}
		return s.cm.CreateCategoryTx(ctx, tx, entity)
	}); err != nil {
		return nil, err
	}
	return &mediadto.CategoryTreeNode{
		ID:           entity.ID,
		CategoryName: entity.CategoryName,
		CategoryCode: entity.CategoryCode,
		ParentID:     entity.ParentID,
		SortOrder:    entity.SortOrder,
		Children:     []mediadto.CategoryTreeNode{},
	}, nil
}

func (s *Service) UpdateCategory(ctx context.Context, req *mediadto.CategoryUpdateReq) error {
	return s.cm.Transaction(ctx, func(tx *gorm.DB) error {
		if lerr := s.cm.LockTreeTx(ctx, tx); lerr != nil {
			return lerr
		}
		current, err := s.cm.GetCategoryTx(ctx, tx, req.ID)
		if err != nil {
			return mediaenums.Err(mediaenums.ErrFileCategoryNotFound)
		}

		newParent := current.ParentID
		if req.ParentID != nil {
			newParent = *req.ParentID
		}
		targetName := strings.TrimSpace(current.CategoryName)
		nameProvided := req.CategoryName != nil && strings.TrimSpace(*req.CategoryName) != ""
		if nameProvided {
			targetName = strings.TrimSpace(*req.CategoryName)
		}
		parentChanged := newParent != current.ParentID

		patch := mediamodel.CategoryPatch{UpdatedAt: time.Now()}
		if nameProvided {
			patch.CategoryName = &targetName
		}
		if req.SortOrder != nil {
			patch.SortOrder = req.SortOrder
		}

		var all []mediamodel.FileCategoryEntity
		if nameProvided || parentChanged || req.ParentID != nil {
			var lerr error
			all, lerr = s.cm.ListAllTx(ctx, tx)
			if lerr != nil {
				return lerr
			}
		}

		if nameProvided || parentChanged {
			for _, c := range all {
				if c.ID != req.ID && c.ParentID == newParent && strings.EqualFold(c.CategoryName, targetName) {
					return mediaenums.Err(mediaenums.ErrFileCategoryNameDuplicated)
				}
			}
		}

		if req.ParentID != nil {
			if newParent == req.ID {
				return mediaenums.Err(mediaenums.ErrFileCategoryCycle)
			}
			if newParent > 0 {
				if _, err := s.cm.GetCategoryTx(ctx, tx, newParent); err != nil {
					return mediaenums.Err(mediaenums.ErrFileCategoryParentNotFound)
				}
				if isDescendant(all, req.ID, newParent) {
					return mediaenums.Err(mediaenums.ErrFileCategoryCycle)
				}
			}
			patch.ParentID = &newParent
		}
		return s.cm.UpdateCategoryTx(ctx, tx, req.ID, patch)
	})
}

func isDescendant(all []mediamodel.FileCategoryEntity, root, target uint64) bool {
	childrenOf := map[uint64][]uint64{}
	for _, c := range all {
		childrenOf[c.ParentID] = append(childrenOf[c.ParentID], c.ID)
	}
	visited := map[uint64]bool{root: true}
	stack := []uint64{root}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, child := range childrenOf[cur] {
			if child == target {
				return true
			}
			if visited[child] {
				continue
			}
			visited[child] = true
			stack = append(stack, child)
		}
	}
	return false
}

func (s *Service) DeleteCategory(ctx context.Context, req *mediadto.CategoryDeleteReq) error {
	return s.cm.Transaction(ctx, func(tx *gorm.DB) error {
		if lerr := s.cm.LockTreeTx(ctx, tx); lerr != nil {
			return lerr
		}
		if _, err := s.cm.GetCategoryTx(ctx, tx, req.ID); err != nil {
			return mediaenums.Err(mediaenums.ErrFileCategoryNotFound)
		}
		hasChildren, err := s.cm.HasChildrenTx(ctx, tx, req.ID)
		if err != nil {
			return err
		}
		if hasChildren {
			return mediaenums.Err(mediaenums.ErrFileCategoryHasChildren)
		}
		if err := s.am.DetachAttachmentsTx(ctx, tx, req.ID); err != nil {
			return err
		}
		return s.cm.DeleteCategoryTx(ctx, tx, req.ID)
	})
}

func (s *Service) UpdateAttachment(ctx context.Context, req *mediadto.AttachmentUpdateReq) error {

	if _, err := s.am.GetByID(ctx, req.ID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return mediaenums.Err(mediaenums.ErrAttachmentNotFound)
		}
		return err
	}
	patch := mediamodel.AttachmentMetadata{UpdatedAt: time.Now()}
	if req.FileName != nil && strings.TrimSpace(*req.FileName) != "" {
		name := strings.TrimSpace(*req.FileName)
		patch.FileName = &name
	}
	if req.CategoryID != nil {
		if *req.CategoryID > 0 {
			if _, err := s.cm.GetCategory(ctx, *req.CategoryID); err != nil {
				return mediaenums.Err(mediaenums.ErrFileCategoryNotFound)
			}
			categoryID := *req.CategoryID
			patch.CategoryID = &categoryID
		} else {
			patch.ClearCategory = true
		}
	}

	setExtra := map[string]any{}
	var delExtra []string
	for _, pair := range []struct {
		key string
		val *string
	}{{"alt", req.Alt}, {"title", req.Title}, {"description", req.Description}} {
		if pair.val == nil {
			continue
		}
		v := strings.TrimSpace(*pair.val)
		if v == "" {
			delExtra = append(delExtra, pair.key)
		} else {
			setExtra[pair.key] = v
		}
	}
	if len(setExtra) > 0 || len(delExtra) > 0 {
		if merr := s.am.MergeAttachmentExtra(ctx, req.ID, setExtra, delExtra); merr != nil {
			return merr
		}
	}
	return s.am.UpdateMetadata(ctx, req.ID, patch)
}

func (s *Service) Replace(ctx context.Context, id uint64, file *multipart.FileHeader) (res *mediadto.AttachmentResp, err error) {
	if file == nil {
		return nil, mediaenums.Err(mediaenums.ErrUploadEmpty)
	}
	unlock := s.lockAttachment(id)
	defer unlock()

	att, err := s.am.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, mediaenums.Err(mediaenums.ErrAttachmentNotFound)
		}
		return nil, err
	}
	if att.StorageType != "local" {
		return nil, mediaenums.Err(mediaenums.ErrVariantStorageNotLocal)
	}

	currentKey := attachmentStorageKey(att)
	if strings.TrimSpace(currentKey) == "" {
		return nil, mediaenums.Err(mediaenums.ErrReplaceFailed)
	}
	newExt := strings.ToLower(filepath.Ext(file.Filename))
	oldExt := strings.ToLower(filepath.Ext(currentKey))
	if newExt != oldExt {
		return nil, mediaenums.Err(mediaenums.ErrReplaceExtMismatch)
	}

	md5hex, err := fileMD5(file)
	if err != nil {
		return nil, mediaenums.ErrDetail(mediaenums.ErrReplaceFailed, err.Error())
	}

	if att.MD5 != nil && *att.MD5 == md5hex {
		if nerr := s.notifyRefsStale(ctx, att.ID); nerr != nil {
			return nil, mediaenums.ErrDetail(mediaenums.ErrReplaceStaleNotifyFailed, nerr.Error())
		}
		resp := entityToResp(att)
		list := []mediadto.AttachmentResp{*resp}
		s.fillVariants(ctx, list)
		return &list[0], nil
	}

	// 落盘覆盖前先校验与其他启用附件的 MD5 唯一约束，避免磁盘被覆盖后触发 23505 造成盘库分裂。
	if existing, derr := s.am.GetByMD5AndType(ctx, md5hex, att.FileType); derr == nil && existing != nil && existing.ID != att.ID {
		return nil, mediaenums.Err(mediaenums.ErrReplaceMD5Duplicated)
	}

	src, err := file.Open()
	if err != nil {
		return nil, mediaenums.ErrDetail(mediaenums.ErrReplaceFailed, err.Error())
	}
	defer src.Close()

	// 嗅探并规范化实际 MIME（去参数、转小写、截断至列宽 100），避免写原始请求头导致失真或超长。
	mimeType := detectContentMIME(src, file.Header.Get("Content-Type"))

	tempKey := fmt.Sprintf("tmp/replace_%d_%d%s", id, time.Now().UnixNano(), newExt)
	staged, err := upload.Upload(ctx, upload.File{
		Filename:    file.Filename,
		Reader:      src,
		Size:        file.Size,
		ContentType: file.Header.Get("Content-Type"),
	}, upload.Request{ObjectKey: tempKey})
	if err != nil {
		return nil, classifyUploadError(err)
	}

	stagedAbs, err := localObjectPath(staged.Key)
	if err != nil {
		s.removeLocalObjectBestEffort(staged.Key, id)
		return nil, err
	}
	targetAbs, err := localObjectPath(currentKey)
	if err != nil {
		removeLocalAbsBestEffort(stagedAbs, id, "清理暂存文件失败")
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(targetAbs), 0o755); err != nil {
		removeLocalAbsBestEffort(stagedAbs, id, "清理暂存文件失败")
		return nil, mediaenums.ErrDetail(mediaenums.ErrReplaceFailed, err.Error())
	}

	var backupAbs string
	if _, statErr := os.Stat(targetAbs); statErr == nil {
		// 每次换图使用独立备份路径，防止共享固定 .replace-bak 导致并发相互覆盖或删除。
		backupAbs = fmt.Sprintf("%s.replace-bak.%d", targetAbs, time.Now().UnixNano())
		if rerr := os.Rename(targetAbs, backupAbs); rerr != nil {
			removeLocalAbsBestEffort(stagedAbs, id, "清理暂存文件失败")
			return nil, mediaenums.ErrDetail(mediaenums.ErrReplaceFailed, rerr.Error())
		}
	}
	if err := os.Rename(stagedAbs, targetAbs); err != nil {
		removeLocalAbsBestEffort(stagedAbs, id, "清理暂存文件失败")
		if backupAbs != "" {
			if rbErr := os.Rename(backupAbs, targetAbs); rbErr != nil {
				logger.Scene("media").With("attachment_id", id).Error(rbErr, "换图失败后恢复原文件失败")
			}
		}
		return nil, mediaenums.ErrDetail(mediaenums.ErrReplaceFailed, err.Error())
	}

	gen, err := s.am.ReplaceContentMeta(ctx, id, md5hex, staged.Size, mimeType, time.Now())
	if err != nil {
		if backupAbs != "" {
			if rbErr := os.Rename(backupAbs, targetAbs); rbErr != nil {
				logger.Scene("media").With("attachment_id", id).Error(rbErr, "换图元数据回填失败且恢复原文件失败")
			}
		} else {
			removeLocalAbsBestEffort(targetAbs, id, "回滚换图清理新文件失败")
		}
		if database.IsUniqueViolation(err) {
			return nil, mediaenums.Err(mediaenums.ErrReplaceMD5Duplicated)
		}
		logger.Scene("media").With("attachment_id", id).
			Error(err, "换图元数据回填失败：已尝试回滚磁盘原文件")
		return nil, err
	}
	if backupAbs != "" {
		removeLocalAbsBestEffort(backupAbs, id, "清理换图备份文件失败")
	}

	att.MD5 = &md5hex
	att.FileSize = staged.Size
	att.MimeType = &mimeType
	att.Generation = gen

	if variantEligible(att.FileType, att.FileName) {
		if _, gerr := s.generateVariantsUnlocked(ctx, id); gerr != nil {
			logger.Scene("media").With("attachment_id", id).Error(gerr, "换图后变体重建失败（已降级）")
		}
	}

	if nerr := s.notifyRefsStale(ctx, id); nerr != nil {
		return nil, mediaenums.ErrDetail(mediaenums.ErrReplaceStaleNotifyFailed, nerr.Error())
	}

	resp := entityToResp(att)
	list := []mediadto.AttachmentResp{*resp}
	s.fillVariants(ctx, list)
	return &list[0], nil
}

const (
	zipDirOriginal = "original"
	zipDirFull     = "full"
	zipDirWebp     = "webp"
	zipDirThumb    = "thumb"
	zipDirSmall    = "small"
	zipDirMedium   = "medium"
)

func sanitizeZipName(name string) string {
	replacer := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	var b strings.Builder
	for _, r := range replacer.Replace(name) {
		if r < 0x20 {
			continue
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	if out == "" || out == "." || out == ".." {
		return "file"
	}
	return out
}

func variantTypeToZipDir(vt string) string {
	switch vt {
	case mediamodel.VariantTypeThumb:
		return zipDirThumb
	case mediamodel.VariantTypeSmall:
		return zipDirSmall
	case mediamodel.VariantTypeMedium:
		return zipDirMedium
	case mediamodel.VariantTypeFull:
		return zipDirFull
	case mediamodel.VariantTypeWebp:
		return zipDirWebp
	default:
		return ""
	}
}

const (
	originalReadmePathInvalid = "pathInvalid"
	originalReadmeMissing     = "missing"
)

func (s *Service) appendAttachmentEntries(ctx context.Context, plan *mediadto.DownloadPlan, att *mediamodel.AttachmentEntity, prefix, lang string, preloaded ...[]mediamodel.MediaVariantEntity) error {
	if att.StorageType != "local" {
		return mediaenums.Err(mediaenums.ErrDownloadStorageNotLocal)
	}

	join := func(parts ...string) string {

		nonEmpty := make([]string, 0, len(parts))
		for _, part := range parts {
			if part != "" {
				nonEmpty = append(nonEmpty, part)
			}
		}
		return strings.Join(nonEmpty, "/")
	}

	origName := sanitizeZipName(att.FileName)
	if srcPath, err := localObjectPath(attachmentStorageKey(att)); err != nil {
		content, renderErr := s.readme.OriginalReadme(originalReadmePathInvalid, lang)
		if renderErr != nil {
			return renderErr
		}
		plan.Entries = append(plan.Entries, mediadto.DownloadEntry{
			Name:    join(prefix, zipDirOriginal, "README.txt"),
			Content: content,
		})
	} else if _, statErr := os.Stat(srcPath); statErr != nil {
		content, renderErr := s.readme.OriginalReadme(originalReadmeMissing, lang)
		if renderErr != nil {
			return renderErr
		}
		plan.Entries = append(plan.Entries, mediadto.DownloadEntry{
			Name:    join(prefix, zipDirOriginal, "README.txt"),
			Content: content,
		})
	} else {
		plan.Entries = append(plan.Entries, mediadto.DownloadEntry{
			Name: join(prefix, zipDirOriginal, origName),
			Path: srcPath,
		})
	}

	var variants []mediamodel.MediaVariantEntity
	if len(preloaded) > 0 {
		variants = preloaded[0]
	} else {
		var verr error
		variants, verr = s.vm.ListByAttachment(ctx, att.ID)
		if verr != nil {
			return verr
		}
	}
	byType := make(map[string]mediamodel.MediaVariantEntity, len(variants))
	for _, v := range variants {
		byType[v.VariantType] = v
	}
	for _, vt := range mediamodel.VariantTypes() {
		dir := variantTypeToZipDir(vt)
		v, ok := byType[vt]
		if !ok || v.Status != mediamodel.VariantStatusReady {
			status := ""
			if ok {
				status = v.Status
			}
			content, renderErr := s.readme.VariantReadme(dir, status, lang)
			if renderErr != nil {
				return renderErr
			}
			plan.Entries = append(plan.Entries, mediadto.DownloadEntry{
				Name:    join(prefix, dir, "README.txt"),
				Content: content,
			})
			continue
		}
		absPath, perr := localObjectPath(v.FilePath)
		if perr != nil {
			content, renderErr := s.readme.VariantReadme(dir, mediamodel.VariantStatusFailed, lang)
			if renderErr != nil {
				return renderErr
			}
			plan.Entries = append(plan.Entries, mediadto.DownloadEntry{
				Name:    join(prefix, dir, "README.txt"),
				Content: content,
			})
			continue
		}
		if fi, statErr := os.Stat(absPath); statErr != nil || !fi.Mode().IsRegular() {
			content, renderErr := s.readme.VariantReadme(dir, mediamodel.VariantStatusFailed, lang)
			if renderErr != nil {
				return renderErr
			}
			plan.Entries = append(plan.Entries, mediadto.DownloadEntry{
				Name:    join(prefix, dir, "README.txt"),
				Content: content,
			})
			continue
		}
		plan.Entries = append(plan.Entries, mediadto.DownloadEntry{
			Name: join(prefix, dir, sanitizeZipName(filepath.Base(filepath.ToSlash(v.FilePath)))),
			Path: absPath,
		})
	}
	return nil
}

func mediaDownloadLang(langs []string) string {
	if len(langs) > 0 {
		return strings.TrimSpace(langs[0])
	}
	return ""
}

func (s *Service) BuildDownloadPlan(ctx context.Context, attachmentID uint64, langs ...string) (plan *mediadto.DownloadPlan, err error) {
	lang := mediaDownloadLang(langs)
	att, err := s.am.GetByID(ctx, attachmentID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, mediaenums.Err(mediaenums.ErrAttachmentNotFound)
		}
		return nil, err
	}
	plan = &mediadto.DownloadPlan{
		FileName: sanitizeZipName(strings.TrimSuffix(att.FileName, filepath.Ext(att.FileName))) + "_package.zip",
		Entries:  []mediadto.DownloadEntry{},
	}
	if err := s.appendAttachmentEntries(ctx, plan, att, "", lang); err != nil {
		return nil, err
	}
	return plan, nil
}

const (
	maxBatchDownloadFiles = 100
	maxBatchDownloadBytes = 512 << 20
)

func (s *Service) BuildBatchDownloadPlan(ctx context.Context, ids []uint64, langs ...string) (plan *mediadto.DownloadPlan, err error) {
	lang := mediaDownloadLang(langs)
	ids = utils.MergePositive(0, ids)
	if len(ids) == 0 {
		return nil, mediaenums.Err(mediaenums.ErrDownloadEmpty)
	}
	if len(ids) > maxBatchDownloadFiles {
		return nil, mediaenums.Err(mediaenums.MsgBadRequest)
	}
	plan = &mediadto.DownloadPlan{
		FileName: "media_export_" + time.Now().Format("20060102") + ".zip",
		Entries:  []mediadto.DownloadEntry{},
	}
	// 批量取附件与变体：一条 IN 查询代替逐 id GetByID + ListByAttachment（N+1 消除）。
	attachments, err := s.am.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	attachmentMap := make(map[uint64]*mediamodel.AttachmentEntity, len(attachments))
	var totalBytes int64
	for i := range attachments {
		attachmentMap[attachments[i].ID] = &attachments[i]
		totalBytes += attachments[i].FileSize
		if totalBytes > maxBatchDownloadBytes {
			return nil, mediaenums.Err(mediaenums.MsgBadRequest)
		}
	}
	variantsByAttachment, err := s.vm.ListByAttachmentIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		att := attachmentMap[id]
		if att == nil {
			continue
		}
		stem := strings.TrimSuffix(filepath.Base(filepath.ToSlash(att.FileName)), filepath.Ext(att.FileName))
		prefix := sanitizeZipName(fmt.Sprintf("%s_%d", stem, att.ID))
		if aerr := s.appendAttachmentEntries(ctx, plan, att, prefix, lang, variantsByAttachment[att.ID]); aerr != nil {
			return nil, aerr
		}
	}
	if len(plan.Entries) == 0 {
		return nil, mediaenums.Err(mediaenums.ErrDownloadEmpty)
	}
	return plan, nil
}

func (s *Service) References(ctx context.Context, id uint64) (res []mediadto.AttachmentRefResp, err error) {
	if _, err := s.am.GetByID(ctx, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, mediaenums.Err(mediaenums.ErrAttachmentNotFound)
		}
		return nil, err
	}
	refs, err := s.am.ListRefs(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]mediadto.AttachmentRefResp, 0, len(refs))
	for _, r := range refs {
		out = append(out, mediadto.AttachmentRefResp{Kind: r.Kind, ID: r.ID, Title: r.Title})
	}
	return out, nil
}

func (s *Service) SyncReferences(ctx context.Context, req *mediacontract.SyncRefsInput) (n int, err error) {
	if req == nil {
		return 0, mediaenums.Err(mediaenums.MsgBadRequest)
	}
	kind := strings.TrimSpace(req.RefKind)
	refID := strings.TrimSpace(req.RefID)
	if kind == "" || refID == "" {
		return 0, mediaenums.Err(mediaenums.MsgBadRequest)
	}

	// 批量解析 URL：先按路径一次查附件与变体，避免每个 URL 两次单条查询。
	keys := make([]string, 0, len(req.URLs))
	for _, raw := range req.URLs {
		if key := localMediaStorageKey(raw); key != "" {
			keys = append(keys, key)
		}
	}
	target := make(map[uint64]struct{}, len(keys))
	if len(keys) > 0 {
		atts, aerr := s.am.ListByFilePaths(ctx, keys)
		if aerr != nil {
			return 0, aerr
		}
		for _, att := range atts {
			target[att.ID] = struct{}{}
		}
		variants, verr := s.vm.ListByFilePaths(ctx, keys)
		if verr != nil {
			return 0, verr
		}
		for _, v := range variants {
			target[v.AttachmentID] = struct{}{}
		}
	}

	current, err := s.am.ListIDsByRef(ctx, kind, refID)
	if err != nil {
		return 0, err
	}
	currentSet := make(map[uint64]struct{}, len(current))
	for _, id := range current {
		currentSet[id] = struct{}{}
	}

	ref := mediamodel.AttachmentRef{Kind: kind, ID: refID, Title: strings.TrimSpace(req.RefTitle)}
	toAdd := make([]uint64, 0)
	for id := range target {
		if _, ok := currentSet[id]; !ok {
			toAdd = append(toAdd, id)
		}
	}
	if len(toAdd) > 0 {
		if _, aerr := s.am.AddRefBatch(ctx, toAdd, ref); aerr != nil {
			return n, aerr
		}
	}
	toRemove := make([]uint64, 0)
	for _, id := range current {
		if _, ok := target[id]; !ok {
			toRemove = append(toRemove, id)
		}
	}
	if len(toRemove) > 0 {
		if _, rerr := s.am.RemoveRefFromAttachments(ctx, toRemove, kind, refID); rerr != nil {
			return n, rerr
		}
	}
	return len(target), nil
}

// SyncReferencesBatch 批量同步/清理多个实体的媒体引用；纯清理批次按 RefKind 合并为一条 SQL UPDATE。
func (s *Service) SyncReferencesBatch(ctx context.Context, reqs []*mediacontract.SyncRefsInput) error {
	if len(reqs) == 0 {
		return nil
	}
	clearByKind := make(map[string][]string)
	rest := make([]*mediacontract.SyncRefsInput, 0)
	for _, r := range reqs {
		if r == nil {
			continue
		}
		kind := strings.TrimSpace(r.RefKind)
		refID := strings.TrimSpace(r.RefID)
		if kind == "" || refID == "" {
			continue
		}
		if len(r.URLs) == 0 {
			clearByKind[kind] = append(clearByKind[kind], refID)
		} else {
			rest = append(rest, r)
		}
	}
	for kind, refIDs := range clearByKind {
		if err := s.am.RemoveRefBatch(ctx, kind, refIDs); err != nil {
			return err
		}
	}
	for _, r := range rest {
		if _, err := s.SyncReferences(ctx, r); err != nil {
			return err
		}
	}
	return nil
}

func localMediaStorageKey(raw string) string {
	raw = strings.TrimSpace(raw)
	base := upload.BaseURL()
	if !strings.HasPrefix(raw, "/storage/") && (base == "" || !strings.HasPrefix(raw, base+"/")) {
		return ""
	}
	return upload.StorageKey(raw)
}

func collectStorageURLs(html string) []string {
	const prefix = "/storage/"
	seen := make(map[string]struct{})
	out := make([]string, 0)
	for {
		idx := strings.Index(html, prefix)
		if idx < 0 {
			break
		}
		start := idx
		for start > 0 && !mediaURLDelimiter(html[start-1]) {
			start--
		}
		end := idx
		for end < len(html) && !mediaURLDelimiter(html[end]) {
			end++
		}
		mediaURL := html[start:end]
		html = html[end:]
		if localMediaStorageKey(mediaURL) == "" {
			continue
		}
		if _, ok := seen[mediaURL]; ok {
			continue
		}
		seen[mediaURL] = struct{}{}
		out = append(out, mediaURL)
	}
	return out
}

func mediaURLDelimiter(c byte) bool {
	switch c {
	case '"', '\'', '(', ')', '<', '>', ' ', ',', '\n', '\r', '\t':
		return true
	}
	return false
}

func (s *Service) SyncReferencesFromHTML(ctx context.Context, refKind, refID, refTitle, html string) (int, error) {
	if strings.TrimSpace(refID) == "" || html == "" {
		return 0, nil
	}
	urls := collectStorageURLs(html)
	n, err := s.SyncReferences(ctx, &mediacontract.SyncRefsInput{
		RefKind: refKind, RefID: refID, RefTitle: refTitle, URLs: urls,
	})
	if err != nil {
		logger.Scene("build").With("ref_id", refID).Error(err, "媒体引用缓存同步失败")
		return n, err
	}
	return n, nil
}
