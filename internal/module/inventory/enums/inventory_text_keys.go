package inventoryenums

const (
	InventoryWarehousesTitle       = "whTitle"
	InventoryReasonsTitle          = "invWhyTitle"
	InventoryStockNotStocked       = "stkNotStocked"
	InventoryStockUnlimited        = "stkUnlimited"
	InventoryCostUnknown           = "invCostUnknown"
	InventoryStatusActive          = "invStatusActive"
	InventoryStatusDisabled        = "invStatusOff"
	InventoryDirectionIn           = "invDirectionIn"
	InventoryDirectionOut          = "invDirectionOut"
	InventoryDirectionAdjust       = "invDirectionAdj"
	InventoryAdjustDirectionAdjust = "adjDirectionAdj"
	InventoryAdjustDirectionOut    = "adjDirectionOut"

	InventoryWarehouseTypeSelf       = "whTypeSelf"
	InventoryWarehouseTypeThirdParty = "whThirdParty"
	InventoryWarehouseTypeVirtual    = "whTypeVirtual"

	InventoryChangeWarehouseDefaultSuffix = "invDefWhSuffix"

	InventoryFilterAll      = "invFilterAll"
	InventoryStockSKUsTitle = "skuTtl"

	InventoryMovementsTitle = "moveTitle"
	InventoryStockSKUsLead  = "skuLead"
	InventoryStockSKUsBold  = "skuBold"
	InventoryStockSKUsTail  = "skuTail"

	InventoryTransfersTitle           = "invTrTitle"
	InventoryTransfersStatusRequested = "invTrRequested"
	InventoryTransfersStatusPending   = "invTrStatusPend"
	InventoryTransfersStatusInTransit = "invTrInTransit"
	InventoryTransfersStatusCompleted = "invTrCompleted"
	InventoryTransfersStatusRejected  = "invTrRejected"
	InventoryTransfersStatusCancelled = "invTrCancelled"

	InventoryTransfersApprove        = "invTrApprove"
	InventoryTransfersReject         = "invTrReject"
	InventoryTransfersApproveTitle   = "invTrApproveTtl"
	InventoryTransfersRejectTitle    = "invTrRejectTtl"
	InventoryTransfersApproveSubmit  = "invTrApprSubmit"
	InventoryTransfersRejectSubmit   = "invTrRejectSend"
	InventoryTransfersRejectReason   = "invTrRejectWhy"
	InventoryTransfersRejectReasonPh = "trRejectWhyHint"
	InventoryTransfersApproveToWh    = "invTrApprToWh"
	InventoryTransfersColRejected    = "invTrColReject"
	InventoryTransfersLinesEmpty     = "invTrLinesEmpty"

	InventoryActionDone             = "invActionDone"
	InventoryBulkWarehousePartial   = "invBulkPartial"
	InventoryBulkWarehouseDone      = "invBulkDeleted"
	InventoryBulkReasonPartial      = "invBulkWhyPart"
	InventoryBulkReasonDone         = "invBulkWhyDone"
	InventoryBulkReasonNoneSelected = "invNoWhyPicked"
)
