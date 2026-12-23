package presentationhttp

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"go_wp/internal/middleware/builtin"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/publish"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// SiteFormSubmittedTemplate 站点表单提交成功的结论片段：替换表单区域。
const SiteFormSubmittedTemplate = "fragments/site_form_submitted.html"

// SiteFormHandle 是站点表单提交的访客面处理器。
type SiteFormHandle struct {
	svc    presentationcontract.PresentationService
	pepper string
}

func NewSiteFormHandle(svc presentationcontract.PresentationService, pepper string) *SiteFormHandle {
	return &SiteFormHandle{svc: svc, pepper: pepper}
}

// Submit 绑定协议头和正文，字段声明由当前发布产物给出。
func (h *SiteFormHandle) Submit(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, honeypot, err := h.parseSubmit(c)
	if err != nil {
		pageview.FailParam(c, "presentation")
		return
	}
	if !honeypot {
		if serr := h.svc.SubmitSiteForm(c.Request().Context(), req, func(guard *publish.GuardMeta, entry string) bool {
			return builtin.GuardAllows(c, guard, entry)
		}); serr != nil {
			pageview.FailScene(c, "presentation", serr)
			return
		}
	}
	// 蜜罐命中同样返回成功片段，但不落库、不通知、不暴露拦截事实。
	pageview.RenderFragment(c, SiteFormSubmittedTemplate, nil)
}

// siteFormInboxPageResp 是表单收件后台页的渲染数据；
// presentation/dto 反向引用 contract 会成环（contract 已依赖 dto），因此留在控制器侧。
type siteFormInboxPageResp struct {
	Inbox *presentationcontract.SiteFormInbox
}

// FormInbox 按后台独立读权限展示表单收件，不缓存联系人资料。
func (h *Handle) FormInbox(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseQuery[presentationdto.SiteFormInboxQuery](c)
	if err != nil {
		pageview.FailParam(c, "presentation")
		return
	}
	inbox, err := h.svc.FormInbox(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, "presentation", err)
		return
	}
	pageview.RenderPage(c, "admin/page/form_inbox.html", &siteFormInboxPageResp{Inbox: inbox})
}

// FormInboxUpdateStatus 更新表单收件处理状态（已读 / 已处理 / 未读）。
func (h *Handle) FormInboxUpdateStatus(c *web.Ctx) {
	req, err := binding.ParseForm[presentationdto.SiteFormInboxStatusFormReq](c)
	if err != nil {
		pageview.FailParam(c, "presentation")
		return
	}
	if err := h.svc.UpdateFormSubmissionStatus(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, "presentation", err)
		return
	}
	pageview.SuccessWith(c, pageview.SuccessFact{Key: "formStUpdated", Fallback: "收件状态已更新"})
}

// FormInboxBulkStatus 批量更新站点表单收件处理状态。
func (h *Handle) FormInboxBulkStatus(c *web.Ctx) {
	req, err := binding.ParseForm[presentationdto.SiteFormInboxBulkStatusFormReq](c)
	if err != nil {
		pageview.FailParam(c, "presentation")
		return
	}
	if err := h.svc.BulkUpdateFormSubmissionStatus(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, "presentation", err)
		return
	}
	pageview.SuccessWith(c, pageview.SuccessFact{Key: "formStUpdated", Fallback: "收件状态已更新"})
}

// FormInboxBulkDelete 批量删除站点表单收件。
func (h *Handle) FormInboxBulkDelete(c *web.Ctx) {
	req, err := binding.ParseForm[presentationdto.SiteFormInboxBulkDeleteFormReq](c)
	if err != nil {
		pageview.FailParam(c, "presentation")
		return
	}
	if err := h.svc.BulkDeleteFormSubmissions(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, "presentation", err)
		return
	}
	pageview.SuccessWith(c, pageview.SuccessFact{Key: "MsgDeleteOk", Fallback: "已删除"})
}

// parseSubmit 保留表单编码的动态正文，只剥离协议键，不混入查询串。
func (h *SiteFormHandle) parseSubmit(c *web.Ctx) (*presentationdto.SiteFormSubmitReq, bool, error) {
	head, err := binding.ParseForm[presentationdto.SiteFormSubmitForm](c)
	if err != nil {
		return nil, false, err
	}
	values := c.Request().PostForm
	if c.Request().MultipartForm != nil {
		values = c.Request().MultipartForm.Value
	}
	fields, err := collectSiteFormFields(values)
	if err != nil {
		return nil, false, err
	}
	req := &presentationdto.SiteFormSubmitReq{ProjectID: head.Project, PagePath: head.Page,
		Contract: head.Contract, IPHash: h.hashIP(c.ClientIP()), Fields: fields}
	applySiteFormScope(c, req)
	return req, strings.TrimSpace(head.Honeypot) != "", nil
}

func applySiteFormScope(c *web.Ctx, req *presentationdto.SiteFormSubmitReq) {
	if trustedProjectID, trustedSiteID, trustedDomain, _, ok := builtin.SiteScopeFromCtx(c); ok {
		if trustedProjectID != "" {
			req.ProjectID = trustedProjectID
		}
		req.SourceSiteID = trustedSiteID
		req.SourceDomain = trustedDomain
	}
}

// collectSiteFormFields 只剥离协议键，其余动态字段原值交 service 按发布契约过滤。
func collectSiteFormFields(values map[string][]string) (map[string]string, error) {
	fields := make(map[string]string)
	for name, v := range values {
		switch name {
		case "project", "page_path", "_form", "_hp":
			if name != "_hp" && len(v) != 1 {
				return nil, errors.New("表单定位字段重复")
			}
		default:
			if len(v) > 0 {
				fields[name] = v[len(v)-1]
			}
		}
	}
	return fields, nil
}

// hashIP 与 analytics/comments 同口径：pepper + sha256，取前 16 字节 hex。
func (h *SiteFormHandle) hashIP(ip string) string {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(h.pepper + "\x00" + ip))
	return hex.EncodeToString(sum[:16])
}

// FormInboxExport 把当前筛选下的表单收件导出为 CSV（列与组装在 service，控制器只做出口）。
func (h *Handle) FormInboxExport(c *web.Ctx) {
	req, err := binding.ParseQuery[presentationdto.SiteFormInboxQuery](c)
	if err != nil {
		pageview.FailParam(c, "presentation")
		return
	}
	data, err := h.svc.FormInboxExport(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, "presentation", err)
		return
	}
	c.SetHeader("Cache-Control", "no-store")
	c.SetHeader("Content-Disposition", "attachment; filename=form-inbox.csv")
	c.Bytes(http.StatusOK, "text/csv; charset=utf-8", data)
}
