package productservice

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/rls"
	"go_wp/pkg/storage/upload"
	"gorm.io/gorm"
	"strconv"
	"strings"
)

const (
	defaultPageSize = 20
	maxPageSize     = 200
)

func (s *Service) productWriteScopeTx(ctx context.Context, tx *gorm.DB, projectID string) error {
	id, err := uuid.Parse(projectID)
	if err != nil {
		return rls.ErrInvalidProjectID
	}
	projectID = id.String()
	if err := s.m.LockEntityTx(ctx, tx, "product:write:"+projectID); err != nil {
		return err
	}
	return rls.ScopeTx(tx, projectID)
}

func (s *Service) resolveProjectID(ctx context.Context, projectID string) (id string, err error) {
	missingErr := productenums.Err(productenums.ErrInvalidParam)
	if s == nil {
		return "", missingErr
	}
	return projectcontract.Resolve(ctx, s.project, projectID, missingErr)
}

func pageArgs(req *productdto.ListReq) pagination.Paging {
	inPage, inSize := 0, 0
	if req != nil {
		inPage, inSize = req.Page, req.Size
	}
	return pagination.NormalizePaging(inPage, inSize, defaultPageSize, maxPageSize)
}

func optionalPaging(page, size int) (limit, offset int) {
	if page <= 0 && size <= 0 {
		return 0, 0
	}
	paging := pagination.NormalizePaging(page, size, defaultPageSize, maxPageSize)
	return paging.Size, paging.Offset
}

func normalizeSlug(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.ToLower(strings.ReplaceAll(s, " ", "-"))
	if !isLegalSlug(s) {
		return ""
	}
	return s
}

func isLegalSlug(s string) bool {
	if s == "" || strings.HasPrefix(s, "-") || strings.HasSuffix(s, "-") {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9':
		case r == '-' || r == '_':
		case r > 127:
		default:
			return false
		}
	}
	return true
}

func deriveSlug(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func orJSONList(items []string) json.RawMessage {
	if items == nil {
		return json.RawMessage("[]")
	}
	b, err := json.Marshal(items)
	if err != nil {
		return json.RawMessage("[]")
	}
	return b
}

func orIDList(items []string) json.RawMessage { return orJSONList(items) }

func mediaURL(u string) string { return upload.StorageURL(u) }

func mediaURLs(list []string) []string {
	out := make([]string, 0, len(list))
	for _, u := range list {
		if s := mediaURL(u); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func decodeStrings(raw json.RawMessage) (out []string) {
	out = []string{}
	if len(raw) == 0 {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		out = []string{}
	}
	return out
}

const refGuardRefSamples = 2

const refDetailBudget = 380

const refDetailProjectIDs = 2

func (s *Service) crossProjectRefScope(ctx context.Context) (projectIDs []string, err error) {
	if s.project == nil {
		return nil, errors.New("product: 跨工程引用检查需要工程清单，但 project 契约未注入")
	}
	list, err := s.project.List(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(list))
	for _, p := range list {
		if id := strings.TrimSpace(p.ID); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, errors.New("product: 跨工程引用检查拿不到任何工程（projects 为空）")
	}
	return ids, nil
}

func (s *Service) crossProjectRefs(ctx context.Context, scan func(projectIDs []string) (*productmodel.CrossProjectRef, error)) (*productmodel.CrossProjectRef, error) {
	scope, err := s.crossProjectRefScope(ctx)
	if err != nil {
		return nil, err
	}
	return scan(scope)
}

func crossProjectRefBlocked(key string, ref *productmodel.CrossProjectRef) error {
	if detail := refGuardDetail(ref); detail != "" {
		return fmt.Errorf("%w: %s", productenums.Err(key), detail)
	}
	return productenums.Err(key)
}

func refGuardDetail(ref *productmodel.CrossProjectRef) string {
	if !ref.Referenced() {
		return ""
	}
	return i18n.ErrorDetail(productenums.DetailRefGuardBlocked,
		"columns", strings.Join(ref.RefColumns, " + "),
		"n", strconv.Itoa(ref.Total),
		"projects", strconv.Itoa(len(ref.ProjectIDs)),
		"refs", refGuardRefs(ref))
}

func refGuardRefs(ref *productmodel.CrossProjectRef) string {
	if len(ref.Products) == 0 {
		return ""
	}
	listed := len(ref.Products)
	if listed > refGuardRefSamples {
		listed = refGuardRefSamples
	}
	parts := make([]string, 0, listed)
	for _, p := range ref.Products[:listed] {
		if sku := strings.TrimSpace(p.SKUCode); sku != "" {
			parts = append(parts, p.ProductID+"("+sku+")@"+p.ProjectID)
			continue
		}
		parts = append(parts, p.ProductID+"@"+p.ProjectID)
	}
	return strings.Join(parts, "、")
}

// validatePublishableTx 是上架强校验：至少 1 条启用变量，且每条启用变量至少 1 条 SKU 构成，
// 所引用 SKU 均存在于主档且为启用状态。草稿不校验。
func (s *Service) validatePublishableTx(ctx context.Context, tx *gorm.DB, projectID, productID string) error {
	variants, err := s.m.ListVariants(ctx, productID)
	if err != nil {
		return err
	}
	enabled := 0
	codes := make([]string, 0)
	for _, v := range variants {
		if v == nil || !v.Enabled {
			continue
		}
		enabled++
		for _, l := range productmodel.DecodeSKULines(v.SKULines) {
			codes = append(codes, l.SKUCode)
		}
	}
	if enabled == 0 {
		return productenums.Err(productenums.ErrPublishNoVariant)
	}
	// 每条启用变量都必须有至少一条 SKU 构成。
	for _, v := range variants {
		if v == nil || !v.Enabled {
			continue
		}
		if len(productmodel.DecodeSKULines(v.SKULines)) == 0 {
			return productenums.Err(productenums.ErrPublishSKUMissing)
		}
	}
	if len(codes) == 0 {
		return productenums.Err(productenums.ErrPublishSKUMissing)
	}
	if s.invSvc == nil {
		// 未接库存只读口（如构建/测试装配）时只做结构校验；生产装配一定会接。
		return nil
	}
	active, aerr := s.invSvc.ActiveSKUCodes(ctx, projectID, codes)
	if aerr != nil {
		return aerr
	}
	for _, code := range codes {
		if !active[strings.ToUpper(strings.TrimSpace(code))] {
			return productenums.Err(productenums.ErrPublishSKUOff)
		}
	}
	return nil
}
