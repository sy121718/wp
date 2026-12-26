const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

const analysisKeys = ['seo_keyword_research','seo_content_gap','content_brief_writer','content_auditor','seo_serp_geo_analyzer','page_design','on_page_seo_checker'];
const {execFileSync} = require('node:child_process');
const dir = fs.mkdtempSync(path.join(require('node:os').tmpdir(), 'ai-skill-'));
let skillFields;
try {
    const file = path.join(dir, 'fields.html');
    execFileSync('go', ['test', '-count=1', './public/test/viewtest/templates', '-run', '^TestAISkillFieldsFixture$'], {
        cwd:path.resolve(__dirname, '../../../../..'), env:{...process.env, GOWP_AI_SKILL_FIXTURE:file}, stdio:'inherit'
    });
    skillFields = fs.readFileSync(file, 'utf8');
} finally {
    fs.rmSync(dir, {recursive:true, force:true});
}
const nativePage = `<!doctype html><meta charset="UTF-8"><meta name="csrf-token" content="test">
<section data-skill-run><a data-skill-chat href="/admin?tab=ai&project=p">工作台</a>
<form data-write method="post" action="/admin/ai/skills/run" data-write-target="result" data-write-swap="innerHTML">
<input type="hidden" name="project" value="p"><input type="hidden" name="params">
<select name="skill" data-wb-native><option value="">选择</option>
${[...analysisKeys,'knowledge_search'].map(key=>'<option value="'+key+'">'+key+'</option>').join('')}
<option value="blocked" disabled>停用</option></select>
<p data-skill-disabled></p><div data-skill-query><textarea data-skill-goal></textarea></div>
${skillFields}
<button type="submit" data-skill-submit disabled>运行</button>
<div data-write-status role="status"></div><div data-write-result data-skill-result tabindex="-1"></div></form></section>
<script src="/static/js/ui/admin-ui.bundle.min.js"></script>`;

const dashboard=fs.readFileSync(path.join(__dirname,'../../../admin/dashboard.html'),'utf8');
const resources=dashboard.slice(dashboard.indexOf('<dialog class="ai-wb-reader" data-wb-search-dialog'),dashboard.indexOf('<template data-wb-report-tools>'))
    .replace(/\{\{\s*t\("[^"]+",\s*"([^"]+)"\)\s*\}\}/g,'$1').replace(/\{\{[^}]*\}\}/g,'');
