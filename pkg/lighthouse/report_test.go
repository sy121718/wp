package lighthouse

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"
)

const validReport = `{
  "configSettings":{"formFactor":"mobile"},
  "finalDisplayedUrl":"http://audit.localhost/shop/",
  "categories":{"performance":{"score":0.895},"accessibility":{"score":1},"best-practices":{"score":1},"seo":{"score":1}},
  "audits":{
    "first-contentful-paint":{"numericValue":1122.25,"numericUnit":"millisecond"},
    "largest-contentful-paint":{"numericValue":2450},
    "total-blocking-time":{"numericValue":0},
    "cumulative-layout-shift":{"numericValue":0,"numericUnit":"unitless"},
    "speed-index":{"numericValue":2200},
    "network-requests":{"score":1,"details":{"type":"table","items":[{"url":"http://audit.localhost/shop/","resourceType":"Document","statusCode":200,"finished":true,"sessionTargetType":"page","experimentalFromMainFrame":true}]}}
  }
}`

func TestParseRequiredReadings(t *testing.T) {
	r, err := Parse([]byte(validReport), nil)
	if err != nil || r.Scores["performance"] != 90 || r.Metrics != (Metrics{FCP: 1122.25, LCP: 2450, SI: 2200}) || r.Incomplete || len(r.Issues) != 0 {
		t.Fatalf("评分、指标或空建议错误 %+v %v", r, err)
	}
	for _, tc := range []struct{ from, to string }{
		{"seo", "other"}, {"accessibility", "other"}, {"best-practices", "other"},
		{`"seo":{"score":1}`, `"seo":{"score":null}`},
		{`"accessibility":{"score":1}`, `"accessibility":{"score":1.1}`},
		{`"best-practices":{"score":1}`, `"best-practices":{"score":-0.1}`},
		{"mobile", "desktop"}, {"formFactor", "other"}, {"network-requests", "missing"},
		{"Document", "Other"}, {`"experimentalFromMainFrame":true`, `"experimentalFromMainFrame":false`},
		{"0.895", "null"}, {"0.895", "1.2"}, {"0.895", "-0.1"}, {"0.895", `"0.1"`},
		{"1122.25", "null"}, {"1122.25", "-1"}, {"1122.25", "1e9999"}, {"1122.25", `"secret"`},
		{"millisecond", "second"}, {"largest-contentful-paint", "unrelated"},
		{`"audits":`, `"runtimeError":{"message":"secret"},"audits":`},
		{`"numericValue":2450`, `"scoreDisplayMode":"error","numericValue":2450`},
		{"{", "{" + "!secret"},
	} {
		raw := strings.Replace(validReport, tc.from, tc.to, 1)
		if _, err := Parse([]byte(raw), nil); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("损坏的报告应安全失败 %+v %v", tc, err)
		}
	}
}

