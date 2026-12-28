package inventorydto

import json "go_wp/pkg/jsonx"

type WarehouseThirdPartyReq struct {
	Provider       string `json:"provider" form:"provider"`
	ExternalCode   string `json:"externalCode" form:"externalCode"`
	Address        string `json:"address" form:"address"`
	Contact        string `json:"contact" form:"contact"`
	AllowsShipping bool   `json:"allowsShipping" form:"allowsShipping"`

	APICredential string `json:"apiCredential" form:"apiCredential"`

	ClearCredential bool `json:"clearCredential" form:"clearCredential"`

	SecretRef string `json:"secretRef" form:"secretRef"`
}

type CreateWarehouseReq struct {
	ProjectID string `json:"projectId" form:"projectId"`
	Code      string `json:"code" form:"code" binding:"required"`
	Name      string `json:"name" form:"name" binding:"required"`

	Type      string `json:"type" form:"type"`
	IsDefault bool   `json:"isDefault" form:"isDefault"`
	Status    string `json:"status" form:"status"`
	Sort      int    `json:"sort" form:"sort"`

	DeductPriority int             `json:"deductPriority" form:"deductPriority"`
	Metadata       json.RawMessage `json:"metadata" form:"metadata"`

	ThirdParty *WarehouseThirdPartyReq `json:"thirdParty" form:"thirdParty"`
	// Sellable 是「参与销售」。用指针区分「没提交」与「显式关掉」：缺省沿用表默认 true
	// （与 inventory_warehouses.sellable DEFAULT true 一致），显式传 false 才落非可售。
	Sellable *bool `json:"sellable" form:"sellable"`
}

type UpdateWarehouseReq struct {
	ID string `json:"id" form:"id" binding:"required"`

	ProjectID string  `json:"projectId" form:"projectId"`
	Code      *string `json:"code" form:"code"`
	Name      *string `json:"name" form:"name"`

	IsDefault *bool   `json:"isDefault" form:"isDefault"`
	Status    *string `json:"status" form:"status"`
	Sort      *int    `json:"sort" form:"sort"`

	DeductPriority *int `json:"deductPriority" form:"deductPriority"`

	Type     *string         `json:"type" form:"type"`
	Metadata json.RawMessage `json:"metadata" form:"metadata"`

	ThirdParty *WarehouseThirdPartyReq `json:"thirdParty" form:"thirdParty"`
	Sellable   *bool                   `json:"sellable" form:"sellable"`
}

type GetWarehouseReq struct {
	ID string `form:"id" binding:"required"`

	ProjectID string `form:"projectId"`
}

type ListWarehouseReq struct {
	ProjectID string `form:"projectId"`
}

type DeleteWarehouseReq struct {
	ID string `json:"id" form:"id" binding:"required"`

	ProjectID string `json:"projectId" form:"projectId"`
}

// BulkDeleteWarehouseReq 批量删除仓库：整批一个事务，任一失败全量回滚。
type BulkDeleteWarehouseReq struct {
	IDs []string `json:"ids" form:"ids" binding:"required,min=1,dive,required"`

	ProjectID string `json:"projectId" form:"projectId"`
}

// BulkReasonStatusReq 批量改原因启停：整批一个事务，任一失败全量回滚。
type BulkReasonStatusReq struct {
	IDs []string `json:"ids" form:"ids" binding:"required,min=1,dive,required"`

	ProjectID string `json:"projectId" form:"projectId"`

	Status string `json:"status" form:"status" binding:"required"`
}

// DeleteReasonsReq 批量删除自定义变动原因。
type DeleteReasonsReq struct {
	ProjectID string   `json:"projectId" form:"projectId"`
	IDs       []string `json:"ids" form:"ids"`
}

// BulkDeleteSKUReq 批量删除未被引用的 SKU 主档（ids 传 SKU 编码列表）。
type BulkDeleteSKUReq struct {
	ProjectID string   `json:"projectId" form:"projectId"`
	IDs       []string `json:"ids" form:"ids"`
}

