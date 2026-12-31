package feature

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"go_wp/pkg/casbin"
)

// 使用真实PG、业务Service、路由、Jet、Casbin与CSRF；测试actor由服务器夹具注入，不冒充登录验收。
func TestGovernanceRealBrowser(t *testing.T) {
	if os.Getenv("GOWP_HTML_UI_BROWSER") != "1" {
		t.Skip("需GOWP_HTML_UI_BROWSER=1、独占PG及Chrome/Puppeteer")
	}
	e := newGovernanceHTTP(t)
	casbin.GetEnforcer().ClearPolicy()
	for _, path := range []string{"/admin/business-entities", "/admin/business-entities/detail"} {
		e.allow(t, path, "GET")
	}
	for _, path := range []string{"/admin/business-entities/create", "/admin/business-entities/status", "/admin/business-entities/members/save", "/admin/business-entities/bind-project", "/admin/business-entities/site-grants/save"} {
		e.allow(t, path, "POST")
	}
	server := httptest.NewServer(e.router)
	defer server.Close()
	dir := os.Getenv("GOWP_GOVERNANCE_SHOTS")
	if dir == "" {
		dir = t.TempDir()
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	script := `const assert=require('node:assert/strict');
const p=require(process.env.GOWP_PUPPETEER_MODULE||require('node:path').join(require('node:os').homedir(),'.dsh/profiles/desktop/node_modules/puppeteer-core'));
(async()=>{const browser=await p.launch({executablePath:process.env.GOWP_CHROME||'/usr/bin/google-chrome',headless:true,args:['--no-sandbox','--disable-gpu']});
try{for(const width of [1440,768,375]){const page=await browser.newPage();await page.setViewport({width,height:1000});const errors=[];page.on('pageerror',e=>errors.push(e.message));page.on('response',r=>{if(r.request().method()==='POST')console.log('post',r.status(),r.url())});page.setDefaultTimeout(10000);
let res=await page.goto(process.env.J_BASE+'/admin/business-entities',{waitUntil:'networkidle0'});assert.equal(res.status(),200);
assert.ok(await page.$('form[action="/admin/business-entities/create"]'));
await page.screenshot({path:process.env.J_SHOTS+'/index-'+width+'.png',fullPage:true});
await page.type('#be-code','browser-'+width);await page.type('#be-name','浏览器主体 '+width);await page.type('#be-reason','键盘创建');await page.focus('#be-reason');await page.keyboard.press('Tab');
const focused=await page.evaluate(()=>document.activeElement?.type);assert.equal(focused,'submit');
const createResponse=page.waitForResponse(r=>r.url().endsWith('/business-entities/create')&&r.request().method()==='POST');await page.keyboard.press('Enter');res=await createResponse;assert.equal(res.status(),200,await res.text());await page.waitForFunction(()=>!!document.querySelector('a[href*="/business-entities/detail?subjectId="]'));
const link=await page.evaluate(code=>{const row=Array.from(document.querySelectorAll('tr')).find(n=>n.textContent.includes(code));return row.querySelector('a[href*="/business-entities/detail?subjectId="]').href},'browser-'+width);await page.goto(link,{waitUntil:'networkidle0'});
await page.screenshot({path:process.env.J_SHOTS+'/detail-'+width+'.png',fullPage:true});
const form='form[action="/admin/business-entities/status"]';await page.$eval(form+' [name="expectedAuthRevision"]',n=>n.value='999');await page.type('#status-reason','409后保留输入');
const before=page.url();const response=page.waitForResponse(r=>r.url().endsWith('/business-entities/status')&&r.request().method()==='POST');await page.$eval(form+' button[type="submit"]',n=>n.click());res=await response;assert.equal(res.status(),409);
await page.waitForFunction(()=>!document.querySelector('form[action="/admin/business-entities/status"] button[type="submit"]').disabled);
assert.equal(await page.$eval('#status-reason',n=>n.value),'409后保留输入');assert.equal(page.url(),before);assert.equal(await page.$eval(form+' [name="expectedAuthRevision"]',n=>n.value),'999');
assert.ok(await page.$eval(form,n=>n.textContent.includes('409')||!!n.querySelector('[data-write-result]')));
await page.screenshot({path:process.env.J_SHOTS+'/conflict-'+width+'.png',fullPage:true});
const csrf=await page.evaluate(async()=>{const r=await fetch('/admin/business-entities/status',{method:'POST',headers:{'Content-Type':'application/x-www-form-urlencoded'},body:'enabled=false'});return r.status});assert.equal(csrf,403);
assert.equal(errors.length,0,errors.join(';'));console.log(JSON.stringify({width,create:200,conflict:409,csrf:403,inputPreserved:true,keyboard:true,url:page.url()}));await page.close();}}
finally{await browser.close()}})().catch(e=>{console.error(e);process.exit(1)});`
	file := filepath.Join(t.TempDir(), "governance.cjs")
	if err := os.WriteFile(file, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", file)
	cmd.Env = append(os.Environ(), "J_BASE="+server.URL, "J_SHOTS="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("真实浏览器失败: %v\n%s", err, out)
	}
	t.Logf("截图=%s\n%s", dir, out)
	var unchanged int64
	if err := e.db.Table("business_entities").Where("code LIKE ? AND auth_revision = 1 AND status = ?", "browser-%", "active").Count(&unchanged).Error; err != nil || unchanged != 3 {
		t.Fatalf("409发生业务修改 count=%d err=%v", unchanged, err)
	}
	var count int64
	if err := e.db.Table("business_entities").Where("code LIKE ?", "browser-%").Count(&count).Error; err != nil || count != 3 {
		t.Fatalf("真实创建回读 count=%d err=%v", count, err)
	}
}
