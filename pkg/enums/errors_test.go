package enums

import (
	"fmt"
	"net/http"
	"testing"

	"go_wp/pkg/facing"
)

func TestSharedErrorStatus(t *testing.T) {
	for _, tc := range []struct {
		err  error
		key  string
		want int
	}{
		{Err(ErrInvalidParams), ErrInvalidParams, http.StatusBadRequest},
		{AuthError(ErrInvalidToken), ErrInvalidToken, http.StatusUnauthorized},
		{AuthError(ErrPermissionDenied), ErrPermissionDenied, http.StatusForbidden},
		{Err(ErrNotFound), ErrNotFound, http.StatusNotFound},
		{Err(ErrRequestEntityTooLarge), ErrRequestEntityTooLarge, http.StatusRequestEntityTooLarge},
		{Err(ErrSystemError), ErrSystemError, http.StatusInternalServerError},
		{facing.WithStatus(Err(ErrInvalidParams), http.StatusGone), ErrInvalidParams, http.StatusGone},
		{facing.WithStatus(Err(ErrInvalidParams), http.StatusConflict), ErrInvalidParams, http.StatusConflict},
	} {
		wrapped := fmt.Errorf("private: %w", tc.err)
		if got, ok := facing.StatusOf(wrapped); !ok || got != tc.want || facing.KeyOf(wrapped) != tc.key {
			t.Errorf("%s 声明 %d，期望 %d", tc.key, got, tc.want)
		}
	}
}