// BulkStockAlertThresholdReq 按选中仓库库存行批量设置对应 SKU 的低库存预警阈值。
type BulkStockAlertThresholdReq struct {
	ProjectID      string   `json:"projectId" form:"projectId"`
	IDs            []string `json:"ids" form:"ids"`
	AlertThreshold int      `json:"alertThreshold" form:"alertThreshold"`
}

type EnsureStockReq struct {
	ProjectID   string `json:"projectId" form:"projectId"`
	ProductID   string `json:"productId" form:"productId"`
	VariantID   string `json:"variantId" form:"variantId" binding:"required"`
	SKUCode     string `json:"skuCode" form:"skuCode"`
	WarehouseID string `json:"warehouseId" form:"warehouseId"`
}

type UpdateStockTrackingReq struct {
	ProjectID   string `json:"projectId" form:"projectId"`
	WarehouseID string `json:"warehouseId" form:"warehouseId" binding:"required"`

	SKUCode   string `json:"skuCode" form:"skuCode"`
	VariantID string `json:"variantId" form:"variantId"`

	TrackQuantity bool `json:"trackQuantity" form:"trackQuantity"`

	Quantity int `json:"quantity" form:"quantity"`
}

type GetStockReq struct {
	ID        string `form:"id"`
	VariantID string `form:"variantId"`
	// SKUCode + WarehouseID 是仓库域的定位口径（只认 SKU 编码，不依赖变体）。
	SKUCode     string `form:"skuCode"`
	WarehouseID string `form:"warehouseId"`

	ProjectID string `form:"projectId"`
}

type ListStockBySKUReq struct {
	ProjectID string `form:"projectId"`
	SKUCode   string `form:"skuCode" binding:"required"`
}

type ListStockReq struct {
	ProjectID   string `form:"projectId"`
	WarehouseID string `form:"warehouseId"`
	ProductID   string `form:"productId"`
	VariantID   string `form:"variantId"`
	SKUCode     string `form:"skuCode"`

	ExternalSKU string `form:"externalSku"`
	Page        int    `form:"page"`
	Size        int    `form:"size"`
}

type ListWarehouseSKUReq struct {
	ProjectID    string   `form:"projectId"`
	ID           string   `form:"id"`
	IDs          []string `form:"ids"`
	WarehouseID  string   `form:"-"`
	WarehouseIDs []string `form:"warehouseId"`
	Keyword      string   `form:"keyword"`
	// ProductID 按商品筛库存 SKU（inventory_stocks.product_id）。
	ProductID string `form:"productId"`

	Status string `form:"status"`
	Page   int    `form:"page"`
	Size   int    `form:"size"`
}

type GetWarehouseSKUReq struct {
	ProjectID   string `form:"projectId"`
	WarehouseID string `form:"warehouseId" binding:"required"`
	SKUCode     string `form:"skuCode" binding:"required"`
}

type BindExternalSKUReq struct {
	ProjectID   string `json:"projectId" form:"projectId"`
	WarehouseID string `json:"warehouseId" form:"warehouseId" binding:"required"`
	VariantID   string `json:"variantId" form:"variantId" binding:"required"`
	ExternalSKU string `json:"externalSku" form:"externalSku"`
}

type CreateStockReq struct {
	ProjectID   string `json:"projectId" form:"projectId"`
	WarehouseID string `json:"warehouseId" form:"warehouseId" binding:"required"`

	SKUCode       string   `json:"skuCode" form:"skuCode" binding:"required"`
	ExternalSKU   string   `json:"externalSku" form:"externalSku"`
	Quantity      int      `json:"quantity" form:"quantity"`
	TrackQuantity bool     `json:"trackQuantity" form:"trackQuantity"`
	CostPrice     *float64 `json:"costPrice" form:"costPrice"`

	// 展示字段不入库存行，而是同步进 SKU 主档（名称 / 图片 / 条码）。
	Name     string `json:"name" form:"name"`
	ImageURL string `json:"imageUrl" form:"imageUrl"`
	Barcode  string `json:"barcode" form:"barcode"`

	Remark       string   `json:"remark" form:"remark"`
	Status       string   `json:"status" form:"status"`
	FreightPrice *float64 `json:"freightPrice" form:"freightPrice"`

	// AlertThreshold 是低库存预警阈值，落 SKU 主档（0 = 不按阈值预警）。
	AlertThreshold int `json:"alertThreshold" form:"alertThreshold"`

	// OperatorID / OperatorName 由控制器注入（身份只从会话取），用于初始数量入库流水的操作人留痕。
	OperatorID   string `json:"-" form:"-"`
	OperatorName string `json:"-" form:"-"`
}

