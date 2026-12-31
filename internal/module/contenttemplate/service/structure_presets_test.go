package contenttemplateservice

import (
	"fmt"
	"testing"

	"go_wp/internal/builder/extensions/presets"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	productservice "go_wp/internal/module/product/service"
	"go_wp/pkg/builder/source"
)

func TestStructurePresetRequestUsesAuthoritativeRoleAndDocument(t *testing.T) {
	options, err := presets.StructurePresetOptions()
	if err != nil || len(options) == 0 {
		t.Fatalf("目录不可用: %v", err)
	}
	reg := source.NewRegistry()
	if err := (&productservice.Service{}).RegisterEntityTypes(reg); err != nil {
		t.Fatal(err)
	}
	svc := &Service{registry: reg}
	for _, option := range options {
		form := contenttemplatedto.TemplateCreateFormReq{ProjectID: "project", Name: "示例模板", EntityType: option.Role}
		choice := fmt.Sprintf("%s@%d", option.Key, option.Version)
		if option.Role == "header" {
			form.HeaderPreset = choice
		} else {
			form.FooterPreset = choice
		}
		req, err := PresetRequestOf(&form)
		if err != nil {
			t.Fatalf("%s: %v", option.Key, err)
		}
		if _, err = svc.validateDocumentStrict(req.EntityType, req.DraftDocument); err != nil {
			t.Fatalf("%s: %v", option.Key, err)
		}
		form.EntityType = "article"
		if _, err := PresetRequestOf(&form); err == nil {
			t.Fatal("角色篡改未拒绝")
		}
		form.EntityType = option.Role
		form.FromFields = true
		if _, err := PresetRequestOf(&form); err == nil {
			t.Fatal("同时选择字段骨架未拒绝")
		}
		form.FromFields = false
		form.TemplateRole = "archive"
		if _, err := PresetRequestOf(&form); err == nil {
			t.Fatal("非detail角色未拒绝")
		}
	}
	for _, value := range []string{"unknown@1", options[0].Key + "@999", options[0].Key + "@0", "@1", "malformed"} {
		form := contenttemplatedto.TemplateCreateFormReq{ProjectID: "project", Name: "拒绝", EntityType: "header", HeaderPreset: value}
		if _, err := PresetRequestOf(&form); err == nil {
			t.Fatalf("非法来源未拒绝: %s", value)
		}
	}
	headers, footers, err := StructurePresetGroups()
	if err != nil || len(headers) == 0 || len(footers) == 0 {
		t.Fatalf("分组缺失 %v", err)
	}
	count := 0
	for _, group := range append(headers, footers...) {
		count += len(group.Presets)
	}
	if count != len(options) {
		t.Fatal("分组丢失真实变体")
	}
}
