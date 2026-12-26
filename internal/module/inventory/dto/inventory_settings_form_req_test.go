package inventorydto

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go_wp/pkg/binding"
	"go_wp/pkg/web/webtest"
)

func TestInventorySettingsForm(t *testing.T) {
	c := webtest.Context(nil, httptest.NewRecorder())
	c.SetRequest(httptest.NewRequest(http.MethodPost, "/", strings.NewReader("projectId=+p+&alertEnabled=1&inTransitIncluded=true&requireShipVoucher=1&requireTransferVoucher=on&defaultLeadDays=0&defaultSafetyDays=-1&replenishCycleDays=003&overstockDays=3.5&statWindowDays=&fallbackThreshold=4")))
	c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r, err := binding.Form[InventorySettingsForm](c)
	want := InventorySettingsReq{AlertEnabled: true, RequireShipVoucher: true, DefaultLeadDays: 0, DefaultSafetyDays: 7, ReplenishCycleDays: 3, OverstockDays: 60, StatWindowDays: 30, MinHistoryDays: 7, FallbackThreshold: 4}
	if err != nil || r.ProjectID != "p" || r.InventorySettingsReq != want {
		t.Fatalf("库存默认值或精确勾选值异常 %+v %v", r, err)
	}
}
