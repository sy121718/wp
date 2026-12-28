package projectservice

import (
	"testing"

	projectdto "go_wp/internal/module/project/dto"
)

func TestHostRegistryActiveSiteNames(t *testing.T) {
	r := NewHostRegistry()
	b := projectdto.HostBinding{ProjectID: "p", SiteID: "s", SiteName: "主店", PrimaryHost: "a.example.org"}
	r.Replace(1, map[string]projectdto.HostBinding{"a.example.org": b, "alias.example.org": b, "b.example.org": {ProjectID: "q", SiteID: "t", SiteName: "其他", PrimaryHost: "b.example.org"}})
	if names := r.ActiveSiteNames([]string{"p", "p"}); len(names) != 1 || names[0].Name != "主店" {
		t.Fatal(names)
	}
	if visitor, ok := r.ResolveHost("a.example.org"); !ok || visitor.SiteName != "" || visitor.ProjectID != "p" {
		t.Fatalf("访客信息越界或变更 %+v", visitor)
	}
	r.Revoke("a.example.org")
	if names := r.ActiveSiteNames([]string{"p"}); len(names) != 0 {
		t.Fatal("撤销后仍展示名称")
	}
}
