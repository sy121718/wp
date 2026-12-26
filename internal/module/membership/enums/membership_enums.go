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
	ErrInvalidParam = "ErrMbrBadParam"

	ErrNotFound = "ErrMbrNotFound"

	ErrTierNameTaken = "ErrMbrTierDup"

	ErrThresholdTaken = "ErrLimitTaken"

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

const (
	PageTiersTitle       = "mbrTtl"
	PageAssignmentsTitle = "mbrAsnTitle"
)

var EntitlementKinds = []string{KindFreeShipping, KindDiscount}

func Err(key string) error {
	err := facing.New(key)
	switch key {
	case ErrNotFound:
		return facing.WithStatus(err, http.StatusNotFound)
	case ErrRecalcUnavailable:
		return facing.WithStatus(err, http.StatusServiceUnavailable)
	case ErrTierNameTaken, ErrThresholdTaken, ErrDefaultTierExists, ErrDefaultTierRequired, ErrTierInUse, ErrManualNotLocked:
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
