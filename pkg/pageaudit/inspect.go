package pageaudit

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"go_wp/pkg/seo/compliance"
	"golang.org/x/net/html"
)

var (
	ErrInput  = errors.New("检测页面或路径无效")
	component = regexp.MustCompile(`^sky-c-([A-Za-z0-9_-]{1,64})$`)
)

const (
	maxHTML   = 8 << 20
	maxIssues = 100
)

type inspection struct {
	ctx                                context.Context
	in                                 Input
	page, media                        *url.URL
	seen                               map[string]bool
	report                             Report
	lang, title, viewport, description bool
	headings                           int
}

// Inspect 只检查本次构建的 HTML 和本地资源，不执行脚本、不发起网络请求。
// 阻断问题通过报告返回。输入无效、检查中断时不签发结果。
func Inspect(ctx context.Context, in Input) (Report, error) {
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	if len(in.HTML) > maxHTML || len(bytes.TrimSpace(in.HTML)) == 0 {
		return Report{}, ErrInput
	}
	a := inspection{ctx: ctx, in: in, seen: make(map[string]bool), report: Report{Passed: true, HTMLBytes: len(in.HTML), Issues: []Issue{}}}
	if err := a.prepare(); err != nil {
		return Report{}, err
	}
	root, err := html.Parse(bytes.NewReader(in.HTML))
	if err != nil {
		return Report{}, err
	}
	if err := a.walk(root, ""); err != nil {
		return Report{}, err
	}
	a.check(a.lang, Issue{Category: "accessibility", Kind: "lang"})
	a.check(a.title, Issue{Category: "seo", Kind: "title"})
	a.check(a.description, Issue{Category: "seo", Kind: "description"})
	a.check(a.headings == 1, Issue{Category: "seo", Kind: "heading", Value: float64(a.headings)})
	a.check(a.viewport, Issue{Category: "best-practices", Kind: "viewport"})
	total := int64(len(in.HTML)) + a.report.ResourceBytes
	a.check(total <= 2<<20, Issue{Category: "performance", Kind: "payload", Value: float64(total)})
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	score, issues := compliance.InspectGEODocument(root)
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	a.report.GEO = score
	a.report.Checks++
	for _, issue := range issues {
		a.issue(Issue{Category: "geo", Kind: issue.Kind, NodeID: issue.NodeID})
	}
	return a.report, nil
}

func (a *inspection) check(ok bool, issue Issue) {
	a.report.Checks++
	if !ok {
		a.issue(issue)
	}
}

func (a *inspection) issue(issue Issue) {
	r := &a.report
	if len(r.Issues) < maxIssues {
		r.Issues = append(r.Issues, issue)
	} else if issue.Blocking && r.Passed {
		// 即使建议已占满上限，也要返回首个阻断原因。
		r.Issues[maxIssues-1] = issue
	}
	if issue.Blocking {
		r.Passed = false
	}
}

func attribute(n *html.Node, key string) (string, bool) {
	for _, attr := range n.Attr {
		if attr.Key == key {
			return strings.TrimSpace(attr.Val), true
		}
	}
	return "", false
}

func (a *inspection) walk(n *html.Node, id string) error {
	if err := a.ctx.Err(); err != nil {
		return err
	}
	if n.Type == html.ElementNode {
		if n.Data == "template" || n.Data == "noscript" {
			return nil
		}
		class, _ := attribute(n, "class")
		for name := range strings.FieldsSeq(class) {
			if match := component.FindStringSubmatch(name); match != nil {
				id = match[1]
				break
			}
		}
		attr := func(key string) string { v, _ := attribute(n, key); return v }
		src := func(key string) {
			if value, ok := attribute(n, key); ok {
				a.resource(value, id)
			}
		}
		switch n.Data {
		case "html":
			a.lang = attr("lang") != ""
		case "title":
			if n.Parent.Data == "head" && n.FirstChild != nil && strings.TrimSpace(n.FirstChild.Data) != "" {
				a.title = true
			}
		case "meta":
			if attr("content") != "" {
				switch strings.ToLower(attr("name")) {
				case "viewport":
					a.viewport = true
				case "description":
					a.description = true
				}
			}
		case "h1":
			a.headings++
		case "script":
			if _, ok := attribute(n, "src"); ok {
				src("src")
				_, async := attribute(n, "async")
				_, deferred := attribute(n, "defer")
				a.check(async || deferred || strings.EqualFold(attr("type"), "module"), Issue{Category: "performance", Kind: "blocking", NodeID: id})
			}
		case "img", "source":
			if n.Data == "img" {
				_, alt := attribute(n, "alt")
				a.check(alt, Issue{Category: "accessibility", Kind: "alt", NodeID: id})
			}
			src("src")
			a.srcset(attr("srcset"), id)
		case "video":
			src("poster")
			src("src")
		case "audio", "track":
			src("src")
		case "link":
			for rel := range strings.FieldsSeq(strings.ToLower(attr("rel"))) {
				switch rel {
				case "icon", "apple-touch-icon":
					if attr("href") != "/favicon.ico" {
						src("href")
					}
				case "stylesheet", "preload", "modulepreload":
					src("href")
					a.srcset(attr("imagesrcset"), id)
				}
			}
		case "style":
			if n.FirstChild != nil {
				if err := a.stylesheet(n.FirstChild.Data, id); err != nil {
					return err
				}
			}
		}
		if css := attr("style"); css != "" {
			if err := a.stylesheet(css, id); err != nil {
				return err
			}
		}
	}
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if err := a.walk(child, id); err != nil {
			return err
		}
	}
	return nil
}
