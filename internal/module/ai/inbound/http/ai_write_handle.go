package aihttp

import (
	"errors"
	"net/http"

	"go_wp/internal/middleware/builtin"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/facing"
	r "go_wp/pkg/response"
	"go_wp/pkg/web"
)

const aiErrScene = "ai"

// aiWriteResultTemplate 是「操作成功」结论片段。
const aiWriteResultTemplate = "admin/ai/components/ai_write_result.html"

// userID 取认证上下文里的操作人，读不到时为 0（由 service 按缺身份拒绝）。
func userID(c *web.Ctx) int64 {
	return int64(builtin.CurrentUserID(c))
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
	return http.StatusBadRequest
}

// aiWriteErr 保留原写端点错误语义：业务错误按声明表取状态码，其余交 response.ErrorStatus。
func aiWriteErr(err error) error {
	if err == nil {
		return nil
	}
	status := r.ErrorStatus(err)
	if fact, ok := facing.FactOf(err); ok && fact.Business {
		if declared := aienums.StatusOf(fact.Key); declared != 0 {
			status = declared
		}
	}
	return facing.WithStatus(err, status)
}
