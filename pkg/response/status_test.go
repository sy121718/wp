package response

import (
	"errors"
	"net/http"
	"testing"

	"go_wp/pkg/facing"
	"go_wp/pkg/web"
)

func TestErrorStatusUsesDeclaredStatus(t *testing.T) {
	business := facing.New("inventory.err.invalidParam")
	notFound := facing.WithStatus(facing.New("inventory.err.warehouseNotFound"), http.StatusNotFound)
	conflict := facing.WithStatus(facing.New("inventory.err.stockInsufficient"), http.StatusConflict)
	internal := errors.New("pq: relation inventory_stocks does not exist")

	tests := []struct {
		name string
		err  error
		want int
	}{
		{"business default", business, http.StatusBadRequest},
		{"declared 404", notFound, http.StatusNotFound},
		{"declared 409", conflict, http.StatusConflict},
		{"wrapped declared", errors.Join(errors.New("outer"), conflict), http.StatusConflict},
		{"body limit", &http.MaxBytesError{Limit: 512}, http.StatusRequestEntityTooLarge},
		{"wrapped body limit", errors.Join(errors.New("private context"), &http.MaxBytesError{Limit: 512}), http.StatusRequestEntityTooLarge},
		{"internal", internal, http.StatusInternalServerError},
		{"nil", nil, http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := web.ErrorStatus(tt.err); got != tt.want {
				t.Fatalf("ErrorStatus = %d，want %d", got, tt.want)
			}
		})
	}
}

func TestInternalFailureDeclarations(t *testing.T) {
	if errors.Is(ErrInternal, ErrUnavailable) {
		t.Fatal("内部错误与临时不可用应为不同错误")
	}
	for err, status := range map[error]int{ErrInternal: 500, ErrUnavailable: 503} {
		wrapped := errors.Join(errors.New("private context"), err)
		if web.ErrorStatus(wrapped) != status || facing.KeyOf(wrapped) != InternalKey || !errors.Is(wrapped, err) {
			t.Fatalf("错误声明丢失：%v", wrapped)
		}
	}
}