const fixture = `<!doctype html><html lang="zh-CN"><meta charset="UTF-8"><meta name="csrf-token" content="sample">
<div data-home-tabs data-tabs data-active-tab="ai" data-tasks-url="/tasks">
<div role="tablist"><button role="tab" data-home-tab="overview" aria-controls="overview">概览</button>
<button role="tab" data-home-tab="ai" aria-selected="true" aria-controls="ai">AI</button></div>
<section id="overview" data-home-panel="overview" hidden></section>
<section id="ai" data-home-panel="ai">
<button data-wb-new-task>新建</button><button data-wb-rail-toggle>会话</button>
<div data-wb-bootstrap-url="/bootstrap" data-wb-context-url="/context" data-wb-action-base="/actions"
     data-wb-stream-url="/stream" data-wb-import-url="/import" data-wb-file-export="/file-export" data-status-waiting_confirm="待确认" data-status-running="运行中"
     data-status-completed="完成" data-wb-label-retry="请核对">
<div data-wb-stage>
<div data-wb-task-detail><strong data-wb-task-goal></strong><span data-wb-task-state></span>
<button data-wb-refresh-task>刷新</button><span data-wb-task-note></span></div>
<div data-wb-turns></div>
${resources}
<button data-wb-search-open>联网检索</button>
<input type="file" data-wb-file-input>
<p data-wb-file-error hidden></p>
<select data-wb-project-select aria-label="工程"><option value="">全局</option></select>
<select data-wb-site-select aria-label="站点"><option value="">未指定站点</option></select>
<button data-wb-skill-open>内容技能</button>
<dialog data-wb-skill-dialog><div class="ai-wb-reader-body">${skillFields}</div>
<button data-wb-skill-close>返回</button><button data-wb-skill-clear>清空</button></dialog>
<p data-wb-skill-error hidden data-limit="正文过长" data-missing="技能不可用"></p>
<div data-wb-skill-edit hidden><button data-wb-skill-edit-btn>资料与示例</button></div>
<button data-wb-assist="standard">标准</button><button data-wb-assist="team">团队</button>
<div data-wb-attached></div><input data-wb-ctx-note><div data-wb-skill-list></div>
<button data-wb-manage="capabilities" data-drawer-open data-drawer-src="/capabilities">我能做什么</button>
<button data-wb-manage="memory" data-drawer-open data-drawer-src="/manage?panel=memory">记忆</button>
<button data-wb-manage="daily" data-drawer-open data-drawer-src="/manage?panel=daily">巡检</button>
<button data-wb-workflow="operations" data-wb-prompt="检查本周订单"><strong>经营巡检</strong></button>
<button data-wb-workflow="seo"><strong>SEO 与知识库</strong></button>
<button data-wb-workflow="reference"><strong>参考网页建站</strong></button>
<div data-wb-flow-editor hidden><strong data-wb-flow-caption></strong><button data-wb-example>示例</button><button data-wb-exit-flow>关闭</button></div>
<p data-wb-flow-error data-reference="缺少链接或截图" data-project="需要工程" hidden></p>
<div data-wb-cache-detail hidden><span data-wb-cache-hit></span><span data-wb-cache-miss></span><span data-wb-cache-empty>暂无统计</span></div>
<template data-wb-progress><details open><summary data-wb-progress-name></summary><ol></ol></details></template>
<template data-wb-step><li><span data-step-name data-orders="订单"></span><span data-step-state data-forbidden="无权限" data-success="成功" data-stopped="已中止"></span></li></template>
<template data-wb-report-tools><div>
<button data-wb-read>阅读报告</button><button data-wb-copy>复制</button><button data-wb-download>导出</button>
<button data-wb-next data-seo="准备文章草稿" data-reference="准备页面草稿">准备草稿</button>
<button data-wb-manage="schedule" data-drawer-open data-drawer-src="/manage?panel=daily">创建巡检</button>
<button data-wb-retry-flow>重试</button><span data-wb-action-message data-busy="保留输入"></span></div></template>
<dialog data-wb-reader><button data-wb-close-reader>关闭</button><div class="ai-wb-reader-body"></div>
<footer><div data-wb-reader-tools></div><button data-wb-save-open hidden>存入知识库</button></footer></dialog>
<template data-wb-save-template><section hidden><span data-wb-save-name></span>
<form data-write method="post" action="/admin/knowledge/documents/save" data-write-target="result" data-write-swap="innerHTML" data-write-feedback="inline">
<input name="project" type="hidden"><fieldset><input name="title" required maxlength="200"><textarea name="content" required></textarea>
<input type="checkbox" required><button type="submit">确认</button></fieldset><p data-wb-stale hidden>已过期</p>
<span data-write-result></span><span data-write-status role="status" hidden></span></form>
<button data-wb-back-report>返回</button></section></template>
<textarea data-wb-task-input></textarea>
<button data-wb-task-create>发送</button>
<div data-wb-bootstrap-error hidden><span data-wb-load-failed>加载失败</span><span data-wb-bad-model>模型不可用</span><span data-wb-first-model hidden>请接入模型</span><button data-wb-reload>重试</button></div>
<div data-wb-model-list></div><span data-wb-model-label></span>
<template data-wb-decision><span role="status" data-executed="已执行" data-cancelled="已取消"></span><button data-ok>确认</button><button data-cancel>取消</button></template>
</div>
<aside id="ai-wb-rail-panel" hidden>
<button data-wb-rail-filter="active">未归档</button><button data-wb-rail-filter="running">运行中</button>
<button data-wb-rail-filter="waiting_confirm">待确认</button>
<template data-wb-task-template><div class="ai-wb-task-row"><button class="ai-wb-task-item"><span class="ai-wb-task-goal"></span><span class="ai-wb-task-status"></span></button>
<button class="ai-wb-task-archive-btn"><span data-archive></span><span data-restore></span></button></div></template>
<div data-wb-task-list><div class="ai-wb-empty"><p></p></div></div>
</aside>
</div></section></div>
<div data-drawer-mask hidden></div><aside data-drawer data-write-host hidden aria-hidden="true">
<header><span data-drawer-title></span><button type="button" data-drawer-close>关闭</button></header><div data-drawer-body></div></aside>
<script src="/static/js/ui/admin-ui.bundle.min.js"></script>`;

