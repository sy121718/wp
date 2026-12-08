package orderenums

import (
	"net/http"
	"strings"

	"go_wp/pkg/facing"
)

const (
	MsgCreateSuccess = "MsgOrdCreateOk"
	MsgStatusChanged = "MsgOrdChanged"
	MsgCancelled     = "MsgOrdCancelled"

	MsgRefunded    = "MsgOrdRefunded"
	MsgPaid        = "MsgOrdPaid"
	MsgNoteUpdated = "MsgNoteUpdated"

	OkSaved          = "ordSaved"
	OkStatusChanged  = "ordStChanged"
	OkCancelled      = "ordCancelled"
	OkRefunded       = "ordRefunded"
	OkNoteSaved      = "ordNoteSaved"
	OkCouponCreated  = "ordCpCreated"
	OkCouponUpdated  = "ordCpUpdated"
	OkCouponDeleted  = "ordCpDeleted"
	OkShipped        = "ordShipped"
	OkCarrierSaved   = "ordCarrierSaved"
	OkReturnApproved = "ordRetApproved"
	OkReturnRejected = "ordRetRejected"
	OkReturnReceived = "ordRetReceived"
)

const (
	ErrInvalidParam          = "ErrOrdBadParam"
	ErrProjectRequired       = "ErrOrdProjNeed"
	ErrItemsRequired         = "ErrOrdItemsNeed"
	ErrItemLimitExceeded     = "ErrItemLimitHit"
	ErrQuantityInvalid       = "ErrOrdQtyBad"
	ErrCustomerEmailRequired = "ErrCustEmailReq"
	ErrCustomerEmailInvalid  = "ErrCustEmailBad"
	ErrOrderNoInvalid        = "ErrOrderNoBad"
	ErrStatusInvalid         = "ErrOrdStatusBad"

	ErrCurrencyUnknown = "ErrOrdCurrUnk"

	ErrNoteTooLong = "ErrNoteTooLong"
)

const (
	ErrOrderNotFound = "ErrOrdOrderMiss"
	ErrOrderNoTaken  = "ErrOrderNoTaken"

	ErrOrderHasNoItems = "ErrOrdNoLines"

	ErrOrderFrozen = "ErrOrdFrozen"
)

const (
	ErrStatusTransition     = "ErrTransition"
	ErrOrderNotCancellable  = "ErrOrdNoCancel"
	ErrOrderNotRefundable   = "ErrOrdNoRefund"
	ErrAlreadyCancelled     = "ErrOrdWasVoid"
	ErrAlreadyRefunded      = "ErrAlreadyRfd"
	ErrCancelReasonRequired = "ErrCancelWhyReq"
)

const (
	ErrPaymentMethodRequired = "ErrPayMethodReq"

	ErrPaymentChannelFailed = "ErrOrdPayChan"
)

const (
	MsgReturnRequested = "MsgRetRequested"
	MsgReturnApproved  = "MsgReturnAppr"
	MsgReturnRejected  = "MsgReturnReject"
	MsgReturnReceived  = "MsgReturnRecvd"
	MsgReturnCancelled = "MsgRetCanceled"

	ErrReturnNotFound             = "ErrReturnMiss"
	ErrReturnItemsRequired        = "ErrRetNeedItems"
	ErrReturnQuantityInvalid      = "ErrReturnQtyBad"
	ErrReturnQuantityExceeded     = "ErrReturnQtyHit"
	ErrReturnReasonRequired       = "ErrReturnWhyReq"
	ErrReturnNotCancellable       = "ErrRetNoCancel"
	ErrReturnOrderNotReturnable   = "ErrOrdNoReturn"
	ErrReturnNotReviewable        = "ErrRetNoReview"
	ErrReturnNotReceivable        = "ErrRetNoReceive"
	ErrReturnRejectReasonRequired = "ErrRetNeedWhy"
	ErrReturnRequestConflict      = "ErrRetReqClash"
)

