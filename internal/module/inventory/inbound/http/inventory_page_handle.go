package inventoryhttp

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	bulkids "go_wp/pkg/bulkids"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/reqparams"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
)

// InventoryListPageTemplate 是库存管理首页模板。
const InventoryListPageTemplate = "admin/inventory/inventory.html"

const (
	inventoryPagePath         = "/admin/inventory"
	inventoryWarehousesPath   = "/admin/inventory/warehouses"
	inventoryReasonsPath      = "/admin/inventory/reasons"
	inventorySourcesPath      = "/admin/inventory/sources"
	inventoryMovementPageSize = 50

	inventoryMovementMaxPageSize = 200
)

// OptionResp 是页面下拉项：只交值与顺序，标签由模板取词。
type OptionResp struct {
	Value string
	Label string
}

// ProjectOptionResp 是工程下拉项的渲染数据。
type ProjectOptionResp struct {
	ID   string
	Name string
}

// VariantOptionResp 是商品变体下拉项的渲染数据。
type VariantOptionResp struct {
	VariantID string
	ProductID string
	SKUCode   string
	Label     string
}

// StockByWarehouseRowResp 是某 SKU 在各仓库存的渲染行。
type StockByWarehouseRowResp struct {
	WarehouseID   string
	WarehouseName string
	WarehouseCode string

	Present   bool
	VariantID string
	SKUCode   string

	ExternalSKU string

	TrackQuantity bool
	Quantity      int

	ReservedQuantity  int
	AvailableQuantity int

	// 数量展示由模板决定：TrackQuantity 与 Quantity 就是全部事实。
	UpdatedAt string
}

// InventoryPageResp 是库存管理首页的渲染数据。
type InventoryPageResp struct {
	Title string `view:"title"`
	Menu  string `view:"menu"`

	Projects        []ProjectOptionResp
	SelectedProject string

	Warehouses      []WarehouseRowResp
	VariantOptions  []VariantOptionResp
	SelectedSKU     string
	SelectedVariant string
	StockRows       []StockByWarehouseRowResp
	Reasons         []ReasonRowResp

	AdjustReasons    []ReasonRowResp
	AdjustDirections []OptionResp
	Directions       []OptionResp
	Movements        []MovementRowResp

	FilterSKU       string
	FilterWarehouse string
	FilterDirection string
	FilterReason    string
	FilterTimeFrom  string
	FilterTimeTo    string

	ListQuery string

	Pagination pagination.Page

	WarehouseTypes      []WarehouseTypeOptionResp
	WarehouseCreateForm *WarehouseFormResp

	ReasonCreateForm *ReasonFormResp
}

type inventoryPageHandle struct {
	inventory inventorycontract.InventoryService
	projects  projectcontract.ProjectService

	products productcontract.VariantOptionsReader
}

// NewInventoryPageHandle 构造库存页面控制器。
func NewInventoryPageHandle(inventory inventorycontract.InventoryService,
	projects projectcontract.ProjectService, products productcontract.VariantOptionsReader) *inventoryPageHandle {
	return &inventoryPageHandle{inventory: inventory, projects: projects, products: products}
}

