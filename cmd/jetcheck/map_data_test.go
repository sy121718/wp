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
 func rows(err error) (Data,error) {
 if err != nil { return nil, err }
 return Data{"items": OrdersData{}}, nil
 }
 func maps(c any,k string) {
 data,_:=rows(nil)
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

// 能确定来源的调用仍要报告缺失字段，不可将同一包内的动态调用一起算成已检查。
func TestPageMapDataEscapes(t *testing.T) {
	dir, roots := writeFixtureModule(t, map[string]string{
		"orders.html":  "{{.Orders}}",
		"known.html":   "{{.Missing}}",
		"unknown.html": "{{.Changed}}",
	})
	src := `package page
import "fixture/render"
type Data map[string]any
func fill(d Data) { d["Changed"] = 1 }
func branches(b bool) (d Data) {
 if b { d=Data{"Changed":1}; return }
 return Data{}
}
func maybe(b bool) Data {
 if b { return nil }
 return Data{"Changed":1}
}
func makeData() Data {
 d:=Data{}
 fill(d)
 return d
}
func page(c any, b bool) {
 a:=Data{}
 alias:=a
 alias["Changed"]=1
 render.View(c,"unknown.html",a)
 d:=Data{"Changed":1}
 if b { clear(d) }
 render.View(c,"unknown.html",d)
 x:=Data{}
 if b { fill((x)) }
 render.View(c,"unknown.html",x)
 y:=Data{}
 if b { (y)=Data{"Changed":1} }
 render.View(c,"unknown.html",y)
 z:=Data{}
 for _, z = range []Data{{"Changed":1}} {}
 render.View(c,"unknown.html",z)
 render.View(c,"unknown.html",branches(b))
 render.View(c,"unknown.html",maybe(b))
 removed:=Data{"Changed":1}
 other:=removed
 delete(other,"Changed")
 render.View(c,"unknown.html",removed)
 render.View(c,"unknown.html",makeData())
 clean:=Data{"Present":true}
 if b { render.View(c,"known.html",(clean)); return }
 render.View(c,"known.html",clean)
}`
	if err := os.WriteFile(filepath.Join(dir, "page", "escapes.go"), []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := checkPageFields(fixtureOptions(dir, roots))
	if err != nil {
		t.Fatal(err)
	}
	if r.MappedTemplates != 2 || r.UncoveredCalls != 9 || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], ".Missing") {
		t.Fatalf("写入、别名、传参和分支来源不唯一时应跳过，稳定数据仍应检查：%+v", r)
	}
}
