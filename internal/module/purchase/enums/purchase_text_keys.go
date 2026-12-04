package purchaseenums

const (
	KeyStatusActive   = "invStatusActive"
	KeyStatusDisabled = "invStatusOff"

	KeyWarehouseDefaultSuffix = "invDefWhSuffix"

	KeySourcesRelatedTypeDefault = "srcDefRelType"
	KeySourcesTypeInternal       = "srcTypeInternal"
	KeySourcesStatsExternal      = "srcStatsExt"
	KeySourcesStatsRelated       = "srcHasRelation"
	KeySourcesStatsUnrelated     = "srcNoRelation"

	KeyPurchasesStatusDraft     = "purStatDraft"
	KeyPurchasesStatusOrdered   = "purStatOrdered"
	KeyPurchasesStatusPartial   = "purStatPartial"
	KeyPurchasesStatusReceived  = "purStatReceived"
	KeyPurchasesStatusException = "purHasException"
	KeyPurchasesColReceived     = "purColReceived"
	KeyPurchasesColOutstanding  = "purOutstanding"
	KeyPurchasesKindPurchase    = "purKindPurchase"
	KeyPurchasesProductionOpen  = "purProdOpen"
	KeyPurchasesOptionCostLabel = "purOptCostLabel"
	KeyPurchasesStatusFinished  = "purStatFinished"
	KeyPurchasesStatusCancelled = "purStatCanceled"
	KeyPurchasesOptionCostUnset = "purOptCostUnset"

	KeyBulkSourcePartial = "invBulkSrcPart"
	KeyBulkSourceDone    = "invBulkSrcDone"
)

var ErrDetailFallbacks = map[string]string{}
