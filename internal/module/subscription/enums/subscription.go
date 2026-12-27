package subscriptionenums

import (
	"go_wp/pkg/facing"
	"net/http"
)

const ErrPayment = "SubPayment"

const ErrAuth = "SubAuth"

const ErrScope = "SubScope"
const ErrMissing = "SubMissing"
const ErrChanged = "SubChanged"
const ErrConsent = "SubConsent"
const ErrRenewal = "SubRenewal"
const ErrCap = "SubCap"

func Err(key string) error {
	status := http.StatusUnprocessableEntity
	if key == ErrAuth {
		status = 401
	}
	if key == ErrScope {
		status = 403
	}
	if key == ErrMissing {
		status = 404
	}
	if key == ErrChanged {
		status = 409
	}
	return facing.WithStatus(facing.New(key), status)
}