const answer = '## 经营建议\n1. 准备库存\n2. <img src=x onerror=alert(1)>核实订单';
const telemetry = {turns:1,toolSteps:0,totalTokens:350,tokensPerSec:24.5,cacheHitPct:75,cachedTokens:225,uncachedTokens:75,hasCacheStats:true};
function workflowSteps(workflow) {
    return [['orders','success'],['analytics','forbidden'],['overview','empty'],['knowledge','skipped'],['report','success']]
        .map(([source,status]) => ({source, status, workflow, turnSeq:2, runId:'run-1'}));
}
async function start(t, chatOnly = false, native = false) {
    const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome', headless:true});
    t.after(() => browser.close());
    const page = await browser.newPage();
    page.setDefaultTimeout(7000);
    const state = {seen:[], errors:[], attempts:0, running:true, submissions:[], saved:[]};
    const summary = (id, status) => ({id, status, archived:false, goal:'目标 '+id, projectId:'', siteId:'', sessionId:1});
    const card = {actionId:'change', summary:'更改商品 <b>价格</b>', path:'/products', method:'POST',diffPreview:{price:'12.00'}};
    await page.setRequestInterception(true);
    page.on('pageerror', e => state.errors.push(e.message));
    page.on('request', req => {
        const url = new URL(req.url());
        const name = path.basename(url.pathname);
        state.seen.push(url.pathname + url.search);
        if (req.isNavigationRequest()) return req.respond({contentType:'text/html; charset=utf-8',body:native ? nativePage : chatOnly ? fixture.replace('data-wb-stream-url', 'data-wb-no-history data-wb-stream-url') : fixture});
        if (['ai-skill.js','admin-ui.bundle.min.js','home-workbench.bundle.js','dashboard-home.js','ai-stream.js'].includes(name)) {
            return req.respond({contentType:'application/javascript',body:fs.readFileSync(path.join(__dirname,name))});
        }
        if (name.endsWith('.css')) return req.respond({contentType:'text/css', body:''});
        const reply = (data,status=200) => req.respond({status,contentType:'application/json',body:JSON.stringify({code:status,message:'',data})});
        if (name==='manage' || name==='capabilities') {
            return req.respond({contentType:'text/html; charset=utf-8', body:
                '<div data-drawer-fragment data-drawer-readonly data-ai-manager data-project="'+url.searchParams.get('projectId')+'" data-site="'+url.searchParams.get('siteId')+'">'+
                '<details data-schedule-draft><summary>巡检</summary><form><fieldset disabled><input name="providerKey"><input name="model"><span data-model-label></span>'+
                '<textarea name="goal"></textarea><select name="workflow"><option>operations</option><option>seo</option></select></fieldset></form></details></div>'});
        }
        if (name==='search') {
            state.query=Object.fromEntries(new URLSearchParams(req.postData()));
            return req.respond({contentType:'text/html; charset=utf-8',body:'<div data-wb-results><p data-wb-provider>备用百科</p><article><label><input type="checkbox" data-wb-source>来源甲</label><p>资料一</p><a href="https://example.org/">https://example.org/</a></article><article><label><input type="checkbox" data-wb-source>来源乙</label><p>资料二</p></article><button type="button" data-wb-cite disabled>添加</button></div>'});
        }
        if (name==='import') {
            if(state.badPDF)return req.respond({status:422,contentType:'application/json',body:JSON.stringify({code:422,message:'未识别文字'})});
            return reply({name:'report.csv',text:'名称,数值\n一,12'});
        }
        if (name==='file-export') {
            const request=JSON.parse(req.postData());
            (state.exported||=[]).push(request);
            return req.respond({contentType:'application/vnd.openxmlformats-officedocument.'+(request.format==='xlsx'?'spreadsheetml.sheet':'wordprocessingml.document'),body:'mock'});
        }
        if (name==='run') {
            state.submissions.push(Object.fromEntries(new URLSearchParams(req.postData())));
            return req.respond({contentType:'text/html; charset=utf-8',body:'<article data-skill-report>分析结果</article>'});
        }
        if (name==='save') {
            state.saved.push(req.postData());
            return req.respond({status:200,headers:{'X-UI-Action':'1'},contentType:'application/json',body:JSON.stringify({code:200,message:'已保存'})});
        }
        if (name==='bootstrap') {
            const project = url.searchParams.get('projectId');
            const site = url.searchParams.get('siteId');
            const data = {
                providers:state.noModel?[]:[{providerKey:'self',displayName:'自接',models:[{id:'custom'}]}],defaultProvider:'self',defaultModel:'custom',
                projects:[{id:'p',name:'甲'},{id:'q',name:'乙'}],
                sites:project==='p'?[{id:'x',name:'旧店'},{id:'y',name:'新店'}]:project==='q'?[{id:'z',name:'分店'}]:[],
                skills:project?[{key:'sku',name:project+' 技能'},...analysisKeys.map(key=>({key,name:key}))]:[],
            };
            if (site==='y' && state.holdSite) {
                state.releaseSite=()=>reply(data);
                return;
            }
            return reply(data,state.failBoot?503:200);
        }
        const a = summary('a',state.running?'running':'completed');
        const b = summary('b',state.attempts<2?'waiting_confirm':'completed');
        if (name==='tasks') {
            const filter = url.searchParams.get('status');
            return reply({running: +state.running,waitingConfirm: +(state.attempts<2),archivedCount:0,
                tasks: [a,b].filter(row => !filter || (filter==='active_run' ? row.status==='running' : row.status===filter))});
        }
        if (name==='a') return reply(a);
        if (name==='turns') {
            const task = url.pathname.includes('/a/') ? a : b;
            if (state.restoreFlow) return reply({
                task:{...task,projectId:'p',siteId:state.site||''},canSend:true,sessionId:1,telemetry,workflowSteps:workflowSteps('seo'),
                items:[{seq:2,kind:'user',content:'品牌首页'},{seq:3,kind:'assistant',content:answer},{seq:4,kind:'user',content:'普通消息'},{seq:5,kind:'assistant',content:'普通回复'}],
            });
            return reply({task, canSend:task.status==='completed', sessionId:1,
                items:[{kind:'assistant',content:task.id + ' ' + task.status}],pendingActions:task.status==='waiting_confirm'?[card]:[]});
        }
        if (name==='confirm' || name==='cancel') {
            state.attempts++;
            return reply({actionId:'change',status:name==='confirm'?'executed':'cancelled'},state.attempts===1?503:200);
        }
        if (name==='stream') {
            const request = JSON.parse(req.postData());
            state.submissions.push(request);
            if(state.query || state.chart){
                const answer='业绩月表\n\n| 月份 | 销量 | 利润率 |\n| --- | --- | --- |\n| 一月 | 20 | -5% |\n| 二月 | 30 | 10% |\n\n总数：50';
                const steps=['analyst','supply','marketing','researcher','quality','editor','designer','audit_report','strategy_seo'].map(source=>({kind:'workflow_step',workflowStep:{source,workflow:'team',turnSeq:1,status:'success',runId:'id'}}));
                const frames=[{kind:'meta',taskId:'c'},...steps,{kind:'done',taskId:'c',sessionId:3,text:answer}];
                return req.respond({contentType:'text/event-stream',body:frames.map(v=>'data: '+JSON.stringify(v)+'\n\n').join('')});
            }
            if (request.skillInput) {
                const frames=[{kind:'meta',taskId:'c'}, ...['running','success'].map(status=>({kind:'workflow_step',workflowStep:{workflow:'skill',source:request.skillKey,status,runId:'skill-turn',turnSeq:1}})),{kind:'done',sessionId:3,taskId:'c',text:'模型草稿'}];
                return req.respond({contentType:'text/event-stream',body:frames.map(v=>'data: '+JSON.stringify(v)+'\n\n').join('')});
            }
            if (request.workflow) {
                const steps = workflowSteps(request.workflow);
                const startStep = {...steps[0],status:'running'};
                const frames = [{kind:'meta',taskId:'c'}, ...[startStep,...(state.failFlow?[{...steps[1],status:'failed'}]:steps)]
                    .map(workflowStep => ({kind:'workflow_step',workflowStep})), state.failFlow?
                    {kind:'error',text:'服务暂停'}:{kind:'done',taskId:'c',text:answer,sessionId:3,telemetry}];
                return req.respond({contentType:'text/event-stream',body:frames.map(frame=>'data: '+JSON.stringify(frame)+'\n\n').join('')});
            }
            return req.respond({contentType:'text/event-stream',body:'data: {"kind":"meta","taskId":"c"}\n\ndata: {"kind":"done","taskId":"c","sessionId":3,"text":"回复"}\n\n'});
        }
        return reply({});
    });
    await page.goto(native?'http://app.test/admin/ai/skills?project=p':'http://app.test/admin?tab=ai',{waitUntil:'networkidle2'});
    await page.waitForSelector(native?'[data-skill-submit]:enabled':'[data-home-tabs-bound]');
    return {page,state};
}

