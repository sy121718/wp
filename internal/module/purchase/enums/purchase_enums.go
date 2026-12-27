package purchaseenums

import (
	"fmt"
	"net/http"
	"strings"

	"go_wp/pkg/facing"
)

const (
	MsgCreateSuccess = "MsgCreateOk"
	MsgUpdateSuccess = "MsgUpdateOk"
	MsgDeleteSuccess = "MsgDeleteOk"
	MsgListSuccess   = "MsgListSuccess"
	MsgDetailSuccess = "MsgDetailOk"

	MsgReceiptSuccess = "MsgReceiptOk"
)

const (
	ErrInvalidParam    = "ErrInvalidParam"
	ErrPayApplyInvalid = "ErrPayApplyBad"
	ErrPayApplyOver    = "ErrPayApplyOver"
	ErrPayBillInvalid  = "ErrPayBillBad"

	ErrSourceNotFound      = "ErrPurSrcMiss"
	ErrSourceNameRequired  = "ErrSrcNeedName"
	ErrSourceCodeRequired  = "ErrSrcNeedCode"
	ErrSourceCodeInvalid   = "ErrSrcCodeBad"
	ErrSourceCodeTaken     = "ErrSrcCodeTaken"
	ErrSourceTypeInvalid   = "ErrSrcTypeBad"
	ErrSourceStatusInvalid = "ErrSrcStatusBad"

	ErrSourceInternalNotRelated = "ErrSrcNeedParty"

	ErrSourceSettleNotInternal = "ErrSrcNoSettle"
	ErrSourceSettleInvalid     = "ErrSrcSettleBad"
	ErrSourceConfigInvalid     = "ErrSrcConfigBad"
	ErrSourceFilterInvalid     = "ErrSrcFilterBad"

	ErrPurchaseOrderNotFound = "ErrPurOrdMiss"
	ErrReturnNotFound        = "ErrPurRetMiss"
	// ErrPurchaseOrderFrozen 表示采购单已完结冻结，任何写入都必须走更正。
	ErrPurchaseOrderFrozen     = "ErrPurOrdFrozen"
	ErrPurchaseCodeRequired    = "ErrPurNeedCode"
	ErrPurchaseCodeInvalid     = "ErrPurCodeBad"
	ErrPurchaseCodeTaken       = "ErrPurCodeTaken"
	ErrPurchaseSourceRequired  = "ErrPurNeedSrc"
	ErrPurchaseSourceDisabled  = "ErrPurSrcOff"
	ErrPurchaseLinesRequired   = "ErrBuyLinesNeed"
	ErrPurchaseLinesTooMany    = "ErrPurLineLimit"
	ErrPurchaseLineRequired    = "ErrPurNeedLine"
	ErrPurchaseLineDuplicate   = "ErrPurLineDup"
	ErrPurchaseQuantityInvalid = "ErrPurQtyBad"
	ErrPurchasePriceInvalid    = "ErrPurPriceBad"
	ErrPurchaseStatusInvalid   = "ErrBuyStatusBad"
	ErrPurchaseLinesLocked     = "ErrPurLinesLock"
	ErrPurchaseLineNotFound    = "ErrPurLineMiss"

	ErrReceiptLinesRequired   = "ErrRcptLinesReq"
	ErrReceiptLineDuplicate   = "ErrRcptLineDup"
	ErrReceiptQuantityInvalid = "ErrRcptQtyBad"

	ErrReceiptOverReceive    = "ErrRcptQtyOver"
	ErrReceiptOrderDone      = "ErrRcptOrdDone"
	ErrReceiptRequestInvalid = "ErrRcptReqBad"

	// 收货凭证：至少一张，且每张都在媒体库里存在。
	ErrAttachmentRequired = "ErrAttachReq"
	ErrAttachmentNotFound = "ErrPurAttachNA"

	ErrProductionSourceNotInternal = "ErrProdSrcExt"
	ErrProductionVariantRequired   = "ErrProdVarNeed"
	ErrProductionCostInvalid       = "ErrProdCostBad"

	ErrPurchaseStatusNotFinishable    = "ErrPurNoFinish"
	ErrPurchaseStatusNotCancelable    = "ErrPurNoCancel"
	ErrPurchaseStatusNotPlaceable     = "ErrPurNoPlace"
	ErrPurchaseStatusNotExceptionable = "ErrPurNoExcept"
	ErrPurchaseStatusNotResumable     = "ErrPurNoResume"
	ErrPurchaseStatusNotReceivable    = "ErrPurNoReceive"

	ErrStockSKURequired = "ErrStockSKUNeed"
)

