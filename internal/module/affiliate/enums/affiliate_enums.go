package affiliateenums

import (
	"go_wp/pkg/facing"
	"net/http"
)

const Invalid = "affInvalid"
const Unavailable = "affUnavailable"
const Conflict = "affConflict"
const Login = "affLogin"

func Err(key string) error {
	status := http.StatusBadRequest
	switch key {
	case Unavailable, Conflict:
		status = http.StatusConflict
	case Login:
		status = http.StatusUnauthorized
	}
	return facing.WithStatus(facing.New(key), status)
}
