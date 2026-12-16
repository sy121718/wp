package mailservice

import (
	"context"
	"testing"
)

type fakeResolver struct {
	txt  map[string][]string
	fail map[string]bool
}

func (f fakeResolver) LookupTXT(_ context.Context, name string) ([]string, error) {
	if f.fail[name] {
		return nil, context.DeadlineExceeded
	}
	return f.txt[name], nil
}
func (f fakeResolver) LookupCNAME(_ context.Context, name string) (string, error) { return "", nil }

func TestCheckDomainAuth(t *testing.T) {
	r := fakeResolver{txt: map[string][]string{
		"shop.com":                      {"v=spf1 include:amazonses.com ~all"},
		"selector1._domainkey.shop.com": {"v=DKIM1; k=rsa; p=..."},
		"_dmarc.shop.com":               {"v=DMARC1; p=none"},
	}}
	s := NewService(nil, "", testRenderer)
	s.Link(MailLinkDeps{DNSResolver: r})
	res, err := s.CheckDomainAuth(context.Background(), "shop.com", "selector1")
	if err != nil {
		t.Fatal(err)
	}
	if res.SPFStatus != "pass" || res.DKIMStatus != "pass" || res.DMARCStatus != "pass" {
		t.Fatalf("三项都应通过，实际 %+v", res)
	}

	// 缺记录 → missing。
	empty := fakeResolver{txt: map[string][]string{}}
	s.Link(MailLinkDeps{DNSResolver: empty})
	res2, _ := s.CheckDomainAuth(context.Background(), "nope.com", "default")
	if res2.SPFStatus != "missing" || res2.DMARCStatus != "missing" {
		t.Fatalf("缺记录应为 missing，实际 %+v", res2)
	}
}
