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

var UserFacingMessages = []string{
	MsgCartUpdated, MsgCartCleared,
	ErrInvalidParam, ErrProjectRequired, ErrVariantRequired,
	ErrQuantityInvalid, ErrQuantityTooMany, ErrCartEmpty, ErrCartFull, ErrCartItemAbsent,
	ErrVariantNotFound, ErrOutOfStock,
	ErrEmailRequired, ErrEmailInvalid, ErrNameRequired, ErrPhoneRequired, ErrAddressRequired,
	ErrPaymentFailed,
	ErrInternal,
}

func Err(key string) error {
	status := http.StatusBadRequest
	switch key {
	case ErrInternal:
		status = http.StatusInternalServerError
	case ErrVariantNotFound, ErrCartItemAbsent, ErrCallbackOrderMissing:
		status = http.StatusNotFound
	}
	return facing.WithStatus(facing.New(key), status)
}
