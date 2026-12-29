package orderhttp

import (
	"context"
	"strings"

	"go_wp/internal/middleware/builtin"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	orderservice "go_wp/internal/module/order/service"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/utils/money"
	"go_wp/pkg/web"
)

type orderImportService interface {
	PreviewOrderImportAttachment(ctx context.Context, projectID, orderMode string,
		attachmentID int64, variants []orderdto.OrderImportVariantOption) (*orderdto.OrderImportPreviewResp, error)
	CommitOrderImport(ctx context.Context, req *orderdto.OrderImportCommitReq) (*orderdto.OrderImportPreviewResp, error)
}

type orderImportHandle struct {
	svc      orderImportService
	projects projectcontract.ProjectLister
	catalog  productcontract.ProductService
}

// OrderImportForm 渲染订单 Excel 导入第一步抽屉。
func (h *orderImportHandle) OrderImportForm(c *web.Ctx) (any, error) {
	query, err := binding.Query[orderdto.OrderImportFormQuery](c)
	if err != nil {
		return nil, err
	}
	projects, err := h.projects.List(c.Context())
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(query.Project, projects)
	return &orderdto.OrderImportFormResp{
		Projects:        projects,
		SelectedProject: selected,
		OrderMode:       orderdto.OrderImportModeSelf,
		MaxFileSizeMB:   orderservice.MaxOrderImportFileBytes >> 20,
	}, nil
}

// OrderImportTemplate 下载标准多工作表订单导入模板（.xlsx）。
func (h *orderImportHandle) OrderImportTemplate(_ *web.Ctx) (web.Result, error) {
	body, err := orderservice.OrderImportTemplateXLSX()
	if err != nil {
		return nil, err
	}
	return web.Attachment(
		"order-import-template.xlsx",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		body,
	), nil
}

// OrderImportPreview 从媒体库读取已入库的 .xlsx / .csv 表格附件，解析并返回核对预览片段。
func (h *orderImportHandle) OrderImportPreview(c *web.Ctx) (any, error) {
	query, err := binding.Query[orderdto.OrderImportPreviewQuery](c)
	if err != nil {
		return nil, err
	}
	attachmentID := query.FirstAttachmentID()
	if attachmentID == 0 {
		return nil, orderenums.Err(orderenums.ErrImportFile)
	}

	ctx := c.Context()
	projectID := strings.TrimSpace(query.ProjectID)
	if projectID == "" && h.projects != nil {
		projects, perr := h.projects.List(ctx)
		if perr != nil {
			return nil, perr
		}
		projectID = projectcontract.PickSelected("", projects)
	}
	if projectID == "" {
		return nil, orderenums.Err(orderenums.ErrProjectRequired)
	}

	variants, err := h.loadProjectVariants(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return h.svc.PreviewOrderImportAttachment(ctx, projectID, query.OrderMode, attachmentID, variants)
}

// OrderImportCommit 接收确认后的导入订单 JSON 清单，整批单事务建单并返回结果片段。
func (h *orderImportHandle) OrderImportCommit(c *web.Ctx) (any, error) {
	req, err := binding.JSON[orderdto.OrderImportCommitReq](c)
	if err != nil {
		return nil, err
	}
	req.IPAddress = c.ClientIP()
	req.UserAgent = c.Request().UserAgent()
	req.CreateBy = builtin.CurrentUserID(c)
	return h.svc.CommitOrderImport(c.Context(), req)
}

func (h *orderImportHandle) loadProjectVariants(ctx context.Context, projectID string) ([]orderdto.OrderImportVariantOption, error) {
	if h.catalog == nil || projectID == "" {
		return nil, nil
	}
	opts, err := h.catalog.ListVariantOptions(ctx, &productcontract.ListVariantOptionReq{ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	if len(opts) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(opts))
	for _, o := range opts {
		if o != nil && o.VariantID != "" {
			ids = append(ids, o.VariantID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	snaps, err := h.catalog.VariantSnapshots(ctx, ids, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]orderdto.OrderImportVariantOption, 0, len(snaps))
	for _, sn := range snaps {
		if sn == nil || !sn.Enabled {
			continue
		}
		out = append(out, orderdto.OrderImportVariantOption{
			VariantID:    sn.VariantID,
			ProductID:    sn.ProductID,
			SKU:          sn.SKU,
			ProductName:  sn.ProductName,
			VariantLabel: sn.VariantLabel,
			PriceCents:   sn.Price,
			PriceText:    money.FormatCentsFixed(sn.Price),
		})
	}
	return out, nil
}
