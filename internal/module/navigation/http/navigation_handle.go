package navigationhttp

import (
	"errors"
	"go_wp/internal/middleware/builtin"
	l10ncontract "go_wp/internal/module/l10n/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationdto "go_wp/internal/module/navigation/dto"
	navigationenums "go_wp/internal/module/navigation/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"net/http"

	"go_wp/pkg/web"
)

type Handle struct {
	svc navigationcontract.NavigationService

	// 后台页面用：工程筛选、站点筛选、区块面板读口与编辑页的语种/槽位读口。
	projects projectcontract.ProjectLister
	sites    projectcontract.SiteReader
	blocks   BlockPanelPort
	l10n     l10ncontract.EditReader
}

func NewHandle(svc navigationcontract.NavigationService) *Handle {
	return &Handle{svc: svc}
}

// NewPageHandle 页面选择工程与站点后再取菜单和来源候选。
func NewPageHandle(svc navigationcontract.NavigationService, projects projectcontract.ProjectLister, sites projectcontract.SiteReader, blocks BlockPanelPort) *Handle {
	return &Handle{svc: svc, projects: projects, sites: sites, blocks: blocks}
}

func (h *Handle) Create(c *web.Ctx) error {
	// 普通界面提交是标准表单；「从来源批量加入」是另一个端点（CreateFromSource）。
	req, err := binding.Form[navigationdto.CreateReq](c)
	if err != nil {
		return err
	}

	_, err = h.svc.Create(c.Context(), req)
	if err != nil {
		return navigationFailure(c, err)
	}

	return nil
}

// Update 是导航项基本字段的编辑：标准表单，一份确定的输入协议。
// 换位走 /api/navigation/move，译文批量写走 /api/navigation/translations。
func (h *Handle) Update(c *web.Ctx) error {
	req, err := binding.Form[navigationdto.UpdateReq](c)
	if err != nil {
		return err
	}

	_, err = h.svc.Update(c.Context(), req)
	if err != nil {
		return navigationFailure(c, err)
	}

	return nil
}

// Move 是上移 / 下移：标准表单（id / dir / projectId）。
func (h *Handle) Move(c *web.Ctx) error {
	req, err := binding.Form[navigationdto.SwapMoveReq](c)
	if err != nil {
		return err
	}

	_, err = h.svc.SwapMove(c.Context(), req)
	if err != nil {
		return navigationFailure(c, err)
	}

	// 边界移动是合法结果（没有可交换的邻居），按钮在模板侧已按首末项禁用；
	// 成功只需公共提示，不另造结果模板或导航协议。
	return nil
}

func (h *Handle) Get(c *web.Ctx) (any, error) {
	req, err := binding.Query[navigationdto.GetReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.Get(c.Context(), req)
	if err != nil {
		return nil, navigationFailure(c, err)
	}
	return res, nil
}

func (h *Handle) List(c *web.Ctx) (any, error) {
	req, err := binding.Query[navigationdto.ListReq](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.List(c.Context(), req)
	if err != nil {
		return nil, navigationFailure(c, err)
	}
	return list, nil
}

func (h *Handle) Delete(c *web.Ctx) error {
	// 一个端点一种形状：单条用 id，批量是独立端点 DeleteBulk。
	// 单条分支用显式表单入口：字段与 DeleteReq 的 form tag 一一对应，形状由 binding 判。
	formReq, err := binding.Form[navigationdto.DeleteReq](c)
	if err != nil {
		return err
	}

	err = h.svc.Delete(c.Context(), formReq)
	if err != nil {
		return navigationFailure(c, err)
	}

	return nil
}

const navigationErrScene = "navigation"

func navigationFailure(c *web.Ctx, err error) error {
	// 只有无业务事实、无协议状态的故障才需要导航专属兜底。
	var explicit facing.Statused
	var limit *http.MaxBytesError
	if errors.As(err, &explicit) || errors.As(err, &limit) || facing.IsBusinessError(err) {
		return err
	}
	logger.Scene(navigationErrScene).With("user_id", builtin.CurrentUserID(c)).Error(err, "navigation 接口内部错误")
	return navigationenums.Err(navigationenums.InternalKey)
}
