package web

import "testing"

type countingCatalog struct {
	directCatalog
	checks map[ViewBinding]int
}

func (c *countingCatalog) CheckView(v ViewBinding) error {
	c.checks[v]++
	return c.directCatalog.CheckView(v)
}

func TestBindViewsChecksOnlyEquivalentTargetsOncePerBind(t *testing.T) {
	c := &countingCatalog{checks: map[ViewBinding]int{}}
	c.declarations = map[string]ViewBinding{
		"GET /first":  {Template: "list.html"},
		"GET /second": {Template: "list.html"},
		"GET /bare":   {Template: "list.html", Bare: true},
		"GET /row":    {Template: "list.html", Block: "row"},
		"GET /footer": {Template: "list.html", Block: "footer"},
	}
	r := New(c)
	h := &directController{}
	for _, path := range []string{"/first", "/second", "/bare", "/row", "/footer"} {
		r.GET(path, h.List)
	}
	for round := 1; round <= 2; round++ {
		if err := r.BindViews(); err != nil {
			t.Fatal(err)
		}
		for _, route := range r.Routes() {
			want := c.declarations["GET "+route.Path]
			if route.View != want || c.checks[want] != round {
				t.Fatalf("第 %d 次绑定 %s，目标 %+v，期望 %+v，校验次数 %d", round, route.Path, route.View, want, c.checks[want])
			}
		}
	}
}
