package userservice

import "testing"

func TestSiteSessionSubjectPreservesFullIdentity(t *testing.T) {
	s := &Service{}
	guest := s.SiteSession(0)
	if guest.Authenticated || guest.Subject != "" {
		t.Fatalf("访客不得带用户主体: %+v", guest)
	}
	logged := s.SiteSession(^uint64(0))
	if !logged.Authenticated || logged.Subject != "18446744073709551615" {
		t.Fatalf("用户主体必须无精度损失: %+v", logged)
	}
}