test('工作台切换、历史回退与后台任务完成，重新打开的确认卡可重试且防重复提交', async t => {
    const {page,state} = await start(t);
    await page.setViewport({width:1280,height:850});
    await page.click('[data-wb-rail-toggle]');
    await page.waitForSelector('#ai-wb-rail-panel:not([hidden])');
    await page.setViewport({width:375,height:812});
    await page.waitForSelector('#ai-wb-rail-panel[hidden]');
    await page.click('[data-wb-rail-toggle]');
    await page.click('[data-wb-rail-filter="running"]');
    await page.waitForSelector('[data-task-id="a"]');
    await page.click('[data-task-id="a"]');
    await page.waitForSelector('[data-wb-task-detail][data-status="running"]');
    await page.type('[data-wb-task-input]','草稿 A');
    await page.keyboard.press('Enter');
    assert.equal(await page.$eval('#ai-wb-rail-panel',el=>el.hidden),true);
    await page.click('[data-wb-rail-toggle]');
    await page.click('[data-wb-rail-filter="waiting_confirm"]');
    await page.waitForSelector('[data-task-id="b"]');
    await page.click('[data-task-id="b"]');
    await page.waitForSelector('[data-ok]:enabled');
    assert.equal(await page.$eval('[data-wb-task-input]',el=>el.value),'');
    assert.equal(await page.$eval('[data-wb-task-create]',el=>el.disabled),true);
    assert.equal(await page.$eval('.ai-wb-confirm-head',el=>el.textContent),'更改商品 <b>价格</b>');
    assert.equal(new URL(page.url()).searchParams.get('task'),'b');
    await page.click('[data-ok]');
    await page.waitForFunction(()=>document.querySelector('[data-wb-turns] .ai-wb-confirm-card [role="status"]')?.textContent==='请核对');
    await page.$eval('[data-cancel]', el=>{el.click();el.click()});
    await page.waitForSelector('[data-wb-task-detail][data-status="completed"]');
    assert.equal(state.attempts,2);
    assert.equal(await page.$('[data-ok]'),null);
    await page.goBack();
    await page.waitForSelector('[data-wb-task-detail][data-status="running"]');
    assert.equal(await page.$eval('[data-wb-task-input]',el=>el.value),'草稿 A');
    state.running=false;
    await page.waitForFunction(()=>document.querySelector('[data-wb-turns]').textContent.includes('a completed'));
    await page.goForward();
    await page.waitForFunction(()=>document.querySelector('[data-wb-turns]').textContent.includes('b completed'));
    await page.setViewport({width:1280,height:850});
    await page.waitForSelector('#ai-wb-rail-panel:not([hidden])');
    assert.ok(!state.seen.some(url=>url.endsWith('/control')));
    assert.ok(state.seen.some(url=>url.includes('status=active_run')));
    assert.deepEqual(state.submissions,[]);
    assert.deepEqual(state.errors,[]);
});

