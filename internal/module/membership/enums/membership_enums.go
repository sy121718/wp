package membershipenums

import (
	"fmt"
	"net/http"
	"strings"

	"go_wp/pkg/facing"
)

const (
	MsgTierCreated      = "MsgTierCreated"
	MsgTierUpdated      = "MsgTierUpdated"
	MsgTierDeleted      = "MsgTierDeleted"
	MsgEntitlementSaved = "MsgMbrEntSaved"
	MsgAssignSet        = "MsgMbrAssignSet"
	MsgAssignUnlocked   = "MsgMbrUnlocked"
)

const (
	ErrContentConflict = "mbrDocConflict"
	ErrContentAuth     = "mbrDocAuth"
	ErrContentDenied   = "mbrDocDenied"
	ErrInvalidParam    = "ErrMbrBadParam"

	ErrNotFound = "ErrMbrNotFound"

	ErrTierNameTaken = "ErrMbrTierDup"

	ErrDefaultTierExists = "ErrMbrDefDup"

	ErrDefaultTierRequired = "ErrDefTierNeed"

	ErrDefaultTierMissing = "ErrDefTierMiss"

	ErrTierInUse = "ErrMbrTierInUse"

	ErrEntitlementKind = "ErrMbrEntKind"

	ErrEntitlementValue = "ErrMbrEntValue"

	ErrThresholdInvalid = "ErrMbrLimitBad"

	ErrUserRequired = "ErrMbrUserNeed"

	ErrProjectRequired = "ErrMbrProjNeed"

	ErrManualNotLocked = "ErrMbrNotLocked"

	ErrRecalcUnavailable = "ErrMbrRecalcNA"
)

const (
	KindFreeShipping = "free_shipping"

	KindDiscount = "discount"
)

const (
	SourceAuto = "auto"

	SourceManual = "manual"
)

var EntitlementKinds = []string{KindFreeShipping, KindDiscount}

func Err(key string) error {
	err := facing.New(key)
	switch key {
	case ErrContentAuth:
		return facing.WithStatus(err, http.StatusUnauthorized)
	case ErrContentDenied:
		return facing.WithStatus(err, http.StatusForbidden)
	case ErrContentConflict:
		return facing.WithStatus(err, http.StatusConflict)
	case ErrNotFound:
		return facing.WithStatus(err, http.StatusNotFound)
	case ErrRecalcUnavailable:
		return facing.WithStatus(err, http.StatusInternalServerError)
	case ErrTierNameTaken, ErrDefaultTierExists, ErrDefaultTierRequired, ErrTierInUse, ErrManualNotLocked:
		return facing.WithStatus(err, http.StatusConflict)
	case ErrInvalidParam, ErrDefaultTierMissing, ErrEntitlementKind, ErrEntitlementValue, ErrThresholdInvalid, ErrUserRequired, ErrProjectRequired:
		return facing.WithStatus(err, http.StatusBadRequest)
	}
	return err
}

func ErrDetail(key, detail string) error {
	detail = strings.TrimSpace(detail)
	if detail == "" {
		return Err(key)
	}
	return fmt.Errorf("%w: %s", Err(key), detail)
}