// InventoryPage 渲染库存管理首页。
func (h *inventoryPageHandle) InventoryPage(c *gin.Context) {
	ctx := c.Request.Context()
	query, err := binding.ParseQuery[inventorydto.StockPageQuery](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	projects, err := h.projects.List(ctx)
	if err != nil {
		inventoryFail(c, err)
		return
	}
	selected := strings.TrimSpace(query.Project)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}

	warehouses, err := h.listWarehouses(c, selected)
	if err != nil {
		inventoryFail(c, err)
		return
	}
	options, err := h.variantOptions(ctx, selected)
	if err != nil {
		inventoryFail(c, err)
		return
	}

	sku := strings.TrimSpace(query.SKUCode)
	variantID := strings.TrimSpace(query.VariantID)
	if variantID != "" && sku == "" {
		sku = skuOfVariant(options, variantID)
	}

	stockRows := []StockByWarehouseRowResp{}
	if sku != "" {
		rows, serr := h.inventory.ListStocksBySKU(ctx, &inventorydto.ListStockBySKUReq{
			ProjectID: selected, SKUCode: sku,
		})
		if serr != nil {
			inventoryFail(c, serr)
			return
		}
		byWarehouse := make(map[string]*inventorydto.StockResp, len(rows))
		for _, r := range rows {
			byWarehouse[r.WarehouseID] = r
		}
		for _, w := range warehouses {
			r := byWarehouse[w.ID]
			if r == nil {
				stockRows = append(stockRows, StockByWarehouseRowResp{
					WarehouseID: w.ID, Present: false,
					WarehouseName: w.Name, WarehouseCode: w.Code,
					SKUCode: sku,
				})
				continue
			}

			stockRows = append(stockRows, StockByWarehouseRowResp{
				WarehouseID: w.ID, Present: true,
				WarehouseName: r.WarehouseName, WarehouseCode: r.WarehouseCode,
				VariantID: r.VariantID, SKUCode: r.SKUCode,
				ExternalSKU:   r.ExternalSKU,
				TrackQuantity: r.TrackQuantity, Quantity: r.Quantity,

				ReservedQuantity:  r.ReservedQuantity,
				AvailableQuantity: r.AvailableQuantity,
				UpdatedAt:         r.UpdatedAt,
			})
		}
	}

	reasons, err := h.listReasons(c, selected)
	if err != nil {
		inventoryFail(c, err)
		return
	}

	filterWarehouse := strings.TrimSpace(query.WarehouseID)
	filterDirection := strings.TrimSpace(query.Direction)
	filterReason := strings.TrimSpace(query.ReasonCode)
	filterTimeFrom := strings.TrimSpace(query.TimeFrom)
	filterTimeTo := strings.TrimSpace(query.TimeTo)

	page, limit := inventoryPageWindow(query.Page, query.Limit)
	movements, total, page, err := h.listMovements(c, selected, sku, filterWarehouse, filterDirection,
		filterReason, filterTimeFrom, filterTimeTo, page, limit)
	if err != nil {
		inventoryFail(c, err)
		return
	}

	pageData := &InventoryPageResp{
		Menu:            "inventory",
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Warehouses:      warehouses,
		VariantOptions:  options,
		SelectedSKU:     sku,
		SelectedVariant: variantID,
		StockRows:       stockRows,
		Reasons:         reasons,

		AdjustReasons:    adjustReasonOptions(reasons),
		AdjustDirections: adjustDirectionOptions(),
		Directions:       directionOptions(),
		Movements:        movements,

		FilterWarehouse: filterWarehouse,
		FilterDirection: filterDirection,
		FilterReason:    filterReason,
		FilterTimeFrom:  filterTimeFrom,
		FilterTimeTo:    filterTimeTo,

		ListQuery: binding.ListQuery(c, inventoryStockBackKeys...),
	}

	pg := pagination.Page{Total: total, Page: page, Limit: limit}
	pg.Base = reqparams.FilterBaseURL(inventoryPagePath, map[string]string{
		"project":     selected,
		"sku":         sku,
		"variantId":   variantID,
		"warehouseId": filterWarehouse,
		"direction":   filterDirection,
		"reasonCode":  filterReason,
		"timeFrom":    filterTimeFrom,
		"timeTo":      filterTimeTo,
	})
	pageData.Pagination = pg
	pageview.RenderPage(c, InventoryListPageTemplate, pageData)
}

