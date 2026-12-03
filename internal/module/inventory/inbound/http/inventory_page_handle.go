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
	"go_wp/pkg/reqparams"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
)

// InventoryListPageTemplate 是库存管理首页模板。
const InventoryListPageTemplate = "admin/inventory/inventory.html"

// InventoryAdjustPageTemplate 是库存调整（盘点 / 报损）独立页模板。
const InventoryAdjustPageTemplate = "admin/inventory/drawers/inventory_adjust.html"

// InventoryStockDetailPageTemplate 是某 SKU 各仓库存编辑页模板。
const InventoryStockDetailPageTemplate = "admin/inventory/inventory_stock_detail.html"

const (
	inventoryPagePath         = "/admin/inventory"
	inventoryWarehousesPath   = "/admin/inventory/warehouses"
	inventoryReasonsPath      = "/admin/inventory/reasons"
	inventorySourcesPath      = "/admin/inventory/sources"
	inventoryMovementPageSize = 50

	inventoryMovementMaxPageSize = 200
)

type inventoryPageHandle struct {
	inventory inventorycontract.InventoryService
	projects  projectcontract.ProjectLister

	products productcontract.VariantOptionsReader

	// importService 与 inventory 是同一实例：这里只为批量导入的契约方法留一个显式名字。
	importService inventorycontract.InventoryService
}

// NewInventoryPageHandle 构造库存页面控制器。
func NewInventoryPageHandle(inventory inventorycontract.InventoryService,
	projects projectcontract.ProjectLister, products productcontract.VariantOptionsReader) *inventoryPageHandle {
	return &inventoryPageHandle{inventory: inventory, projects: projects, products: products, importService: inventory}
}

// InventoryPage 渲染库存概览：仓库列表带库存汇总，点击进入该仓的 SKU 列表。
func (h *inventoryPageHandle) InventoryPage(c *gin.Context) {
	query, err := binding.ParseQuery[inventorydto.ProjectPageQuery](c)
	if err != nil {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	pageData, err := h.inventoryOverviewData(c, query.Project)
	if err != nil {
		inventoryFail(c, err)
		return
	}
	pageview.RenderPage(c, InventoryListPageTemplate, pageData)
}

func (h *inventoryPageHandle) inventoryOverviewData(c *gin.Context,
	projectQuery string) (*inventorydto.InventoryOverviewPageResp, error) {
	ctx := c.Request.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(projectQuery, projects)
	warehouses, err := h.listWarehouses(c, selected)
	if err != nil {
		return nil, err
	}

	summaries := []*inventorydto.WarehouseStockSummaryResp{}
	if selected != "" {
		summaries, err = h.inventory.ListWarehouseStockSummaries(ctx,
			&inventorydto.WarehouseStockSummaryReq{ProjectID: selected})
		if err != nil {
			return nil, err
		}
	}
	byWarehouse := make(map[string]*inventorydto.WarehouseStockSummaryResp, len(summaries))
	for _, s := range summaries {
		if s != nil {
			byWarehouse[s.WarehouseID] = s
		}
	}

	rows := make([]inventorydto.InventoryOverviewRowResp, 0, len(warehouses))
	for _, w := range warehouses {
		row := inventorydto.InventoryOverviewRowResp{
			ID: w.ID, Code: w.Code, Name: w.Name, Type: w.Type, Status: w.Status,
			IsDefault: w.IsDefault, Sellable: w.Sellable, Sort: w.Sort, DeductPriority: w.DeductPriority,
			ThirdParty: w.ThirdParty,
		}
		if s := byWarehouse[w.ID]; s != nil {
			row.SKUCount = s.SKUCount
			row.Quantity = s.Quantity
			row.ReservedQuantity = s.ReservedQuantity
			row.AvailableQuantity = s.AvailableQuantity
			row.UnlimitedCount = s.UnlimitedCount
		}
		rows = append(rows, row)
	}
	return &inventorydto.InventoryOverviewPageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Warehouses:      rows,
		ListQuery:       binding.ListQuery(c, inventoryWarehouseBackKeys...),
	}, nil
}

// InventoryStockDetailPage 渲染某 SKU 的各仓库存页：外部编码与跟踪开关按仓维护。
func (h *inventoryPageHandle) InventoryStockDetailPage(c *gin.Context) {
	query, err := binding.ParseQuery[inventorydto.StockPageQuery](c)
	if err != nil {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	ctx := c.Request.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		inventoryFail(c, err)
		return
	}
	selected := projectcontract.PickSelected(query.Project, projects)
	sku := strings.TrimSpace(query.SKUCode)
	if sku == "" {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	warehouses, err := h.listWarehouses(c, selected)
	if err != nil {
		inventoryFail(c, err)
		return
	}
	stockRows := []inventorydto.StockByWarehouseRowResp{}
	if selected != "" {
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
				stockRows = append(stockRows, inventorydto.StockByWarehouseRowResp{
					WarehouseID: w.ID, Present: false,
					WarehouseName: w.Name, WarehouseCode: w.Code,
					IsDefault: w.IsDefault,
					SKUCode:   sku,
				})
				continue
			}
			stockRows = append(stockRows, inventorydto.StockByWarehouseRowResp{
				WarehouseID: w.ID, Present: true,
				WarehouseName: r.WarehouseName, WarehouseCode: r.WarehouseCode,
				IsDefault: w.IsDefault,
				VariantID: r.VariantID, SKUCode: r.SKUCode,
				ExternalSKU:   r.ExternalSKU,
				TrackQuantity: r.TrackQuantity, Quantity: r.Quantity,
				ReservedQuantity:  r.ReservedQuantity,
				AvailableQuantity: r.AvailableQuantity,
				UpdatedAt:         r.UpdatedAt,
			})
		}
	}
	data := &inventorydto.InventoryPageResp{
		Projects:        projectOptions(projects),
		SelectedProject: selected,
		Warehouses:      warehouses,
		SelectedSKU:     sku,
		StockRows:       stockRows,
		ListQuery:       binding.ListQuery(c, inventoryStockBackKeys...),
	}
	pageview.RenderPage(c, InventoryStockDetailPageTemplate, data)
}

