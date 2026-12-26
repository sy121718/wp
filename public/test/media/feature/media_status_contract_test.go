package feature

import (
	"context"
	mediaenums "go_wp/internal/module/media/enums"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	mediadto "go_wp/internal/module/media/dto"
	mediahttp "go_wp/internal/module/media/inbound/http"
	mediamodel "go_wp/internal/module/media/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"gorm.io/gorm"
)

// 本文件钉住「状态码由 enums 声明、handler 只调 ErrorStatusAuto」这条契约的真实出口。
//
// 改造前 media_handle.go 每个失败分支各写一个状态码：Detail/Delete/References 一律 404，
// GenerateVariants/Download/DownloadBatch 一律 400，Upload 一律 500 —— 同一 scene 下
// 404/400/500 混着来，分类权在 handler 手里。现在这些分支都改调
// response.ErrorStatusAuto，状态取自 mediaenums.StatusOf，所以下面是**对外契约**的断言：
// 改动任何一个声明都会让这里红，这是有意的。

func newMediaStatusRouter(t *testing.T) (*web.Router, *gorm.DB) {
	t.Helper()
	db, svc := newMediaService(t)
	handle := mediahttp.NewHandle(svc)
	router := web.New(nil)
	view.InstallOnRouter(router)
	g := router.Group("/api/media").Scene("media").JSON()
	{
		// 逐条对齐 media_router.go 的 SetupMediaRoutes：这里去掉权限中间件（测试的
		// 关注点是状态码而不是授权），但**路径与 handler 必须一条不少** —— 漏注册
		// 会让请求打到 Gin 的 NoRoute，拿到一个看起来像业务 404 的「404 page not found」。
		g.GET("/detail", handle.Detail)
		g.POST("/delete", handle.Delete).JSON().OnSuccess(mediaenums.MsgSuccess)
		g.GET("/references", handle.References)
		g.GET("/download", handle.Download)
		g.GET("/download/batch", handle.DownloadBatch)
		g.POST("/variants/generate", handle.GenerateVariants).JSON().OnSuccess(mediaenums.MsgSuccess)
	}
	return router, db
}

// mediaStatusOf 解出响应体里的 code，与真实 HTTP 状态码一起返回。
func mediaStatusOf(t *testing.T, w *httptest.ResponseRecorder) (status int, code int, message string) {
	t.Helper()
	var payload struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &payload)
	return w.Code, payload.Code, payload.Message
}

// TestMediaNotFoundReturns404 附件不存在 → 404（而不是 400 或 500）。
func TestMediaNotFoundReturns404(t *testing.T) {
	router, _ := newMediaStatusRouter(t)
	const missing = "999999"

	cases := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"detail", http.MethodGet, "/api/media/detail?projectId=p1&id=" + missing, ""},
		{"delete", http.MethodPost, "/api/media/delete", `{"ids":["` + missing + `"]}`},
		{"references", http.MethodGet, "/api/media/references?id=" + missing, ""},
		{"download", http.MethodGet, "/api/media/download?id=" + missing, ""},
		{"variants", http.MethodPost, "/api/media/variants/generate", `{"id":` + missing + `}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			var req *http.Request
			if c.body == "" {
				req = httptest.NewRequest(c.method, c.path, nil)
			} else {
				req = httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
				req.Header.Set("Content-Type", "application/json")
			}
			router.ServeHTTP(w, req)

			status, code, message := mediaStatusOf(t, w)
			if status != http.StatusNotFound {
				t.Fatalf("%s 附件不存在应 404，实际 status=%d body=%s", c.name, status, w.Body.String())
			}
			if code != http.StatusNotFound {
				t.Errorf("%s 响应体 code 应与 HTTP 状态同值，实际 %d", c.name, code)
			}
			// 出口取词：缺词时给归口文案，不给裸 key、不给内部原文。
			if message == "" {
				t.Errorf("%s 不应是空 message", c.name)
			}
			if strings.Contains(message, "ErrAttMissing") {
				t.Errorf("%s 把裸 key 当 message 交给前端了：%q", c.name, message)
			}
			if strings.Contains(message, "SQLSTATE") || strings.Contains(message, "gorm") {
				t.Errorf("%s message 里带了内部原文：%q", c.name, message)
			}
		})
	}
}

// TestMediaDeleteReferencedReturns409 仍被引用的附件 → 409，不是 404。
//
// 这是本轮最容易回归的一条：pkg/web.ErrorStatus 的第二档会把「业务事实但无
// 状态」判成 400，所以 ErrAttachmentReferenced 必须在 enums 里显式声明 409。
func TestMediaDeleteReferencedReturns409(t *testing.T) {
	router, db := newMediaStatusRouter(t)

	attID := seedAttachment(t, db, nil, "ref-target.png", "image", "image/png")
	// 直接按附件表真实的版本字段写一处页面引用（extra_info->refs），
	// 走的是创建时同一条 JSON 形状，不做"近似"构造。
	added, aerr := mediamodel.NewAttachmentModel(db).AddRef(t.Context(), attID,
		mediamodel.AttachmentRef{Kind: "page", ID: "page-1", Title: "首页"})
	if aerr != nil {
		t.Fatalf("写入引用失败：%v", aerr)
	}
	if !added {
		t.Fatalf("写入引用失败：AddRef 没有落到 extra_info->refs")
	}

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/media/delete",
		strings.NewReader(`{"ids":["`+strconv.FormatUint(attID, 10)+`"]}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	status, code, message := mediaStatusOf(t, w)
	if status != http.StatusConflict {
		t.Fatalf("被引用的附件删除应 409，实际 status=%d body=%s", status, w.Body.String())
	}
	if code != http.StatusConflict {
		t.Errorf("响应体 code 应为 409，实际 %d", code)
	}
	if strings.Contains(message, "ErrAttInUse") {
		t.Errorf("把裸 key 当 message：%q", message)
	}
	// 附件仍在：409 是拒绝，不是半途删掉。
	var n int64
	if err := db.Model(&mediamodel.AttachmentEntity{}).Where("id = ?", attID).Count(&n).Error; err != nil {
		t.Fatalf("回查附件失败: %v", err)
	}
	if n != 1 {
		t.Errorf("409 之后附件应仍存在，实际 %d 行", n)
	}
}