func (h *inventoryPageHandle) listMovements(c *gin.Context, projectID, sku, warehouseID,
	direction, reasonCode, timeFrom, timeTo string, page, limit int) (out []MovementRowResp, total int64, curPage int, err error) {
	ctx := c.Request.Context()
	out = []MovementRowResp{}
	if projectID == "" {
		return out, 0, 1, nil
	}

	filterReq := &inventorydto.ListMovementReq{
		ProjectID: projectID, SKUCode: sku, WarehouseID: warehouseID,
		Direction: direction, ReasonCode: reasonCode,
		TimeFrom: timeFrom, TimeTo: timeTo,
	}

	total, err = h.inventory.CountMovements(ctx, filterReq)
	if err != nil {
		return nil, 0, 0, err
	}
	curPage = clampInventoryPage(page, limit, total)
	listReq := *filterReq
	listReq.Page, listReq.Size = curPage, limit
	rows, err := h.inventory.ListMovements(ctx, &listReq)
	if err != nil {
		return nil, 0, 0, err
	}

	for _, m := range rows {
		out = append(out, movementRowResp(m))
	}
	return out, total, curPage, nil
}

// inventoryPageWindow 解析页面分页事实：缺失或非法值回落默认窗口。
func inventoryPageWindow(page, limit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = inventoryMovementPageSize
	}
	if limit > inventoryMovementMaxPageSize {
		limit = inventoryMovementMaxPageSize
	}
	return page, limit
}

func clampInventoryPage(page, limit int, total int64) int {
	if limit < 1 {
		limit = inventoryMovementPageSize
	}
	if page < 1 {
		page = 1
	}
	pages := int((total + int64(limit) - 1) / int64(limit))
	if pages < 1 {
		return 1
	}
	if page > pages {
		return pages
	}
	return page
}

func isHXRequest(c *gin.Context) bool {
	return reqparams.IsHXRequest(c)
}

const inventoryErrScene = "inventory"

func inventoryErrMsg(c *gin.Context, err error) facing.Msg {
	return inventoryErrMsgOf(c, text.FactOf(c, inventoryErrScene, err))
}

func inventoryErrMsgOf(c *gin.Context, f facing.Fact) facing.Msg {
	if f.Key == "" {
		return facing.Msg{}
	}
	if !f.Business {
		return response.InternalMsg()
	}
	if f.Tail != "" {
		if detail := inventoryErrDetailText(c, f.Tail); detail != "" {

			return facing.Msg{Fallback: response.ArgsText(c, f.Key, inventoryErrFallback(f.Key), nil) + "：" + detail}
		}
	}
	return facing.Msg{Key: f.Key, Fallback: inventoryErrFallback(f.Key)}
}

func inventoryErrText(c *gin.Context, err error) string {
	return inventoryMsgText(c, inventoryErrMsg(c, err))
}

func inventoryErrDetailText(c *gin.Context, tail string) string {
	parts, ok := i18n.ParseErrorDetails(tail)
	if !ok {
		return tail
	}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		fallback, registered := inventoryenums.ErrDetailFallbacks[p.Key]
		if !registered || fallback == "" {
			logger.Scene(inventoryErrScene).With("detail_key", p.Key).
				Warn("业务错误的补充说明词条未登记，已省略该段")
			continue
		}
		out = append(out, response.FillText(c, p.Key, fallback, p.Args))
	}
	return strings.Join(out, "；")
}

const (
	inventoryActionDoneKey      = inventoryenums.InventoryActionDone
	inventoryActionDoneFallback = "操作已完成"
)

var (
	inventoryBulkWarehousePartial   = facing.Msg{Key: inventoryenums.InventoryBulkWarehousePartial, Fallback: "已删除 %s 个，%s 个未能删除（默认仓或仓内仍有非零库存）"}
	inventoryBulkWarehouseDone      = facing.Msg{Key: inventoryenums.InventoryBulkWarehouseDone, Fallback: "已删除 %s 个仓库"}
	inventoryBulkReasonPartial      = facing.Msg{Key: inventoryenums.InventoryBulkReasonPartial, Fallback: "已更新 %s 个原因，%s 个未能更新"}
	inventoryBulkReasonDone         = facing.Msg{Key: inventoryenums.InventoryBulkReasonDone, Fallback: "已更新 %s 个原因"}
	inventoryBulkReasonNoneSelected = facing.Msg{Key: inventoryenums.InventoryBulkReasonNoneSelected, Fallback: "请选择要操作的原因"}
)

