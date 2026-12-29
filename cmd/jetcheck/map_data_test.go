package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPageMapData(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{
		"orders.html":  "{{.Orders}}",
		"rows.html":    "{{.items.BasePath}} {{.items.Missing}} {{.Unknown}}",
		"mixed.html":   "{{.Title}}",
		"dynamic.html": "{{.Absent}}",
	})
	src := `package page
 import "fixture/render"
 type Data map[string]any
 func rows() (Data,error) { return Data{"items": OrdersData{}}, nil }
 func maps(c any,k string) {
 data,_:=rows()
 render.View(c,"rows.html",data)
 render.View(c,"mixed.html",Data{"Title":"ok"})
 render.View(c,"mixed.html",OrdersData{})
 render.View(c,"mixed.html",c)
 render.View(c,"dynamic.html",Data{k:true})
 changed:=Data{}
 changed[k]=true
 render.View(c,"dynamic.html",changed)
 removed:=Data{"Absent":true}
 delete(removed,k)
 render.View(c,"dynamic.html",removed)
 render.View(c,k,OrdersData{})
 }`
	if err := os.WriteFile(filepath.Join(dir, "page", "maps.go"), []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := checkPageFields(fixtureOptions(dir, roots))
	if err != nil {
		t.Fatal(err)
	}
	warnings := strings.Join(r.Warnings, "\n")
	if r.MappedTemplates != 3 || r.UncoveredCalls != 5 || len(r.Warnings) != 3 || !strings.Contains(warnings, ".Missing") || !strings.Contains(warnings, ".Unknown") || !strings.Contains(warnings, ".Title") {
		t.Fatalf("静态键、嵌套类型和各出口应独立校验 %+v", r)
	}
}