// TestMediaParamErrorsStay400 参数不合法仍然是 400 —— 改造不能把这一类也带走。
func TestMediaParamErrorsStay400(t *testing.T) {
	router, _ := newMediaStatusRouter(t)

	cases := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"detail 缺 id", http.MethodGet, "/api/media/detail", ""},
		{"delete 缺 id", http.MethodPost, "/api/media/delete", `{"projectId":"p1"}`},
		{"references 非数字 id", http.MethodGet, "/api/media/references?id=abc", ""},
		{"download 空 ids", http.MethodGet, "/api/media/download/batch?ids=", ""},
		{"variants 缺 id", http.MethodPost, "/api/media/variants/generate", `{}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			var req *http.Request
			if c.body == "" {
				req = httptest.NewRequest(c.method, c.path, nil)
			} else {
				req = httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
				req.Header.Set("Content-Type", "application/json")
			}
			router.ServeHTTP(w, req)
			status, code, _ := mediaStatusOf(t, w)
			if status != http.StatusBadRequest {
				t.Fatalf("%s 应 400，实际 status=%d body=%s", c.name, status, w.Body.String())
			}
			if code != http.StatusBadRequest {
				t.Errorf("%s 响应体 code 应为 400，实际 %d", c.name, code)
			}
		})
	}
}

func TestMediaDeleteBatchAtomic(t *testing.T) {
	router, db := newMediaStatusRouter(t)
	first := seedAttachment(t, db, nil, "free.png", "image", "image/png")
	second := seedAttachment(t, db, nil, "used.png", "image", "image/png")
	am := mediamodel.NewAttachmentModel(db)
	ref := mediamodel.AttachmentRef{Kind: "presentation", ID: "other-site", Title: "private-reference-title"}
	if ok, err := am.AddRef(t.Context(), second, ref); err != nil || !ok {
		t.Fatalf("添加引用：%v", err)
	}
	ids := []uint64{first, second}
	checkActive := func(want int) {
		t.Helper()
		active, err := am.ListByIDs(t.Context(), ids)
		if err != nil || len(active) != want {
			t.Fatalf("应有 %d 条有效附件，实际 %d，错误 %v", want, len(active), err)
		}
	}
	post := func(want int) string {
		t.Helper()
		body := `{"ids":["` + strconv.FormatUint(first, 10) + `","` + strconv.FormatUint(second, 10) + `"]}`
		req := httptest.NewRequest(http.MethodPost, "/api/media/delete", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("删除应返回 %d，实际 %d %s", want, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	body := post(http.StatusConflict)
	var result struct {
		Data struct {
			Items []struct{ ID, Name, Message string }
		}
	}
	if err := json.Unmarshal([]byte(body), &result); err != nil || len(result.Data.Items) != 1 || result.Data.Items[0].ID != strconv.FormatUint(second, 10) || result.Data.Items[0].Message == "" || strings.Contains(body, ref.Title) {
		t.Fatalf("拒绝明细须定位到附件且不得泄漏引用：%s", body)
	}
	checkActive(2)
	for _, raw := range []string{`{"refs":{}}`, `{"refs":null}`, `["unexpected"]`} {
		if err := db.Exec("UPDATE sys_attachment SET extra_info = ?::jsonb WHERE id = ?", raw, second).Error; err != nil {
			t.Fatal(err)
		}
		post(http.StatusConflict)
		checkActive(2)
	}
	if err := db.Exec("UPDATE sys_attachment SET extra_info = '{}'::jsonb WHERE id = ?", second).Error; err != nil {
		t.Fatal(err)
	}
	// 触发器仅跳过第二条更新，模拟被数据库过滤后的影响行数不符。
	if err := db.Exec(`CREATE FUNCTION skip_used() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN IF OLD.file_name = 'used.png' THEN RETURN NULL; END IF; RETURN NEW; END $$`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TRIGGER skip_used BEFORE UPDATE OF status ON sys_attachment FOR EACH ROW EXECUTE FUNCTION skip_used()").Error; err != nil {
		t.Fatal(err)
	}
	post(http.StatusNotFound)
	checkActive(2)
	if err := db.Exec("DROP TRIGGER skip_used ON sys_attachment").Error; err != nil {
		t.Fatal(err)
	}
	post(http.StatusOK)
	checkActive(0)
	post(http.StatusNotFound)
	if n, err := am.AddRefBatch(t.Context(), ids, ref); err != nil || n != 0 {
		t.Fatalf("不得向已删除附件追加引用：%d %v", n, err)
	}
}

func TestMediaDeleteConcurrentReferences(t *testing.T) {
	db, svc := newMediaService(t)
	am := mediamodel.NewAttachmentModel(db)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for i := 0; i < 8; i++ {
		a := seedAttachment(t, db, nil, "a"+strconv.Itoa(i)+".png", "image", "image/png")
		b := seedAttachment(t, db, nil, "b"+strconv.Itoa(i)+".png", "image", "image/png")
		start := make(chan struct{})
		deleted := make(chan error, 1)
		go func() {
			<-start
			deleted <- svc.Delete(ctx, &mediadto.DeleteReq{IDs: []string{strconv.FormatUint(b, 10), strconv.FormatUint(a, 10)}})
		}()
		close(start)
		n, addErr := am.AddRefBatch(ctx, []uint64{a, b}, mediamodel.AttachmentRef{Kind: "page", ID: "page-1"})
		delErr := <-deleted
		rows, readErr := am.ListByIDs(ctx, []uint64{a, b})
		if addErr != nil || readErr != nil {
			t.Fatalf("引用写入或回查失败：%v %v", addErr, readErr)
		}
		if delErr == nil && n == 0 && len(rows) == 0 {
			continue
		}
		if web.ErrorStatus(delErr) == http.StatusConflict && n == 2 && len(rows) == 2 {
			continue
		}
		t.Fatalf("并发删除和引用必须互斥：新增引用 %d，剩余附件 %d，删除错误 %v", n, len(rows), delErr)
	}
}

func TestMediaDeleteMissingAndLargeID(t *testing.T) {
	router, db := newMediaStatusRouter(t)
	const largeID = "9007199254740993"
	id := seedAttachment(t, db, nil, "large.png", "image", "image/png")
	if err := db.Exec("UPDATE sys_attachment SET id = ? WHERE id = ?", largeID, id).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body   string
		status int
		active int64
	}{
		{`{"ids":["9007199254740993","9007199254740994"]}`, 404, 1},
		{`{"ids":["9007199254740993"]}`, 200, 0},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/media/delete", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		var active int64
		if err := db.Model(&mediamodel.AttachmentEntity{}).Where("id = ? AND status = 1", largeID).Count(&active).Error; err != nil || active != tc.active || w.Code != tc.status {
			t.Fatalf("删除大整数附件错误：%v 有效记录 %d 响应 %d %s", err, active, w.Code, w.Body.String())
		}
	}
}
