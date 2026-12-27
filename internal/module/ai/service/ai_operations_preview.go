package aiservice

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils/money"
)

const (
	operationDiscount = "/api/v1/discounts/drafts"
	operationPurchase = "/api/v1/purchase/drafts"
	operationCopy     = "/api/v1/products/draft-copy"
	operationStocks   = "/api/v1/inventory/stocks"
)

type OperationOption struct{ ID, Name string }
type OperationStock struct{ WarehouseID, SKUCode string }

type operationTaskMeta struct {
	NoticeID string `json:"noticeId,omitempty"`
	ID       string `json:"operationId"`
	Version  int64  `json:"version"`
	Source   string `json:"source"`
	Metric   string `json:"metric"`
	Mode     string `json:"mode"`
	Kind     string `json:"kind,omitempty"`
	Digest   string `json:"digest,omitempty"`
	Expert   string `json:"expert,omitempty"`
}

func (op *operationBinding) taskMeta() operationTaskMeta {
	meta := operationTaskMeta{ID: op.ID, Version: op.Version, Source: op.Current.Source, Metric: op.Current.Metric, Mode: op.Mode, Kind: op.Kind, Expert: op.Expert}
	if op.Mode == "preview" {
		meta.Digest = operationDigest(op.Body)
	}
	return meta
}