type UpdateStockReq struct {
	ProjectID string `json:"projectId" form:"projectId"`
	ID        string `json:"id" form:"id" binding:"required"`

	ExternalSKU  string   `json:"externalSku" form:"externalSku"`
	Remark       string   `json:"remark" form:"remark"`
	Status       string   `json:"status" form:"status"`
	FreightPrice *float64 `json:"freightPrice" form:"freightPrice"`

	// 展示字段与预警阈值同步进 SKU 主档；阈值用指针区分「没提交」与「清成 0」。
	Name           string `json:"name" form:"name"`
	ImageURL       string `json:"imageUrl" form:"imageUrl"`
	Barcode        string `json:"barcode" form:"barcode"`
	AlertThreshold *int   `json:"alertThreshold" form:"alertThreshold"`
}

type UpdateStockStatusReq struct {
	ProjectID string `json:"projectId" form:"projectId"`
	ID        string `json:"id" form:"id" binding:"required"`
	Status    string `json:"status" form:"status" binding:"required"`
}

type ReserveStockLine struct {
	ProductID   string `json:"productId"`
	VariantID   string `json:"variantId" binding:"required"`
	SKUCode     string `json:"skuCode"`
	Quantity    int    `json:"quantity"`
	WarehouseID string `json:"warehouseId"`
}

type ReserveStockReq struct {
	ProjectID  string             `json:"projectId" form:"projectId"`
	SourceType string             `json:"sourceType" form:"sourceType"`
	SourceRef  string             `json:"sourceRef" form:"sourceRef"`
	Remark     string             `json:"remark" form:"remark"`
	Lines      []ReserveStockLine `json:"lines" form:"lines" binding:"required"`
}

type StockChangeLineReq struct {
	WarehouseID string `json:"warehouseId" form:"warehouseId"`
	ProductID   string `json:"productId" form:"productId"`
	VariantID   string `json:"variantId" form:"variantId" binding:"required"`
	SKUCode     string `json:"skuCode" form:"skuCode"`

	Quantity int `json:"quantity" form:"quantity"`

	CostPrice *float64 `json:"costPrice" form:"costPrice"`
}

type ChangeStockReq struct {
	ProjectID   string `json:"projectId" form:"projectId"`
	WarehouseID string `json:"warehouseId" form:"warehouseId"`
	Direction   string `json:"direction" form:"direction" binding:"required"`
	ReasonCode  string `json:"reasonCode" form:"reasonCode" binding:"required"`
	SourceType  string `json:"sourceType" form:"sourceType"`
	SourceRef   string `json:"sourceRef" form:"sourceRef"`
	Remark      string `json:"remark" form:"remark"`
	OperatorID  string `json:"-" form:"-"`
	// OperatorName 是操作人姓名快照，写进流水留痕（人离职 / 改名后仍能读懂当时是谁）。
	OperatorName string `json:"-" form:"-"`
	// AttachmentIDs 是本次变动的凭证（媒体库附件 id）；手工出入库 / 盘点要求至少一张。
	AttachmentIDs []int64 `json:"attachmentIds" form:"attachmentIds"`
	// WeightedCost 为 true 时显式成本按移动加权平均合并到库存行；
	// 缺省 false = 直接覆盖（显式改价）。采购收货走加权，手工改价走覆盖。
	WeightedCost bool                 `json:"weightedCost" form:"weightedCost"`
	Lines        []StockChangeLineReq `json:"lines" form:"lines" binding:"required"`
}

