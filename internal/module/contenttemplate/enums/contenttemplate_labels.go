package contenttemplateenums

type LabelPair struct {
	Key      string
	Fallback string
}

var (
	LabelEntityHeader       = LabelPair{"admin.content.templates.entityHeader", "页眉（结构模板）"}
	LabelEntityFooter       = LabelPair{"admin.content.templates.entityFooter", "页脚（结构模板）"}
	LabelEntityAnnouncement = LabelPair{"tplEntAnn", "公告条（结构模板）"}
	LabelEntityPopup        = LabelPair{"tplEntPopup", "全站弹窗"}
	LabelEntityProduct      = LabelPair{"admin.content.templates.entityProduct", "商品详情"}
	LabelEntityArticle      = LabelPair{"admin.content.templates.entityArticle", "文章详情"}
	LabelEntityCategory     = LabelPair{"admin.content.templates.entityCategory", "分类归档"}
	LabelEntityTag          = LabelPair{"admin.content.templates.entityTag", "标签归档"}
	LabelEntityBrand        = LabelPair{"admin.content.templates.entityBrand", "品牌归档"}
	LabelEntityCommerce     = LabelPair{"tplEntCom", "电商核心页"}
	LabelEntitySystem       = LabelPair{"tplEntSys", "系统功能页"}
)

var (
	LabelRoleArchive  = LabelPair{"admin.content.templates.roleArchive", "归档页"}
	LabelRoleDetail   = LabelPair{"admin.content.templates.roleDetail", "详情页"}
	LabelRoleCart     = LabelPair{"tplRoleCart", "购物车页"}
	LabelRoleCheckout = LabelPair{"tplRoleChk", "结账页"}
	LabelRoleOrders   = LabelPair{"tplRoleOrders", "订单中心"}
	LabelRoleNotFound = LabelPair{"tplRole404", "404 页面"}
	LabelRoleSearch   = LabelPair{"tplRoleSearch", "搜索结果页"}
	LabelRoleAccount  = LabelPair{"tplRoleAcct", "会员中心"}
)

var (
	LabelSlotHeader       = LabelPair{"admin.content.templates.slotHeader", "页眉"}
	LabelSlotFooter       = LabelPair{"admin.content.templates.slotFooter", "页脚"}
	LabelSlotAnnouncement = LabelPair{"tplSlotAnn", "公告条"}
	LabelSlotPopup        = LabelPair{"tplSlotPopup", "弹窗"}
)

func EntityTypeLabel(entityType string) LabelPair {
	switch entityType {
	case "header":
		return LabelEntityHeader
	case "footer":
		return LabelEntityFooter
	case "announcement":
		return LabelEntityAnnouncement
	case "popup":
		return LabelEntityPopup
	case "product":
		return LabelEntityProduct
	case "article":
		return LabelEntityArticle
	case "category":
		return LabelEntityCategory
	case "tag":
		return LabelEntityTag
	case "brand":
		return LabelEntityBrand
	case "commerce":
		return LabelEntityCommerce
	case "system":
		return LabelEntitySystem
	default:
		return LabelPair{Fallback: entityType}
	}
}

func TemplateRoleLabel(role string) LabelPair {
	switch role {
	case "archive":
		return LabelRoleArchive
	case "cart":
		return LabelRoleCart
	case "checkout":
		return LabelRoleCheckout
	case "orders":
		return LabelRoleOrders
	case "404":
		return LabelRoleNotFound
	case "search":
		return LabelRoleSearch
	case "account":
		return LabelRoleAccount
	case "", "detail":
		return LabelRoleDetail
	default:
		return LabelPair{Fallback: role}
	}
}