test('仅聊天用户手选自接模型，失效选择及加载失败禁止发送，不读取历史', async t => {
    const {page,state} = await start(t,true);
    await page.evaluate(()=>localStorage.setItem('gowp.ai.wb.prefs.v1',JSON.stringify({providerKey:'old',model:'retired',executionMode:'full'})));
    await page.reload({waitUntil:'networkidle2'});
    await page.waitForSelector('[data-wb-bad-model]',{visible:true});
    await page.type('[data-wb-task-input]','只查订单');
    await page.keyboard.press('Enter');
    state.failBoot=true;
    await page.click('[data-wb-reload]');
    await page.waitForSelector('[data-wb-load-failed]',{visible:true});
    assert.equal(await page.$eval('[data-wb-task-create]',el=>el.disabled),true);
    state.failBoot=false;
    await page.click('[data-wb-reload]');
    await page.waitForSelector('.ai-wb-model-item');
    await page.click('.ai-wb-model-item');
    await page.click('[data-wb-task-create]');
    await page.waitForSelector('[data-wb-task-detail][data-status="completed"]');
    assert.deepEqual(state.submissions.map(s=>[s.providerKey,s.model,s.input,s.executionMode]),[['self','custom','只查订单','confirm']]);
    assert.ok(!state.seen.some(url=>url.startsWith('/tasks') || url.startsWith('/context')));
    assert.deepEqual(state.errors,[]);
});

test('切换站点清除上下文，迟到的站点响应不会替换新工程，发送只携带当前范围', async t => {
    const {page,state} = await start(t,true);
    const project = '[data-wb-project-select]';
    const site = '[data-wb-site-select]';
    const send = '[data-wb-task-create]';
    const attached = '[data-wb-attached]';
    await page.select(project,'p');
    await page.waitForSelector(site+':enabled');
    await page.select(site,'x');
    await page.waitForSelector(send+':enabled');
    await page.type('[data-wb-ctx-note]','旧站点说明');
    await page.click('.ai-wb-skill-item');
    assert.match(await page.$eval(attached,el=>el.textContent),/旧店.*p 技能.*旧站点说明/);
    state.holdSite=true;
    const late = page.waitForRequest(req=>req.url().includes('siteId=y'));
    await page.select(site,'y');
    await late;
    assert.equal(await page.$eval(send,el=>el.disabled),true);
    assert.equal(await page.$eval('[data-wb-ctx-note]',el=>el.value),'');
    assert.doesNotMatch(await page.$eval(attached,el=>el.textContent),/旧店|p 技能/);
    await page.select(project,'q');
    await page.waitForSelector(site+':enabled');
    assert.equal(await page.$eval(site,el=>el.value),'');
    const released = page.waitForResponse(resp=>resp.url().includes('siteId=y'));
    await state.releaseSite();
    await released;
    await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
    assert.equal(await page.$eval(project,el=>el.value),'q');
    assert.equal(await page.$eval('.ai-wb-skill-item strong',el=>el.textContent),'q 技能');
    await page.select(site,'z');
    await page.waitForSelector(send+':enabled');
    assert.match(await page.$eval(attached,el=>el.textContent),/工程 · 乙.*站点 · 分店/);
    await page.type('[data-wb-task-input]','查看当前站点');
    await page.click(send);
    await page.waitForSelector('[data-wb-task-detail][data-status="completed"]');
    assert.deepEqual(state.submissions.map(s=>[s.projectId,s.siteId,s.contextNote,s.skillKey]),[['q','z','','']]);
    assert.deepEqual(state.errors,[]);
});