const (
	SourceTypeExternal = "external"
	SourceTypeInternal = "internal"
)

const (
	SourceStatusActive   = "active"
	SourceStatusDisabled = "disabled"
)

const (
	StatusActive   = "active"
	StatusDisabled = "disabled"
)

const (
	PurchaseStatusDraft = "draft"

	PurchaseStatusOrdered   = "ordered"
	PurchaseStatusPartial   = "partial"
	PurchaseStatusReceived  = "received"
	PurchaseStatusException = "exception"

	PurchaseStatusFinished = "finished"

	PurchaseStatusCancelled = "cancelled"
)

var PurchaseDerivedStatuses = []string{
	PurchaseStatusOrdered, PurchaseStatusPartial, PurchaseStatusReceived,
}

var PurchaseReceivableStatuses = []string{
	PurchaseStatusOrdered, PurchaseStatusPartial,
}

var PurchaseTerminalStatuses = []string{
	PurchaseStatusFinished, PurchaseStatusCancelled,
}

var PurchaseStatuses = []string{
	PurchaseStatusDraft, PurchaseStatusOrdered, PurchaseStatusPartial,
	PurchaseStatusReceived, PurchaseStatusException,
	PurchaseStatusFinished, PurchaseStatusCancelled,
}

func IsKnownPurchaseStatus(status string) bool {
	for _, s := range PurchaseStatuses {
		if s == status {
			return true
		}
	}
	return false
}

func IsReceivableStatus(status string) bool {
	for _, s := range PurchaseReceivableStatuses {
		if s == status {
			return true
		}
	}
	return false
}

const (
	ReceiptKindPurchase   = "purchase"
	ReceiptKindProduction = "production"
)

const (
	ReceiptStatusPending = "pending"
	ReceiptStatusPosted  = "posted"
)

const (
	DirectionIn = "in"

	// 付款状态（独立于订单状态，由已付 vs 账单推导）。
	PaymentStatusUnpaid  = "unpaid"
	PaymentStatusPartial = "partial"
	PaymentStatusPaid    = "paid"
)

const ErrStockLinesTooMany = "ErrStkManyLines"

const (
	MovementSourcePurchaseOrder = "purchase_order"
	MovementSourceProduction    = "production"
)

const (
	ReasonCodePurchaseIn   = "purchase_in"
	ReasonCodeProductionIn = "production_in"
)

const (
	MsgInventorySourcesTitle = "MsgInvSrcsTitle"

	MsgInventoryPurchasesTitle = "MsgInvPurchList"
)

var errStatuses = map[string]int{
	ErrInvalidParam:    http.StatusBadRequest,
	ErrPayApplyInvalid: http.StatusUnprocessableEntity,
	ErrPayApplyOver:    http.StatusConflict,
	ErrPayBillInvalid:  http.StatusNotFound,

	ErrSourceNotFound:        http.StatusNotFound,
	ErrPurchaseOrderNotFound: http.StatusNotFound,
	ErrReturnNotFound:        http.StatusNotFound,
	ErrPurchaseOrderFrozen:   http.StatusConflict,
	ErrPurchaseLineNotFound:  http.StatusNotFound,

	ErrSourceCodeTaken:                http.StatusConflict,
	ErrPurchaseCodeTaken:              http.StatusConflict,
	ErrPurchaseSourceDisabled:         http.StatusConflict,
	ErrPurchaseLinesLocked:            http.StatusConflict,
	ErrPurchaseStatusNotFinishable:    http.StatusConflict,
	ErrPurchaseStatusNotCancelable:    http.StatusConflict,
	ErrPurchaseStatusNotPlaceable:     http.StatusConflict,
	ErrPurchaseStatusNotExceptionable: http.StatusConflict,
	ErrPurchaseStatusNotResumable:     http.StatusConflict,
	ErrPurchaseStatusNotReceivable:    http.StatusConflict,
	ErrReceiptOverReceive:             http.StatusConflict,
	ErrReceiptOrderDone:               http.StatusConflict,
	ErrAttachmentRequired:             http.StatusBadRequest,
	ErrAttachmentNotFound:             http.StatusNotFound,
}

func Err(key string) error {
	return facing.WithStatus(facing.New(key), errStatuses[key])
}

func ErrDetail(key, detail string) error {
	detail = strings.TrimSpace(detail)
	if detail == "" {
		return Err(key)
	}
	return fmt.Errorf("%w: %s", Err(key), detail)
}