func TestParseLocationsAndPrivacy(t *testing.T) {
	markup := `<!doctype html><html><head></head><body>
	<section class="sky-c-shell sky-section"><!-- 正式页面注释 -->文字
	<div class="sky-c-product_1 sky-image"><picture>
	<source srcset="/img/small.webp 320w, /img/phone.webp?key=private 640w">
	<img class="sky-image-media" src="/img/main.jpg?signature=private" alt="private"></picture></div>
	<div class="sky-c-shift"><h2>private</h2></div></section>
	<div class="sky-c-tiny"><img src="/shared.png"></div>
	<div class="sky-c-other"><img src="/shared.png"></div>
	</body></html>`
	raw := strings.Replace(validReport, "2450", "3600", 1)
	raw = strings.Replace(raw, `"numericValue":0,"numericUnit":"unitless"`, `"numericValue":0.3,"numericUnit":"unitless"`, 1)
	raw = strings.Replace(raw, `"audits":{`, `"audits":{
		"lcp-breakdown-insight":{"score":null,"details":{"items":[{"type":"table","items":[{"duration":100}]},{"type":"node","path":"1,HTML,1,BODY,0,SECTION,2,DIV,0,PICTURE,1,IMG","selector":"div.sky-c-shell > img","nodeLabel":"private"}]}},
		"cls-culprits-insight":{"score":0,"details":{"items":[{"type":"table","items":[{"node":{"type":"text","value":"total"},"score":0.3},{"node":{"type":"node","selector":"section.sky-c-shell > div.sky-c-shift > h2"},"score":0.25}]}]}},
		"image-delivery-insight":{"score":0,"details":{"items":[
			{"url":"http://audit.localhost/img/phone.webp?token=private#private","wastedBytes":550000,"subItems":{"items":[{"wastedBytes":22}]}},
			{"url":"/shared.png","wastedBytes":12000,"node":{"selector":"div.sky-c-private"}},
			{"url":"/shared.png","wastedBytes":18000,"node":{"snippet":"<img class=\"sky-c-tiny\" alt=\"private\">"}}
		]}},
		"render-blocking-insight":{"score":0,"details":{"items":[{"url":"https://private.example/private/app.css?private","wastedMs":50}]}},
		"cache-insight":{"score":0,"details":{"items":[{"url":"https://private.example/u/a%40private.example.jpg?private","wastedBytes":1024}]}},
		"unused-javascript":{"score":0,"details":{"items":[{"url":"/app.js?private","wastedBytes":9000}]}},
		"unminified-javascript":{"score":0,"details":{"items":[{"url":"/app.js?private","wastedBytes":8000}]}},
		"unused-css-rules":{"score":1,"details":{"items":[{"url":"/private.css","wastedBytes":123}]}},
	`, 1)
	r, err := Parse([]byte(raw), []byte(markup))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Issues) == 0 || r.Issues[0] != (Issue{Category: "performance", Kind: "image", NodeID: "product_1", Resource: "phone.webp", Value: 550000}) {
		t.Fatalf("影响排序错误 %+v", r.Issues)
	}
	want := map[Issue]bool{
		{Category: "performance", Kind: "lcp", NodeID: "product_1", Resource: "main.jpg", Value: 3600}: true,
		{Category: "performance", Kind: "layout", NodeID: "shift", Resource: "", Value: 0.25}:          true,
		{Category: "performance", Kind: "image", NodeID: "tiny", Resource: "shared.png", Value: 18000}: true,
		{Category: "performance", Kind: "image", NodeID: "", Resource: "shared.png", Value: 12000}:     true,
		{Category: "performance", Kind: "blocking", NodeID: "", Resource: "app.css", Value: 50}:        true,
		{Category: "performance", Kind: "javascript", NodeID: "", Resource: "app.js", Value: 9000}:     true,
	}
	for _, issue := range r.Issues {
		if issue.Kind == "cls" || issue.Kind == "javascript" && issue.Value != 9000 {
			t.Errorf("重复建议 %+v", issue)
		}
		delete(want, issue)
	}
	if len(want) > 0 {
		t.Errorf("缺少定位 %+v 实际 %+v", want, r.Issues)
	}
	data, err := json.Marshal(r)
	if err != nil || strings.Contains(string(data), "private") || strings.ContainsAny(string(data), "?<>") || !strings.Contains(string(data), `"nodeId":"product_1"`) {
		t.Fatalf("泄漏诊断内容或 JSON 协议错误 %s %v", data, err)
	}
}

func TestParseNetworkFailures(t *testing.T) {
	for _, tc := range []struct {
		item       string
		incomplete bool
	}{
		{`{"resourceType":"Image","url":"https://outside.example/a.jpg?secret","statusCode":-1,"finished":true}`, true},
		{`{"resourceType":"Image","url":"/missing.jpg","statusCode":404}`, true},
		{`{"resourceType":"Font","url":"/font.woff2","statusCode":0}`, true},
		{`{"resourceType":"Stylesheet","url":"/style.css","statusCode":403}`, true},
		{`{"resourceType":"Script","url":"/app.js","blockedReason":"other"}`, true},
		{`{"resourceType":"Document","url":"http://audit.localhost/shop/","statusCode":503}`, true},
		{`{"resourceType":"Document","sessionTargetType":"iframe","url":"/embed","statusCode":403}`, false},
		{`{"resourceType":"Image","url":"/favicon.ico","statusCode":404}`, false},
		{`{"resourceType":"Image","url":"data:image/gif;base64,secret","statusCode":0}`, false},
		{`{"resourceType":"Image","url":"blob:https://outside.example/secret","statusCode":0}`, false},
		{`{"resourceType":"Script","url":"/analytics/collect?secret","statusCode":403}`, false},
		{`{"resourceType":"XHR","url":"/missing","statusCode":404}`, false},
		{`{"resourceType":"Fetch","url":"/missing","statusCode":500}`, false},
		{`{"resourceType":"Script","url":"/assets/site.js","statusCode":304}`, false},
	} {
		raw := strings.Replace(validReport, `"items":[`, `"items":[`+tc.item+`,`, 1)
		r, err := Parse([]byte(raw), []byte(`<div class="sky-c-photo"><img src="https://outside.example/a.jpg"></div>`))
		if err != nil || r.Incomplete != tc.incomplete || (len(r.Issues) == 1) != tc.incomplete {
			t.Errorf("网络判断错 %s %+v %v", tc.item, r, err)
		}
		if tc.incomplete && len(r.Issues) == 1 && (r.Issues[0].Kind != "network" || r.Issues[0].Value < 0 || strings.Contains(r.Issues[0].Resource, "secret")) {
			t.Errorf("网络诊断错误 %+v", r)
		}
	}
}

