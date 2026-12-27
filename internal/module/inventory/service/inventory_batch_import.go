package inventoryservice

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventorymodel "go_wp/internal/module/inventory/model"
	mediadto "go_wp/internal/module/media/dto"
	"go_wp/pkg/httpclient"
	i18n "go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/storage"
	"go_wp/pkg/storage/upload"
	"go_wp/pkg/utils"
)

const (
	// maxImportRows 是单次批量导入的行数上限：再多应该拆文件，避免一个请求占住事务太久。
	maxImportRows = 2000
	// maxImportFileBytes 是上传文件体积上限（10MB）：正常的几千行表格远小于它。
	maxImportFileBytes = 10 << 20
)

// ParseStockImportAttachment 从媒体库里读已入库的表格附件，解析成预览行。
// 文件上传与去重归媒体库；这里只读内容，不接收文件输入。
func (s *Service) ParseStockImportAttachment(ctx context.Context, projectID, warehouseID string,
	attachmentID int64) (res *inventorydto.StockImportPreviewResp, err error) {
	if s.media == nil || attachmentID <= 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrImportFileUnreadable)
	}
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	fileName, content, rerr := s.readMediaSheet(ctx, pid, attachmentID)
	if rerr != nil {
		return nil, inventoryenums.Err(inventoryenums.ErrImportFileUnreadable)
	}
	return s.ParseStockImportFile(ctx, projectID, warehouseID, fileName, content)
}

func (s *Service) readMediaSheet(ctx context.Context, projectID string, attachmentID int64) (string, []byte, error) {
	att, err := s.media.Detail(ctx, &mediadto.DetailReq{ProjectID: projectID, ID: uint64(attachmentID)})
	if err != nil || att == nil || att.ID == 0 {
		return "", nil, errors.New("sheet attachment not found")
	}
	rawURL := strings.TrimSpace(att.URL)
	if rawURL == "" {
		return "", nil, errors.New("sheet attachment has no url")
	}
	// 本地存储附件优先通过磁盘契约直读，避免经过回环或外部 HTTP 请求造成 SSRF。
	if key := upload.StorageKey(rawURL); key != "" && (att.StorageType == "" || strings.EqualFold(att.StorageType, "local")) {
		disk, derr := storage.NewLocal(upload.LocalDir())
		if derr != nil {
			return "", nil, derr
		}
		defer func() { _ = disk.Close() }()
		rc, gerr := disk.Get(ctx, key)
		if gerr != nil {
			return "", nil, errors.New("sheet attachment unreadable")
		}
		defer func() { _ = rc.Close() }()
		body, rerr := io.ReadAll(io.LimitReader(rc, maxImportFileBytes+1))
		if rerr != nil {
			return "", nil, errors.New("sheet attachment unreadable")
		}
		if len(body) > maxImportFileBytes {
			return "", nil, errors.New("sheet attachment too large")
		}
		return att.FileName, body, nil
	}

	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return "", nil, errors.New("sheet attachment url invalid")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return "", nil, err
	}
	client := &http.Client{
		Timeout:   20 * time.Second,
		Transport: httpclient.NewSafeTransport(false, 20*time.Second),
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", nil, errors.New("sheet attachment unreadable")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxImportFileBytes+1))
	if err != nil {
		return "", nil, errors.New("sheet attachment unreadable")
	}
	if len(body) > maxImportFileBytes {
		return "", nil, errors.New("sheet attachment too large")
	}
	return att.FileName, body, nil
}

