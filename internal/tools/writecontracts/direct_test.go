package writecontracts

import (
	"testing"

	"go_wp/pkg/web"
)

type directController struct{}

func (*directController) Update(*web.Ctx) error       { return nil }
func (*directController) Query(*web.Ctx) (any, error) { return nil, nil }

// 从运行时的真实处理器名称反查源码，验证签名适配闭包不会遮蔽原方法。
func TestDirectHandlersKeepBindingContracts(t *testing.T) {
	const pkg = "go_wp/internal/tools/writecontracts"
	root := writeSources(t, map[string]string{
		"handler.go": `package writecontracts
 import ("go_wp/pkg/web"; "go_wp/pkg/binding")
 type directController struct{}
 type Request struct { ID string ` + "`form:\"id\" json:\"recordId\" binding:\"required\"`" + ` }
 func (*directController) Update(c *web.Ctx) error { _,err:=binding.Form[Request](c);return err }
 func (*directController) Query(c *web.Ctx) (any,error) { return binding.JSON[Request](c) }
 `,
	})
	idx, err := scanSources(root, pkg)
	if err != nil {
		t.Fatal(err)
	}
	h := new(directController)
	r := web.New(nil)
	r.POST("/update", h.Update)
	r.JSON().POST("/query", h.Query)
	var routes []route
	for _, rt := range r.Routes() {
		routes = append(routes, route{Method: rt.Method, Path: rt.Path, Handler: rt.Handler})
	}
	got := buildContracts(routes, idx)
	for key, want := range map[string][2]string{"POST /update": {"form", "id"}, "POST /query": {"json", "recordId"}} {
		ep := got[key]
		if ep.Reason != "" || ep.Protocol != want[0] || ep.DTO != pkg+".Request" || len(ep.Fields) != 1 || ep.Fields[0] != (fieldSchema{Name: want[1], Required: true}) {
			t.Fatalf("%s 契约未识别: %+v", key, ep)
		}
	}
}
