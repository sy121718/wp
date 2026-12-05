package inventorydto

// CreateSKUReq 建 SKU 主档。
type CreateSKUReq struct {
	ProjectID           string `form:"projectId" json:"projectId"`
	SKUCode             string `form:"skuCode" json:"skuCode" binding:"required"`
	Name                string `form:"name" json:"name"`
	ImageURL            string `form:"imageUrl" json:"imageUrl"`
	Barcode             string `form:"barcode" json:"barcode"`
	SpecValue           string `form:"specValue" json:"specValue"`
	Unit                string `form:"unit" json:"unit"`
	AlertFixedThreshold int    `form:"alertFixedThreshold" json:"alertFixedThreshold"`
	AlertLeadDays       int    `form:"alertLeadDays" json:"alertLeadDays"`
	AlertSafetyDays     int    `form:"alertSafetyDays" json:"alertSafetyDays"`
	AlertDisabled       bool   `form:"alertDisabled" json:"alertDisabled"`
	Status              string `form:"status" json:"status"`
	Remark              string `form:"remark" json:"remark"`
}

// UpdateSKUReq 改 SKU 主档（与新建同字段；显式声明便于写契约工具解析）。
type UpdateSKUReq struct {
	ProjectID           string `form:"projectId" json:"projectId"`
	SKUCode             string `form:"skuCode" json:"skuCode" binding:"required"`
	Name                string `form:"name" json:"name"`
	ImageURL            string `form:"imageUrl" json:"imageUrl"`
	Barcode             string `form:"barcode" json:"barcode"`
	SpecValue           string `form:"specValue" json:"specValue"`
	Unit                string `form:"unit" json:"unit"`
	AlertFixedThreshold int    `form:"alertFixedThreshold" json:"alertFixedThreshold"`
	AlertLeadDays       int    `form:"alertLeadDays" json:"alertLeadDays"`
	AlertSafetyDays     int    `form:"alertSafetyDays" json:"alertSafetyDays"`
	AlertDisabled       bool   `form:"alertDisabled" json:"alertDisabled"`
	Status              string `form:"status" json:"status"`
	Remark              string `form:"remark" json:"remark"`
}

// GetSKUQuery 读单个 SKU 主档（编辑抽屉）。
type GetSKUQuery struct {
	ProjectID string `form:"projectId"`
	SKUCode   string `form:"skuCode" binding:"required"`
}

// ListSKUReq 列 SKU 主档。
type ListSKUReq struct {
	ProjectID string `form:"projectId" json:"projectId"`
	Keyword   string `form:"keyword" json:"keyword"`
	Status    string `form:"status" json:"status"`
	Page      int    `form:"page" json:"page"`
	Size      int    `form:"size" json:"size"`
}

// SKUResp 是 SKU 主档的展示对象。
type SKUResp struct {
	SKUCode             string `json:"skuCode"`
	Name                string `json:"name"`
	ImageURL            string `json:"imageUrl"`
	Barcode             string `json:"barcode"`
	SpecValue           string `json:"specValue"`
	Unit                string `json:"unit"`
	AlertFixedThreshold int    `json:"alertFixedThreshold"`
	AlertLeadDays       int    `json:"alertLeadDays"`
	AlertSafetyDays     int    `json:"alertSafetyDays"`
	AlertDisabled       bool   `json:"alertDisabled"`
	Status              string `json:"status"`
	Remark              string `json:"remark"`
	// 合计库存（仅计启用且参与销售的仓）：「仓库库存」页看单仓明细，这里看该 SKU 全局合计。
	OnHand     int    `json:"onHand"`
	Available  int    `json:"available"`
	Reserved   int    `json:"reserved"`
	CreateTime string `json:"createTime"`
	UpdateTime string `json:"updateTime"`
}

// SKUPageResp 是 SKU 主档列表页结果。
type SKUPageResp struct {
	List  []*SKUResp `json:"list"`
	Total int64      `json:"total"`
	Page  int        `json:"page"`
	Size  int        `json:"size"`
}