// ParseStockImportFile 解析 .xlsx / .csv 内容，并按所选仓库匹配仓库 SKU。
//
// 匹配规则（只做展示用的建议，提交时以用户确认的结果为准）：
//  1. 编码归一后在该仓精确命中 → exact；
//  2. 名称非空且包含表中名称 → fuzzy（列出候选，不自动选中）；
//  3. 都没有 → none（允许勾选「显式新建仓库 SKU」）。
func (s *Service) ParseStockImportFile(ctx context.Context, projectID, warehouseID, fileName string, content []byte) (
	res *inventorydto.StockImportPreviewResp, err error) {
	if len(content) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrImportFileEmpty)
	}
	if len(content) > maxImportFileBytes {
		return nil, inventoryenums.Err(inventoryenums.ErrImportFileTooLarge)
	}
	pid, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	wh, err := s.resolveWarehouse(ctx, pid, strings.TrimSpace(warehouseID))
	if err != nil {
		return nil, err
	}
	raw, perr := parseImportRows(fileName, content)
	if perr != nil {
		return nil, perr
	}
	if len(raw) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrImportRowsRequired)
	}
	if len(raw) > maxImportRows {
		return nil, inventoryenums.Err(inventoryenums.ErrImportRowsTooMany)
	}

	var rows []*inventorymodel.StockEntity
	if lerr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		var terr error
		rows, terr = s.m.ListStocksByWarehouseTx(ctx, tx, pid, wh.ID)
		return terr
	}); lerr != nil {
		return nil, lerr
	}
	skuNames, _ := s.skuNameIndex(ctx, pid)
	rowsResp := make([]inventorydto.StockImportPreviewRow, 0, len(raw))
	matchedCount := 0
	for i, r := range raw {
		row := inventorydto.StockImportPreviewRow{
			Index: i + 1, RawSKU: r.SKU, RawName: r.Name, RawQuantity: r.Quantity,
		}
		matched := matchImportStock(rows, skuNames, wh.Code, r)
		if matched != nil {
			matchedCount++
			row.MatchedStockID = matched.ID
			row.MatchedSKU = matched.SKUCode
			row.MatchedName = matched.skuName
			row.CurrentQuantity = matched.Quantity
			row.MatchedBy = matched.by
			row.Delta = r.Quantity - matched.Quantity
		}
		rowsResp = append(rowsResp, row)
	}
	totalCount := len(rowsResp)
	return &inventorydto.StockImportPreviewResp{
		ProjectID: pid, WarehouseID: wh.ID, WarehouseCode: wh.Code, WarehouseName: wh.Name,
		FileName: strings.TrimSpace(fileName),
		TotalCount: totalCount, MatchedCount: matchedCount, UnmatchedCount: totalCount - matchedCount,
		Rows: rowsResp,
	}, nil
}

type importRawRow struct {
	SKU      string
	Name     string
	Quantity int
}

type importMatch struct {
	*inventorymodel.StockEntity
	skuName string
	by      string
}

func matchImportStock(stocks []*inventorymodel.StockEntity, skuNames map[string]string, warehouseCode string, r importRawRow) *importMatch {
	bare := strings.TrimSpace(r.SKU)
	if bare != "" {
		if normalized, err := normalizeStockSKU(bare, warehouseCode); err == nil {
			bare = normalized
		}
		for _, st := range stocks {
			if st.SKUCode == bare && bare != "" {
				return &importMatch{StockEntity: st, skuName: skuNames[st.SKUCode], by: "exact"}
			}
		}
	}
	name := strings.TrimSpace(r.Name)
	if name != "" {
		lower := strings.ToLower(name)
		for _, st := range stocks {
			name := skuNames[st.SKUCode]
			if name != "" && strings.Contains(strings.ToLower(name), lower) {
				return &importMatch{StockEntity: st, skuName: name, by: "fuzzy"}
			}
		}
	}
	return nil
}

// parseImportRows 解析表格为原始行；表头按关键字识别，缺失就按默认列序。
func parseImportRows(fileName string, content []byte) (rows []importRawRow, err error) {
	lower := strings.ToLower(strings.TrimSpace(fileName))
	switch {
	case strings.HasSuffix(lower, ".csv"):
		return parseCSVImport(content)
	case strings.HasSuffix(lower, ".xlsx"):
		return parseXLSXImport(content)
	default:
		return nil, inventoryenums.Err(inventoryenums.ErrImportFileTypeInvalid)
	}
}

