package orderservice

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	mediadto "go_wp/internal/module/media/dto"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	ordermodel "go_wp/internal/module/order/model"
	productcontract "go_wp/internal/module/product/contract"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/database"
	"go_wp/pkg/httpclient"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"go_wp/pkg/storage"
	"go_wp/pkg/storage/upload"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/money"
)

const (
	// MaxOrderImportFileBytes 是订单 Excel / CSV 导入文件体积上限（10MB）。
	MaxOrderImportFileBytes = 10 << 20
	// MaxOrderImportOrders 是单次批量导入的订单数上限，避免单事务过长。
	MaxOrderImportOrders = 200
	// MaxOrderImportTotalItems 是单次批量导入的总商品明细行数上限。
	MaxOrderImportTotalItems = 2000

	orderImportFuzzyThreshold = 80
	orderImportMaxCandidates  = 8
	orderImportAdminNoteSelf  = "[Excel导入·自建订单]"
	orderImportAdminNoteDrop  = "[Excel导入·一件代发]"
)

const (
	errOrdImpFile    = orderenums.ErrImportFile
	errOrdImpSize    = orderenums.ErrImportSize
	errOrdImpType    = orderenums.ErrImportType
	errOrdImpRead    = orderenums.ErrImportRead
	errOrdImpEmpty   = orderenums.ErrImportEmpty
	errOrdImpRows    = orderenums.ErrImportRows
	errOrdImpMode    = orderenums.ErrImportMode
	errOrdImpVar     = orderenums.ErrImportVariant
	errOrdImpPrice   = orderenums.ErrImportPrice
	errOrdImpContact = orderenums.ErrImportContact
)

func importErr(key string) error {
	return orderenums.Err(key)
}

// NormalizeOrderImportMode 校验并归一导入订单模式（默认 self）。
func NormalizeOrderImportMode(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return orderdto.OrderImportModeSelf, nil
	}
	if v == orderdto.OrderImportModeSelf || v == orderdto.OrderImportModeDropship {
		return v, nil
	}
	return "", importErr(errOrdImpMode)
}

// OrderImportTemplateXLSX 生成标准多工作表订单导入模板（.xlsx）。
func OrderImportTemplateXLSX() ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	writeSheet := func(sheet string, rows [][]any) error {
		for rIdx, row := range rows {
			for cIdx, val := range row {
				cell, err := excelize.CoordinatesToCellName(cIdx+1, rIdx+1)
				if err != nil {
					return err
				}
				if err := f.SetCellValue(sheet, cell, val); err != nil {
					return err
				}
			}
		}
		return nil
	}

	sheet1 := "订单1"
	if err := f.SetSheetName("Sheet1", sheet1); err != nil {
		return nil, err
	}
	if err := writeSheet(sheet1, [][]any{
		{"收件人", "张三", "邮箱", "buyer1@example.com"},
		{"电话", "13800138000", "国家", "US"},
		{"省/州", "CA", "城市", "Los Angeles"},
		{"区/县", "Downtown", "邮编", "90001"},
		{"详细地址", "123 Main St Apt 4B", "备注", "请尽快发出"},
		{},
		{"SKU编码", "商品名称", "规格", "数量", "单价"},
		{"SKU-DEMO-001", "示例经典T恤", "红色 / L", 2, "29.90"},
		{"", "示例帆布包", "米白色", 1, ""},
	}); err != nil {
		return nil, err
	}

	sheet2 := "订单2"
	if _, err := f.NewSheet(sheet2); err != nil {
		return nil, err
	}
	if err := writeSheet(sheet2, [][]any{
		{"收件人", "李四", "邮箱", "buyer2@example.com"},
		{"电话", "13900139000", "国家", "US"},
		{"省/州", "NY", "城市", "New York"},
		{"区/县", "Manhattan", "邮编", "10001"},
		{"详细地址", "456 Broadway Ave", "备注", "代发包裹不放价格单"},
		{},
		{"SKU编码", "商品名称", "规格", "数量", "单价"},
		{"SKU-DEMO-002", "示例棒球帽", "黑色 / 均码", 3, "15.00"},
	}); err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// PreviewOrderImportAttachment 从媒体库读取已入库的 .xlsx / .csv 附件，解析并执行智能变体匹配。
// 文件上传与去重归媒体库唯一入口；订单模块只按附件 ID 读取内容，不接收文件输入。
func (s *Service) PreviewOrderImportAttachment(ctx context.Context, projectID, orderMode string,
	attachmentID int64, variants []orderdto.OrderImportVariantOption) (*orderdto.OrderImportPreviewResp, error) {
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	if s == nil || s.media == nil || attachmentID <= 0 {
		return nil, importErr(errOrdImpFile)
	}
	fileName, content, err := s.readMediaSheet(ctx, pid, attachmentID)
	if err != nil {
		return nil, err
	}
	return s.PreviewOrderImport(ctx, pid, orderMode, fileName, content, variants)
}

func (s *Service) readMediaSheet(ctx context.Context, projectID string, attachmentID int64) (string, []byte, error) {
	att, err := s.media.Detail(ctx, &mediadto.DetailReq{ProjectID: projectID, ID: uint64(attachmentID)})
	if err != nil || att == nil || att.ID == 0 {
		return "", nil, importErr(errOrdImpFile)
	}
	rawURL := strings.TrimSpace(att.URL)
	if rawURL == "" {
		return "", nil, importErr(errOrdImpFile)
	}
	// 本地存储附件优先通过磁盘契约直读，避免经过回环或外部 HTTP 请求造成 SSRF。
	if key := upload.StorageKey(rawURL); key != "" && (att.StorageType == "" || strings.EqualFold(att.StorageType, "local")) {
		disk, derr := storage.NewLocal(upload.LocalDir())
		if derr != nil {
			return "", nil, importErr(errOrdImpRead)
		}
		defer func() { _ = disk.Close() }()
		rc, gerr := disk.Get(ctx, key)
		if gerr != nil {
			return "", nil, importErr(errOrdImpRead)
		}
		defer func() { _ = rc.Close() }()
		body, rerr := io.ReadAll(io.LimitReader(rc, MaxOrderImportFileBytes+1))
		if rerr != nil {
			return "", nil, importErr(errOrdImpRead)
		}
		if len(body) > MaxOrderImportFileBytes {
			return "", nil, importErr(errOrdImpSize)
		}
		return att.FileName, body, nil
	}

	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return "", nil, importErr(errOrdImpRead)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return "", nil, importErr(errOrdImpRead)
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
		return "", nil, importErr(errOrdImpRead)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", nil, importErr(errOrdImpRead)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxOrderImportFileBytes+1))
	if err != nil {
		return "", nil, importErr(errOrdImpRead)
	}
	if len(body) > MaxOrderImportFileBytes {
		return "", nil, importErr(errOrdImpSize)
	}
	return att.FileName, body, nil
}

