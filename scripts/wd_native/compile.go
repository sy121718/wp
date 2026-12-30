//go:build ignore

// 发布模式编译真实回读的主题文档；仅使用隔离导入产生的实体解析快照。
package main

import (
	"context"
	"fmt"
	"go_wp/internal/builder/commerceport"
	_ "go_wp/internal/builder/extensions"
	pipeline "go_wp/internal/builder/publish"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/source"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/storage/upload"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type fields map[string]string

func (r fields) ResolveString(k string) (string, error) { return r[k], nil }

type products []map[string]any

func (rows products) ResolveCollection(_ context.Context, name string, filters map[string]string) ([]map[string]any, error) {
	if name != "product" && name != "content:product" {
		return []map[string]any{}, nil
	}
	out := products{}
	for _, item := range rows {
		var variants []struct {
			Options map[string]string `json:"options"`
		}
		if s, ok := item["variants"].(string); ok {
			if err := json.Unmarshal([]byte(s), &variants); err != nil {
				return nil, err
			}
		}
		keep := true
		for key, value := range filters {
			if !strings.HasPrefix(key, "option.") || value == "" {
				continue
			}
			found := false
			for _, v := range variants {
				if v.Options[strings.TrimPrefix(key, "option.")] == value {
					found = true
					break
				}
			}
			if !found {
				keep = false
				break
			}
		}
		if keep {
			out = append(out, item)
		}
	}
	return out, nil
}

// 从真实实体回读的属性标签构建离线目录筛选；线上使用相同provider契约。
func (rows products) CollectionFilterOptions(_ context.Context, name, projectID string) (source.CollectionFilterOptions, error) {
	out := source.CollectionFilterOptions{}
	groups := map[string]*source.CollectionFilterAttributeGroup{}
	seen := map[string]bool{}
	for _, row := range rows {
		var options []struct {
			Key    string `json:"key"`
			Name   string `json:"name"`
			Values []struct {
				Key   string `json:"key"`
				Label string `json:"label"`
			} `json:"values"`
		}
		raw, _ := row["options"].(string)
		if raw == "" {
			continue
		}
		if e := json.Unmarshal([]byte(raw), &options); e != nil {
			return out, e
		}
		for _, option := range options {
			g := groups[option.Key]
			if g == nil {
				g = &source.CollectionFilterAttributeGroup{Key: option.Key, Name: option.Name}
				groups[option.Key] = g
			}
			for _, v := range option.Values {
				k := option.Key + ":" + v.Key
				if !seen[k] {
					g.Values = append(g.Values, source.CollectionFilterChoice{ID: v.Key, Key: v.Key, Name: v.Label, Slug: v.Key})
					seen[k] = true
				}
			}
		}
	}
	keys := []string{}
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		out.Attributes = append(out.Attributes, *groups[key])
	}
	return out, nil
}

type entry struct{ Key, File, Slug string }
type manifest struct {
	Entries []entry
	Actions map[string]string
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func load(name string, v any) { raw, e := os.ReadFile(name); check(e); check(json.Unmarshal(raw, v)) }
func main() {
	if len(os.Args) != 2 {
		panic("需要工作目录")
	}
	work := os.Args[1]
	dir := filepath.Join(work, ".verify")
	check(upload.Init(upload.Config{DefaultProvider: "local", LocalDir: dir, BaseURL: "https://media.example.test"}))
	set, e := templates.NewEmbeddedComponentSet()
	check(e)
	var m manifest
	load(filepath.Join(dir, "manifest.json"), &m)
	var theme builder.ThemeSettings
	load(filepath.Join(dir, "theme.conf"), &theme)
	check(builder.ValidateThemeSettings(&theme))
	var pack struct {
		Products []map[string]any `json:"products"`
	}
	load(filepath.Join(work, "theme.json"), &pack)
	rows := products(pack.Products)
	for _, item := range rows {
		slug := item["slug"].(string)
		var data fields
		load(filepath.Join(dir, slug+".fields"), &data)
		for k, v := range data {
			item[strings.TrimPrefix(k, "product.")] = v
		}
		item["url"] = "/products/" + slug
	}
	base := append(pipeline.ClientAssetOptions(), builder.WithComponentSet(set), builder.WithCompileMode(builder.CompileModePublish), builder.WithThemeSettings(&theme), builder.WithCollectionResolver(rows), builder.WithProjectID("00000000-0000-0000-0000-000000000001"), builder.WithLanguage("zh-CN"), builder.WithPublishedActionPaths(func(id string) (string, error) {
		if path, ok := m.Actions[id]; ok {
			return path, nil
		}
		return "", fmt.Errorf("未知动作页面 %s", id)
	}, nil), builder.WithRenderAttachment(func(rc *core.RenderContext) {
		commerceport.SetCheckout(rc, commerceport.CheckoutInput{Countries: []commerceport.CheckoutCountry{{Code: "US", Label: "United States"}}, DefaultCountry: "US"})
	}))
	for _, entry := range m.Entries {
		raw, e := os.ReadFile(filepath.Join(dir, "documents", entry.File+".json"))
		check(e)
		p, e := builder.ParsePage(raw)
		check(e)
		check(builder.ValidatePage(p))
		builder.EnsureRepeaterIDs(p)
		opts := append([]builder.CompileOption{}, base...)
		if entry.Slug != "" {
			var data fields
			load(filepath.Join(dir, entry.Slug+".fields"), &data)
			opts = append(opts, builder.WithContentResolver(data), builder.WithArchiveEntity("product", data["product.id"]))
		}
		c, e := builder.Compile(p, opts...)
		if e != nil {
			panic(entry.File + ": " + e.Error())
		}
		html, e := builder.RenderDocument(c)
		check(e)
		if strings.Contains(html, "待完善内容") {
			panic(entry.File + " 含待完善内容")
		}
		check(os.WriteFile(filepath.Join(dir, "compiled", entry.File+".html"), []byte(html), 0644))
	}
	fmt.Println("发布模式逐页编译通过", len(m.Entries))
}
