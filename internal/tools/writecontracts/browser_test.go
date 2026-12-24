package writecontracts

import "testing"

func TestBrowserEndpointRejectsDrift(t *testing.T) {
	index, err := scanSources("../../", "go_wp/internal")
	if err != nil {
		t.Fatal(err)
	}
	const key = "GET /api/product/category/parents"
	routes := map[string]auditRoute{key: {"go_wp/internal/module/product/inbound/http.(*ProductHandle).ProductCategoryParents-fm", "json"}}
	var ep BrowserEndpoint
	for _, e := range BrowserEndpoints() {
		if e.Key == key {
			ep = e
		}
	}
	check := func(wantOK bool, e BrowserEndpoint) {
		t.Helper()
		if err := checkBrowserEndpoints([]BrowserEndpoint{e}, routes, index); (err == nil) != wantOK {
			t.Fatalf("检查 %+v，预期通过=%t，实际 %v", e, wantOK, err)
		}
	}
	check(true, ep)
	bad := ep
	bad.Key = "POST /api/product/category/parents"
	check(false, bad)
	bad = ep
	bad.Encoding = "json"
	check(false, bad)
	bad = ep
	bad.Input = nil
	check(false, bad)
	bad = ep
	bad.serviceMethod = "Missing"
	check(false, bad)
	r := routes[key]
	r.protocol = "action"
	routes[key] = r
	check(false, ep)
}