const (
	ErrVariantNotFound   = "ErrOrdVarMiss"
	ErrStockInsufficient = "ErrOrdStockLow"
	ErrStockUnavailable  = "ErrOrdStockNA"
)

const (
	ErrOrderNotShippable      = "ErrOrdNoShip"
	ErrShipQuantityExceeded   = "ErrShipQtyHit"
	ErrShipLinesRequired      = "ErrShipLinesReq"
	ErrShipRequestKeyConflict = "ErrShipKeyClash"
	ErrShipWarehouseRequired  = "ErrOrdShipWhReq"

	ErrCarrierNotFound  = "ErrCarrierMiss"
	// ErrCarrierInUse：历史发货单已引用该承运商，删除会让外键悬空 —— 应停用而不是删除。
	ErrCarrierInUse = "ErrCarrierUsed"
	ErrCarrierCodeTaken = "ErrCarrierDup"

	ErrCarrierTemplateInvalid = "ErrShipTplBad"
	ErrCarrierStatusInvalid   = "ErrCarrierBad"
)

const (
	ErrFinishUnshipped = "owFinishUnship"
	ErrFinishAftersale = "owActiveCase"
)

const ErrInternal = "ErrOrdInternal"

// ErrOriginalRefundPending 表示存在未确认的原路退款。
const ErrOriginalRefundPending = "payRefundWait"

// ErrOriginalRefundFailed 表示通道已明确拒绝退款。
const ErrOriginalRefundFailed = "payRefundFailed"

func Err(key string) error {
	if key == ErrOriginalRefundPending {
		return facing.WithStatus(facing.New(key), http.StatusConflict)
	}
	if key == ErrOriginalRefundFailed {
		return facing.WithStatus(facing.New(key), http.StatusBadGateway)
	}
	err := error(facing.New(key))
	if key == ErrReturnRequestConflict {
		return facing.WithStatus(err, http.StatusConflict)
	}
	if key == ErrOrderNotFound {
		return facing.WithStatus(err, http.StatusNotFound)
	}
	if key == ErrOrderFrozen {
		return facing.WithStatus(err, http.StatusConflict)
	}
	return err
}

var UserFacingMessages = []string{
	MsgCreateSuccess, MsgStatusChanged, MsgCancelled, MsgRefunded, MsgPaid,
	ErrInvalidParam, ErrProjectRequired, ErrItemsRequired, ErrItemLimitExceeded,
	ErrQuantityInvalid, ErrCustomerEmailRequired, ErrCustomerEmailInvalid,
	ErrOrderNoInvalid, ErrStatusInvalid,

	ErrCurrencyUnknown,
	ErrOrderNotFound, ErrOrderNoTaken, ErrOrderHasNoItems, ErrOrderFrozen,
	ErrStatusTransition, ErrOrderNotCancellable, ErrOrderNotRefundable,
	ErrAlreadyCancelled, ErrAlreadyRefunded, ErrCancelReasonRequired,
	ErrPaymentMethodRequired, ErrPaymentChannelFailed,
	ErrVariantNotFound, ErrStockInsufficient, ErrStockUnavailable,

	ErrOrderNotShippable, ErrShipQuantityExceeded, ErrShipLinesRequired, ErrFinishUnshipped, ErrFinishAftersale,
	ErrShipWarehouseRequired, ErrShipRequestKeyConflict,
	ErrCarrierNotFound, ErrCarrierCodeTaken, ErrCarrierTemplateInvalid, ErrCarrierStatusInvalid,
	ErrCarrierInUse,

	ErrCouponNotFound, ErrCouponCodeRequired, ErrCouponDisabled,
	ErrCouponNotStarted, ErrCouponExpired, ErrCouponExhausted,
	ErrCouponUserLimit, ErrCouponMinSubtotal,

	MsgReturnRequested, MsgReturnCancelled,
	ErrReturnItemsRequired, ErrReturnQuantityInvalid, ErrReturnQuantityExceeded,
	ErrReturnReasonRequired, ErrReturnNotCancellable, ErrReturnOrderNotReturnable, ErrReturnRequestConflict,
	ErrInternal,
}