func TestParseBackgroundAndRelativePaths(t *testing.T) {
	markup := `<section class="sky-c-banner"><div class="sky-bg-slide" style="background-image:url('../storage/bg.jpg')"></div><div data-bg="/storage/other.jpg"></div></section>`
	raw := strings.Replace(validReport, `"items":[`, `"items":[
		{"resourceType":"Image","url":"http://audit.localhost/storage/bg.jpg","statusCode":404},
		{"resourceType":"Image","url":"http://audit.localhost/storage/other.jpg","statusCode":404},
		{"resourceType":"Image","url":"https://another.example/storage/bg.jpg","statusCode":404},
	`, 1)
	r, err := Parse([]byte(raw), []byte(markup))
	if err != nil || !r.Incomplete || len(r.Issues) != 3 || r.Issues[0].NodeID != "banner" || r.Issues[1].NodeID != "banner" || r.Issues[2].NodeID != "" {
		t.Fatalf("背景图归属或跨域重名错误 %+v %v", r, err)
	}
}

func TestParseRanksActualMetricLoss(t *testing.T) {
	raw := strings.NewReplacer(
		`"numericValue":2450`, `"numericValue":4500,"score":0.4`,
		`"total-blocking-time":{"numericValue":0}`, `"total-blocking-time":{"numericValue":500,"score":0.6}`,
		`"numericValue":2200`, `"numericValue":7000,"score":0.3`,
	).Replace(validReport)
	r, err := Parse([]byte(raw), nil)
	if err != nil || len(r.Issues) != 3 || r.Issues[0].Kind != "lcp" || r.Issues[1].Kind != "tbt" || r.Issues[2].Kind != "si" {
		t.Fatalf("分项影响排序错误 %+v %v", r, err)
	}
}

func TestParseCategoryIssues(t *testing.T) {
	raw := strings.NewReplacer(
		`"seo":{"score":1}`, `"seo":{"score":0.825,"auditRefs":[{"id":"image-alt","weight":1},{"id":"link-text","weight":1},{"id":"robots-txt","weight":0},{"id":"structured-data","weight":0},{"id":"meta-description","weight":1}]},
		"other":{"score":0,"auditRefs":[{"id":"unrelated","weight":10}]}`,
		`"accessibility":{"score":1}`, `"accessibility":{"score":0.8,"auditRefs":[{"id":"image-alt","weight":10},{"id":"empty-heading","weight":0},{"id":"hidden-check","weight":0,"group":"hidden"}]}`,
		`"best-practices":{"score":1}`, `"best-practices":{"score":0,"auditRefs":[{"id":"errors-in-console","weight":1},{"id":"js-libraries","weight":0}]}`,
		`"audits":{`, `"audits":{
			"image-alt":{"score":0,"scoreDisplayMode":"binary","details":{"items":[{"node":{"selector":"div.sky-c-photo > img","snippet":"<img src=\"/media/hero.webp?private\">"}}]}},
			"empty-heading":{"score":0,"scoreDisplayMode":"binary","details":{"items":[{"node":{"selector":"h2.sky-c-subtitle"}}]}},
			"hidden-check":{"score":0,"scoreDisplayMode":"binary"},
			"link-text":{"score":0,"details":{"items":[{"href":"http://audit.localhost/shop/news?private","text":"private"}]}},
			"meta-description":{"score":0},
			"robots-txt":{"score":null,"scoreDisplayMode":"notApplicable"},
			"structured-data":{"score":null,"scoreDisplayMode":"manual"},
			"js-libraries":{"score":null,"scoreDisplayMode":"informative"},
			"unrelated":{"score":0},
			"errors-in-console":{"score":0,"details":{"items":[{"sourceLocation":{"url":"https://private.test/debug/app.js?private#private"},"description":"private"}]}},
		`,
	).Replace(validReport)
	html := []byte(`<div class="sky-c-photo"><img src="/media/hero.webp"></div><h2 class="sky-c-subtitle"></h2><a class="sky-c-anchor" href="news">private</a>`)
	r, err := Parse([]byte(raw), html)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(r.Scores, map[string]int{"performance": 90, "seo": 83, "accessibility": 80, "best-practices": 0}) {
		t.Fatalf("应直接使用官方分类分 %+v", r.Scores)
	}
	want := []Issue{
		{Category: "accessibility", Kind: "image-alt", NodeID: "photo", Resource: "hero.webp"},
		{Category: "accessibility", Kind: "empty-heading", NodeID: "subtitle"},
		{Category: "best-practices", Kind: "errors-in-console", Resource: "app.js"},
		{Category: "seo", Kind: "image-alt", NodeID: "photo", Resource: "hero.webp"},
		{Category: "seo", Kind: "link-text", NodeID: "anchor"},
		{Category: "seo", Kind: "meta-description"},
	}
	if !slices.Equal(r.Issues, want) {
		t.Fatalf("分类定位错误 %+v", r.Issues)
	}
	data, err := json.Marshal(r)
	if err != nil || strings.Contains(string(data), "private") || strings.Contains(string(data), `"score":`) || !strings.Contains(string(data), `"category":"seo"`) {
		t.Fatalf("分类诊断隐私或协议错误 %s %v", data, err)
	}
	for _, invalid := range []string{
		strings.Replace(raw, `"id":"link-text"`, `"id":"missing"`, 1),
		strings.Replace(raw, `"link-text"`, `"private?token"`, -1),
		strings.Replace(raw, `"meta-description":{"score":0}`, `"meta-description":{"score":null,"scoreDisplayMode":"error"}`, 1),
	} {
		if _, err := Parse([]byte(invalid), html); err == nil || strings.Contains(err.Error(), "private") {
			t.Errorf("异常检查应安全拒绝 %v", err)
		}
	}
}

