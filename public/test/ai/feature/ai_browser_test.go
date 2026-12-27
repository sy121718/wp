package feature

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	json "go_wp/pkg/jsonx"
)

// 经正式授权的两个工作台入口模拟客户端，不给主请求注入额外权限或渲染回调。
func mockBrowser(t *testing.T, r http.Handler, q aidto.BrowserClaimReq, handle func(aidto.BrowserJobResp) ([]byte, error), run func()) (count int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	post := func(path string, v any) (*httptest.ResponseRecorder, error) {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/admin/ai/workbench/browser/"+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec, nil
	}
	done := make(chan error, 1)
	var jobs int
	poll := func() error {
		for ctx.Err() == nil {
			res, err := post("claim", q)
			if err != nil {
				return err
			}
			if res.Code == 409 && jobs > 0 || ctx.Err() != nil {
				break
			}
			if res.Code != 200 {
				return fmt.Errorf("领取任务 HTTP %d", res.Code)
			}
			var next struct{ Data aidto.BrowserJobResp }
			if err := json.Unmarshal(res.Body.Bytes(), &next); err != nil {
				return errors.New("任务解码失败")
			}
			if next.Data.Token == "" {
				continue
			}
			if len(next.Data.Token) != 64 {
				return errors.New("令牌长度不符合约定")
			}
			raw, renderErr := handle(next.Data)
			reply := aidto.BrowserResultReq{BrowserClaimReq: q, Token: next.Data.Token, OK: renderErr == nil, Result: raw}
			res, err = post("result", reply)
			if renderErr != nil {
				return renderErr
			}
			if err != nil {
				return err
			}
			if res.Code != 200 || !bytes.Contains(res.Body.Bytes(), []byte(`"accepted":true`)) {
				return fmt.Errorf("回传任务 HTTP %d", res.Code)
			}
			jobs++
			reply.Result = nil
			reply.OK = false
			if res, err = post("result", reply); err != nil || res.Code != 409 {
				return errors.New("未拒绝重复回传")
			}
		}
		return nil
	}
	go func() { done <- poll() }()
	defer func() {
		cancel()
		err := <-done
		count = jobs
		if err != nil {
			t.Errorf("浏览器任务未完成，已回传 %d 次，%v", jobs, err)
		}
	}()
	run()
	return
}
