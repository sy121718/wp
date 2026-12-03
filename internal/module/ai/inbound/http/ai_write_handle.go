package aihttp

import (
	"errors"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/facing"
	r "go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

const aiErrScene = "ai"

// aiWriteResultTemplate 是「操作成功」结论片段。
const aiWriteResultTemplate = "admin/ai/components/ai_write_result.html"

// userID 取认证上下文里的操作人，读不到时为 0（由 service 按缺身份拒绝）。
func userID(c *gin.Context) int64 {
	return int64(builtin.CurrentUserID(c))
}

// aiErrExit 是 ai 域唯一的 JSON 失败出口：业务错误按声明里的状态码写真实状态，
// 非业务错误归口成 500 且不把内部原文交给前端。
func aiErrExit(c *gin.Context, err error) {
	pageview.FailScene(c, aiErrScene, aiErrFact(err))
}

// aiErrFact 把任意错误归一成「带声明状态的可出口错误」。
//
// 走 facing.FactOf 而不是自己判 key 形状：FactOf 认的不只是 `enums.Err(key)` 造出来的
// 错误，还包括 Source 接口，service 与 casbin 那类带自己 Fact 的错误也能原样透出。
func aiErrFact(err error) error {
	if err == nil {
		return aienums.Err(aienums.ErrInternal)
	}
	fact, ok := facing.FactOf(err)
	if !ok || fact.Key == "" {
		// 不是业务声明：出口会给 500 与归口文案，原文只进日志。
		return err
	}
	return facing.WithStatus(errors.New(fact.Key), aiErrStatus(fact.Key))
}

// aiErrStatus 取声明里的状态码；未登记时按 400 —— 能走到业务出口的错误至少说明请求有问题。
func aiErrStatus(key string) int {
	if status := aienums.StatusOf(key); status != 0 {
		return status
	}
	return 400
}

// aiPageFail 用于页面 GET 失败：与 aiErrExit 同一条出口。
//
// 声明状态（如 404 的会话不存在）按 StatusOf 输出；不用固定 500 的页面失败器，
// 否则带声明的页面失败会被压成 500。
func aiPageFail(c *gin.Context, err error) {
	aiErrExit(c, err)
}

// aiWriteBadInput 把原生 binder 的失败交给统一失败出口：状态 400，文案由 Jet 取词。
func aiWriteBadInput(c *gin.Context) {
	aiWriteFail(c, aienums.Err(aienums.ErrInvalidParam))
}

// aiWriteFail 是 ai 写端点的 HTML 失败出口：状态码取错误声明表（与 JSON 出口同源），
// 文案由失败模板取词。非业务错误仍由 response.ErrorStatus 归口成 500。
func aiWriteFail(c *gin.Context, err error) {
	status := r.ErrorStatus(err)
	if fact, ok := facing.FactOf(err); ok && fact.Business {
		if declared := aienums.StatusOf(fact.Key); declared != 0 {
			status = declared
		}
	}
	pageview.FailStatus(c, status, aiErrScene, err)
}

// aiWriteResult 渲染一条操作结论片段；句子只在 Jet 里按词条取。
func aiWriteResult(c *gin.Context, key string) {
	pageview.RenderFragment(c, aiWriteResultTemplate, map[string]any{"Key": key})
}
