package webhookservice

import (
	"net/http"
	"testing"

	webhookenums "go_wp/internal/module/webhook/enums"
	"go_wp/pkg/facing"
)

func TestWebhookWave1DErrStatusesAndFormatting(t *testing.T) {
	cases := []struct {
		key  string
		want int
	}{
		{webhookenums.ErrEndpointNotFound, http.StatusNotFound},
		{webhookenums.ErrDeliveryNotFound, http.StatusNotFound},
		{webhookenums.ErrDeliveryNotFailed, http.StatusConflict},
		{webhookenums.ErrDeliveryNotPending, http.StatusConflict},
		{webhookenums.ErrInvalidParam, http.StatusBadRequest},
	}
	for _, tc := range cases {
		err := webhookenums.Err(tc.key)
		if got, ok := facing.StatusOf(err); !ok || got != tc.want {
			t.Errorf("Err(%q) status = (%d, %v), want (%d, true)", tc.key, got, ok, tc.want)
		}
	}

	identity := func(_, fallback string) string { return fallback }
	for _, key := range []string{
		webhookenums.DeliveryErrEndpointDisabled,
		webhookenums.ErrURLMalformed,
		webhookenums.ErrURLSchemeUnsupported,
		webhookenums.ErrURLHostMissing,
		webhookenums.ErrURLUnresolvable,
		webhookenums.ErrURLDenied,
	} {
		encoded := webhookenums.EncodeDeliveryErr(key, nil)
		got := webhookenums.FormatDeliveryErr(identity, encoded)
		if got == "" || got == key {
			t.Errorf("FormatDeliveryErr(%q) 未命中中文兜底，实得 %q", key, got)
		}
	}

	if got := deliveryURLErrKey(ErrWebhookURLDenied); got != webhookenums.ErrURLDenied {
		t.Errorf("deliveryURLErrKey(ErrWebhookURLDenied) = %q, want %q", got, webhookenums.ErrURLDenied)
	}
}

func TestIsValidEndpointStatus(t *testing.T) {
	if !isValidEndpointStatus(webhookenums.EndpointStatusDisabled) || !isValidEndpointStatus(webhookenums.EndpointStatusEnabled) {
		t.Fatal("0 与 1 应为合法状态")
	}
	if isValidEndpointStatus(2) || isValidEndpointStatus(-1) {
		t.Fatal("越界状态应被拒绝")
	}
}