test('经营巡检只读，实时来源去重，报告支持导出、人工复核后存入工程并另行配置巡检', async t => {
    const {page,state} = await start(t,true);
    await page.click('[data-wb-workflow="operations"]');
    await page.waitForSelector('[data-wb-flow-error]:not([hidden])');
    await page.select('[data-wb-project-select]','p');
    await page.waitForSelector('[data-wb-task-create]:enabled');
    await page.click('[data-wb-example]');
    assert.deepEqual(state.submissions,[]);
    await page.click('[data-wb-task-create]');
    await page.waitForSelector('[data-wb-turns] [data-wb-read]');
    assert.deepEqual(state.submissions.map(s=>[s.workflow,s.input,s.executionMode,s.projectId]),[['operations','检查本周订单','readonly','p']]);
    assert.deepEqual(await page.$$eval('[data-step-status]',rows=>rows.map(el=>el.dataset.stepStatus)),['success','forbidden','empty','skipped','success']);
    assert.equal(await page.$eval('[data-step-source="analytics"] [data-step-state]',el=>el.textContent),'无权限');
    assert.equal(await page.$eval('[data-wb-cache-hit]',el=>el.textContent),'225 tok');
    assert.equal(await page.$eval('[data-wb-cache-miss]',el=>el.textContent),'75 tok');
    await page.click('[data-wb-read]');
    await page.waitForSelector('dialog[open] article ol');
    assert.equal(await page.$('dialog article img'),null);
    await page.evaluate(()=>{
        Object.defineProperty(navigator,'clipboard',{value:{writeText:async value=>{window.copy=value;}}});
        HTMLAnchorElement.prototype.click = async function(){ window.download=[this.download,await (await fetch(this.href)).text()]; };
    });
    await page.click('dialog [data-wb-copy]');
    await page.click('dialog [data-wb-download]');
    await page.waitForFunction(()=>window.download);
    assert.deepEqual(await page.evaluate(()=>[window.copy,window.download]),[answer,['report-operations.md',answer]]);
    await page.click('[data-wb-save-open]');
    const form = 'dialog[data-wb-reader] form';
    assert.deepEqual(await page.$eval(form,f=>[f.elements.project.value,f.elements.title.value,f.elements.content.value]),['p','检查本周订单',answer]);
    await page.click('dialog[data-wb-reader] [type="submit"]');
    assert.equal(await page.$eval(form,f=>f.checkValidity()),false);
    await page.$eval(form,f=>{f.elements.title.value='reviewed';f.elements.content.value='verified';});
    await page.click('dialog[data-wb-reader] [type="checkbox"]');
    await page.click('dialog[data-wb-reader] [type="submit"]');
    await page.waitForSelector('dialog fieldset:disabled');
    assert.equal(state.saved.length,1);
    assert.match(state.saved[0],/reviewed/);
    assert.match(state.saved[0],/verified/);
    assert.doesNotMatch(state.saved[0],/doc_key/);
    await page.click('[data-wb-close-reader]');
    await page.type('[data-wb-task-input]','未发送内容');
    await page.click('[data-wb-manage="schedule"]');
    await page.waitForSelector('[data-schedule-draft][open]');
    assert.equal(state.seen.filter(s=>s.startsWith('/manage')).at(-1),'/manage?panel=daily&projectId=p&siteId=');
    assert.deepEqual(await page.$eval('[data-schedule-draft] form',f=>[f.elements.providerKey.value,f.elements.model.value,f.elements.workflow.value,f.elements.goal.value]),
        ['self','custom','operations','检查本周订单']);
    assert.equal(state.submissions.length,1);
    assert.deepEqual(state.errors,[]);
});

test('恢复多轮历史只关联对应来源，站点范围隐藏工程入库，准备草稿不会覆盖用户输入或自动发送', async t => {
    const {page,state} = await start(t);
    state.running=false;
    state.restoreFlow=true;
    state.site='x';
    await page.setViewport({width:375,height:812});
    await page.click('[data-wb-rail-toggle]');
    await page.waitForSelector('[data-task-id="a"]');
    await page.click('[data-task-id="a"]');
    await page.waitForSelector('[data-wb-next]:enabled');
    assert.equal((await page.$$('[data-wb-turns] [data-wb-read]')).length,1);
    assert.equal(await page.$eval('[data-wb-progress-name]',el=>el.textContent),'SEO 与知识库');
    await page.click('[data-wb-read]');
    assert.equal(await page.$eval('dialog h2',el=>el.textContent),'品牌首页');
    assert.equal(await page.$eval('[data-wb-save-open]',el=>el.hidden),true);
    await page.click('[data-wb-close-reader]');
    await page.type('[data-wb-task-input]','继续提问');
    await page.click('[data-wb-next]');
    assert.equal(await page.$eval('[data-wb-task-input]',el=>el.value),'继续提问');
    await page.$eval('[data-wb-task-input]',el=>{el.value='';});
    await page.click('[data-wb-next]');
    assert.equal(await page.$eval('[data-wb-task-input]',el=>el.value),'准备文章草稿');
    assert.deepEqual(state.submissions,[]);
    state.site='';
    await page.click('[data-wb-refresh-task]');
    await page.waitForSelector('[data-wb-next]:enabled');
    await page.click('[data-wb-read]');
    await page.click('[data-wb-save-open]');
    await page.$eval('dialog[data-wb-reader] form',form=>{
        form.elements.project.value='q';
        form.querySelector('input[type="checkbox"]').checked=true;
        form.requestSubmit();
    });
    await page.waitForSelector('[data-wb-stale]:not([hidden])');
    assert.deepEqual(state.saved,[]);
    assert.deepEqual(state.errors,[]);
});