// 同一行动可有多个操作选项，预演任务只能使用其中一个。确认时以任务中绑定的参数摘要核对待执行记录。
func operationDigest(body map[string]any) string {
	b, err := json.Marshal(body)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func operationPath(kind string) string {
	switch kind {
	case "discount":
		return operationDiscount
	case "purchase":
		return operationPurchase
	case "product", "seo":
		return operationCopy
	}
	return ""
}

func operationKinds(source string) []string {
	switch source {
	case "orders":
		return []string{"discount"}
	case "inventory":
		return []string{"purchase"}
	case "products":
		return []string{"product", "seo"}
	case "seo":
		return []string{"seo"}
	}
	return nil
}

func (p *OpenAPIToolProvider) previewAllowed(ctx context.Context, k aimodel.ToolScope, kind string) (bool, error) {
	path := operationPath(kind)
	if k.ProjectID == "" || k.SiteID != "" || path == "" {
		return false, nil
	}
	ok, e := p.operationAllowed(ctx, k, http.MethodPost, path)
	if e != nil || !ok {
		return false, e
	}
	if path == operationPurchase {
		return p.operationAllowed(ctx, k, http.MethodGet, operationStocks)
	}
	return true, nil
}

func operationText(v any, maxLen int) bool {
	s, ok := v.(string)
	return ok && s != "" && utf8.ValidString(s) && strings.TrimSpace(s) == s && utf8.RuneCountInString(s) <= maxLen && strings.IndexFunc(s, unicode.IsControl) < 0
}

func operationCopyText(v any, n int) bool {
	return operationText(v, n) && !strings.ContainsAny(v.(string), "<>")
}

func validSEOCopy(title, description any) bool {
	return operationCopyText(title, 100) && operationCopyText(description, 320)
}

func operationUUID(v any) bool {
	id, ok := v.(string)
	u, e := uuid.Parse(id)
	return ok && e == nil && u != uuid.Nil && u.String() == id
}

// 只接受表单明确提交的原字段。工程和版本从服务端补齐，不接收模型给出的写入参数。
func parseOperationBody(kind, raw string) (map[string]any, error) {
	var fields map[string]json.RawMessage
	if len(raw) > 4096 || !json.Valid([]byte(raw)) || json.Unmarshal([]byte(raw), &fields) != nil {
		return nil, ErrInvalidParam
	}
	b := make(map[string]any, len(fields))
	for field, data := range fields {
		if string(data) == "null" {
			return nil, ErrInvalidParam
		}
		switch field {
		case "quantity", "percentOff":
			// 数量和折扣严格读整数，拒绝经浮点舍入后恰好落在边界的输入。
			var n int64
			if json.Unmarshal(data, &n) != nil {
				return nil, ErrInvalidParam
			}
			b[field] = n
		case "firstOrder":
			var first bool
			if json.Unmarshal(data, &first) != nil {
				return nil, ErrInvalidParam
			}
			b[field] = first
		default:
			var text string
			if json.Unmarshal(data, &text) != nil {
				return nil, ErrInvalidParam
			}
			b[field] = text
		}
	}
	switch kind {
	case "discount":
		_, ok := b["firstOrder"].(bool)
		n, _ := b["percentOff"].(int64)
		if len(b) == 3 && ok && n >= 1 && n <= 99 && operationText(b["name"], 60) {
			return b, nil
		}
	case "purchase":
		q, _ := b["quantity"].(int64)
		currency, _ := b["currency"].(string)
		price, _ := b["unitPrice"].(string)
		cents, valid := money.ParseYuanToCents(price)
		if len(b) == 7 && operationUUID(b["warehouseId"]) && operationUUID(b["sourceId"]) &&
			operationText(b["skuCode"], 100) && operationText(b["code"], 32) && q >= 1 && q <= 1000000 &&
			operationCurrency.MatchString(currency) && valid && cents > 0 && cents <= 999999999999/q && operationText(price, 16) {
			return b, nil
		}
	case "product", "seo":
		if operationUUID(b["productId"]) &&
			(kind == "product" && len(b) == 2 && operationCopyText(b["subtitle"], 200) || kind == "seo" && len(b) == 3 && validSEOCopy(b["seoTitle"], b["seoDescription"])) {
			return b, nil
		}
	}
	return nil, ErrInvalidParam
}

func (p *OpenAPIToolProvider) operationRead(ctx context.Context, k aimodel.ToolScope, path string, query map[string]any) (ToolRunResult, error) {
	ctx = WithToolExecutionMode(WithOverview(ctx, k.OwnerID, k.ProjectID, k.SiteID), ExecModeReadOnly)
	res, err := readOperation(ctx, p, overviewScope{k.OwnerID, k.ProjectID, k.SiteID}, path, query)
	if err != nil {
		return ToolRunResult{}, err
	}
	switch res.Status {
	case aienums.ToolCallStatusOK:
		return res, nil
	case aienums.ToolCallStatusForbidden:
		return ToolRunResult{}, enums.AuthError(enums.ErrPermissionDenied)
	default:
		return ToolRunResult{}, errOperationNoData
	}
}

type stockCandidate struct {
	WarehouseID string `json:"warehouseId"`
	SKUCode     string `json:"skuCode"`
	Status      string `json:"status"`
	Track       bool   `json:"trackQuantity"`
	Quantity    *int64 `json:"quantity"`
	Reserved    *int64 `json:"reserved"`
}

func (r stockCandidate) matches(metric string) bool {
	if r.Status != "active" || !r.Track || r.Quantity == nil || r.Reserved == nil || r.SKUCode == "" || !operationUUID(r.WarehouseID) {
		return false
	}
	return metric == "outOfStock" && *r.Quantity <= 0 || metric == "lowStock" && *r.Quantity > 0 && *r.Reserved >= *r.Quantity
}

func (p *OpenAPIToolProvider) operationTarget(ctx context.Context, k aimodel.ToolScope, metric, kind string, b map[string]any, confirm bool) error {
	switch kind {
	case "purchase":
		res, e := p.operationRead(ctx, k, operationStocks, map[string]any{"warehouseId": b["warehouseId"], "skuCode": b["skuCode"]})
		if e != nil {
			return e
		}
		var stocks []stockCandidate
		if decodeOperation(res, &stocks) {
			for _, s := range stocks {
				if s.WarehouseID == b["warehouseId"] && s.SKUCode == b["skuCode"] && s.matches(metric) {
					return nil
				}
			}
		}
		return errOperationConflict
	case "product", "seo":
		id, _ := b["productId"].(string)
		if !operationUUID(id) {
			return ErrInvalidParam
		}
		res, e := p.operationRead(ctx, k, operationProducts+"/"+id, nil)
		if e != nil {
			return e
		}
		var draft struct {
			ID        string `json:"id"`
			ProjectID string `json:"projectId"`
			Status    string `json:"status"`
			Revision  string `json:"draftRevision"`
		}
		if !decodeOperation(res, &draft) || draft.ID != id || draft.ProjectID != k.ProjectID || draft.Status != "draft" || len(draft.Revision) != 64 || confirm && b["revision"] != draft.Revision {
			return errOperationConflict
		}
		b["revision"] = draft.Revision
	}
	return nil
}

// 候选只用于人工选择。共享相同数据源的立项复用一次读取，失败时仍可手填标识，提交另行核验。
func (p *OpenAPIToolProvider) attachPreviewChoices(ctx context.Context, k aimodel.ToolScope, rows []OperationRow) error {
	if k.ProjectID == "" || k.SiteID != "" {
		return nil
	}
	needed := map[string]bool{}
	for _, row := range rows {
		if row.CanStart && slices.Contains(operationKinds(row.Signal.Source), "seo") {
			needed[operationCopy] = true
		}
		for _, kind := range row.PreviewKinds {
			needed[operationPath(kind)] = true
		}
	}
	if len(needed) == 0 {
		return nil
	}
	var products, sources, warehouses []OperationOption
	var stocks []stockCandidate
	for _, kind := range []string{"discount", "purchase", "product"} {
		path := operationPath(kind)
		if !needed[path] {
			continue
		}
		ok, e := p.previewAllowed(ctx, k, kind)
		if e != nil {
			return e
		}
		needed[path] = ok
	}
	if needed[operationCopy] {
		if res, e := p.operationRead(ctx, k, operationProducts, map[string]any{"status": "draft", "page": 1, "size": 30}); e == nil {
			products = operationProductOptions(res)
		}
	}
	if needed[operationPurchase] {
		sources = p.operationOptions(ctx, k, "/api/v1/purchase/sources")
		warehouses = p.operationOptions(ctx, k, "/api/v1/inventory/warehouses")
		if res, e := p.operationRead(ctx, k, operationStocks, nil); e == nil && !decodeOperation(res, &stocks) {
			stocks = nil
		}
	}
	for i := range rows {
		row := &rows[i]
		row.PreviewKinds = slices.DeleteFunc(row.PreviewKinds, func(kind string) bool { return !needed[operationPath(kind)] })
		row.CanSuggestSEO = len(products) > 0 && (slices.Contains(row.PreviewKinds, "seo") ||
			row.CanStart && slices.Contains(operationKinds(row.Signal.Source), "seo"))
		if len(row.PreviewKinds) == 0 && !row.CanSuggestSEO {
			continue
		}
		switch row.Signal.Source {
		case "inventory":
			row.Sources, row.Warehouses = sources, warehouses
			for _, s := range stocks {
				if s.matches(row.Signal.Metric) {
					row.Stocks = append(row.Stocks, OperationStock{s.WarehouseID, s.SKUCode})
				}
			}
		case "products", "seo":
			row.Products = products
		}
	}
	return nil
}

func (p *OpenAPIToolProvider) operationOptions(ctx context.Context, k aimodel.ToolScope, path string) []OperationOption {
	res, e := p.operationRead(ctx, k, path, nil)
	var rows []struct{ ID, Name, Status string }
	if e != nil || !decodeOperation(res, &rows) {
		return nil
	}
	var out []OperationOption
	for _, r := range rows {
		if r.Status == "active" && operationUUID(r.ID) {
			out = append(out, OperationOption{r.ID, r.Name})
		}
		if len(out) == 30 {
			break
		}
	}
	return out
}

func operationProductOptions(res ToolRunResult) []OperationOption {
	var fields struct {
		Columns []string
		Rows    [][]json.RawMessage
	}
	if !res.projectedList || json.Unmarshal([]byte(res.Text), &fields) != nil {
		return nil
	}
	id, name, status := slices.Index(fields.Columns, "id"), slices.Index(fields.Columns, "name"), slices.Index(fields.Columns, "status")
	if min(id, name, status) < 0 {
		return nil
	}
	var out []OperationOption
	for _, r := range fields.Rows {
		var row OperationOption
		if len(r) == len(fields.Columns) && string(r[status]) == `"draft"` && json.Unmarshal(r[id], &row.ID) == nil && operationUUID(row.ID) && json.Unmarshal(r[name], &row.Name) == nil {
			out = append(out, row)
		}
		if len(out) == 30 {
			break
		}
	}
	return out
}
