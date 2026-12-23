package pubdto_test

import (
	pubdto "go_wp/internal/module/publication/dto"
	"go_wp/pkg/validate"
	"testing"
)

func TestSeoAuditRequiresProjectAndSite(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	for _, r := range []pubdto.SeoAuditReq{{Project: id}, {SiteID: id}, {Project: id, SiteID: "../other"}, {Project: "bad", SiteID: id}} {
		if validate.Validate(&r) == nil {
			t.Fatalf("无效参数未拒绝 %+v", r)
		}
	}
	if err := validate.Validate(&pubdto.SeoAuditReq{Project: id, SiteID: id}); err != nil {
		t.Fatal(err)
	}
}
