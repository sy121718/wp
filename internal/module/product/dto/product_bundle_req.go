package productdto

import "strings"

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
	ItemProductID []string `form:"itemProductId"`
	ItemMinQty    []string `form:"itemMinQty"`
	ItemMaxQty    []string `form:"itemMaxQty"`
	ItemDefaultQty []string `form:"itemDefaultQty"`
	BundleText     string   `form:"bundleText"`
}

// ToReq 把平行数组或文本行组装成套装明细请求。
func (f *SaveBundleFormReq) ToReq() *SaveBundleReq {
	if len(f.ItemProductID) == 0 && strings.TrimSpace(f.BundleText) != "" {
		return f.fromText()
	}
	items := make([]BundleItemReq, 0, len(f.ItemProductID))
	for i, pid := range f.ItemProductID {
		pid = strings.TrimSpace(pid)
		if pid == "" {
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
