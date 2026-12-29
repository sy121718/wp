package masterdataenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

const (
	EntityProduct = "product"

	EntityProductVariant = "product_variant"

	EntityInventorySource = "inventory_source"
)

const (
	ActionCreate = "create"

	ActionUpdate = "update"

	ActionDelete = "delete"
)

const (
	OriginProduct = "product"

	OriginVariant = "variant"

	OriginVariantGenerate = "variant_generate"

	OriginPricing = "pricing"

	OriginReceipt = "receipt"

	OriginSource = "source"
)

const (
	LabelKeyProduct         = "mdEntityProduct"
	LabelKeyProductVariant  = "mdEntityPrdVar"
	LabelKeyInventorySource = "mdEntityInvSrc"
)

const (
	LabelProduct         = "商品"
	LabelProductVariant  = "商品变体"
	LabelInventorySource = "货源"
)

const (
	LabelKeyActionCreate = "mdActionCreate"
	LabelKeyActionUpdate = "mdActionUpdate"
	LabelKeyActionDelete = "mdActionDelete"
)

const (
	LabelActionCreate = "新增"
	LabelActionUpdate = "修改"
	LabelActionDelete = "删除"
)

type LabelPair struct {
	Key      string
	Fallback string
}

const (
	ErrInvalidParam = "ErrMDBadParam"

	ErrEntityTypeInvalid = "ErrMDBadEntType"

	ErrActionInvalid = "ErrMDActionBad"

	ErrEntityIDRequired = "ErrMDNeedEntID"

	ErrProjectRequired = "ErrMDNeedProj"

	ErrTimeRangeInvalid = "ErrMDBadTimeRng"
)

const (
	MsgListSuccess = "MsgMDListOk"
)

func EntityTypeLabel(entityType string) LabelPair {
	switch entityType {
	case EntityProduct:
		return LabelPair{LabelKeyProduct, LabelProduct}
	case EntityProductVariant:
		return LabelPair{LabelKeyProductVariant, LabelProductVariant}
	case EntityInventorySource:
		return LabelPair{LabelKeyInventorySource, LabelInventorySource}
	default:
		return LabelPair{"", entityType}
	}
}

func ActionLabel(action string) LabelPair {
	switch action {
	case ActionCreate:
		return LabelPair{LabelKeyActionCreate, LabelActionCreate}
	case ActionUpdate:
		return LabelPair{LabelKeyActionUpdate, LabelActionUpdate}
	case ActionDelete:
		return LabelPair{LabelKeyActionDelete, LabelActionDelete}
	default:
		return LabelPair{"", action}
	}
}

func EntityTypes() []string {
	return []string{EntityProduct, EntityProductVariant, EntityInventorySource}
}

func Actions() []string {
	return []string{ActionCreate, ActionUpdate, ActionDelete}
}

func IsValidEntityType(entityType string) bool {
	switch entityType {
	case EntityProduct, EntityProductVariant, EntityInventorySource:
		return true
	default:
		return false
	}
}

func IsValidAction(action string) bool {
	switch action {
	case ActionCreate, ActionUpdate, ActionDelete:
		return true
	default:
		return false
	}
}

var fieldLabelPairs = map[string]LabelPair{
	EntityProduct + ".name":                 {"mdPrdName", "商品名"},
	EntityProduct + ".slug":                 {"mdPrdSlug", "URL 段"},
	EntityProduct + ".status":               {"mdPrdStatus", "上下架状态"},
	EntityProduct + ".default_price":        {"mdPrdDefPrice", "商品级默认售价"},
	EntityProduct + ".description_mode":     {"mdPrdDescMode", "描述模式"},
	EntityProduct + ".description_block_id": {"mdPrdDescBlock", "描述画布"},
	EntityProduct + ".brand_id":             {"mdPrdBrandId", "品牌"},

	EntityProductVariant + ".sku_code":            {"mdVarSkuCode", "SKU 编码"},
	EntityProductVariant + ".barcode":             {"mdVarBarcode", "条码"},
	EntityProductVariant + ".price":               {"mdVarPrice", "售价"},
	EntityProductVariant + ".compare_price":       {"mdVarCmpPrice", "划线价"},
	EntityProductVariant + ".cost_price":          {"mdVarCostPrice", "成本价"},
	EntityProductVariant + ".enabled":             {"mdVarEnabled", "启用状态"},
	EntityProductVariant + ".option_values":       {"mdVarValues", "规格组合"},
	EntityProductVariant + ".home_warehouse_id":   {"mdVarHomeWhId", "默认发货仓"},
	EntityProductVariant + ".home_warehouse_code": {"mdVarHomeWhCode", "默认发货仓短码"},

	EntityInventorySource + ".code":          {"mdInvCode", "货源编码"},
	EntityInventorySource + ".name":          {"mdInvName", "货源名称"},
	EntityInventorySource + ".type":          {"mdInvType", "货源类型"},
	EntityInventorySource + ".related_party": {"mdInvRelParty", "关联方"},
	EntityInventorySource + ".settle_price":  {"mdInvSettlePrc", "内部结算价"},
	EntityInventorySource + ".status":        {"mdInvStatus", "货源状态"},
	EntityInventorySource + ".config":        {"mdInvConfig", "对接配置"},
	EntityInventorySource + ".sort":          {"mdInvSort", "排序"},
}

func FieldLabel(entityType, field string) LabelPair {
	if pair, ok := fieldLabelPairs[entityType+"."+field]; ok {
		return pair
	}
	return LabelPair{"", field}
}

func Err(key string) error { return facing.WithStatus(facing.New(key), http.StatusBadRequest) }