test('无可用模型时阻止发送，参考网页检查本轮来源，失败后手动重试，打开记忆携带当前站点', async t => {
    const {page,state} = await start(t,true);
    state.noModel=true;
    await page.reload({waitUntil:'networkidle2'});
    await page.waitForSelector('[data-wb-first-model]',{visible:true});
    assert.equal(await page.$eval('[data-wb-task-create]',el=>el.disabled),true);
    state.noModel=false;
    await page.click('[data-wb-reload]');
    await page.waitForSelector('[data-wb-task-create]:enabled');
    await page.select('[data-wb-project-select]','p');
    await page.waitForSelector('[data-wb-site-select]:enabled');
    await page.select('[data-wb-site-select]','x');
    await page.waitForSelector('[data-wb-task-create]:enabled');
    await page.click('[data-wb-workflow="reference"]');
    await page.type('[data-wb-task-input]','建站');
    await page.click('[data-wb-task-create]');
    assert.equal(await page.$eval('[data-wb-flow-error]',el=>el.textContent),'缺少链接或截图');
    assert.deepEqual(state.submissions,[]);
    await page.type('[data-wb-task-input]',' https://example.test/');
    state.failFlow=true;
    await page.click('[data-wb-task-create]');
    await page.waitForSelector('[data-wb-retry-flow]:enabled');
    assert.deepEqual(await page.$$eval('[data-step-status]',rows=>rows.map(el=>el.dataset.stepStatus)),['stopped','failed']);
    await page.click('[data-wb-retry-flow]');
    assert.equal(await page.$eval('[data-wb-task-input]',el=>el.value),'建站 https://example.test/');
    assert.equal(state.submissions.length,1);
    state.failFlow=false;
    await page.click('[data-wb-task-create]');
    await page.waitForSelector('[data-wb-next]:enabled:not([hidden])');
    assert.deepEqual(state.submissions.map(s=>s.workflow),['reference','reference']);
    await page.click('[data-wb-new-task]');
    await page.waitForSelector('[data-wb-task-create]:enabled');
    await page.click('[data-wb-manage="capabilities"]');
    await page.waitForSelector('[data-ai-manager]');
    assert.equal(state.seen.filter(s=>s.startsWith('/capabilities')).at(-1),'/capabilities?projectId=p&siteId=x');
    await page.click('[data-drawer-close]');
    await page.waitForSelector('[data-drawer][hidden]');
    await page.click('[data-wb-manage="memory"]');
    await page.waitForSelector('[data-ai-manager]');
    assert.equal(state.seen.filter(s=>s.startsWith('/manage')).at(-1),'/manage?panel=memory&projectId=p&siteId=x');
    assert.deepEqual(state.errors,[]);
});

test('技能管理页按七项示例提交原生证据，保留指标零值，知识检索继续仅用查询条件', async t => {
    const {page,state} = await start(t,false,true);
    const choice = 'select[name=skill]';
    await page.setViewport({width:390,height:830});
    for (const key of analysisKeys) {
        await page.select(choice,key);
        await page.$eval('[data-skill-goal]',el=>{el.value='';});
        await page.click('[data-skill-example]');
        const link=await page.$eval('[data-skill-chat]',el=>el.href);
        assert.equal(new URL(link).searchParams.get('skill'),key);
        assert.equal(new URL(link).searchParams.get('project'),'p');
        assert.equal(new URL(link).searchParams.has('params'),false);
        await page.click('[data-skill-submit]');
        await page.waitForSelector('[data-skill-report]');
        await page.waitForSelector('form:not([aria-busy]) [data-skill-submit]:enabled');
        const current=state.submissions.at(-1);
        assert.equal(current.skill,key);
        assert.equal(current.project,'p');
        const input=JSON.parse(current.params);
        assert.equal(input.keywords.length,3);
        assert.ok(input.query && input.text && input.sources[0].excerpt);
        if (key==='seo_keyword_research') {
            assert.equal(input.metrics[0].clicks,0);
            assert.equal(input.metrics[0].volume,undefined);
        }
        if (key==='content_auditor') assert.equal(input.pages,undefined);
        if (key==='seo_serp_geo_analyzer') assert.equal(input.serp[0].position,1);
        if (key==='on_page_seo_checker') assert.match(input.text,/<title>Travel mug<\/title>/);
    }
    await page.select(choice,'knowledge_search');
    await page.$eval('[data-skill-goal]',el=>{el.value='产品手册';});
    await page.click('[data-skill-submit]');
    await page.waitForSelector('[data-skill-report]');
    assert.deepEqual(JSON.parse(state.submissions.at(-1).params),{query:'产品手册'});
    assert.equal(state.submissions.length,8);
    assert.equal(state.seen.some(url=>url.startsWith('/stream')||url.endsWith('/home-workbench.bundle.js')),false);
    assert.deepEqual(state.errors,[]);
});

test('工作台原生技能附带结构化证据，独立审核自动隔离其他工作流和顾问，切换范围清理资料', async t => {
    const {page,state}=await start(t,true);
    const select=key=>page.click('[data-skill-key="'+key+'"]');
    await page.select('[data-wb-project-select]','p');
    await page.waitForSelector('[data-wb-task-create]:enabled');
    await page.click('[data-wb-workflow="seo"]');
    await page.click('[data-wb-assist="team"]');
    await select('content_auditor');
    await page.waitForSelector('[data-wb-skill-dialog][open]');
    assert.equal(await page.$eval('[data-wb-assist="team"]',el=>el.disabled),true);
    assert.equal(await page.$eval('[data-wb-flow-editor]',el=>el.hidden),true);
    await page.click('[data-skill-example]');
    await page.click('[data-wb-skill-close]');
    assert.deepEqual(state.submissions,[]);
    await page.click('[data-wb-task-create]');
    await page.waitForSelector('[data-wb-turns] [data-wb-read]');
    const req=state.submissions[0];
    assert.equal(req.skillKey,'content_auditor');
    assert.equal(req.executionMode,'readonly');
    assert.equal(req.assistMode,'standard');
    assert.equal(req.workflow,undefined);
    const input=JSON.parse(req.skillInput);
    assert.equal(input.query,req.input);
    assert.ok(input.text && input.sources[0].excerpt);
    assert.equal((await page.$$('[data-step-source="content_auditor"][data-step-status="success"]')).length,1);
    await page.click('[data-wb-new-task]');
    await page.waitForSelector('[data-wb-task-create]:enabled');
    await select('seo_content_gap');
    await page.click('[data-skill-example]');
    await page.click('[data-wb-skill-close]');
    await page.select('[data-wb-site-select]','x');
    await page.waitForSelector('[data-wb-task-create]:enabled');
    assert.equal(await page.$eval('[data-wb-skill-edit]',el=>el.hidden),true);
    assert.equal(await page.$eval('[data-skill-field="text"]',el=>el.value),'');
    assert.equal(await page.$('[data-skill-group] fieldset'),null);
    assert.deepEqual(state.errors,[]);
});


