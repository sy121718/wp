package giftcardenums

import (
	"go_wp/pkg/facing"
	"net/http"
)

const (
	Invalid     = "giftInvalid"
	Missing     = "giftMissing"
	Conflict    = "giftConflict"
	Unavailable = "giftCannotPay"
	Login       = "giftLogin"
)

func Err(key string) error {
	code := http.StatusBadRequest
	switch key {
	case Missing:
		code = http.StatusNotFound
	case Conflict, Unavailable:
		code = http.StatusConflict
	case Login:
		code = http.StatusUnauthorized
	}
	return facing.WithStatus(facing.New(key), code)
}
