package lighthouse

import (
	"math"
	"net/url"
	"strings"

	auditresult "go_wp/pkg/lighthouse/result"
	"golang.org/x/net/html"
)

// 绘制证据与改进建议分开，达标时也可查看。尺寸来自本次模拟中的元素框。
func (l *locator) paint(audits map[string]audit, requests []row) (row, *auditresult.LCPElement) {
	for _, id := range []string{"lcp-breakdown-insight", "lcp-discovery-insight", "largest-contentful-paint-element"} {
		for _, r := range audits[id].rows() {
			node, ok := r["node"].(row)
			if !ok {
				node = r
			}
			if text(node, "type") != "node" && text(node, "path") == "" && text(node, "selector") == "" && text(node, "snippet") == "" {
				continue
			}
			target, name := l.locate(r)
			rect, _ := node["boundingRect"].(row)
			el := &auditresult.LCPElement{NodeID: target}
			if w, h := number(rect, "width"), number(rect, "height"); w > 0 && h > 0 && w < 1e6 && h < 1e6 {
				el.Width, el.Height = int(math.Round(w)), int(math.Round(h))
			}
			el.Resource, el.TransferBytes = l.paintImage(node, audits["image-delivery-insight"], requests)
			if target != "" || name != "" || el.Width != 0 || el.Resource != "" {
				return r, el
			}
		}
	}
	return nil, nil
}

// 含响应式候选时 src 可能只是回退图。只关联同一个元素和唯一的成功请求，查询串仅在内存中比对。
func (l *locator) paintImage(node row, images audit, requests []row) (string, int) {
	candidates := map[string]bool{}
	add := func(raw string) {
		if raw == "" || l.base == nil {
			return
		}
		u, err := url.Parse(raw)
		if err != nil {
			return
		}
		u = l.base.ResolveReference(u)
		u.Fragment = ""
		candidates[u.String()] = true
	}
	for _, r := range images.rows() {
		n, _ := r["node"].(row)
		if id := text(node, "lhId"); id != "" && id == text(n, "lhId") {
			add(text(r, "url"))
		}
	}
	if len(candidates) == 0 {
		img := l.byPath(text(node, "path"))
		if img == nil || img.Data != "img" {
			return "", 0
		}
		sources := func(n *html.Node) {
			for _, attr := range n.Attr {
				switch attr.Key {
				case "src":
					add(attr.Val)
				case "srcset":
					for part := range strings.SplitSeq(attr.Val, ",") {
						if fields := strings.Fields(part); len(fields) > 0 {
							add(fields[0])
						}
					}
				}
			}
		}
		sources(img)
		if img.Parent != nil && img.Parent.Data == "picture" {
			for n := img.Parent.FirstChild; n != nil; n = n.NextSibling {
				if n.Data == "source" {
					sources(n)
				}
			}
		}
	}
	var match row
	for _, req := range requests {
		if !candidates[text(req, "url")] || text(req, "resourceType") != "Image" || req["finished"] != true ||
			number(req, "statusCode") < 200 || number(req, "statusCode") >= 300 || req["experimentalFromMainFrame"] == false || text(req, "sessionTargetType") == "iframe" {
			continue
		}
		if match != nil {
			return "", 0
		}
		match = req
	}
	_, name := l.asset(text(match, "url"))
	size := number(match, "transferSize")
	if size < 0 || size > 1<<30 || size != math.Trunc(size) {
		return name, 0
	}
	return name, int(size)
}