test('联网检索先看来源，手动引用摘要随范围清理，回答可切换图表指标并按表导出', async t=>{
    const {page,state}=await start(t,true);
    await page.setViewport({width:390,height:820});
    await page.type('[data-wb-task-input]','内部目标');
    await page.click('[data-wb-search-open]');
    await page.type('[data-wb-search-dialog] [name=query]','旅行杯');
    await page.click('[data-wb-search-dialog] button[type=submit]');
    await page.waitForSelector('[data-wb-source]');
    assert.deepEqual(state.query,{query:'旅行杯'});
    assert.equal(state.submissions.length,0);
    await page.click('[data-wb-source]');
    await page.click('[data-wb-cite]');
    await page.waitForFunction(()=>document.querySelector('[data-wb-attached]').textContent.includes('sources.txt'));
    await page.select('[data-wb-project-select]','p');
    await page.waitForFunction(()=>!document.querySelector('[data-wb-attached]').textContent.includes('sources.txt'));
    await page.click('[data-wb-search-open]');
    await page.type('[data-wb-search-dialog] [name=query]','旅行杯');
    await page.click('[data-wb-search-dialog] button[type=submit]');
    await page.waitForSelector('[data-wb-source]');
    await page.click('[data-wb-source]');
    await page.click('[data-wb-cite]');
    await page.waitForSelector('[data-wb-task-create]:enabled');
    await page.click('[data-wb-task-create]');
    await page.waitForSelector('[data-wb-plot]',{visible:true});
    const request=state.submissions[0];
    assert.match(request.fileText,/资料一/);
    assert.doesNotMatch(request.fileText,/资料二/);
    assert.equal(request.input,'内部目标');
    assert.equal((await page.$$('[data-step-source]')).length,9);
    await page.click('[data-wb-plot]');
    await page.select('[data-wb-series]','2');
    assert.equal(await page.$eval('.ai-wb-plot .is-negative',e=>e.parentElement.parentElement.textContent),'一月-5%');
    await page.click('[data-wb-xlsx]');
    await page.waitForFunction(()=>!document.querySelector('[data-wb-xlsx]').disabled);
    assert.match(state.exported[0].text,/"一月","20","-5%"/);
    await page.click('[data-wb-docx]');
    await page.waitForFunction(()=>!document.querySelector('[data-wb-docx]').disabled);
    assert.equal(state.exported[1].format,'docx');
    assert.equal(state.exported[1].text,'业绩月表\n\n月份\t销量\t利润率\n一月\t20\t-5%\n二月\t30\t10%\n\n总数：50');
    await page.click('[data-wb-pdf]');
    await page.waitForFunction(()=>!!document.querySelector('iframe.ai-wb-print')?.contentDocument.querySelector('table'));
    assert.deepEqual(state.errors,[]);
});

test('办公文件经本站提取，失败仅显示安全提示，成功时只提交提取正文',async t=>{
    const {page,state}=await start(t,true);
    async function pick(name){
        await page.$eval('[data-wb-file-input]',(input,name)=>{
            const dt=new DataTransfer();
            dt.items.add(new File(['fake'],name));
            input.files=dt.files;
            input.dispatchEvent(new Event('change',{bubbles:true}));
        },name);
    }
    state.badPDF=true;
    await pick('scan.pdf');
    await page.waitForSelector('[data-wb-file-error]:not([hidden])');
    assert.equal(await page.$eval('[data-wb-file-error]',e=>e.textContent),'未识别文字');
    state.badPDF=false;
    await pick('report.xlsx');
    await page.waitForFunction(()=>document.querySelector('[data-wb-attached]').textContent.includes('report.csv'));
    await page.type('[data-wb-task-input]','请说明');
    await page.click('[data-wb-task-create]');
    await page.waitForFunction(()=>document.querySelector('.ai-wb-answer')?.textContent.includes('回复'));
    assert.equal(state.submissions[0].fileName,'report.csv');
    assert.equal(state.submissions[0].fileText,'名称,数值\n一,12');
    assert.deepEqual(state.errors,[]);
});