type DeductStockReq struct {
	ReservationRef string               `json:"-" form:"-"`
	ProjectID      string               `json:"projectId" form:"projectId"`
	WarehouseID    string               `json:"warehouseId" form:"warehouseId"`
	ReasonCode     string               `json:"reasonCode" form:"reasonCode" binding:"required"`
	SourceType     string               `json:"sourceType" form:"sourceType"`
	SourceRef      string               `json:"sourceRef" form:"sourceRef"`
	Remark         string               `json:"remark" form:"remark"`
	OperatorID     string               `json:"-" form:"-"`
	OperatorName   string               `json:"-" form:"-"`
	AttachmentIDs  []int64              `json:"attachmentIds" form:"attachmentIds"`
	WeightedCost   bool                 `json:"weightedCost" form:"weightedCost"`
	Lines          []StockChangeLineReq `json:"lines" form:"lines" binding:"required"`
}

type ListMovementReq struct {
	ProjectID    string   `form:"projectId"`
	WarehouseID  string   `form:"-"`
	WarehouseIDs []string `form:"warehouseId"`
	ProductID    string   `form:"productId"`
	VariantID    string   `form:"variantId"`
	SKUCode      string   `form:"skuCode"`
	Direction    string   `form:"direction"`
	ReasonCode   string   `form:"-"`
	ReasonCodes  []string `form:"reasonCode"`
	SourceType   string   `form:"sourceType"`
	SourceRef    string   `form:"sourceRef"`
	BatchID      string   `form:"batchId"`

	TimeFrom string `form:"timeFrom"`
	TimeTo   string `form:"timeTo"`
	Page     int    `form:"page"`
	Size     int    `form:"size"`
}

type MovementPageReq struct {
	ListQuery    string   `form:"-" json:"-" listquery:"project,sku,warehouseId[],direction,reasonCode[],timeFrom,timeTo,page,limit"`
	ProjectID    string   `form:"project"`
	SKUCode      string   `form:"sku"`
	WarehouseID  string   `form:"-"`
	WarehouseIDs []string `form:"warehouseId"`
	Direction    string   `form:"direction"`
	ReasonCode   string   `form:"-"`
	ReasonCodes  []string `form:"reasonCode"`
	TimeFrom     string   `form:"timeFrom"`
	TimeTo       string   `form:"timeTo"`
	Page         int      `form:"page"`
	Limit        int      `form:"limit"`
}

type ListReasonReq struct {
	ProjectID       string `form:"projectId"`
	Direction       string `form:"direction"`
	Keyword         string `form:"keyword"`
	IncludeDisabled bool   `form:"includeDisabled"`
}

type CreateReasonReq struct {
	ProjectID string `json:"projectId" form:"projectId"`
	Code      string `json:"code" form:"code" binding:"required"`
	Name      string `json:"name" form:"name" binding:"required"`
	Direction string `json:"direction" form:"direction" binding:"required"`
	Sort      int    `json:"sort" form:"sort"`
}

type UpdateReasonReq struct {
	ID     string  `json:"id" form:"id" binding:"required"`
	Name   *string `json:"name" form:"name"`
	Status *string `json:"status" form:"status"`
	Sort   *int    `json:"sort" form:"sort"`

	ProjectID string `json:"projectId" form:"projectId"`
}

// DeleteReasonReq 删除一条自定义变动原因（内置于已引用的由 service 拦截）。
type DeleteReasonReq struct {
	ID        string `json:"id" form:"id" binding:"required"`
	ProjectID string `json:"projectId" form:"projectId"`
}

type CreateSourceReq struct {
	ProjectID    string          `json:"projectId" form:"projectId"`
	Code         string          `json:"code" form:"code" binding:"required"`
	Name         string          `json:"name" form:"name" binding:"required"`
	Type         string          `json:"type" form:"type"`
	RelatedParty *bool           `json:"relatedParty" form:"relatedParty"`
	SettlePrice  *float64        `json:"settlePrice" form:"settlePrice"`
	Status       string          `json:"status" form:"status"`
	Config       json.RawMessage `json:"config" form:"config"`
	Sort         int             `json:"sort" form:"sort"`
	Metadata     json.RawMessage `json:"metadata" form:"metadata"`

	OperatorID string `json:"-"`
}