const (
	MsgCouponCreated = "MsgCpnCreated"
	MsgCouponUpdated = "MsgCpnUpdated"
	MsgCouponDeleted = "MsgCpnDeleted"

	ErrCouponNotFound      = "ErrCouponMiss"
	ErrCouponCodeRequired  = "ErrCpnNeedCode"
	ErrCouponCodeTaken     = "ErrCpnCodeDup"
	ErrCouponTypeInvalid   = "ErrCpnBadType"
	ErrCouponValueInvalid  = "ErrCpnBadVal"
	ErrCouponWindowInvalid = "ErrCpnBadWindow"
	ErrCouponDisabled      = "ErrOrdCouponOff"
	ErrCouponNotStarted    = "ErrCpnNotYet"
	ErrCouponExpired       = "ErrOrdCouponExp"
	ErrCouponExhausted     = "ErrCouponUsedUp"
	ErrCouponUserLimit     = "ErrCpnUserCap"
	ErrCouponMinSubtotal   = "ErrCouponMinSub"
	ErrCouponInUse         = "ErrCouponInUse"
)

const (
	BulkNoneSelected = "ordBulkNoneSel"
	BulkAllDone      = "ordBulkAllDone"
	BulkAllSkipped   = "ordBulkSkipAll"
	BulkPartial      = "ordBulkPartial"

	BulkVerbFlowed    = "ordVerbFlowed"
	BulkVerbCancelled = "ordVerbCanceled"
	BulkVerbApproved  = "ordVerbApproved"
	BulkVerbRejected  = "ordVerbRejected"
	BulkVerbDeleted   = "ordVerbDeleted"
	BulkVerbDisabled  = "ordVerbDisabled"
	BulkVerbEnabled   = "ordVerbEnabled"

	BulkNounOrder  = "ordNounOrder"
	BulkNounReturn = "ordNounReturn"
	BulkNounCoupon = "ordNounCoupon"

	BulkCouponTargetInvalid = "ErrCpnBadTarget"

	BulkCancelReasonRequired = "ErrOrdCancelWhy"

	ErrBulkRejected = "ErrBulkRejected"

	BulkReturnRejectReasonRequired = "ErrRetRejectWhy"
)

func OrderStatusLabel(status string) (key, fallback string) {
	switch strings.TrimSpace(status) {
	case "pending":
		return "ordPending", "待付款"
	case "paid":
		return "ordProcessing", "待处理"
	case "ready_to_ship":
		return "ordReadyShip", "待出库"
	case "partial_shipped":
		return "ordPartShip", "部分发货"
	case "shipped":
		return "ordSiteShipped", "已发货"
	case "reshipping":
		return "ordReshipping", "补发中"
	case "completed":
		return "ordCompleted", "完结"
	case "returned":
		return "ordReturned", "退货"
	case "refunded":
		return "ordSiteRefund", "退款"
	case "cancelled":
		return "ordCanceled", "取消"
	case "failed":
		return "ordFailed", "失败"
	case "":
		return "", "—"
	default:
		return "", status
	}
}

func OrderStatusTone(status string) string {
	switch strings.TrimSpace(status) {
	case "pending":
		return "warn"
	case "paid", "ready_to_ship", "partial_shipped", "shipped", "reshipping", "returned":
		return "info"
	case "completed":
		return "ok"
	case "refunded", "failed":
		return "danger"
	default:
		return "mute"
	}
}

func CreatedViaLabel(v string) (key, fallback string) {
	switch strings.TrimSpace(v) {
	case "checkout":
		return "ordViaCheckout", "访客结算"
	case "admin":
		return "ordViaAdmin", "后台自建"
	case "api":
		return "ordViaApi", "接口"
	case "":
		return "", "—"
	default:
		return "", v
	}
}