// InventoryAdjustPage 渲染库存调整（盘点 / 报损 / 入库）抽屉片段。
func (h *inventoryPageHandle) InventoryAdjustPage(c *gin.Context) {
	query, err := binding.ParseQuery[inventorydto.StockPageQuery](c)
	if err != nil {
		pageview.FailParam(c, inventoryErrScene)
		return
	}
	ctx := c.Request.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		inventoryFail(c, err)
		return
	}
	selected := projectcontract.PickSelected(query.Project, projects)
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
	reasons, err := h.listReasons(c, selected)
	if err != nil {
		inventoryFail(c, err)
		return
	}
	directions := adjustDirectionOptions()
	reasons = adjustReasonOptions(reasons)
	if d := strings.TrimSpace(query.Direction); d != "" {
		for _, o := range directions {
			if o.Value == d {
				directions = []inventorydto.OptionResp{o}
				break
			}
		}
		// 预填方向时只留同方向的原因：服务端要求原因方向与变动方向一致，
		// 把异方向选项留着只会让提交后在错误区里报「方向不匹配」。
		matched := make([]inventorydto.ReasonRowResp, 0, len(reasons))
		for _, r := range reasons {
			if r.Direction == d {
				matched = append(matched, r)
			}
		}
		reasons = matched
	}
	pageview.RenderFragment(c, InventoryAdjustPageTemplate, &inventorydto.InventoryAdjustPageResp{
		Projects:          projectOptions(projects),
		SelectedProject:   selected,
		Warehouses:        warehouses,
		VariantOptions:    options,
		AdjustReasons:     reasons,
		AdjustDirections:  directions,
		SelectedVariant:   strings.TrimSpace(query.VariantID),
		SelectedWarehouse: strings.TrimSpace(query.WarehouseID),
		SelectedDirection: strings.TrimSpace(query.Direction),
		ListQuery:         binding.ListQuery(c, inventoryStockBackKeys...),
	})
}

func (h *inventoryPageHandle) listMovements(c *gin.Context, projectID, sku, warehouseID,
	direction, reasonCode, timeFrom, timeTo string, page, limit int) (out []inventorydto.MovementRowResp, total int64, curPage int, err error) {
	ctx := c.Request.Context()
	out = []inventorydto.MovementRowResp{}
	if projectID == "" {
		return out, 0, 1, nil
	}

	res, err := h.inventory.ListMovementsPage(ctx, &inventorydto.ListMovementReq{
		ProjectID: projectID, SKUCode: sku, WarehouseID: warehouseID,
		Direction: direction, ReasonCode: reasonCode,
		TimeFrom: timeFrom, TimeTo: timeTo,
		Page: page, Size: limit,
	})
	if err != nil {
		return nil, 0, 0, err
	}

	for _, m := range res.List {
		out = append(out, movementRowResp(m))
	}
	return out, res.Total, res.Page, nil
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
}

var (
	inventoryMetaWarehouses = inventoryPageMeta{
		titleKey: inventoryenums.InventoryWarehousesTitle, titleFallback: "仓库管理",
	}
	inventoryMetaTransfers = inventoryPageMeta{
		titleKey: inventoryenums.InventoryTransfersTitle, titleFallback: "调拨单",
	}
	inventoryMetaReasons = inventoryPageMeta{
		titleKey: inventoryenums.InventoryReasonsTitle, titleFallback: "变动原因字典",
	}
	inventoryMetaMovements = inventoryPageMeta{
		titleKey: inventoryenums.InventoryMovementsTitle, titleFallback: "库存流水",
	}
	inventoryMetaStockSKUs = inventoryPageMeta{
		titleKey: inventoryenums.InventoryStockSKUsTitle, titleFallback: "仓库商品 SKU",
	}
)

type inventoryLoadFailedView gin.H

func (inventoryLoadFailedView) PageStatus() int   { return http.StatusInternalServerError }
func (inventoryLoadFailedView) PageNoStore() bool { return true }

func inventoryPageErrorData(c *gin.Context, meta inventoryPageMeta, err error) inventoryLoadFailedView {
	return inventoryLoadFailedView{
		"title": response.MsgText(c, facing.Msg{Key: meta.titleKey, Fallback: meta.titleFallback}),

		"Projects":        []projectcontract.ProjectResp{},
		"SelectedProject": "",

		"SelectedVariant":  "",
		"SelectedSKU":      "",
		"Warehouses":       []inventorydto.WarehouseRowResp{},
		"WarehouseTypes":   []gin.H{},
		"VariantOptions":   []gin.H{},
		"StockRows":        []inventorydto.StockByWarehouseRowResp{},
		"Reasons":          []inventorydto.ReasonRowResp{},
		"AdjustReasons":    []inventorydto.ReasonRowResp{},
		"AdjustDirections": []inventorydto.OptionResp{},
		"Directions":       []inventorydto.OptionResp{},
		"Movements":        []inventorydto.MovementRowResp{},

		"Rows":            []inventorydto.StockSKURowResp{},
		"FilterKeyword":   "",
		"FilterStatus":    "",
		"StatusOptions":   []inventorydto.OptionResp{},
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
