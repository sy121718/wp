package cartenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

const (
	MsgCartUpdated = "cartUpdated"
	MsgCartCleared = "cartCleared"
)

const (
	MsgCallbackReceived    = "MsgCartCbSeen"
	MsgCallbackApplied     = "MsgCartCbDone"
	MsgCallbackUnpaid      = "MsgCartCbUnpaid"
	MsgCallbackNeedsReview = "MsgCartCbReview"
	MsgCallbackAlreadyPaid = "MsgCbPaidBefore"
)

const (
	ErrReorderItems    = "ErrCartReorder"
	ErrInvalidParam    = "ErrCartBadParam"
	ErrProjectRequired = "ErrCartProjNeed"
	ErrVariantRequired = "ErrCartVarNeed"
	ErrQuantityInvalid = "ErrCartQtyBad"
	ErrQuantityTooMany = "ErrQtyTooMany"
	ErrCartEmpty       = "ErrCartCartNil"
	ErrCartFull        = "ErrCartCartFull"
	ErrCartItemAbsent  = "ErrCartNoItem"
)

const (
	ErrVariantNotFound = "ErrCartVarMiss"
	ErrOutOfStock      = "ErrOutOfStock"
)

const (
	ErrEmailRequired   = "ErrCartEmailReq"
	ErrEmailInvalid    = "ErrCartEmailBad"
	ErrNameRequired    = "ErrCartNameNeed"
	ErrPhoneRequired   = "ErrCartPhoneReq"
	ErrAddressRequired = "ErrAddressNeed"
)

const (
	ErrPaymentFailed = "cartPayFailed"

	ErrCallbackSignature = "ErrCartCbSign"

	ErrCallbackOrderMissing = "ErrCartCbNoOrd"

	ErrCallbackAmountMismatch = "ErrCartCbAmount"
)

const ErrInternal = "ErrCartInternal"

const ErrQuoteChanged = "crtPriceChanged"
const ErrQuoteExisting = "crtQuoteExists"

// ErrRecoveryOff 表示弃购挽回（或召回券）未开启。
const ErrRecoveryOff = "ErrRecoveryOff"

// ErrRecoveryCool 表示同一快照在冷却期内重复发挽回邮件。
const ErrRecoveryCool = "ErrRecoveryCool"

var UserFacingMessages = []string{
	MsgCartUpdated, MsgCartCleared,
	ErrInvalidParam, ErrProjectRequired, ErrVariantRequired,
	ErrQuantityInvalid, ErrQuantityTooMany, ErrCartEmpty, ErrCartFull, ErrCartItemAbsent,
	ErrReorderItems, ErrVariantNotFound, ErrOutOfStock,
	ErrEmailRequired, ErrEmailInvalid, ErrNameRequired, ErrPhoneRequired, ErrAddressRequired,
	ErrPaymentFailed,
	ErrRecoveryOff,
	ErrRecoveryCool,
	ErrInternal,
}

func Err(key string) error {
	status := http.StatusBadRequest
	switch key {
	case ErrReorderItems, ErrQuoteChanged, ErrQuoteExisting:
		status = http.StatusConflict
	case ErrInternal:
		status = http.StatusInternalServerError
	case ErrVariantNotFound, ErrCartItemAbsent, ErrCallbackOrderMissing:
		status = http.StatusNotFound
	}
	return facing.WithStatus(facing.New(key), status)
}

// SiteForbidden 拒绝超出站点授权范围的访客请求，沿用公开参数错误键，避免暴露工程归属。
func SiteForbidden() error {
	return facing.WithStatus(facing.New(ErrInvalidParam), http.StatusForbidden)
}