func parseCSVImport(content []byte) (rows []importRawRow, err error) {
	reader := csv.NewReader(strings.NewReader(string(content)))
	reader.FieldsPerRecord = -1
	header, herr := reader.Read()
	if herr != nil {
		return nil, inventoryenums.Err(inventoryenums.ErrImportFileUnreadable)
	}
	cols := importColumns(header)
	for {
		record, rerr := reader.Read()
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			return nil, inventoryenums.Err(inventoryenums.ErrImportFileUnreadable)
		}
		if row, ok := importRowOf(record, cols); ok {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func parseXLSXImport(content []byte) (rows []importRawRow, err error) {
	f, ferr := excelize.OpenReader(strings.NewReader(string(content)))
	if ferr != nil {
		return nil, inventoryenums.Err(inventoryenums.ErrImportFileUnreadable)
	}
	defer func() { _ = f.Close() }()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrImportFileUnreadable)
	}
	allRows, xerr := f.GetRows(sheets[0])
	if xerr != nil || len(allRows) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrImportFileUnreadable)
	}
	cols := importColumns(allRows[0])
	for _, record := range allRows[1:] {
		if row, ok := importRowOf(record, cols); ok {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

type importCols struct{ sku, name, qty int }

func importColumns(header []string) importCols {
	cols := importCols{sku: 0, name: 1, qty: 2}
	for i, h := range header {
		l := strings.ToLower(strings.TrimSpace(h))
		switch {
		case strings.Contains(l, "sku"), strings.Contains(l, "编码"), strings.Contains(l, "货号"):
			cols.sku = i
		case strings.Contains(l, "名称"), strings.Contains(l, "口味"), strings.Contains(l, "name"):
			cols.name = i
		case strings.Contains(l, "数量"), strings.Contains(l, "库存"), strings.Contains(l, "qty"):
			cols.qty = i
		}
	}
	return cols
}

func importRowOf(record []string, cols importCols) (importRawRow, bool) {
	cell := func(i int) string {
		if i < 0 || i >= len(record) {
			return ""
		}
		return strings.TrimSpace(record[i])
	}
	sku, name := cell(cols.sku), cell(cols.name)
	qtyRaw := cell(cols.qty)
	if sku == "" && name == "" {
		return importRawRow{}, false
	}
	qty, qerr := strconv.Atoi(qtyRaw)
	if qerr != nil || qty < 0 {
		// 数量非法按 0 处理并在预览里体现差额：整行仍展示，让用户自己改目标值。
		qty = 0
	}
	return importRawRow{SKU: sku, Name: name, Quantity: qty}, true
}

// CommitStockImport 整批同一事务：先为显式新建的行建仓库 SKU，再逐行按差额校准并在库并写盘点流水。
// 任一行失败整批回滚 —— 不做「部分成功」，避免表格与系统悄悄对不上。
func (s *Service) CommitStockImport(ctx context.Context, req *inventorydto.StockImportCommitReq) (
	res *inventorydto.StockImportCommitResp, err error) {
	if req == nil || len(req.Rows) == 0 {
		return nil, inventoryenums.Err(inventoryenums.ErrImportRowsRequired)
	}
	if len(req.Rows) > maxImportRows {
		return nil, inventoryenums.Err(inventoryenums.ErrImportRowsTooMany)
	}
	pid, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	wh, err := s.resolveWarehouse(ctx, pid, strings.TrimSpace(req.WarehouseID))
	if err != nil {
		return nil, err
	}
	reason, rerr := s.resolveReason(ctx, pid, inventoryenums.ReasonManualAdjust, inventoryenums.DirectionAdjust)
	if rerr != nil {
		return nil, rerr
	}
	now := time.Now().UTC()
	out := &inventorydto.StockImportCommitResp{}
	skuNames, skuImages := s.skuNameIndex(ctx, pid)
	rows := make([]inventorydto.StockImportCommitRow, len(req.Rows))
	copy(rows, req.Rows)
	// 进入行锁前按 (sku_code, stock_id) 规范顺序排序，避免两次反序批量导入互锁触发 40P01。
	sort.SliceStable(rows, func(i, j int) bool {
		si := strings.ToUpper(strings.TrimSpace(rows[i].SKUCode))
		sj := strings.ToUpper(strings.TrimSpace(rows[j].SKUCode))
		if si != sj {
			return si < sj
		}
		return strings.TrimSpace(rows[i].StockID) < strings.TrimSpace(rows[j].StockID)
	})
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		movements := make([]*inventorymodel.MovementEntity, 0, len(rows))
		for i := range rows {
			row := rows[i]
			if row.TargetQuantity < 0 {
				return inventoryenums.Err(inventoryenums.ErrStockQuantityInvalid)
			}
			stockRow, serr := s.importCommitStockRow(ctx, tx, pid, wh, row, now)
			if serr != nil {
				return serr
			}
			if row.TargetQuantity < stockRow.ReservedQuantity {
				// 目标低于已预占：这批货已被未发货订单占住，压下去会让预占失真。
				return inventoryenums.ErrDetail(inventoryenums.ErrImportBelowReserved,
					i18n.ErrorDetail(inventoryenums.DetailImportReserved, "sku", stockRow.SKUCode,
						"reserved", strconv.Itoa(stockRow.ReservedQuantity)))
			}
			delta := row.TargetQuantity - stockRow.Quantity
			if delta == 0 {
				if row.CreateNew {
					out.Created++
				}
				continue
			}
			if uerr := s.m.UpdateStockQuantityAndTrackingTx(ctx, tx, stockRow.ID, row.TargetQuantity, true, now); uerr != nil {
				return uerr
			}
			stockID := stockRow.ID
			stockName := skuNames[stockRow.SKUCode]
			if stockName == "" {
				if rawName := strings.TrimSpace(row.Name); rawName != "" {
					stockName = rawName
					skuNames[stockRow.SKUCode] = rawName
				}
			}
			movements = append(movements, &inventorymodel.MovementEntity{
				ID: utils.NewTimeOrderedID(), ProjectID: pid, WarehouseID: wh.ID,
				ProductID: stockRow.ProductID, VariantID: stockRow.VariantID, SKUCode: stockRow.SKUCode,
				Direction: inventoryenums.DirectionAdjust, Quantity: abs(delta), Delta: delta,
				QuantityBefore: stockRow.Quantity, QuantityAfter: row.TargetQuantity,
				ReasonID: &reason.ID, ReasonCode: reason.Code, StockID: &stockID,
				StockName: stockName, StockImageURL: skuImages[stockRow.SKUCode],
				SourceType: inventoryenums.MovementSourceBatchImport, SourceRef: stockRow.SKUCode,
				Remark: strings.TrimSpace(req.Remark), OperatorID: req.OperatorID, OperatorName: req.OperatorName,
				AttachmentIDs: json.RawMessage("[]"),
				UnitCost:      stockRow.CostPrice, BatchID: utils.NewTimeOrderedID(), CreatedAt: now,
			})
			if delta > 0 {
				var unitCost float64
				if stockRow.CostPrice != nil {
					unitCost = *stockRow.CostPrice
				}
				if _, berr := s.CreateInboundBatchTx(ctx, tx, &inventorydto.CreateInboundBatchReq{
					ProjectID:    pid,
					WarehouseID:  wh.ID,
					StockID:      stockRow.ID,
					SKUCode:      stockRow.SKUCode,
					SourceType:   batchSourceImport,
					SourceRef:    stockRow.SKUCode,
					ReceivedAt:   now,
					Quantity:     delta,
					Currency:     defaultCostCurrency,
					UnitCost:     unitCost,
					BaseUnitCost: unitCost,
					Remark:       strings.TrimSpace(req.Remark),
					OperatorID:   req.OperatorID,
					OperatorName: req.OperatorName,
				}); berr != nil {
					return berr
				}
			} else if delta < 0 {
				if _, berr := s.DeductBatchTx(ctx, tx, &inventorydto.DeductBatchReq{
					ProjectID:    pid,
					WarehouseID:  wh.ID,
					SKUCode:      stockRow.SKUCode,
					ActionType:   batchActionAdjustOut,
					RefType:      inventoryenums.MovementSourceBatchImport,
					RefID:        stockRow.ID,
					Quantity:     -delta,
					Remark:       strings.TrimSpace(req.Remark),
					OperatorID:   req.OperatorID,
					OperatorName: req.OperatorName,
				}); berr != nil {
					return berr
				}
			}
			out.Adjusted++
			if row.CreateNew {
				out.Created++
			}
		}
		if len(movements) > 0 {
			return s.m.CreateMovementsTx(ctx, tx, movements)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// importCommitStockRow 取这一行的目标货行：已有 stockId 直接锁读；
// 显式新建则先建一条跟踪数量的空行；都没有就按「仓库 + 编码」查找。
func (s *Service) importCommitStockRow(ctx context.Context, tx *gorm.DB, projectID string,
	wh *inventorymodel.WarehouseEntity, row inventorydto.StockImportCommitRow, now time.Time) (
	e *inventorymodel.StockEntity, err error) {
	if id := strings.TrimSpace(row.StockID); id != "" {
		e, err = s.m.LockStockScopedTx(ctx, tx, id, projectID)
		if err != nil {
			return nil, mapStockNotFound(err)
		}
		if e.WarehouseID != wh.ID {
			return nil, inventoryenums.Err(inventoryenums.ErrItemNotInSourceWarehouse)
		}
		return e, nil
	}
	bare, berr := normalizeStockSKU(strings.TrimSpace(row.SKUCode), wh.Code)
	if berr != nil {
		return nil, berr
	}
	existing, gerr := s.m.LockStockByWarehouseSKUTx(ctx, tx, projectID, wh.ID, bare)
	if gerr == nil && existing != nil {
		return existing, nil
	}
	if gerr != nil && !errors.Is(gerr, gorm.ErrRecordNotFound) {
		return nil, gerr
	}
	if !row.CreateNew {
		return nil, inventoryenums.Err(inventoryenums.ErrWarehouseSKUNotFound)
	}
	// 同步创建 SKU 主档（已存在时只补空字段），避免导入表里的商品名称丢失。
	if kerr := s.upsertSKUMasterTx(ctx, tx, projectID, bare, skuMasterWrite{
		Name: strings.TrimSpace(row.Name),
	}, false); kerr != nil {
		return nil, kerr
	}
	created := &inventorymodel.StockEntity{
		ID: uuid.NewString(), ProjectID: projectID, WarehouseID: wh.ID,
		SKUCode:       bare,
		TrackQuantity: true, Quantity: 0,
		Status:   inventoryenums.StatusActive,
		Metadata: json.RawMessage("{}"), CreatedAt: now, UpdatedAt: now,
	}
	if cerr := s.m.CreateStockRowTx(ctx, tx, created); cerr != nil {
		return nil, cerr
	}
	return created, nil
}

// skuNameIndex 取工程内 SKU 主档的 名称 / 图片 映射（展示字段的唯一来源）。
func (s *Service) skuNameIndex(ctx context.Context, projectID string) (names, images map[string]string) {
	names = map[string]string{}
	images = map[string]string{}
	list, err := s.m.ListSKUs(ctx, inventorymodel.SKUFilter{ProjectID: projectID}, 2000, 0)
	if err != nil {
		return names, images
	}
	for _, k := range list {
		names[k.SKUCode] = k.Name
		images[k.SKUCode] = k.ImageURL
	}
	return names, images
}
