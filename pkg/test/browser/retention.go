package browser

import (
	"fmt"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/heapprofiler"
	"github.com/chromedp/cdproto/memory"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// Retention 只计浏览器目标回收后仍存活的资源，不含驱动侧的事件记录。
type Retention struct {
	HeapBytes, Nodes, Documents, Listeners int64
}

// SampleRetention 在调用方确认界面回到相同状态后采样。
func (s *Session) SampleRetention() (Retention, error) {
	if _, err := chromedp.Call(s.ctx, heapprofiler.CollectGarbage, cdp.Empty{}); err != nil {
		return Retention{}, err
	}
	dom, err := chromedp.Call(s.ctx, memory.GetDOMCounters, cdp.Empty{})
	if err != nil {
		return Retention{}, err
	}
	heap, err := chromedp.Call(s.ctx, runtime.GetHeapUsage, cdp.Empty{})
	if err != nil {
		return Retention{}, err
	}
	if heap.UsedSize <= 0 || dom.Nodes <= 0 || dom.Documents <= 0 {
		return Retention{}, fmt.Errorf("浏览器资源采样不完整：%+v / %v", dom, heap.UsedSize)
	}
	return Retention{int64(heap.UsedSize), dom.Nodes, dom.Documents, dom.JsEventListeners}, nil
}
