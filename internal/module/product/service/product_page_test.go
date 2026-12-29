package productservice

import (
	"context"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	json "go_wp/pkg/jsonx"
)

type productPageProjectStub struct {
	projectcontract.ProjectWithSettings
	rows []projectdto.ProjectResp
	err  error
}

func (s productPageProjectStub) List(context.Context) ([]projectdto.ProjectResp, error) {
	return s.rows, s.err
}

func (productPageProjectStub) GetModuleSettings(context.Context, string, string) (json.RawMessage, error) {
	return nil, nil
}

func (s productPageProjectStub) ResolveProjectID(_ context.Context, id string) (string, error) {
	return id, s.err
}

type productPageWarehousePortStub struct {
	inventorycontract.ProductStockPort
	calls int
	err   error
}

func (s *productPageWarehousePortStub) ListWarehouses(context.Context, *inventorycontract.ListWarehouseReq) ([]*inventorycontract.WarehouseResp, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	return []*inventorycontract.WarehouseResp{}, nil
}

func (s *productPageWarehousePortStub) ListWarehouseSKUsByProject(context.Context, string, int) (map[string][]*inventorycontract.WarehouseSKUResp, error) {
	s.calls++
	return map[string][]*inventorycontract.WarehouseSKUResp{}, nil
}

type productPageTemplatePortStub struct {
	contenttemplatecontract.ContentTemplateService
	calls int
}

func (s *productPageTemplatePortStub) List(context.Context, *contenttemplatecontract.ListReq) ([]*contenttemplatecontract.TemplateResp, error) {
	s.calls++
	return []*contenttemplatecontract.TemplateResp{}, nil
}

func (s *productPageTemplatePortStub) ResolveTemplateScoped(context.Context, string, string) (*contenttemplatecontract.ResolvedTemplate, error) {
	s.calls++
	return nil, nil
}

func newProductPageReadModel(projects productPageProjectStub) (*Service, *productPageWarehousePortStub, *productPageTemplatePortStub) {
	wh := &productPageWarehousePortStub{}
	tpl := &productPageTemplatePortStub{}
	s := NewService(nil, projects, stubMasterDataChanges{}, nil)
	s.Link(ProductLinkDeps{Inventory: wh, Templates: tpl})
	return s, wh, tpl
}
