package contenttemplateservice

import (
	"context"
	"strings"
	"testing"

	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

type skeletonFieldSource struct {
	entityType string
	fields     []string
}

func (s skeletonFieldSource) EntityType() string       { return s.entityType }
func (s skeletonFieldSource) FieldWhitelist() []string { return s.fields }
func (s skeletonFieldSource) ResolverFor(context.Context, string) (core.ContentResolver, error) {
	return nil, nil
}

func TestPresetRequestOfFromFieldsGeneratesSkeletonViaRegistry(t *testing.T) {
	req, err := PresetRequestOf(&contenttemplatedto.TemplateCreateFormReq{
		ProjectID:  "proj-1",
		Name:       "按字段生成",
		EntityType: "product",
		FromFields: true,
	})
	if err != nil {
		t.Fatalf("PresetRequestOf 失败: %v", err)
	}
	if !req.FromFields {
		t.Fatal("PresetRequestOf 应透传 FromFields=true")
	}

	reg := core.NewEntitySourceRegistry()
	_ = reg.Register(skeletonFieldSource{
		entityType: "product",
		fields:     []string{"name", "subtitle", "price", "defaultImage", "description", "attributes", "url"},
	})
	svc := &Service{registry: reg}
	fields := builder.InferSkeletonFields(req.EntityType, svc.registry.FieldWhitelist(req.EntityType))
	_, doc, err := builder.GenerateSkeleton(req.EntityType, fields)
	if err != nil || !json.Valid(doc) {
		t.Fatalf("GenerateSkeleton 失败: %v", err)
	}
	s := string(doc)
	for _, want := range []string{`"product.name"`, `"product.defaultImage"`, `"product.attributes"`, `"core.table"`} {
		if !strings.Contains(s, want) {
			t.Fatalf("生成骨架缺少 %s: %s", want, s)
		}
	}
}
