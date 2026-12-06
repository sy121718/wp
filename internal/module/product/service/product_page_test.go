package productservice

import (
	"context"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
)

type productPageProjectStub struct {
	projectcontract.ProjectService
	rows []projectdto.ProjectResp
	err  error
}

func (s productPageProjectStub) List(context.Context) ([]projectdto.ProjectResp, error) {
	return s.rows, s.err
}

type productPageWarehousePortStub struct {
	inventorycontract.InventoryService
	calls int
	err   error
}

func (s *productPageWarehousePortStub) ListWarehouses(context.Context, *inventorycontract.ListWarehouseReq) ([]*inventorydto.WarehouseResp, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	return []*inventorydto.WarehouseResp{}, nil
}

func (s *productPageWarehousePortStub) ListWarehouseSKUsByProject(context.Context, string, int) (map[string][]*inventorydto.WarehouseSKUResp, error) {
	s.calls++
	return map[string][]*inventorydto.WarehouseSKUResp{}, nil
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
	s.Link(ProductLinkDeps{Inventories: wh, Templates: tpl})
	return s, wh, tpl
}
