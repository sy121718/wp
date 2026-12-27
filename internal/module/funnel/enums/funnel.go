package funnelenums

import (
	"go_wp/pkg/facing"
	"net/http"
)

const ErrPayment = "FunPayment"

const ErrAuth = "FunAuth"

const ErrScope = "FunScope"
const ErrMissing = "FunMissing"
const ErrChanged = "FunChanged"
const ErrConsent = "FunConsent"
const ErrExpired = "FunExpired"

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
	if key == ErrChanged || key == ErrExpired {
		status = 409
	}
	return facing.WithStatus(facing.New(key), status)
}