type UpdateSourceReq struct {
	ID string `json:"id" form:"id" binding:"required"`

	ProjectID        string          `json:"projectId" form:"projectId"`
	Code             *string         `json:"code" form:"code"`
	Name             *string         `json:"name" form:"name"`
	Type             *string         `json:"type" form:"type"`
	RelatedParty     *bool           `json:"relatedParty" form:"relatedParty"`
	SettlePrice      *float64        `json:"settlePrice" form:"settlePrice"`
	ClearSettlePrice bool            `json:"clearSettlePrice" form:"clearSettlePrice"`
	Status           *string         `json:"status" form:"status"`
	Config           json.RawMessage `json:"config" form:"config"`
	Sort             *int            `json:"sort" form:"sort"`
	Metadata         json.RawMessage `json:"metadata" form:"metadata"`

	OperatorID string `json:"-"`
}

type GetSourceReq struct {
	ID string `form:"id" binding:"required"`

	ProjectID string `form:"projectId"`
}

type SourceSummaryReq struct {
	ProjectID string `form:"projectId"`
}

type StockAlertQueryReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
}

// StockPageQuery 是库存首页的筛选与分页：键名与页面链接一致。
type StockPageQuery struct {
	ListQuery   string `form:"-" json:"-" listquery:"project,sku,variantId,warehouseId,direction,reasonCode,timeFrom,timeTo,page,limit"`
	Project     string `form:"project"`
	SKUCode     string `form:"sku"`
	VariantID   string `form:"variantId"`
	WarehouseID string `form:"warehouseId"`
	Direction   string `form:"direction"`
	ReasonCode  string `form:"reasonCode"`
	TimeFrom    string `form:"timeFrom"`
	TimeTo      string `form:"timeTo"`
	Page        int    `form:"page"`
	Limit       int    `form:"limit"`
	ReturnURL   string `form:"returnUrl"`
}

// ProjectPageQuery 是仅按工程筛选的页面查询。
type ProjectPageQuery struct {
	ListQuery string `form:"-" json:"-" listquery:"project"`
	Project   string `form:"project"`
	ID        string `form:"id"`
}

// BatchChangeStockItemReq 是批量库存变动中的单条库存行操作。
type BatchChangeStockItemReq struct {
	StockID  string `json:"stockId" binding:"required"`
	Quantity int    `json:"quantity"`
}

// BatchChangeStockReq 是仓库 SKU 批量库存变动请求：共用方向、原因、来源引用、备注与凭证，整批单事务执行。
type BatchChangeStockReq struct {
	ProjectID     string                    `json:"projectId"`
	Direction     string                    `json:"direction" binding:"required"`
	ReasonCode    string                    `json:"reasonCode" binding:"required"`
	SourceRef     string                    `json:"sourceRef"`
	Remark        string                    `json:"remark"`
	AttachmentIDs []int64                   `json:"attachmentIds"`
	Items         []BatchChangeStockItemReq `json:"items" binding:"required,min=1"`
	OperatorID    string                    `json:"-"`
	OperatorName  string                    `json:"-"`
}

// StockBatchAdjustPageReq 是打开批量库存变动抽屉时的查询参数。
type StockBatchAdjustPageReq struct {
	ListQuery string   `form:"-" json:"-" listquery:"project,warehouseId[],keyword,status,productId,page,limit"`
	ProjectID string   `form:"project"`
	Direction string   `form:"direction"`
	IDs       []string `form:"ids"`
}

// StockSKUExportQuery 是仓库 SKU 多仓导出查询参数。
type StockSKUExportQuery struct {
	Project      string   `form:"project"`
	ProjectID    string   `form:"projectId"`
	WarehouseIDs []string `form:"warehouseId"`
	Keyword      string   `form:"keyword"`
	Status       string   `form:"status"`
	ProductID    string   `form:"productId"`
	IDs          []string `form:"ids"`
	Format       string   `form:"format"`
	Fields       []string `form:"fields"`
}

// StockSKUExportRow 是仓库 SKU 导出的单行投影。
type StockSKUExportRow struct {
	ID                string
	WarehouseID       string
	WarehouseCode     string
	WarehouseName     string
	SKUCode           string
	Name              string
	ExternalSKU       string
	Barcode           string
	TrackQuantity     bool
	Quantity          int
	ReservedQuantity  int
	AvailableQuantity int
	AlertThreshold    int
	CostPrice         *float64
	FreightPrice      *float64
	Status            string
	Remark            string
	UpdatedAt         string
}
