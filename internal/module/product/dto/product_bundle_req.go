package productdto

import (
	"strings"

	jsonx "go_wp/pkg/jsonx"
)

// BundleItemReq 是套装明细项请求。
type BundleItemReq struct {
	ItemProductID    string   `json:"itemProductId" form:"itemProductId"`
	Sort             int      `json:"sort" form:"sort"`
	MinQty           int      `json:"minQty" form:"minQty"`
	MaxQty           *int     `json:"maxQty" form:"maxQty"`
	DefaultQty       int      `json:"defaultQty" form:"defaultQty"`
	Optional         bool     `json:"optional" form:"optional"`
	AllowedVariantIDs []string `json:"allowedVariantIds" form:"allowedVariantIds"`
	DefaultVariantID string   `json:"defaultVariantId" form:"defaultVariantId"`
}

// SaveBundleReq 是套装明细整体保存请求。
type SaveBundleReq struct {
	ProjectID string          `json:"projectId" form:"projectId"`
	ProductID string          `json:"productId" form:"productId" binding:"required"`
	Items     []BundleItemReq `json:"items" form:"-"`
}

// BundleItemResp 是套装明细项的页面视图。
type BundleItemResp struct {
	ID               string
	ItemProductID    string
	ItemProductName  string
	ItemProductType  string
	Sort             int
	MinQty           int
	MaxQty           int
	HasMaxQty        bool
	DefaultQty       int
	Optional         bool
	AllowedVariantIDs []string
	DefaultVariantID string
}

// BundleCandidateResp 是套装明细可选的商品项。
type BundleCandidateResp struct {
	ID   string
	Name string
	Type string
}

// SaveBundleFormReq 是套装明细表单（平行数组成对提交）。
type SaveBundleFormReq struct {
	ProjectID     string   `form:"projectId"`
	ProductID     string   `form:"productId" binding:"required"`
	// ItemProductIDAll 是全部候选行（与数量数组等长对齐）；ItemProductID 是其中勾选的行。
	ItemProductIDAll []string `form:"itemProductIdAll"`
	ItemProductID    []string `form:"itemProductId"`
	ItemMinQty       []string `form:"itemMinQty"`
	ItemMaxQty       []string `form:"itemMaxQty"`
	ItemDefaultQty   []string `form:"itemDefaultQty"`
	BundleText       string   `form:"bundleText"`
}

// ToReq 把平行数组或文本行组装成套装明细请求。
func (f *SaveBundleFormReq) ToReq() *SaveBundleReq {
	if len(f.ItemProductID) == 0 && strings.TrimSpace(f.BundleText) != "" {
		return f.fromText()
	}
	// itemProductId 只含勾选行（稀疏）；数量数组与 itemProductIdAll 对齐，
	// 由控制器把勾选商品的序号映射成数量。
	selected := map[string]bool{}
	for _, pid := range f.ItemProductID {
		if pid = strings.TrimSpace(pid); pid != "" {
			selected[pid] = true
		}
	}
	items := make([]BundleItemReq, 0, len(selected))
	for i, pid := range f.ItemProductIDAll {
		pid = strings.TrimSpace(pid)
		if pid == "" || !selected[pid] {
			continue
		}
		item := BundleItemReq{ItemProductID: pid, Sort: i, MinQty: 1, DefaultQty: 1}
		if i < len(f.ItemMinQty) {
			item.MinQty = atoiOrZero(f.ItemMinQty[i])
		}
		if i < len(f.ItemDefaultQty) {
			item.DefaultQty = atoiOrZero(f.ItemDefaultQty[i])
		}
		if item.DefaultQty < item.MinQty {
			item.DefaultQty = item.MinQty
		}
		if i < len(f.ItemMaxQty) {
			if v := strings.TrimSpace(f.ItemMaxQty[i]); v != "" {
				n := atoiOrZero(v)
				item.MaxQty = &n
			}
		}
		item.Optional = item.MinQty == 0
		items = append(items, item)
	}
	return &SaveBundleReq{ProjectID: f.ProjectID, ProductID: f.ProductID, Items: items}
}

func atoiOrZero(raw string) int {
	n := 0
	for _, r := range strings.TrimSpace(raw) {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// fromText 解析「productId|min|default|max」每行一项（空 max 表示不限）。
func (f *SaveBundleFormReq) fromText() *SaveBundleReq {
	items := make([]BundleItemReq, 0)
	for i, line := range strings.Split(f.BundleText, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "|")
		pid := strings.TrimSpace(parts[0])
		if pid == "" {
			continue
		}
		item := BundleItemReq{ItemProductID: pid, Sort: i, MinQty: 1, DefaultQty: 1}
		if len(parts) > 1 {
			item.MinQty = atoiOrZero(parts[1])
		}
		if len(parts) > 2 {
			item.DefaultQty = atoiOrZero(parts[2])
		}
		if item.DefaultQty < item.MinQty {
			item.DefaultQty = item.MinQty
		}
		if len(parts) > 3 {
			if v := strings.TrimSpace(parts[3]); v != "" {
				n := atoiOrZero(v)
				item.MaxQty = &n
			}
		}
		item.Optional = item.MinQty == 0
		items = append(items, item)
	}
	return &SaveBundleReq{ProjectID: f.ProjectID, ProductID: f.ProductID, Items: items}
}

// BundleConfigFormReq 是套装整体配置表单。
type BundleConfigFormReq struct {
	ProjectID     string `form:"projectId"`
	ProductID     string `form:"productId" binding:"required"`
	PricingMode   string `form:"pricingMode"`
	DiscountPct   string `form:"discountPct"`
	MinTotalQty   string `form:"minTotalQty"`
	MaxTotalQty   string `form:"maxTotalQty"`
	Layout        string `form:"layout"`
	ShowThumb     string `form:"showThumb"`
	ShowQty       string `form:"showQty"`
}

// ToJSON 组装 bundle_config JSON。
func (f *BundleConfigFormReq) ToJSON() []byte {
	pricing := strings.TrimSpace(f.PricingMode)
	if pricing == "" {
		pricing = "fixed"
	}
	layout := strings.TrimSpace(f.Layout)
	switch layout {
	case "list", "table", "grid":
	default:
		layout = "list"
	}
	cfg := map[string]any{
		"pricing":       pricing,
		"discount_pct":  atoiOrZero(f.DiscountPct),
		"min_total_qty": atoiOrZero(f.MinTotalQty),
		"max_total_qty": atoiOrZero(f.MaxTotalQty),
		"layout":        layout,
		"show_thumb":    f.ShowThumb == "1",
		"show_qty":      f.ShowQty == "1",
	}
	b, _ := jsonx.Marshal(cfg)
	return b
}
