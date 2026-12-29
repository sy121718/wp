package lighthouse

import (
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"
)

const validReport = `{
  "configSettings":{"formFactor":"mobile"},
  "finalDisplayedUrl":"http://audit.localhost/shop/",
  "categories":{"performance":{"score":0.895}},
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
	if err != nil || r.Score != 90 || r.Metrics != (Metrics{1122.25, 2450, 0, 0, 2200}) || r.Incomplete || len(r.Issues) != 0 {
		t.Fatalf("评分、指标或空建议错误 %+v %v", r, err)
	}
	for _, tc := range []struct{ from, to string }{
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
	if len(r.Issues) == 0 || r.Issues[0] != (Issue{"image", "product_1", "phone.webp", 550000}) {
		t.Fatalf("影响排序错误 %+v", r.Issues)
	}
	want := map[Issue]bool{
		{"lcp", "product_1", "main.jpg", 3600}: true,
		{"layout", "shift", "", 0.25}:          true,
		{"image", "tiny", "shared.png", 18000}: true,
		{"image", "", "shared.png", 12000}:     true,
		{"blocking", "", "app.css", 50}:        true,
		{"javascript", "", "app.js", 9000}:     true,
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
