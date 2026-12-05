package sysconfighttp

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	pageview "go_wp/pkg/view"
)

// UIKitPageTemplate 是开发用组件陈列页模板（T54-B）。
const UIKitPageTemplate = "admin/system/ui_kit"

// UIKitStreamPath 是陈列页的 SSE 演示端点（同页演示 sse-zone 控件）。
const UIKitStreamPath = "/admin/dev/ui-kit/stream"

const (
	// demoFrameCount 是演示流的帧数，最后帧为 100%。
	demoFrameCount = 5
	// demoFrameInterval 是帧间隔：足够看清进度条推进，又不拖住页面。
	demoFrameInterval = 250 * time.Millisecond
)

// UIKitPage 渲染组件陈列页：部件骨架、声明式微控件与 SSE 实时区各一组。
//
// 页面本身不做任何写操作，只演示模板契约与前端行为，因此不需要 service。
func (h *AdminHandle) UIKitPage(c *gin.Context) {
	pageview.RenderPage(c, UIKitPageTemplate, &sysconfigdto.UIKitPageResp{StreamURL: UIKitStreamPath})
}

// UIKitStream 是演示用 SSE：推 5 帧进度后关闭连接。
//
// 用固定帧序而不是真实任务，是因为陈列页要验证的是「帧格式 + 前端写入策略」，
// 接真实队列会让页面在空队列时无帧可看。
func (h *AdminHandle) UIKitStream(c *gin.Context) {
	streamDemoSSE(c.Writer, c.Request)
}

// streamDemoSSE 按 SSE 协议推送演示帧。
//
// 入参用 gin.ResponseWriter + *http.Request 而不是 *gin.Context：这条流只写响应、
// 不解析请求，把上下文收窄到真正用到的两个事实。
func streamDemoSSE(w gin.ResponseWriter, r *http.Request) {
	header := w.Header()
	header.Set("Content-Type", "text/event-stream; charset=utf-8")
	header.Set("Cache-Control", "no-cache")
	header.Set("Connection", "keep-alive")
	header.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	w.Flush()

	for frame := 1; frame <= demoFrameCount; frame++ {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(demoFrameInterval):
		}
		// label 是技术性帧计数，不是界面文案，故不做取词：由 sse-zone 原样写入标签元素。
		payload := fmt.Sprintf(`{"percent":%d,"label":"frame %d/%d"}`, frame*100/demoFrameCount, frame, demoFrameCount)
		if _, err := w.Write([]byte("event: progress\ndata: " + payload + "\n\n")); err != nil {
			return
		}
		w.Flush()
	}
}