// PreviewOrderImport 解析上传的 .xlsx / .csv 并执行智能变体匹配，返回待人工核对预览。
func (s *Service) PreviewOrderImport(_ context.Context, projectID, orderMode, fileName string,
	content []byte, variants []orderdto.OrderImportVariantOption) (*orderdto.OrderImportPreviewResp, error) {
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	mode, err := NormalizeOrderImportMode(orderMode)
	if err != nil {
		return nil, err
	}
	if len(content) == 0 {
		return nil, importErr(errOrdImpFile)
	}
	if len(content) > MaxOrderImportFileBytes {
		return nil, importErr(errOrdImpSize)
	}

	rawOrders, err := parseOrderImportFile(fileName, content)
	if err != nil {
		return nil, err
	}
	if len(rawOrders) == 0 {
		return nil, importErr(errOrdImpEmpty)
	}
	if len(rawOrders) > MaxOrderImportOrders {
		return nil, importErr(errOrdImpRows)
	}

	totalItems := 0
	for _, ro := range rawOrders {
		totalItems += len(ro.Items)
	}
	if totalItems == 0 {
		return nil, importErr(errOrdImpEmpty)
	}
	if totalItems > MaxOrderImportTotalItems {
		return nil, importErr(errOrdImpRows)
	}

	sortedVariants := make([]orderdto.OrderImportVariantOption, len(variants))
	copy(sortedVariants, variants)
	for i := range sortedVariants {
		if sortedVariants[i].PriceText == "" {
			sortedVariants[i].PriceText = money.FormatCentsFixed(sortedVariants[i].PriceCents)
		}
	}
	sort.Slice(sortedVariants, func(i, j int) bool {
		if sortedVariants[i].ProductName != sortedVariants[j].ProductName {
			return sortedVariants[i].ProductName < sortedVariants[j].ProductName
		}
		if sortedVariants[i].SKU != sortedVariants[j].SKU {
			return sortedVariants[i].SKU < sortedVariants[j].SKU
		}
		return sortedVariants[i].VariantID < sortedVariants[j].VariantID
	})

	resp := &orderdto.OrderImportPreviewResp{
		ProjectID:   pid,
		OrderMode:   mode,
		FileName:    strings.TrimSpace(fileName),
		AllVariants: sortedVariants,
		Orders:      make([]orderdto.OrderImportPreviewOrder, 0, len(rawOrders)),
	}

	for _, ro := range rawOrders {
		po := orderdto.OrderImportPreviewOrder{
			SheetName:     ro.SheetName,
			CustomerName:  ro.CustomerName,
			CustomerEmail: ro.CustomerEmail,
			CustomerPhone: ro.CustomerPhone,
			ShipCountry:   orderdto.NormalizeCountryCode(ro.ShipCountry),
			ShipProvince:  ro.ShipProvince,
			ShipCity:      ro.ShipCity,
			ShipDistrict:  ro.ShipDistrict,
			ShipAddress:   ro.ShipAddress,
			ShipZip:       ro.ShipZip,
			Currency:      strings.ToUpper(strings.TrimSpace(ro.Currency)),
			ShippingFee:   strings.TrimSpace(ro.ShippingFee),
			Remark:        ro.Remark,
			NeedsContact:  strings.TrimSpace(ro.CustomerEmail) == "" && strings.TrimSpace(ro.CustomerPhone) == "",
			Items:         make([]orderdto.OrderImportPreviewItem, 0, len(ro.Items)),
		}
		for idx, it := range ro.Items {
			qty := it.Quantity
			if qty <= 0 {
				qty = 1
			}
			m := matchOrderImportVariant(it.SKU, it.ProductName, it.VariantLabel, sortedVariants)
			item := orderdto.OrderImportPreviewItem{
				RowIndex:            idx + 1,
				RawSKU:              it.SKU,
				RawProductName:      it.ProductName,
				RawVariantLabel:     it.VariantLabel,
				Quantity:            qty,
				RawUnitPrice:        it.UnitPrice,
				MatchStatus:         m.status,
				MatchReason:         m.reason,
				Confidence:          m.confidence,
				MatchedVariantID:    m.variantID,
				MatchedSKU:          m.sku,
				MatchedName:         m.productName,
				MatchedVariantLabel: m.variantLabel,
				Candidates:          m.candidates,
			}

			rawPrice := cleanImportMoneyInput(it.UnitPrice)
			if rawPrice != "" {
				cents, perr := orderdto.ParseYuanCents(rawPrice)
				if perr != nil {
					item.PriceInvalid = true
					item.UnitPriceText = rawPrice
				} else {
					item.UnitPriceCents = cents
					item.UnitPriceText = money.FormatCentsFixed(cents)
					item.PriceSource = "sheet"
				}
			} else if m.variantID != "" {
				item.UnitPriceCents = m.priceCents
				item.UnitPriceText = money.FormatCentsFixed(m.priceCents)
				item.PriceSource = "variant"
			}

			if item.MatchStatus == orderdto.OrderImportMatchManual {
				resp.NeedsConfirmCount++
			} else {
				resp.AutoMatchedCount++
			}
			resp.TotalItems++
			po.Items = append(po.Items, item)
		}
		resp.Orders = append(resp.Orders, po)
	}
	resp.TotalOrders = len(resp.Orders)
	return resp, nil
}

// ------------------------------------------------------------ 解析 .xlsx / .csv

type rawImportOrder struct {
	SheetName     string
	CustomerName  string
	CustomerEmail string
	CustomerPhone string
	ShipCountry   string
	ShipProvince  string
	ShipCity      string
	ShipDistrict  string
	ShipAddress   string
	ShipZip       string
	Currency      string
	ShippingFee   string
	Remark        string
	Items         []rawImportItem
}

type rawImportItem struct {
	SKU          string
	ProductName  string
	VariantLabel string
	Quantity     int
	UnitPrice    string
}

func parseOrderImportFile(fileName string, content []byte) ([]rawImportOrder, error) {
	lower := strings.ToLower(strings.TrimSpace(fileName))
	switch {
	case strings.HasSuffix(lower, ".xlsx"):
		return parseOrderImportXLSX(content)
	case strings.HasSuffix(lower, ".csv"):
		return parseOrderImportCSV(content)
	default:
		return nil, importErr(errOrdImpType)
	}
}

