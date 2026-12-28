package pageservice

import (
	"context"
	"errors"
	pagedto "go_wp/internal/module/page/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"testing"
)

type pageScopeReader struct {
	projectcontract.SiteReader
	sites []projectcontract.SiteResp
	err   error
}

func (r pageScopeReader) ListSites(context.Context, string) ([]projectcontract.SiteResp, error) {
	return r.sites, r.err
}
func TestPageScopeNeverChangesWriteTarget(t *testing.T) {
	projects := []projectcontract.ProjectResp{{ID: "one"}, {ID: "two"}}
	reader := pageScopeReader{sites: []projectcontract.SiteResp{{ProjectID: "one", ID: "site1"}, {ProjectID: "one", ID: "default", IsDefault: true}}}
	for _, creating := range []bool{false, true} {
		got, err := ResolvePageScope(t.Context(), projects, reader, &pagedto.PageListQueryReq{}, creating)
		if err != nil || got.ProjectID != "one" || (creating && got.SiteID != "default") || (!creating && got.SiteID != "") {
			t.Fatalf("默认范围有误 %v %+v", err, got)
		}
		for _, q := range []pagedto.PageListQueryReq{{SiteID: "missing"}, {Project: "two", SiteID: "site1"}, {Site: "site1", SiteID: "default"}, {ProjectID: "one", Project: "two"}} {
			if _, err := ResolvePageScope(t.Context(), projects, reader, &q, creating); err == nil {
				t.Fatalf("必须拒绝 %+v", q)
			}
		}
	}
	if _, err := ResolvePageScope(t.Context(), projects, reader, &pagedto.PageListQueryReq{Project: "unknown"}, true); err == nil {
		t.Fatal("无效工程不能回落首个工程")
	}
	reader.err = errors.New("read failed")
	if _, err := ResolvePageScope(t.Context(), projects, reader, &pagedto.PageListQueryReq{}, false); !errors.Is(err, reader.err) {
		t.Fatalf("不可在读取失败后扩大到全部站点 %v", err)
	}
}
