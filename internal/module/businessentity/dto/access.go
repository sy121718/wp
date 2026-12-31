package businessentitydto

type Capability string

const (
	View   Capability = "view"
	Edit   Capability = "edit"
	Launch Capability = "launch"
	Stock  Capability = "stock"
)

func (c Capability) Valid() bool { return c == View || c == Edit || c == Launch || c == Stock }

type ResourceRef struct{ Kind, Key string }
type SiteRef struct {
	ProjectID string `form:"projectId"`
	SiteID    string `form:"siteId"`
}
type AccessRequest struct {
	SubjectID    string
	Resources    []ResourceRef
	Capabilities []Capability
	Site         *SiteRef
}
type ResourceGrantChange struct {
	SubjectID            string
	TargetAdminID        uint64
	Resources            []ResourceRef
	Capability           Capability
	Enabled              bool
	ExpectedAuthRevision int64
	Reason               string
}

func ResourceCapability(kind string, c Capability) bool {
	switch kind {
	case "product", "article":
		return c == View || c == Edit || c == Launch
	case "product_brand", "product_category", "article_category", "block", "translation", "media":
		return c == View || c == Edit
	case "warehouse", "sku", "stock":
		return c == View || c == Stock
	}
	return false
}