func parseOrderImportXLSX(content []byte) ([]rawImportOrder, error) {
	f, err := excelize.OpenReader(bytes.NewReader(content))
	if err != nil {
		return nil, importErr(errOrdImpRead)
	}
	defer func() { _ = f.Close() }()

	sheets := f.GetSheetList()
	out := make([]rawImportOrder, 0, len(sheets))
	for _, name := range sheets {
		if isInstructionSheet(name) {
			continue
		}
		rows, rerr := f.GetRows(name)
		if rerr != nil {
			return nil, importErr(errOrdImpRead)
		}
		parsed := parseSheetGrid(name, rows)
		out = append(out, parsed...)
	}
	return out, nil
}

func parseOrderImportCSV(content []byte) ([]rawImportOrder, error) {
	trimmed := strings.TrimPrefix(string(content), "\ufeff")
	reader := csv.NewReader(strings.NewReader(trimmed))
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, importErr(errOrdImpRead)
	}
	return parseSheetGrid("CSV", rows), nil
}

func isInstructionSheet(name string) bool {
	norm := strings.ToLower(strings.TrimSpace(name))
	return norm == "说明" || norm == "填表说明" || norm == "填写说明" || norm == "instructions" || norm == "readme"
}

func parseSheetGrid(sheetName string, rows [][]string) []rawImportOrder {
	if len(rows) == 0 {
		return nil
	}
	// 先探测第一行是否为扁平多单表头（同时含收件人列与商品列）。
	firstIdx := firstNonEmptyRow(rows)
	if firstIdx < 0 {
		return nil
	}
	if flatCols, ok := detectFlatHeader(rows[firstIdx]); ok {
		return parseFlatOrders(sheetName, rows[firstIdx+1:], flatCols)
	}

	// 单据式工作表：上方键值收件人区 + 下方商品明细表头与明细行。
	headerIdx := -1
	var itemCols importItemColumns
	for i := firstIdx; i < len(rows); i++ {
		if cols, ok := detectItemHeader(rows[i]); ok {
			headerIdx = i
			itemCols = cols
			break
		}
	}
	if headerIdx < 0 {
		return nil
	}

	order := rawImportOrder{SheetName: strings.TrimSpace(sheetName)}
	for i := firstIdx; i < headerIdx; i++ {
		parseRecipientKeyValueRow(rows[i], &order)
	}
	for i := headerIdx + 1; i < len(rows); i++ {
		row := rows[i]
		if isEmptyRow(row) || isSummaryRow(row) {
			continue
		}
		item, ok := extractItemRow(row, itemCols)
		if ok {
			order.Items = append(order.Items, item)
		}
	}
	if len(order.Items) == 0 {
		return nil
	}
	return []rawImportOrder{order}
}

func firstNonEmptyRow(rows [][]string) int {
	for i, row := range rows {
		if !isEmptyRow(row) {
			return i
		}
	}
	return -1
}