func TestParseCategoryIssueLimits(t *testing.T) {
	var refs, checks []string
	for i := 0; i < 30; i++ {
		id := fmt.Sprintf("test-%d", i)
		refs = append(refs, fmt.Sprintf(`{"id":%q,"weight":%d}`, id, i))
		checks = append(checks, fmt.Sprintf(`%q:{"score":0,"details":{"items":[{"url":"/a.jpg"},{"url":"/b.jpg"},{"url":"/c.jpg"},{"url":"/d.jpg"},{"node":{"selector":"img.sky-c-main"}}]}}`, id))
	}
	raw := strings.Replace(validReport, `"seo":{"score":1}`, `"seo":{"score":0,"auditRefs":[`+strings.Join(refs, ",")+`]}`, 1)
	raw = strings.Replace(raw, `"audits":{`, `"audits":{`+strings.Join(checks, ",")+",", 1)
	r, err := Parse([]byte(raw), []byte(`<img class="sky-c-main">`))
	if err != nil || len(r.Issues) != maxCategoryIssues {
		t.Fatalf("建议应有上限 %+v %v", r, err)
	}
	for i, issue := range r.Issues {
		if issue.Kind != fmt.Sprintf("test-%d", 29-i) || issue.NodeID != "main" {
			t.Errorf("建议应先覆盖多种问题并优先定位节点 %+v", issue)
		}
	}
}

func TestLCPEvidenceWithoutWarning(t *testing.T) {
	markup := `<!doctype html><html><head></head><body><div class="sky-c-photo"><picture><source srcset="/mobile.webp?token=private 640w"><img src="/fallback.jpg"></picture></div></body></html>`
	s := strings.Replace(validReport, `"audits":{`, `"audits":{
	"lcp-breakdown-insight":{"details":{"items":[{"type":"node","path":"1,HTML,1,BODY,0,DIV,0,PICTURE,1,IMG","selector":"div.sky-c-photo > picture > img","boundingRect":{"width":412,"height":460},"nodeLabel":"private"}]}},
	`, 1)
	const hit = `{"url":"http://audit.localhost/mobile.webp?token=private","statusCode":200,"finished":true,"resourceType":"Image","transferSize":337694}`
	for _, tc := range []struct {
		requests, name string
		size           int
	}{
		{hit, "mobile.webp", 337694},
		{hit + "," + hit, "", 0},
		{strings.Replace(hit, "private", "other", 1), "", 0},
		{strings.Replace(hit, "200", "404", 1), "", 0},
	} {
		raw := strings.Replace(s, `"items":[{"url"`, `"items":[`+tc.requests+`,{"url"`, 1)
		report, err := Parse([]byte(raw), []byte(markup))
		el := report.LCPElement
		if err != nil || el == nil || el.NodeID != "photo" || el.Width != 412 || el.Height != 460 || el.TransferBytes != tc.size || el.Resource != tc.name || strings.Contains(fmt.Sprint(el), "private") {
			t.Fatalf("绘制证据错误 %+v %v", el, err)
		}
		if tc.size > 0 {
			if len(report.Issues) != 0 {
				t.Fatal("达标的 LCP 证据不应产生警告")
			}
			slow, err := Parse([]byte(strings.Replace(raw, "2450", "3600", 1)), []byte(markup))
			if err != nil || len(slow.Issues) != 1 || slow.Issues[0].Resource != tc.name {
				t.Fatalf("实测图片与整改建议不一致，%v %v", slow, err)
			}
		}
	}
}
