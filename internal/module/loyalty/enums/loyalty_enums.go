package loyaltyenums

import (
	"go_wp/pkg/facing"
	"net/http"
)

const Invalid = "loyInvalid"
const Unavailable = "loyUnavailable"
const Conflict = "loyConflict"
const Login = "loyLogin"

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