func isEmptyRow(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func isSummaryRow(row []string) bool {
	for _, cell := range row {
		v := normalizeHeaderToken(cell)
		if v == "" {
			continue
		}
		return v == "合计" || v == "总计" || v == "小计" || v == "total" || v == "subtotal" || v == "summary"
	}
	return false
}

func normalizeHeaderToken(raw string) string {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "\ufeff")
	s = strings.TrimRight(s, ":：*＊")
	s = strings.TrimLeft(s, "*＊")
	s = strings.ToLower(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsSpace(r) || r == '_' || r == '-' || r == '/' || r == '(' || r == ')' || r == '（' || r == '）' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

type importItemColumns struct {
	sku          int
	productName  int
	variantLabel int
	quantity     int
	unitPrice    int
}

func newImportItemColumns() importItemColumns {
	return importItemColumns{sku: -1, productName: -1, variantLabel: -1, quantity: -1, unitPrice: -1}
}

func detectItemHeader(row []string) (importItemColumns, bool) {
	cols := newImportItemColumns()
	matched := 0
	for i, cell := range row {
		tok := normalizeHeaderToken(cell)
		if tok == "" {
			continue
		}
		switch {
		case cols.sku < 0 && matchAnyToken(tok, "sku", "skucode", "sku编码", "商品编码", "货号", "编码", "变体编码"):
			cols.sku = i
			matched++
		case cols.productName < 0 && matchAnyToken(tok, "商品名", "商品名称", "产品名", "产品名称", "品名", "商品", "名称", "product", "productname", "itemname", "title"):
			cols.productName = i
			matched++
		case cols.variantLabel < 0 && matchAnyToken(tok, "规格", "变体", "属性", "型号", "颜色尺码", "款式", "variant", "variantlabel", "spec", "specification", "option", "size"):
			cols.variantLabel = i
			matched++
		case cols.quantity < 0 && matchAnyToken(tok, "数量", "件数", "购买数量", "qty", "quantity", "count"):
			cols.quantity = i
			matched++
		case cols.unitPrice < 0 && matchAnyToken(tok, "单价", "价格", "售价", "表格单价", "商品单价", "unitprice", "price"):
			cols.unitPrice = i
			matched++
		}
	}
	hasItemKey := cols.sku >= 0 || cols.productName >= 0
	return cols, hasItemKey && matched >= 2
}

type importFlatColumns struct {
	group        int
	customerName int
	email        int
	phone        int
	country      int
	province     int
	city         int
	district     int
	address      int
	zip          int
	currency     int
	shippingFee  int
	remark       int
	item         importItemColumns
}

func detectFlatHeader(row []string) (importFlatColumns, bool) {
	cols := importFlatColumns{
		group: -1, customerName: -1, email: -1, phone: -1,
		country: -1, province: -1, city: -1, district: -1,
		address: -1, zip: -1, currency: -1, shippingFee: -1, remark: -1,
		item: newImportItemColumns(),
	}
	recipientMatched := 0
	itemMatched := 0
	for i, cell := range row {
		tok := normalizeHeaderToken(cell)
		if tok == "" {
			continue
		}
		switch {
		case cols.group < 0 && matchAnyToken(tok, "订单分组", "分组", "单号", "外部单号", "订单号", "ordergroup", "group", "orderno"):
			cols.group = i
		case cols.customerName < 0 && isRecipientNameKey(tok):
			cols.customerName = i
			recipientMatched++
		case cols.email < 0 && isRecipientEmailKey(tok):
			cols.email = i
			recipientMatched++
		case cols.phone < 0 && isRecipientPhoneKey(tok):
			cols.phone = i
			recipientMatched++
		case cols.country < 0 && isRecipientCountryKey(tok):
			cols.country = i
			recipientMatched++
		case cols.province < 0 && isRecipientProvinceKey(tok):
			cols.province = i
			recipientMatched++
		case cols.city < 0 && isRecipientCityKey(tok):
			cols.city = i
			recipientMatched++
		case cols.district < 0 && isRecipientDistrictKey(tok):
			cols.district = i
			recipientMatched++
		case cols.address < 0 && isRecipientAddressKey(tok):
			cols.address = i
			recipientMatched++
		case cols.zip < 0 && isRecipientZipKey(tok):
			cols.zip = i
			recipientMatched++
		case cols.currency < 0 && isRecipientCurrencyKey(tok):
			cols.currency = i
		case cols.shippingFee < 0 && isRecipientShippingFeeKey(tok):
			cols.shippingFee = i
		case cols.remark < 0 && isRecipientRemarkKey(tok):
			cols.remark = i
		case cols.item.sku < 0 && matchAnyToken(tok, "sku", "skucode", "sku编码", "商品编码", "货号", "编码", "变体编码"):
			cols.item.sku = i
			itemMatched++
		case cols.item.productName < 0 && matchAnyToken(tok, "商品名", "商品名称", "产品名", "产品名称", "品名", "商品", "product", "productname", "itemname", "title"):
			cols.item.productName = i
			itemMatched++
		case cols.item.variantLabel < 0 && matchAnyToken(tok, "规格", "变体", "属性", "型号", "颜色尺码", "款式", "variant", "variantlabel", "spec", "specification", "option", "size"):
			cols.item.variantLabel = i
			itemMatched++
		case cols.item.quantity < 0 && matchAnyToken(tok, "数量", "件数", "购买数量", "qty", "quantity", "count"):
			cols.item.quantity = i
			itemMatched++
		case cols.item.unitPrice < 0 && matchAnyToken(tok, "单价", "价格", "售价", "表格单价", "商品单价", "unitprice", "price"):
			cols.item.unitPrice = i
			itemMatched++
		}
	}
	hasItem := cols.item.sku >= 0 || cols.item.productName >= 0
	return cols, recipientMatched >= 1 && hasItem && itemMatched >= 1
}

func parseFlatOrders(sheetName string, rows [][]string, cols importFlatColumns) []rawImportOrder {
	var out []rawImportOrder
	indexByKey := make(map[string]int)
	var lastKey string
	for _, row := range rows {
		if isEmptyRow(row) || isSummaryRow(row) {
			continue
		}
		item, ok := extractItemRow(row, cols.item)
		if !ok {
			continue
		}
		groupVal := cellAt(row, cols.group)
		name := cellAt(row, cols.customerName)
		email := cellAt(row, cols.email)
		phone := cellAt(row, cols.phone)
		addr := cellAt(row, cols.address)

		key := groupVal
		if key == "" {
			if name != "" || email != "" || phone != "" || addr != "" {
				key = strings.ToLower(strings.Join([]string{email, phone, name, addr}, "|"))
			} else if lastKey != "" {
				key = lastKey
			} else {
				key = "row"
			}
		}
		lastKey = key
		idx, exists := indexByKey[key]
		if !exists {
			label := strings.TrimSpace(sheetName)
			if groupVal != "" {
				label = groupVal
			} else if len(out) > 0 {
				label = fmt.Sprintf("%s #%d", label, len(out)+1)
			}
			ord := rawImportOrder{
				SheetName:     label,
				CustomerName:  name,
				CustomerEmail: email,
				CustomerPhone: phone,
				ShipCountry:   cellAt(row, cols.country),
				ShipProvince:  cellAt(row, cols.province),
				ShipCity:      cellAt(row, cols.city),
				ShipDistrict:  cellAt(row, cols.district),
				ShipAddress:   addr,
				ShipZip:       cellAt(row, cols.zip),
				Currency:      cellAt(row, cols.currency),
				ShippingFee:   cellAt(row, cols.shippingFee),
				Remark:        cellAt(row, cols.remark),
			}
			indexByKey[key] = len(out)
			idx = len(out)
			out = append(out, ord)
		}
		out[idx].Items = append(out[idx].Items, item)
	}
	return out
}

func parseRecipientKeyValueRow(row []string, order *rawImportOrder) {
	for i := 0; i < len(row); i++ {
		raw := strings.TrimSpace(row[i])
		if raw == "" {
			continue
		}
		// 兼容单元格内直接写「收件人: 张三」或「收件人：张三」。
		if k, v, ok := splitInlineKV(raw); ok {
			if applyRecipientField(order, k, v) {
				continue
			}
		}
		// 常规两格配对：[标签, 值]。
		if i+1 < len(row) {
			val := strings.TrimSpace(row[i+1])
			if applyRecipientField(order, raw, val) {
				i++
			}
		}
	}
}

func splitInlineKV(raw string) (k, v string, ok bool) {
	for _, sep := range []string{"：", ":"} {
		left, right, found := strings.Cut(raw, sep)
		if found && strings.TrimSpace(left) != "" && strings.TrimSpace(right) != "" {
			return strings.TrimSpace(left), strings.TrimSpace(right), true
		}
	}
	return "", "", false
}

func applyRecipientField(order *rawImportOrder, rawKey, val string) bool {
	tok := normalizeHeaderToken(rawKey)
	if tok == "" {
		return false
	}
	switch {
	case isRecipientNameKey(tok):
		if val != "" && order.CustomerName == "" {
			order.CustomerName = val
		}
		return true
	case isRecipientEmailKey(tok):
		if val != "" && order.CustomerEmail == "" {
			order.CustomerEmail = val
		}
		return true
	case isRecipientPhoneKey(tok):
		if val != "" && order.CustomerPhone == "" {
			order.CustomerPhone = val
		}
		return true
	case isRecipientCountryKey(tok):
		if val != "" && order.ShipCountry == "" {
			order.ShipCountry = val
		}
		return true
	case isRecipientProvinceKey(tok):
		if val != "" && order.ShipProvince == "" {
			order.ShipProvince = val
		}
		return true
	case isRecipientCityKey(tok):
		if val != "" && order.ShipCity == "" {
			order.ShipCity = val
		}
		return true
	case isRecipientDistrictKey(tok):
		if val != "" && order.ShipDistrict == "" {
			order.ShipDistrict = val
		}
		return true
	case isRecipientAddressKey(tok):
		if val != "" && order.ShipAddress == "" {
			order.ShipAddress = val
		}
		return true
	case isRecipientZipKey(tok):
		if val != "" && order.ShipZip == "" {
			order.ShipZip = val
		}
		return true
	case isRecipientCurrencyKey(tok):
		if val != "" && order.Currency == "" {
			order.Currency = val
		}
		return true
	case isRecipientShippingFeeKey(tok):
		if val != "" && order.ShippingFee == "" {
			order.ShippingFee = val
		}
		return true
	case isRecipientRemarkKey(tok):
		if val != "" && order.Remark == "" {
			order.Remark = val
		}
		return true
	default:
		return false
	}
}

func isRecipientNameKey(tok string) bool {
	return matchAnyToken(tok, "收件人", "收货人", "姓名", "客户姓名", "收件人姓名", "联系人", "name", "customername", "shipname", "recipient", "consignee")
}

func isRecipientEmailKey(tok string) bool {
	return matchAnyToken(tok, "邮箱", "客户邮箱", "电子邮箱", "电邮", "email", "customeremail", "mail")
}

func isRecipientPhoneKey(tok string) bool {
	return matchAnyToken(tok, "电话", "手机", "手机号", "联系电话", "收件人电话", "客户电话", "phone", "tel", "mobile", "shipphone", "customerphone")
}

func isRecipientCountryKey(tok string) bool {
	return matchAnyToken(tok, "国家", "国家代码", "国家地区", "收货国家", "country", "countrycode", "shipcountry")
}

func isRecipientProvinceKey(tok string) bool {
	return matchAnyToken(tok, "省", "省份", "州", "省州", "收货省", "province", "state", "shipprovince")
}

func isRecipientCityKey(tok string) bool {
	return matchAnyToken(tok, "市", "城市", "收货城市", "city", "shipcity")
}

func isRecipientDistrictKey(tok string) bool {
	return matchAnyToken(tok, "区", "区县", "地区", "收货区县", "district", "county", "shipdistrict")
}

func isRecipientAddressKey(tok string) bool {
	return matchAnyToken(tok, "地址", "详细地址", "收货地址", "收件地址", "街道地址", "address", "shipaddress", "street")
}

func isRecipientZipKey(tok string) bool {
	return matchAnyToken(tok, "邮编", "邮政编码", "zip", "zipcode", "postcode", "postalcode", "shipzip")
}

func isRecipientCurrencyKey(tok string) bool {
	return matchAnyToken(tok, "币种", "货币", "currency")
}

func isRecipientShippingFeeKey(tok string) bool {
	return matchAnyToken(tok, "运费", "邮费", "shipping", "shippingfee", "shippingtotal")
}

func isRecipientRemarkKey(tok string) bool {
	return matchAnyToken(tok, "备注", "订单备注", "留言", "客户备注", "remark", "note", "memo")
}

func matchAnyToken(tok string, allowed ...string) bool {
	for _, a := range allowed {
		if tok == a {
			return true
		}
	}
	return false
}

func cellAt(row []string, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

func extractItemRow(row []string, cols importItemColumns) (rawImportItem, bool) {
	sku := cellAt(row, cols.sku)
	name := cellAt(row, cols.productName)
	variant := cellAt(row, cols.variantLabel)
	qtyRaw := cellAt(row, cols.quantity)
	priceRaw := cellAt(row, cols.unitPrice)
	if sku == "" && name == "" && variant == "" {
		return rawImportItem{}, false
	}
	qty := parseImportQty(qtyRaw)
	return rawImportItem{
		SKU:          sku,
		ProductName:  name,
		VariantLabel: variant,
		Quantity:     qty,
		UnitPrice:    priceRaw,
	}, true
}

func parseImportQty(raw string) int {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 1
	}
	if n, err := strconv.Atoi(s); err == nil && n > 0 {
		return n
	}
	// 兼容 Excel 将整数数量格式化成 "2.0" 的情况。
	if f, err := strconv.ParseFloat(s, 64); err == nil && f > 0 && math.Trunc(f) == f && f <= float64(maxItemQuantity) {
		return int(f)
	}
	return 1
}

func cleanImportMoneyInput(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.TrimLeft(s, "¥￥$€£")
	s = strings.TrimSpace(s)
	return s
}

// ------------------------------------------------------------ 智能商品变体匹配

type variantMatchResult struct {
	status       string
	reason       string
	confidence   int
	variantID    string
	sku          string
	productName  string
	variantLabel string
	priceCents   int64
	candidates   []orderdto.OrderImportCandidate
}

func matchOrderImportVariant(rawSKU, rawProductName, rawVariantLabel string,
	variants []orderdto.OrderImportVariantOption) variantMatchResult {
	if len(variants) == 0 {
		return variantMatchResult{status: orderdto.OrderImportMatchManual, reason: "unmatched"}
	}

	// 1. 精确 SKU 匹配（100%）。
	normSKU := strings.TrimSpace(rawSKU)
	if normSKU != "" {
		var exact []orderdto.OrderImportVariantOption
		for _, v := range variants {
			if strings.TrimSpace(v.SKU) != "" && strings.EqualFold(strings.TrimSpace(v.SKU), normSKU) {
				exact = append(exact, v)
			}
		}
		if len(exact) == 1 {
			v := exact[0]
			return variantMatchResult{
				status:       orderdto.OrderImportMatchExact,
				confidence:   100,
				variantID:    v.VariantID,
				sku:          v.SKU,
				productName:  v.ProductName,
				variantLabel: v.VariantLabel,
				priceCents:   v.PriceCents,
				candidates: []orderdto.OrderImportCandidate{{
					VariantID: v.VariantID, SKU: v.SKU, ProductName: v.ProductName,
					VariantLabel: v.VariantLabel, PriceCents: v.PriceCents, PriceText: v.PriceText, Score: 100,
				}},
			}
		}
		if len(exact) > 1 {
			cands := make([]orderdto.OrderImportCandidate, 0, len(exact))
			for _, v := range exact {
				cands = append(cands, orderdto.OrderImportCandidate{
					VariantID: v.VariantID, SKU: v.SKU, ProductName: v.ProductName,
					VariantLabel: v.VariantLabel, PriceCents: v.PriceCents, PriceText: v.PriceText, Score: 100,
				})
			}
			return variantMatchResult{
				status:     orderdto.OrderImportMatchManual,
				reason:     "tied",
				confidence: 100,
				candidates: cands,
			}
		}
	}

	// 2. 按商品名 + 规格计算相似度（0-100）。
	qName := normalizeMatchText(rawProductName)
	qVar := normalizeMatchText(rawVariantLabel)
	qFull := normalizeMatchText(rawProductName + " " + rawVariantLabel)
	if qFull == "" && normSKU != "" {
		qFull = normalizeMatchText(normSKU)
	}
	if qFull == "" {
		return variantMatchResult{status: orderdto.OrderImportMatchManual, reason: "unmatched"}
	}

	scored := make([]orderdto.OrderImportCandidate, 0, len(variants))
	for _, v := range variants {
		score := scoreVariantMatch(qName, qVar, qFull, v)
		if score <= 0 {
			continue
		}
		scored = append(scored, orderdto.OrderImportCandidate{
			VariantID:    v.VariantID,
			SKU:          v.SKU,
			ProductName:  v.ProductName,
			VariantLabel: v.VariantLabel,
			PriceCents:   v.PriceCents,
			PriceText:    v.PriceText,
			Score:        score,
		})
	}
	sort.Slice(scored, func(i, j int) bool {
		if scored[i].Score != scored[j].Score {
			return scored[i].Score > scored[j].Score
		}
		if scored[i].SKU != scored[j].SKU {
			return scored[i].SKU < scored[j].SKU
		}
		return scored[i].VariantID < scored[j].VariantID
	})

	if len(scored) == 0 {
		return variantMatchResult{status: orderdto.OrderImportMatchManual, reason: "unmatched"}
	}
	topCandidates := scored
	if len(topCandidates) > orderImportMaxCandidates {
		topCandidates = topCandidates[:orderImportMaxCandidates]
	}

	best := scored[0]
	tied := len(scored) > 1 && scored[1].Score == best.Score
	if best.Score >= orderImportFuzzyThreshold && !tied {
		return variantMatchResult{
			status:       orderdto.OrderImportMatchFuzzy,
			confidence:   best.Score,
			variantID:    best.VariantID,
			sku:          best.SKU,
			productName:  best.ProductName,
			variantLabel: best.VariantLabel,
			priceCents:   best.PriceCents,
			candidates:   topCandidates,
		}
	}
	reason := "low_confidence"
	if best.Score >= orderImportFuzzyThreshold && tied {
		reason = "tied"
	}
	return variantMatchResult{
		status:     orderdto.OrderImportMatchManual,
		reason:     reason,
		confidence: best.Score,
		candidates: topCandidates,
	}
}

func scoreVariantMatch(qName, qVar, qFull string, v orderdto.OrderImportVariantOption) int {
	tName := normalizeMatchText(v.ProductName)
	tVar := normalizeMatchText(v.VariantLabel)
	tFull := normalizeMatchText(v.ProductName + " " + v.VariantLabel)

	// 同时提供商品名和规格且变体有规格标签时，分别按 50%/50% 评估，避免同品不同规格被高估。
	if qName != "" && qVar != "" && tName != "" && tVar != "" {
		nameScore := textSimilarityScore(qName, tName)
		varScore := textSimilarityScore(qVar, tVar)
		return int(math.Round(float64(nameScore)*0.5 + float64(varScore)*0.5))
	}
	score := textSimilarityScore(qFull, tFull)
	// 若表格未拆分规格列、仅把商品全名放在名称列，对比不含规格的商品名时不高于全串匹配。
	if qVar == "" && tVar == "" && tName != "" {
		if ns := textSimilarityScore(qFull, tName); ns > score {
			score = ns
		}
	}
	return score
}

func normalizeMatchText(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if lower == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(lower))
	lastSpace := true
	for _, r := range lower {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

// textSimilarityScore 计算两段已规范化文本的综合相似度（0-100），结合字符编辑距离与词/双字组 Dice 系数。
func textSimilarityScore(a, b string) int {
	if a == "" || b == "" {
		return 0
	}
	if a == b {
		return 100
	}
	compactA := strings.ReplaceAll(a, " ", "")
	compactB := strings.ReplaceAll(b, " ", "")
	if compactA == compactB {
		return 100
	}

	lev := levenshteinSimilarity(compactA, compactB)
	dice := tokenDiceSimilarity(a, b)
	best := lev
	if dice > best {
		best = dice
	}
	score := int(math.Round(best * 100))
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}

func levenshteinSimilarity(a, b string) float64 {
	ra := []rune(a)
	rb := []rune(b)
	la, lb := len(ra), len(rb)
	if la == 0 || lb == 0 {
		return 0
	}
	prev := make([]int, lb+1)
	curr := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		curr[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			m := del
			if ins < m {
				m = ins
			}
			if sub < m {
				m = sub
			}
			curr[j] = m
		}
		prev, curr = curr, prev
	}
	maxLen := la
	if lb > maxLen {
		maxLen = lb
	}
	return 1.0 - float64(prev[lb])/float64(maxLen)
}

func tokenDiceSimilarity(a, b string) float64 {
	ta := similarityFeatures(a)
	tb := similarityFeatures(b)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	inter := 0
	for k, ca := range ta {
		if cb := tb[k]; cb > 0 {
			if ca < cb {
				inter += ca
			} else {
				inter += cb
			}
		}
	}
	totalA, totalB := 0, 0
	for _, c := range ta {
		totalA += c
	}
	for _, c := range tb {
		totalB += c
	}
	return (2.0 * float64(inter)) / float64(totalA+totalB)
}

func similarityFeatures(s string) map[string]int {
	out := make(map[string]int)
	for _, field := range strings.Fields(s) {
		runes := []rune(field)
		hasCJK := false
		for _, r := range runes {
			if unicode.In(r, unicode.Han) {
				hasCJK = true
				break
			}
		}
		if !hasCJK {
			out["w:"+field]++
			continue
		}
		// 对含中文词段同时切出单字与双字组，兼顾词序互换与微差。
		for _, r := range runes {
			out["c:"+string(r)]++
		}
		for i := 0; i+1 < len(runes); i++ {
			out["b:"+string(runes[i:i+2])]++
		}
	}
	return out
}

// ------------------------------------------------------------ 整批提交建单（单事务全成或全败）

type preparedImportOrder struct {
	sheetName string
	req       *orderdto.CreateOrderReq
	draft     *orderDraft
}

type orderImportTxRunner func(ctx context.Context, projectID string, prepared []*preparedImportOrder) ([]*usercontract.GuestAccountMail, error)

// CommitOrderImport 在单个数据库事务内整批建单（全成或全败），保留自定义单价与订单模式标注。
func (s *Service) CommitOrderImport(ctx context.Context, req *orderdto.OrderImportCommitReq) (*orderdto.OrderImportPreviewResp, error) {
	return s.commitOrderImportWithRunner(ctx, req, s.runOrderImportCommitTx)
}

func (s *Service) commitOrderImportWithRunner(ctx context.Context, req *orderdto.OrderImportCommitReq,
	runner orderImportTxRunner) (*orderdto.OrderImportPreviewResp, error) {
	if req == nil {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}
	mode, err := NormalizeOrderImportMode(req.OrderMode)
	if err != nil {
		return nil, err
	}
	if len(req.Orders) == 0 {
		return nil, importErr(errOrdImpEmpty)
	}
	if len(req.Orders) > MaxOrderImportOrders {
		return nil, importErr(errOrdImpRows)
	}

	prepared, err := s.buildImportOrderDrafts(ctx, projectID, mode, req)
	if err != nil {
		return nil, err
	}

	pendingMails, err := runner(ctx, projectID, prepared)
	if err != nil {
		return nil, err
	}

	// 事务提交成功后异步补发邮件通知（不阻断结果）。
	if s.guest != nil {
		for _, mail := range pendingMails {
			if mail != nil {
				_ = s.guest.SendGuestAccountMail(ctx, mail)
			}
		}
	}
	for _, p := range prepared {
		if p.draft != nil && p.draft.head != nil && p.draft.head.ID > 0 {
			s.notifyOrderStatusMailHead(ctx, p.draft.head, ordermodel.OrderStatusPending)
		}
	}

	created := make([]orderdto.OrderImportCreatedItem, 0, len(prepared))
	for _, p := range prepared {
		head := p.draft.head
		itemQty := 0
		for _, it := range p.draft.items {
			itemQty += it.Quantity
		}
		created = append(created, orderdto.OrderImportCreatedItem{
			ID:           head.ID,
			OrderNo:      head.OrderNo,
			SheetName:    p.sheetName,
			CustomerName: head.CustomerName,
			Total:        head.Total,
			Currency:     head.Currency,
			ItemCount:    itemQty,
		})
	}
	return &orderdto.OrderImportPreviewResp{
		ProjectID:     projectID,
		OrderMode:     mode,
		Committed:     true,
		CreatedCount:  len(created),
		CreatedOrders: created,
	}, nil
}

func (s *Service) runOrderImportCommitTx(ctx context.Context, projectID string,
	prepared []*preparedImportOrder) ([]*usercontract.GuestAccountMail, error) {
	if s.orders == nil {
		return nil, orderenums.Err(orderenums.ErrInternal)
	}
	var pendingMails []*usercontract.GuestAccountMail
	err := s.orders.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		txCtx := database.WithTxCtx(ctx, tx, projectID)
		batchUsers := make(map[string]*uint64, len(prepared))
		for _, p := range prepared {
			if err := s.verifyPurchaseDraftTx(txCtx, tx, p.req, p.draft.items); err != nil {
				return err
			}
			emailKey := strings.ToLower(strings.TrimSpace(p.req.CustomerEmail))
			if p.draft.head.UserID == nil {
				if cached, ok := batchUsers[emailKey]; ok && cached != nil {
					p.draft.head.UserID = cached
					if err := s.applyLineMoney(txCtx, p.draft, cached); err != nil {
						return err
					}
				} else {
					userID, mail, perr := s.provisionGuestAccountTx(txCtx, tx, p.req)
					if perr != nil {
						return perr
					}
					if userID != nil {
						batchUsers[emailKey] = userID
						if !sameUserID(userID, p.draft.head.UserID) {
							p.draft.head.UserID = userID
							if err := s.applyLineMoney(txCtx, p.draft, userID); err != nil {
								return err
							}
						}
					}
					if mail != nil {
						pendingMails = append(pendingMails, mail)
					}
				}
			} else if emailKey != "" {
				batchUsers[emailKey] = p.draft.head.UserID
			}
			// 导入保留显式单价，仍须按实际收货地址在同一事务冻结税则与税额。
			if err := s.applyTaxes(txCtx, p.draft, p.req); err != nil {
				return err
			}
			if perr := s.persistOrderTx(txCtx, tx, p.draft); perr != nil {
				return perr
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return pendingMails, nil
}

func (s *Service) buildImportOrderDrafts(ctx context.Context, projectID, mode string,
	req *orderdto.OrderImportCommitReq) ([]*preparedImportOrder, error) {
	if s.product == nil {
		return nil, orderenums.Err(orderenums.ErrVariantNotFound)
	}

	purchaseLines := []productcontract.PurchaseLineReq{}
	for _, ord := range req.Orders {
		if len(ord.Items) == 0 || len(ord.Items) > maxOrderItems {
			return nil, orderenums.Err(orderenums.ErrItemsRequired)
		}
		for _, it := range ord.Items {
			purchaseLines = append(purchaseLines, productcontract.PurchaseLineReq{VariantID: strings.TrimSpace(it.VariantID), Quantity: it.Quantity, Selections: it.Selections})
		}
	}
	if len(purchaseLines) > MaxOrderImportTotalItems {
		return nil, importErr(errOrdImpRows)
	}
	quoted, err := s.product.QuotePurchaseLines(ctx, productcontract.PurchaseScope{ProjectID: projectID}, purchaseLines)
	if err != nil {
		return nil, err
	}
	quoteIndex := 0

	now := time.Now()
	returnWindowDays := 0
	allowUnreserved := req.AllowUnreserved
	if s.orders != nil {
		if st, serr := s.GetOrderSettings(ctx, projectID); serr == nil && st != nil {
			if st.ReturnWindowDays > 0 {
				returnWindowDays = st.ReturnWindowDays
			}
			if st.AllowUnreservedOrder {
				allowUnreserved = true
			}
		}
	}
	modeTag := orderImportAdminNoteSelf
	if mode == orderdto.OrderImportModeDropship {
		modeTag = orderImportAdminNoteDrop
	}

	prepared := make([]*preparedImportOrder, 0, len(req.Orders))
	for idx, ord := range req.Orders {
		email, cerr := resolveImportCustomerEmail(ord.CustomerEmail, ord.CustomerPhone)
		if cerr != nil {
			return nil, cerr
		}

		items := make([]*ordermodel.OrderItemEntity, 0, len(ord.Items))
		reqItems := make([]orderdto.OrderItemReq, 0, len(ord.Items))
		var subtotal int64
		for _, it := range ord.Items {
			vid := strings.TrimSpace(it.VariantID)
			q := quoted.Lines[quoteIndex]
			quoteIndex++
			sn := q.Variant
			if sn == nil || (sn.ProjectID != "" && sn.ProjectID != projectID) || !sn.Enabled {
				return nil, orderenums.Err(orderenums.ErrVariantNotFound)
			}
			unitPrice := q.UnitPrice
			rawPrice := cleanImportMoneyInput(it.UnitPrice)
			if rawPrice != "" {
				parsed, perr := orderdto.ParseYuanCents(rawPrice)
				if perr != nil {
					return nil, importErr(errOrdImpPrice)
				}
				unitPrice = parsed
				q.Snapshot.OverrideUnitPrice = &unitPrice
			}
			if unitPrice < 0 {
				return nil, importErr(errOrdImpPrice)
			}
			if unitPrice > 0 && int64(it.Quantity) > math.MaxInt64/unitPrice {
				return nil, importErr(errOrdImpPrice)
			}
			lineSubtotal := unitPrice * int64(it.Quantity)
			if lineSubtotal > math.MaxInt64-subtotal {
				return nil, importErr(errOrdImpPrice)
			}
			subtotal += lineSubtotal
			frozen, ferr := json.Marshal(q.Snapshot)
			if ferr != nil {
				return nil, ferr
			}
			items = append(items, &ordermodel.OrderItemEntity{
				ProductID:        sn.ProductID,
				VariantID:        sn.VariantID,
				ProductName:      sn.ProductName,
				VariantLabel:     sn.VariantLabel,
				SKU:              sn.SKU,
				UnitPrice:        unitPrice,
				Quantity:         it.Quantity,
				LineSubtotal:     lineSubtotal,
				LineDiscount:     0,
				LineTax:          0,
				LineTotal:        lineSubtotal,
				CategorySnapshot: json.Or(sn.CategorySnapshot, "[]"),
				BrandSnapshot:    sn.BrandSnapshot,
				ImageURL:         sn.ImageURL,
				IsBundle:         sn.IsBundle,
				SKULines:         encodeSnapshotSKULines(sn.SKULines),
				PurchaseSnapshot: frozen,
				CreateTime:       now,
			})
			reqItems = append(reqItems, orderdto.OrderItemReq{VariantID: vid, Quantity: it.Quantity, Selections: it.Selections})
		}

		shippingCents := int64(0)
		if rawShip := cleanImportMoneyInput(ord.ShippingFee); rawShip != "" {
			parsed, serr := orderdto.ParseYuanCents(rawShip)
			if serr != nil {
				return nil, importErr(errOrdImpPrice)
			}
			shippingCents = parsed
		}

		shipAddr := orderdto.OrderAddress{
			Name:     strings.TrimSpace(ord.CustomerName),
			Phone:    strings.TrimSpace(ord.CustomerPhone),
			Country:  orderdto.NormalizeCountryCode(ord.ShipCountry),
			Province: strings.TrimSpace(ord.ShipProvince),
			City:     strings.TrimSpace(ord.ShipCity),
			District: strings.TrimSpace(ord.ShipDistrict),
			Address:  strings.TrimSpace(ord.ShipAddress),
			Zip:      strings.TrimSpace(ord.ShipZip),
		}
		provision := true
		createReq := &orderdto.CreateOrderReq{
			ProjectID:             projectID,
			CustomerEmail:         email,
			CustomerName:          strings.TrimSpace(ord.CustomerName),
			CustomerPhone:         strings.TrimSpace(ord.CustomerPhone),
			Items:                 reqItems,
			Shipping:              shipAddr,
			Billing:               shipAddr,
			Currency:              strings.ToUpper(strings.TrimSpace(ord.Currency)),
			ShippingTotal:         shippingCents,
			Remark:                strings.TrimSpace(ord.Remark),
			AdminNote:             buildImportAdminNote(modeTag, ord.SheetName),
			RequestID:             fmt.Sprintf("imp-%s-%d", utils.NewTimeOrderedID(), idx+1),
			ProvisionGuestAccount: &provision,
			IPAddress:             req.IPAddress,
			UserAgent:             req.UserAgent,
			CreateBy:              req.CreateBy,
		}
		if err := s.validateOrderCurrency(ctx, createReq); err != nil {
			return nil, err
		}

		currency := orderCurrencyOf(createReq)
		fx, err := s.orderFXSnapshot(ctx, projectID, currency, orderCurrency())
		if err != nil {
			return nil, err
		}

		userID, err := s.resolveDraftUserID(ctx, createReq)
		if err != nil {
			return nil, err
		}
		var orderNo string
		if s.orders != nil {
			orderNo, err = s.newOrderNo(ctx, projectID)
			if err != nil {
				return nil, err
			}
		} else {
			orderNo = fmt.Sprintf("%s%s%06d", orderNoDefaultPrefix, now.UTC().Format("20060102"), idx+1)
		}

		head := &ordermodel.OrderEntity{
			ProjectID:                projectID,
			OrderNo:                  orderNo,
			Status:                   ordermodel.OrderStatusPending,
			ReserveStatus:            ordermodel.ReserveStatusReserved,
			ReturnWindowDaysSnapshot: returnWindowDays,
			UserID:                   userID,
			CustomerEmail:            email,
			CustomerName:             createReq.CustomerName,
			CustomerPhone:            createReq.CustomerPhone,
			Currency:                 currency,
			Subtotal:                 subtotal,
			DiscountTotal:            0,
			ShippingTotal:            shippingCents,
			TaxTotal:                 0,
			ShipName:                 shipAddr.Name,
			ShipPhone:                shipAddr.Phone,
			ShipProvince:             shipAddr.Province,
			ShipCity:                 shipAddr.City,
			ShipDistrict:             shipAddr.District,
			ShipAddress:              shipAddr.Address,
			ShipZip:                  shipAddr.Zip,
			ShipCountry:              shipAddr.Country,
			BillName:                 shipAddr.Name,
			BillPhone:                shipAddr.Phone,
			BillProvince:             shipAddr.Province,
			BillCity:                 shipAddr.City,
			BillDistrict:             shipAddr.District,
			BillAddress:              shipAddr.Address,
			BillZip:                  shipAddr.Zip,
			BillCountry:              shipAddr.Country,
			CreatedVia:               ordermodel.CreatedViaAdmin,
			IPAddress:                createReq.IPAddress,
			UserAgent:                createReq.UserAgent,
			RequestID:                createReq.RequestID,
			Remark:                   createReq.Remark,
			AdminNote:                createReq.AdminNote,
			Attribution:              json.RawMessage("{}"),
			DiscountDetails:          json.RawMessage("[]"),
			CreateBy:                 createReq.CreateBy,
			CreateTime:               now,
			UpdateTime:               now,
		}
		if fx != nil {
			head.FXRate, head.FXRateID, head.FXBaseCode = &fx.Rate, &fx.RateID, fx.QuoteCode
		}
		draft := &orderDraft{
			projectID:       projectID,
			head:            head,
			items:           items,
			allowUnreserved: allowUnreserved,
			subtotal:        subtotal,
			shippingTotal:   shippingCents,
			now:             now,
		}
		if err := s.applyLineMoney(ctx, draft, userID); err != nil {
			return nil, err
		}
		prepared = append(prepared, &preparedImportOrder{
			sheetName: strings.TrimSpace(ord.SheetName),
			req:       createReq,
			draft:     draft,
		})
	}
	return prepared, nil
}

// resolveImportCustomerEmail 优先使用合法邮箱；无邮箱但有手机号时，按规范化数字生成稳定占位邮箱以便同手机号客户复用。
func resolveImportCustomerEmail(rawEmail, rawPhone string) (string, error) {
	email := strings.TrimSpace(rawEmail)
	if email != "" {
		if !strings.Contains(email, "@") || len(email) < 3 {
			return "", orderenums.Err(orderenums.ErrCustomerEmailInvalid)
		}
		return email, nil
	}
	digits := normalizePhoneDigits(rawPhone)
	if len(digits) < 6 {
		return "", importErr(errOrdImpContact)
	}
	return "phone+" + digits + "@import.local", nil
}

func normalizePhoneDigits(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func buildImportAdminNote(modeTag, sheetName string) string {
	sheet := strings.TrimSpace(sheetName)
	if sheet == "" {
		return modeTag
	}
	return modeTag + " 工作表：" + sheet
}