const (
	ReturnStatusKeyRequested = "retStatusAsked"
	ReturnStatusKeyApproved  = "retStatApproved"
	ReturnStatusKeyReceived  = "retStatReceived"
	ReturnStatusKeyCompleted = "retStatusDone"
	ReturnStatusKeyRejected  = "retStatRejected"
	ReturnStatusKeyCancelled = "retStatCanceled"
)

func ReturnStatusLabel(status string) (key, fallback string) {
	switch strings.TrimSpace(status) {
	case "requested":
		return ReturnStatusKeyRequested, "待审核"
	case "approved":
		return ReturnStatusKeyApproved, "待收货"
	case "received":
		return ReturnStatusKeyReceived, "待退款"
	case "completed":
		return ReturnStatusKeyCompleted, "已完成"
	case "rejected":
		return ReturnStatusKeyRejected, "已拒绝"
	case "cancelled":
		return ReturnStatusKeyCancelled, "已撤销"
	case "":
		return "", "—"
	default:
		return "", status
	}
}

func ReturnStatusTone(status string) string {
	switch strings.TrimSpace(status) {
	case "requested", "approved", "received":
		return "warn"
	case "completed":
		return "ok"
	default:
		return "mute"
	}
}

const (
	CouponStateEnabled    = "enabled"
	CouponStateDisabled   = "disabled"
	CouponStateExpired    = "expired"
	CouponStateNotStarted = "not_started"
	CouponStateExhausted  = "exhausted"
)

func CouponStateLabel(state string) (key, fallback string) {
	switch strings.TrimSpace(state) {
	case CouponStateEnabled:
		return "cpnStatusOn", "生效中"
	case CouponStateDisabled:
		return "cpnStatusOff", "已停用"
	case CouponStateExpired:
		return "cpnStatusExp", "已过期"
	case CouponStateNotStarted:
		return "cpnNotStarted", "未开始"
	case CouponStateExhausted:
		return "cpnStatusUsedUp", "已用完"
	case "":
		return "", "—"
	default:
		return "", state
	}
}

func CouponStateTone(state string) string {
	switch strings.TrimSpace(state) {
	case CouponStateEnabled:
		return "ok"
	case CouponStateExpired, CouponStateExhausted:
		return "danger"
	case CouponStateNotStarted:
		return "warn"
	default:
		return "mute"
	}
}

const (
	OrderNewOptionAvailable = "ordNewOptAvail"

	CouponsHeading  = "cpnHeading"
	OrdersHeading   = "ordHeading"
	ReturnsHeading  = "retHeading"
	OrderSalesTitle = "ordDtlSalesTtl"

	PendingShipTitle = "ordPendingShip"

	// 阶段 E：订单设置 / 订单概览 / 商品概览。
	OrderSettingsTitle   = "oeSetTitle"
	OrderOverviewTitle   = "oeOvTitle"
	ProductOverviewTitle = "poOvTitle"
	OrderCarriersTitle   = "carrierTitle"

	OrderActionTransitionTitle = "ordTransition"
	OrderActionCancelTitle     = "ordActionCancel"
	OrderActionRefundTitle     = "ordActionRefund"
	OrderActionNoteTitle       = "ordNoteHeading"

	ReturnActionApproveTitle     = "retActApprove"
	ReturnActionRejectTitle      = "retActionReject"
	ReturnActionReceiveTitle     = "retActReceive"
	ReturnActionRetryRefundTitle = "retActRetryRfd"

	CouponFormInvalidID      = "cpnFormBadId"
	CouponFormForeignProject = "cpnForeignProj"

	OrderNewFieldCountryNone = "ordNoCountry"

	OrderNewFieldCurrency    = "ordNewCurrency"
	OrderNewFieldCurrencyUse = "ordNewCurrDef"
	// OrderNewFieldShipTotalInvalid 是运费不是合法金额时的字段级失败词条。
	OrderNewFieldShipTotalInvalid = "ErrShipYuan"
	OrderNewHintCurrency     = "ordNewHintCurr"
)