func inventoryBulkIDsMsg(c *gin.Context, err error) facing.Msg {
	var tooMany *bulkids.IDsError
	if !errors.As(err, &tooMany) {

		if err != nil {
			logger.Scene(inventoryErrScene).
				With("path", c.Request.URL.Path).
				Error(err, "批量 id 读取失败：未命中受控错误，只对外给归口文案")
		}
		return response.InternalMsg()
	}
	logger.Scene(inventoryErrScene).
		With("path", c.Request.URL.Path).
		With("count", tooMany.Count).
		With("max", tooMany.Max).
		Warn("批量操作被拒：提交的 id 数量超过上限")
	return facing.Msg{Key: bulkids.MsgTooMany, Fallback: bulkids.TooManyTemplate}.
		WithArgs(strconv.Itoa(tooMany.Max), strconv.Itoa(tooMany.Count))
}

func inventoryErrFallback(key string) string { return key }

type inventoryPageMeta struct {
	titleKey      string
	titleFallback string
	menu          string
}

var (
	inventoryMetaHome = inventoryPageMeta{
		titleKey: inventoryenums.InventoryTitle, titleFallback: "库存管理",
		menu: "inventory",
	}
	inventoryMetaWarehouses = inventoryPageMeta{
		titleKey: inventoryenums.InventoryWarehousesTitle, titleFallback: "仓库管理",
		menu: "inventory-warehouses",
	}
	inventoryMetaTransfers = inventoryPageMeta{
		titleKey: inventoryenums.InventoryTransfersTitle, titleFallback: "调拨单",
		menu: "inventory-transfers",
	}
	inventoryMetaReasons = inventoryPageMeta{
		titleKey: inventoryenums.InventoryReasonsTitle, titleFallback: "变动原因字典",
		menu: "inventory-reasons",
	}
	inventoryMetaMovements = inventoryPageMeta{
		titleKey: inventoryenums.InventoryMovementsTitle, titleFallback: "库存流水",
		menu: "inventory-movements",
	}
	inventoryMetaStockSKUs = inventoryPageMeta{
		titleKey: inventoryenums.InventoryStockSKUsTitle, titleFallback: "仓库商品 SKU",
		menu: "inventory-skus",
	}
)

type inventoryLoadFailedView gin.H

func (inventoryLoadFailedView) PageStatus() int   { return http.StatusInternalServerError }
func (inventoryLoadFailedView) PageNoStore() bool { return true }

func inventoryPageErrorData(c *gin.Context, meta inventoryPageMeta, err error) inventoryLoadFailedView {
	return inventoryLoadFailedView{
		"title": response.MsgText(c, facing.Msg{Key: meta.titleKey, Fallback: meta.titleFallback}),
		"menu":  meta.menu,

		"Projects":        []projectcontract.ProjectResp{},
		"SelectedProject": "",

		"SelectedVariant":     "",
		"SelectedSKU":         "",
		"Warehouses":          []WarehouseRowResp{},
		"WarehouseTypes":      []gin.H{},
		"WarehouseCreateForm": gin.H{},
		"VariantOptions":      []gin.H{},
		"StockRows":           []StockByWarehouseRowResp{},
		"Reasons":             []ReasonRowResp{},
		"AdjustReasons":       []ReasonRowResp{},
		"AdjustDirections":    []OptionResp{},
		"Directions":          []OptionResp{},
		"Movements":           []MovementRowResp{},
		"ReasonCreateForm":    gin.H{},

		"Rows":            []inventorydto.StockSKURowResp{},
		"FilterKeyword":   "",
		"FilterStatus":    "",
		"StatusOptions":   []OptionResp{},
		"FilterWarehouse": "",
		"FilterDirection": "",
		"FilterReason":    "",
		"FilterTimeFrom":  "",
		"FilterTimeTo":    "",

		"ListQuery": "",

		"LoadFailed": true,
		"LoadError":  inventoryErrText(c, err),
	}
}
