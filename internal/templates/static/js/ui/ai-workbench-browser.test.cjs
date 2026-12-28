const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(require('node:os').homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

const analysisKeys = ['seo_keyword_research','seo_content_gap','content_brief_writer','content_auditor','seo_serp_geo_analyzer','page_design','on_page_seo_checker'];
const {execFileSync} = require('node:child_process');
const dir = fs.mkdtempSync(path.join(require('node:os').tmpdir(), 'ai-skill-'));
let skillFields, replicaFields, browserFields, draftFields, seoFields, guideFields, roleFields;
const operations={},experts={};
const personal={id:'52222222-2222-4222-8222-222222222222',version:3,name:'日本站商品编辑',base:'market_jp',reviewer:'quality'};
try {
    const file = path.join(dir, 'fields.html');
    const replica = path.join(dir,'replica.html');
    const browserFile=path.join(dir,'browser.html');
    execFileSync('go', ['test', '-count=1', './public/test/viewtest/templates', '-run', '^Test(AI(SkillFields|Replica)Fixture|DashboardReplicaPermissions|OperationReviewTools|OperationPanelFixture|ProactiveFixture|ExpertManagerFixture)$'], {
        cwd:path.resolve(__dirname, '../../../../..'), env:{...process.env, GOWP_AI_SKILL_FIXTURE:file,GOWP_AI_REPLICA_FIXTURE:replica,GOWP_AI_BROWSER_FIXTURE:browserFile,GOWP_AI_EXPERT_FIXTURE:dir,GOWP_AI_OPERATIONS_FIXTURE:dir}, stdio:'inherit'
    });
    skillFields = fs.readFileSync(file, 'utf8');
    replicaFields = fs.readFileSync(replica, 'utf8');
    browserFields=fs.readFileSync(browserFile,'utf8');
    for(const key of ['panel','preview','match'])experts[key]=fs.readFileSync(path.join(dir,'expert-'+key+'.html'),'utf8');
    experts.roleMatch=fs.readFileSync(browserFile+'.roleMatch','utf8');
    roleFields=fs.readFileSync(browserFile+'.roles','utf8');
    guideFields=fs.readFileSync(browserFile+'.guide','utf8');
    seoFields=fs.readFileSync(browserFile+'.seo','utf8');
    draftFields=fs.readFileSync(browserFile+'.draft','utf8');
    for(const key of ['empty','initial','open','pending','reviewed','tools','review','active-dashboard','optional-dashboard','personal-dashboard','active-plan','inbox','inbox-count'])operations[key]=fs.readFileSync(path.join(dir,key+'.html'),'utf8');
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
const searchStart = dashboard.search(/<dialog\b[^>]*\bdata-wb-search-dialog\b/);
const reportStart = dashboard.search(/<template\b[^>]*\bdata-wb-report-tools\b/);
assert.ok(searchStart >= 0 && reportStart > searchStart, '首页检索与导出控件缺失');
const resources=dashboard.slice(searchStart, reportStart)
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
<button data-wb-refresh-task>刷新</button><span data-wb-task-note></span><button data-operation-return hidden>查看经营行动</button></div>
<div data-wb-turns></div>
${resources}
${guideFields}
<button data-wb-guide-open>找功能</button>
<button data-wb-search-open>联网检索</button>
<button data-wb-replica-open>复刻为草稿</button>
${replicaFields}
<input type="file" data-wb-file-input>
<p data-wb-file-error hidden></p>
<select data-wb-project-select data-wb-native aria-label="工程"><option value="">全局</option></select>
<select data-wb-site-select data-wb-native aria-label="站点"><option value="">未指定站点</option></select>
<button data-wb-skill-open>内容技能</button>
<dialog data-wb-skill-dialog><div class="ai-wb-reader-body">${skillFields}</div>
<button data-wb-skill-close>返回</button><button data-wb-skill-clear>清空</button></dialog>
<p data-wb-skill-error hidden data-limit="正文过长" data-missing="技能不可用"></p>
<div data-wb-skill-edit hidden><button data-wb-skill-edit-btn>资料与示例</button></div>
${roleFields}
${experts.roleMatch}
<button><span data-wb-mode-label></span></button>
<input data-wb-ctx-note><div data-wb-skill-list></div>
<button data-wb-manage="operations" data-drawer-open data-drawer-src="/admin/ai/workbench/manage/operations">经营行动<span id="wb-operation-count"></span></button>
<button data-wb-manage="tools" data-drawer-open data-drawer-src="/admin/ai/workbench/manage/tools">我的工具</button>
<button hidden data-wb-operation-refresh data-read-src="/admin/ai/workbench/manage/operation-count" data-read-target="#wb-operation-count" data-read-swap="innerHTML"></button>
<div data-wb-operation hidden data-discount="预演折扣草稿"><span data-wb-operation-label></span><span data-op-plan-hint></span><span hidden data-op-preview-hint>只按表单预演，不调用模型。</span><details data-op-locked hidden><summary>参数</summary><p data-op-values></p></details><button data-wb-operation-clear>解除</button></div>
<div data-wb-operation-error hidden></div>
<button data-wb-manage="capabilities" data-drawer-open data-drawer-src="/capabilities">我能做什么</button>
<button data-wb-manage="memory" data-drawer-open data-drawer-src="/manage?panel=memory">记忆</button>
<button data-wb-manage="daily" data-drawer-open data-drawer-src="/manage?panel=daily">巡检</button>
<button data-wb-workflow="operations" data-wb-prompt="检查本周订单"><strong>经营巡检</strong></button>
<button data-wb-workflow="seo"><strong>SEO 与知识库</strong></button>
<button data-wb-workflow="reference"><strong>参考网页建站</strong></button>
<div data-wb-flow-editor hidden><strong data-wb-flow-caption></strong><button data-wb-example>示例</button><button data-wb-exit-flow>关闭</button></div>
<p data-wb-flow-error data-reference="缺少链接或截图" hidden></p>
<p data-wb-flow-scope data-project="可直接分析提供的资料" hidden></p>
<div data-wb-cache-detail hidden><span data-wb-cache-hit></span><span data-wb-cache-miss></span><span data-wb-cache-empty>暂无统计</span></div>
<template data-wb-progress><details open><summary data-wb-progress-name></summary><ol></ol></details></template>
<template data-wb-step><li><span data-step-name data-orders="订单"></span><span data-step-state data-forbidden="无权限" data-success="成功" data-stopped="已中止"></span></li></template>
<template data-wb-report-tools><div>
<button data-wb-read>阅读报告</button><button data-wb-copy>复制</button><button data-wb-download>导出</button>
<button data-wb-next data-seo="准备文章草稿" data-reference="准备页面草稿">准备草稿</button>
<button data-wb-manage="schedule" data-drawer-open data-drawer-src="/manage?panel=daily">创建巡检</button>
<button data-wb-manage="operations" data-drawer-open data-drawer-src="/admin/ai/workbench/manage/operations">行动</button>
<button data-wb-retry-flow>重试</button><span data-wb-action-message data-busy="保留输入"></span></div></template>
<dialog data-wb-reader><button data-wb-close-reader>关闭</button><div class="ai-wb-reader-body"></div>
<footer><div data-wb-reader-tools></div><button data-wb-save-open hidden>存入知识库</button></footer></dialog>
<template data-wb-save-template><section hidden><span data-wb-save-name></span>
<form data-write method="post" action="/admin/knowledge/documents/save" data-write-target="result" data-write-swap="innerHTML" data-write-feedback="inline">
<input name="project" type="hidden"><fieldset><input name="title" required maxlength="200"><textarea name="content" required></textarea>
<input type="checkbox" required><button type="submit">确认</button></fieldset><p data-wb-stale hidden>已过期</p>
<span data-write-result></span><span data-write-status role="status" hidden></span></form>
<button data-wb-back-report>返回</button></section></template>
${browserFields}
<textarea data-wb-task-input></textarea>
<a hidden data-repo-intent href="/admin/ai/skills">预览仓库</a>
<button data-wb-task-create><span data-wb-send-label data-preview="发起预演">发送</span></button>
<div data-wb-bootstrap-error hidden><span data-wb-load-failed>加载失败</span><span data-wb-bad-model>模型不可用</span><span data-wb-first-model hidden>请接入模型</span><button data-wb-reload>重试</button></div>
<div data-wb-model-list></div><span data-wb-model-label></span>
${draftFields}
${seoFields}
<template data-wb-decision><a data-wb-open-draft href="/workbench" hidden>编辑</a><span role="status" data-executed="已执行" data-cancelled="已取消"></span><button data-ok>确认</button><button data-cancel>取消</button></template>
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
async function start(t, chatOnly = false, native = false, inbox = false) {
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
        if (req.isNavigationRequest()) {
            if(inbox)return req.respond({contentType:'text/html;charset=utf-8',body:operations[(typeof inbox==='string'?inbox:'active')+'-dashboard']});
            const project=url.searchParams.get('project')==='p'?'p':'';
            const doc=fixture.replace('<div data-home-tabs','<div data-project-id="'+project+'" data-home-tabs')
                .replace('data-drawer-src="/admin/ai/workbench/manage/operations"', 'data-drawer-src="/admin/ai/workbench/manage/operations?projectId='+project+'&amp;siteId="');
            return req.respond({contentType:'text/html; charset=utf-8',body:native ? nativePage : chatOnly ? doc.replace('data-wb-stream-url', 'data-wb-no-history data-wb-stream-url') : doc});
        }
        if(inbox && url.pathname.startsWith('/static/')) {
            const ext=path.extname(name);
            const assets=ext==='.css'?'css':'js/ui';
            const file=[path.resolve(__dirname,'../..'),path.resolve(__dirname,'../../../../../pkg/view/ui/assets')].map(root=>path.join(root,assets,name)).find(fs.existsSync);
            if(file) return req.respond({contentType:ext==='.css'?'text/css':'application/javascript',body:fs.readFileSync(file)});
            return req.respond({status:404});
        }
        if (['ai-skill.js','admin-ui.bundle.min.js','home-workbench.bundle.js','dashboard-home.js','ai-stream.js'].includes(name)) {
            return req.respond({contentType:'application/javascript',body:fs.readFileSync(path.join(__dirname,name))});
        }
        if(name==='ai-manage.css')return req.respond({contentType:'text/css',body:fs.readFileSync(path.join(__dirname,'../../css/ai-manage.css'))});
        if (name.endsWith('.css')) return req.respond({contentType:'text/css', body:''});
        const reply = (data,status=200) => req.respond({status,contentType:'application/json',body:JSON.stringify({code:status,message:'',data})});
        if(name==='target'){
            const params=Object.fromEntries(new URLSearchParams(req.postData()));
            (state.targets||=[]).push(params);
            const call=()=>state.conflict ? req.respond({status:409,contentType:'application/json;charset=utf-8',body:JSON.stringify({code:409,message:'范围冲突'})}) :
                reply({projectId:'p',projectName:'晴窗园艺',siteId:'x',siteName:'旧店',readOnly:!state.change});
            if(!state.holdTarget)return call();
            state.releaseTarget=call;
            return;
        }
        if (name==='experts')return req.respond({contentType:'text/html;charset=utf-8',body:experts.panel});
        if (url.pathname.includes('/manage/experts/')) {
            const data=Object.fromEntries(new URLSearchParams(req.postData()));
            (state.roleWrites||=[]).push([name,data]);
            return req.respond({contentType:'text/html;charset=utf-8',body:experts[name] || experts.panel});
        }
        if(name==='tools'||name==='review') {
            if(name==='review')state.lastReview=Object.fromEntries(new URLSearchParams(req.postData()));
            return req.respond({contentType:'text/html; charset=utf-8',body:operations[name]});
        }
        if(inbox && name==='tool-count')return req.respond({contentType:'text/html;charset=utf-8',body:'<span></span>'});
        if(inbox && name==='operation-count')return req.respond({contentType:'text/html;charset=utf-8',body:!state.opWrites && url.searchParams.get('projectId')==='p' ? operations['inbox-count'] : '<span>待处理 1</span>'});
        if(inbox && name==='operations')return req.respond({contentType:'text/html;charset=utf-8',body:operations.inbox});
        if(inbox && name==='manage')return req.respond({contentType:'text/html;charset=utf-8',body:operations['active-plan']});
        if(inbox && name==='schedule')state.plan=Object.fromEntries(new URLSearchParams(req.postData()));
        if (name==='operation-count') return req.respond({contentType:'text/html',body:state.opStage==='open'?'<span>1</span>':'<span></span>'});
        if (name==='operations' && state.holdPanel) {
            state.releasePanel=()=>req.respond({contentType:'text/html; charset=utf-8',body:operations.open}).catch(()=>{});
            return;
        }
        if (name==='operations')return req.respond({contentType:'text/html; charset=utf-8',body:!url.searchParams.get('projectId')?operations.empty:operations[state.opStage||'initial']});
        if (name==='operation') {
            const body=Object.fromEntries(new URLSearchParams(req.postData()));
            (state.opWrites||=[]).push(body);
            state.opStage=body.action==='start'?'open':'reviewed';
            return req.respond({status:200,headers:{'X-UI-Action':'1'},contentType:'application/json',body:JSON.stringify({code:200,message:'完成'})});
        }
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
        if (name==='claim') {
            const {browserKey}=JSON.parse(req.postData());
            assert.match(browserKey,/^[0-9a-f]{64}$/);
            if (state.audit&&!state.auditAsked) {
                state.auditAsked=true;
                return reply({token:'a'.repeat(64),action:'audit'});
            }
            return;
        }
        if (name==='result') {
            state.auditReply=JSON.parse(req.postData());
            state.endBrowser?.();
            return reply({accepted:true});
        }
        if (name==='replica') {
            state.previewCalls = (state.previewCalls || 0)+1;
            state.formType = req.headers()['content-type'];
            if (state.previewError) return req.respond({status:502,contentType:'application/json',body:JSON.stringify({code:502,message:'请上传单文件快照'})});
            const src = 'data:image/jpeg;base64,/9j/2Q==';
            const desktop = {originalPreview:src, draftPreview:src, changedPct:15,meanError:2,initialError:4};
            const data = {taskId:'replica-task',summary:'草稿 /new',sections:7,desktop,mobile:{...desktop,changedPct:22},
                limitations:['frameMismatch','clipped','imageMissing','revisionFailed','keptFirst','<img src=x>','constructor'],corrections:['resized'],
                actionConfirm:{...card,summary:'仅草稿',method:'POST',path:'/api/v1/pages',diffPreview:{valid:true,projectId:'p',siteId:'y',draftPath:'/new'}}};
            if (state.previewUnsafe) data.desktop.originalPreview='https://example.com/untrusted.jpg';
            if (state.holdPreview) {state.releasePreview=()=>reply(data);return;}
            return reply(data);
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
                experts:project==='p' && !site ? [personal] : [],
                projects:[{id:'p',name:'甲'},{id:'q',name:'乙'}],
                sites:project==='p'?[{id:'x',name:'旧店'},{id:'y',name:'新店'}]:project==='q'?[{id:'z',name:'分店'}]:[],
                skills:project?[{key:'sku',name:project+' 技能'},...analysisKeys.map(key=>({key,name:key})),{key:'repo_111111111111111111111111',name:'ui-design'}]:[],
            };
            if(inbox) {
                data.projects[0].name='晴窗园艺';
                data.providers[0].displayName='自接模型';
                data.providers[0].models[0].id='business-chat';
                data.defaultModel='business-chat';
                if(inbox==='personal')data.projects=[];
                if(!project)data.skills=[{key:'knowledge_search',name:'知识库检索'},{key:'content_brief_writer',name:'内容策划与写作'},{key:'repo_111111111111111111111111',name:'界面设计指导'}];
            }
            if (site==='y' && state.holdSite) {
                state.releaseSite=()=>reply(data);
                return;
            }
            return reply(data,state.failBoot?503:200);
        }
        const a = summary('a',state.running?'running':'completed');
        const b = summary('b',state.attempts<2?'waiting_confirm':'completed');
        if(state.previewHistory)Object.assign(b,{goal:'operation:discount:preview',sourceEntry:'operation'});
        if(inbox && name==='tasks')return reply({running:0,waitingConfirm:0,archivedCount:0,tasks:[]});
        if (name==='tasks') {
            const filter = url.searchParams.get('status');
            return reply({running: +state.running,waitingConfirm: +(state.attempts<2),archivedCount:0,
                tasks: [a,b].filter(row => !filter || (filter==='active_run' ? row.status==='running' : row.status===filter))});
        }
        if (name==='a') return reply(a);
        if(inbox && name==='turns' && state.submissions.length){
            const last=state.submissions.at(-1);
            return reply({task:{...summary('c','completed'),sessionId:3,goal:last.input,projectId:last.projectId,siteId:last.siteId},canSend:true,sessionId:3,
                items:[{kind:'user',content:last.input},{kind:'assistant',content:'回复'}]});
        }
        if (name==='turns') {
            const task = url.pathname.includes('/a/') ? a : b;
            if (state.restoreSeo) return reply({
                task:{...task,projectId:'p',siteId:state.site||''},canSend:true,sessionId:1,
                items:[{seq:1,kind:'user',content:'请根据报告起草标题'}, {seq:2,kind:'assistant',content:'正文中的其他描述',seoSuggestion:state.restoreSeo}],
            });
            if (state.restoreFlow) return reply({
                task:{...task,projectId:'p',siteId:state.site||''},canSend:true,sessionId:1,telemetry,workflowSteps:workflowSteps('seo'),
                items:[{seq:2,kind:'user',content:'品牌首页'},{seq:3,kind:'assistant',content:answer},{seq:4,kind:'user',content:'普通消息'},{seq:5,kind:'assistant',content:'普通回复'}],
            });
            return reply({task, canSend:task.status==='completed', sessionId:1,
                items:state.previewHistory?[{seq:1,kind:'user',content:task.goal}]:[{kind:'assistant',content:task.id + ' ' + task.status}],pendingActions:task.status==='waiting_confirm'?(state.pendingCards||[card]):[]});
        }
        if (name==='confirm' || name==='cancel') {
            state.attempts++;
            if(state.previewCalls)return reply({actionId:'change',status:name==='confirm'?'executed':'cancelled',result:{code:200,data:{id:'new-page'}}});
            return reply({actionId:'change',status:name==='confirm'?'executed':'cancelled'},state.attempts===1?503:200);
        }
        if (name==='stream') {
            const request = JSON.parse(req.postData());
            state.submissions.push(request);
            if(state.roleResult){
                const frames=[{kind:'meta',taskId:'c'},{kind:'role_match',taskId:'c',roleMatch:state.roleResult},{kind:'done',taskId:'c',text:'编辑建议'}];
                return req.respond({contentType:'text/event-stream',body:frames.map(v=>'data: '+JSON.stringify(v)+'\n\n').join('')});
            }
            if (request.researchId && state.seoSuggestion) {
                const frames=[{kind:'meta',taskId:'c'},{kind:'done',taskId:'c',text:'正文中的其他描述',seoSuggestion:state.seoSuggestion}];
                return req.respond({contentType:'text/event-stream',body:frames.map(frame=>'data: '+JSON.stringify(frame)+'\n\n').join('')});
            }
            if (request.operationMode==='preview') {
                const frames=[{kind:'meta',taskId:'c'}, {kind:'action_confirm',actionConfirm:card}, {kind:'done',taskId:'c',text:''}];
                return req.respond({contentType:'text/event-stream',body:frames.map(frame=>'data: '+JSON.stringify(frame)+'\n\n').join('')});
            }
            if(state.audit) {
                state.endBrowser=()=>req.respond({contentType:'text/event-stream',body:'data: {"kind":"done","taskId":"c","text":"诊断结果"}\n\n'});
                if (state.auditReply)state.endBrowser();
                return;
            }
            if(state.query || state.chart){
                const answer='业绩月表\n\n| 月份 | 销量 | 利润率 |\n| --- | --- | --- |\n| 一月 | 20 | -5% |\n| 二月 | 30 | 10% |\n\n总数：50';
                const steps=['analyst','supply','marketing','researcher','quality','editor','designer','audit_report','strategy_seo','security','privacy','sysops','incident','accessibility','support','cro','email','localization','market_us','market_gb','market_jp','market_de'].map(source=>({kind:'workflow_step',workflowStep:{source,workflow:'team',turnSeq:1,status:'success',runId:'id'}}));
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
    await page.waitForSelector('[data-wb-flow-scope]:not([hidden])');
    assert.equal(await page.evaluate(()=>document.activeElement.hasAttribute('data-wb-task-input')),true);
    assert.equal(await page.$eval('[data-wb-flow-error]',el=>el.hidden),true);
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
    assert.equal((await page.$$('[data-step-source]')).length,22);
    assert.equal(await page.$eval('[data-step-source="market_gb"] [data-step-name]',el=>el.textContent),'英国市场编辑');
    assert.equal(await page.$eval('[data-step-source="security"] [data-step-name]',el=>el.textContent),'安全审计员');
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

test('复刻草稿在单文件回退前保留输入，校验对比结果并由用户单独确认', async t => {
    const {page,state} = await start(t,true);
    await page.setViewport({width:390,height:844});
    await page.addStyleTag({path:path.join(__dirname,'../../css/ai-workbench.css')});
    await page.evaluate(()=>document.querySelector('[data-home-tabs]').classList.add('dash-page'));
    const form = '[data-wb-replica]';
    const field = name => form + ' [name="'+name+'"]';
    await page.evaluate(()=>window.postMessage({channel:'gowp.local.browser.v1',from:'extension',kind:'status',admin:location.origin,target:''},location.origin));
    await page.waitForSelector('[data-link=connected]');
    await page.click('[data-wb-replica-open]');
    await page.type(field('url'),'https://example.com/');
    await page.select(field('projectId'),'p');
    await page.waitForSelector(field('siteId')+' option[value="y"]');
    await page.select(field('siteId'),'y');
    await page.type(field('path'),'/new');
    state.previewError=true;
    await page.click('[data-replica-submit]');
    await page.waitForFunction(()=>document.querySelector('[data-replica-status]').textContent.includes('单文件快照'));
    assert.equal(await page.$eval('[name=path]',el=>el.value),'/new');
    assert.equal(await page.$eval('[data-wb-replica] details.wb-rep-files',el=>el.open),true);
    assert.equal(state.attempts,0);
    const choose = (name,bytes) => page.$eval(field(name),(el,size)=>{
        const dt = new DataTransfer();
        dt.items.add(new File([new Uint8Array(size)],'page.mhtml',{type:'multipart/related'}));
        el.files=dt.files;
    },bytes);
    await choose('mobileSnapshot',22);
    await page.click('[data-replica-submit]');
    assert.match(await page.$eval('[data-replica-status]',el=>el.textContent),/MHTML/);
    await choose('snapshot',12*1024*1024);
    await page.click('[data-replica-submit]');
    assert.match(await page.$eval('[data-replica-status]',el=>el.textContent),/12 MiB/);
    assert.equal(state.previewCalls,1);
    await choose('snapshot',28);
    state.previewError=false;
    state.previewUnsafe=true;
    await page.click('[data-replica-submit]');
    await page.waitForFunction(()=>document.querySelector('[data-replica-status]').classList.contains('form-error'));
    assert.equal(await page.$('[data-ok]'),null);
    assert.ok(!state.seen.includes('/untrusted.jpg'));
    state.previewUnsafe=false;
    state.holdPreview=true;
    await page.click('[data-replica-submit]');
    await page.waitForSelector('[data-replica-submit]:disabled');
    await page.evaluate(()=>document.querySelector('[data-replica-submit]').click());
    await t.test('等待预演期间仅一次请求',async()=>{
        for (let i=0;i<50 && !state.releasePreview;i++) await new Promise(resolve=>setTimeout(resolve,20));
        assert.equal(state.previewCalls,3);
        assert.match(state.formType,/^multipart\/form-data/);
        await state.releasePreview();
    });
    await page.waitForSelector('[data-ok]');
    assert.equal(state.attempts,0);
    assert.equal(await page.$eval('[data-rep-sections]',el=>el.textContent),'7');
    assert.match(await page.$eval('[data-rep-target]',el=>el.textContent),/新店/);
    assert.equal(await page.$('[data-rep-notes] img'),null);
    const notes = await page.$eval('[data-rep-notes]',el=>el.textContent);
    assert.match(notes,/不同帧.*截图范围.*未在离线截图中加载.*未通过渲染.*同时改善.*未识别的限制/);
    assert.doesNotMatch(notes,/frameMismatch|constructor|<img/);
    assert.match(await page.$eval('[data-rep-fixes]',el=>el.textContent),/调整内容宽度和留白/);
    assert.equal(await page.$eval('[data-rep-change]',el=>el.textContent),'15.00%');
    assert.deepEqual(state.errors,[]);
    await page.click('[data-rep-view=mobile]');
    assert.equal(await page.$eval('[data-rep-change]',el=>el.textContent),'22.00%');
    await page.click('[data-rep-forward]');
    assert.equal(await page.evaluate(()=>document.activeElement.hasAttribute('data-cancel')),true);
    assert.equal(state.attempts,0);
    await page.click('[data-ok]');
    await page.waitForSelector('[data-wb-open-draft]:not([hidden])');
    assert.equal(await page.$eval('[data-wb-open-draft]',el=>el.href),'http://app.test/workbench?id=new-page');
    assert.equal(state.attempts,1);
    assert.equal(state.seen.some(url=>/publish|\/stream|\/turns/.test(url)),false);
    assert.deepEqual(state.errors,[]);
});

test('离开复刻弹窗时不接收迟到预演也不复用快照', async t => {
    const {page,state} = await start(t,true);
    await page.evaluate(()=>window.postMessage({channel:'gowp.local.browser.v1',from:'extension',kind:'status',admin:location.origin,target:''},location.origin));
    await page.waitForSelector('[data-link=connected]');
    await page.click('[data-wb-replica-open]');
    await page.type('[name=url]','https://example.com/');
    await page.select('[name=projectId]','p');
    await page.waitForSelector('[name=siteId] option[value="y"]');
    await page.type('[name=path]','/new');
    state.holdPreview=true;
    await page.click('[data-replica-submit]');
    for (let i=0;i<50 && !state.releasePreview;i++) await new Promise(resolve=>setTimeout(resolve,20));
    assert.ok(state.releasePreview);
    await page.keyboard.press('Escape');
    await page.waitForSelector('[data-wb-replica]:not([open])');
    await state.releasePreview();
    await page.evaluate(()=>window.postMessage({channel:'gowp.local.browser.v1',from:'extension',kind:'status',admin:location.origin,target:''},location.origin));
    await page.waitForSelector('[data-link=connected]');
    await page.click('[data-wb-replica-open]');
    assert.equal(await page.$eval('[name=url]',el=>el.value),'');
    assert.equal(await page.$eval('[data-replica-submit]',el=>el.disabled),false);
    assert.equal(await page.$('[data-ok]'),null);
    assert.equal(state.attempts,0);
    assert.deepEqual(state.errors,[]);
});

test('仓库技能在明确要求时提示预览，手动调用按只读模式携带当前工程',async t=>{
    const {page,state}=await start(t,true);
    await page.select('[data-wb-project-select]','p');
    const key='repo_111111111111111111111111';
    await page.waitForSelector('[data-skill-key="'+key+'"]');
    const address='https://github.com/example/repo/tree/main/ui';
    const offer=async text=>page.$eval('[data-wb-task-input]',(el,text)=>{
        el.value=text;
        el.dispatchEvent(new Event('input',{bubbles:true}));
        const link=document.querySelector('[data-repo-intent]');
        return link.hidden?'':link.href;
    },text);
    assert.equal(await offer('不要安装 '+address),'');
    assert.equal(await offer('请介绍 '+address),'');
    assert.equal(await offer('安装 https://github.com.evil.test/example/repo'),'');
    const target=new URL(await offer('帮我导入 '+address));
    assert.equal(target.pathname,'/admin/ai/skills');
    assert.equal(target.searchParams.get('repository'),address);
    assert.equal(target.searchParams.get('project'),'p');
    assert.deepEqual(state.submissions,[]);
    await offer('卡片悬浮放大');
    await page.click('[data-skill-key="'+key+'"]');
    await page.click('[data-wb-task-create]');
    await page.waitForSelector('[data-wb-turns] [data-wb-read]');
    const req=state.submissions[0];
    assert.equal(req.executionMode,'readonly');
    assert.equal(req.skillKey,key);
    assert.equal(JSON.parse(req.skillInput).query,'卡片悬浮放大');
    assert.deepEqual(state.errors,[]);
});

test('本机快照只保留在浏览器，核对来源与范围后显式预演，拒绝覆盖、过期和串工程',async t=>{
    const {page,state}=await start(t,true);
    await page.setViewport({width:390,height:844});
    await page.addStyleTag({path:path.join(__dirname,'../../css/ai-workbench.css')});
    await page.evaluate(()=>{
        document.querySelector('[data-home-tabs]').classList.add('dash-page');
        const native=window.fetch;
        window.fetch=(url,init)=>{
            if(init?.body instanceof FormData)window.preview=init.body;
            return native(url,init);
        };
    });
    const url='https://example.org/shop/';
    const send=(kind,n,source=url)=>page.evaluate(({kind,n,source,url})=>new Promise(resolve=>{
        const id=String(n).repeat(64);
        const raw='Snapshot-Content-Location: '+url+'\r\nMIME-Version: 1.0\r\nContent-Type: multipart/related; boundary="gowp-0123456789"\r\n\r\n--gowp-0123456789\r\nContent-Type: text/html; charset=utf-8\r\nContent-Location: '+source+'\r\nContent-Transfer-Encoding: base64\r\n\r\nPGgxPkhlbGxvPC9oMT4=\r\n--gowp-0123456789--\r\n';
        function receive(e) {
            if(e.data?.kind==='snapshotAck'&&e.data.id===id) {
                window.removeEventListener('message',receive);
                resolve(e.data.ok||e.data.reason);
            }
        }
        window.addEventListener('message',receive);
        window.postMessage({channel:'gowp.local.browser.v1',from:'extension',kind,url,id,
            ...(kind==='snapshot'?{data:btoa(raw),name:'public-page.mhtml',resources:5,missing:n===5?0:2}:{})},location.origin);
    }),{kind,n,source,url});
    assert.equal(await send('snapshotStart',1),'forbidden');
    await page.evaluate(()=>window.postMessage({channel:'gowp.local.browser.v1',from:'extension',kind:'status',admin:location.origin,target:''},location.origin));
    await page.waitForSelector('[data-link=connected]');
    assert.equal(await send('snapshotStart',1),true);
    await page.select('[data-wb-project-select]','p');
    await page.waitForSelector('[data-wb-site-select] option[value=y]');
    assert.equal(await send('snapshot',1),'scope');
    await page.select('[data-wb-site-select]','y');
    await page.waitForSelector('[data-wb-replica-open]:enabled');
    assert.equal(await send('snapshotStart',2),true);
    assert.equal(await send('snapshot',2,'https://example.org/other'),'invalid');
    assert.equal(await send('snapshotStart',3),true);
    assert.equal(await send('snapshot',3),true);
    assert.equal(await page.$eval('[data-wb-snapshot-url]',el=>el.textContent),url);
    assert.equal(await page.$eval('[data-wb-snapshot-count]',el=>el.textContent),'5');
    assert.equal(await page.$eval('[data-wb-snapshot-missing]',el=>el.textContent),'2');
    assert.equal(await page.$eval('[data-wb-browser-grant]',el=>el.hidden),true);
    assert.match(await page.$eval('[data-wb-snapshot-help]',el=>!el.hidden&&el.textContent),/轮播.*MHTML/);
    assert.equal(await send('snapshotStart',4),'busy');
    await page.click('[data-wb-snapshot-remove]');
    assert.equal(await page.$('[data-wb-snapshot]:not([hidden])'),null);
    assert.equal(await page.$eval('[data-wb-browser-grant]',el=>el.hidden),false);
    await page.evaluate(()=>window.postMessage({channel:'gowp.local.browser.v1',from:'extension',kind:'status',admin:location.origin,target:'https://example.org'},location.origin));
    await page.waitForSelector('[data-wb-browser-consent]:not([hidden])');
    assert.equal(await send('snapshotStart',5),true);
    assert.equal(await send('snapshot',5),true);
    assert.equal(await page.$eval('[data-wb-browser-grant]',el=>el.hidden),true);
    assert.equal(await page.$eval('[data-wb-snapshot-help]',el=>el.hidden),true);
    assert.equal(await page.$eval('[data-wb-snapshot]',el=>el.scrollWidth<=el.clientWidth+1),true);
    await page.click('[data-wb-snapshot-apply]');
    await page.waitForSelector('[data-wb-replica][open]');
    const field=name=>'[data-wb-replica] [name="'+name+'"]';
    assert.equal(await page.$eval(field('url'),el=>el.readOnly&&el.value),url);
    assert.equal(await page.$eval(field('projectId'),el=>el.disabled&&el.value),'p');
    assert.equal(await page.$eval(field('siteId'),el=>el.disabled&&el.value),'y');
    assert.equal(await page.$eval(field('snapshot'),el=>el.disabled&&el.files[0].name),'public-page.mhtml');
    await page.type(field('path'),'/new');
    assert.equal(await send('snapshotStart',6),'busy');
    await page.$eval(field('url'),el=>el.value='https://example.org/other');
    await page.click('[data-replica-submit]');
    await page.waitForSelector('[data-replica-status].form-error');
    assert.equal(state.previewCalls,undefined);
    assert.equal(await page.evaluate(()=>window.preview),undefined);
    assert.equal(state.submissions.length,0);
    await page.evaluate(()=>window.postMessage({channel:'gowp.local.browser.v1',from:'extension',kind:'status',admin:'',target:''},location.origin));
    await page.waitForSelector('[data-link=offline]');
    assert.equal(await page.$eval(field('snapshot'),el=>el.files.length),0);
    assert.equal(await page.$eval(field('path'),el=>el.value),'/new');
    assert.equal(await page.$eval('[data-replica-submit]',el=>el.disabled),true);
    await page.click('[data-replica-close]');
    await page.evaluate(()=>window.postMessage({channel:'gowp.local.browser.v1',from:'extension',kind:'status',admin:location.origin,target:''},location.origin));
    await page.waitForSelector('[data-link=connected]');
    assert.equal(await send('snapshotStart',7),true);
    assert.equal(await send('snapshot',7),true);
    await page.click('[data-wb-snapshot-apply]');
    await page.type(field('path'),'/new');
    await page.click('[data-replica-submit]');
    await page.waitForSelector('[data-ok]');
    assert.deepEqual(await page.evaluate(()=>['url','projectId','siteId','path','snapshot'].map(k=>window.preview.get(k)?.name||window.preview.get(k))),[url,'p','y','/new','public-page.mhtml']);
    assert.equal(state.previewCalls,1);
    assert.equal(state.attempts,0);
    assert.equal(await page.$('[data-wb-snapshot]:not([hidden])'),null);
    assert.deepEqual(state.errors,[]);
});

test('本机一键诊断保留已有输入，仅明确勾选后发送只读问题，回传字段仅含结构样本',async t=>{
    const {page,state}=await start(t,true);
    state.audit=true;
    const prompt='[data-wb-task-input]', check='[data-wb-browser-use]', button='[data-wb-browser-diagnose]';
    await page.evaluate(()=>{
        const channel='gowp.local.browser.v1';
        const send=(data)=>window.postMessage({channel,from:'extension',...data},location.origin);
        window.addEventListener('message',e=>{
            const {from,kind,id,job}=e.data||{};
            if(from!=='workbench')return;
            if(kind==='start')send({kind,id,ok:true});
            if(kind==='job'&&job.action==='audit')send({kind,id,ok:true,result:{url:'https://example.org/shop',title:'Shop',text:'',refs:[],confirmed:false,
                audit:{description:'Shop online',headings:[{level:1,text:'Shop',private:'skip'}],images:10,missingAlt:1,links:5,unlabeledLinks:0,navLinks:4,actions:['See more'],
                    viewportWidth:390,contentWidth:410,bodyFontSize:16,bodyColor:'#000000',background:'#ffffff',fontFamily:'Arial',truncated:false,private:'skip'}}});
        });
        send({kind:'status',admin:location.origin,target:'https://example.org'});
    });
    await page.waitForSelector(button+':enabled');
    await page.type(prompt,'my question');
    await page.click(button);
    assert.equal(await page.$eval(prompt,el=>el.value),'my question');
    await page.$eval(prompt,el=>el.value='');
    await page.click(button);
    assert.match(await page.$eval(prompt,el=>el.value),/audit.*H1.*alt.*SEO.*3.*400/);
    assert.equal(await page.$eval(check,el=>el.checked),false);
    assert.equal(await page.$eval('[data-wb-task-create]',el=>el.disabled),true);
    await page.type(prompt,' compare');
    await page.keyboard.press('Enter');
    assert.equal(state.submissions.length,0);
    await page.click(check);
    await page.evaluate(()=>window.postMessage({channel:'gowp.local.browser.v1',from:'extension',kind:'status',admin:location.origin,target:'https://example.org'},location.origin));
    await page.waitForSelector('[data-wb-task-create]:disabled');
    assert.equal(await page.$eval(check,el=>el.checked),false);
    await page.click(check);
    await page.click('[data-wb-task-create]');
    await page.waitForFunction(()=>document.body.textContent.includes('诊断结果'));
    const request=state.submissions[0];
    assert.equal(request.browserOrigin,'https://example.org');
    assert.equal(request.executionMode,'readonly');
    assert.match(request.input,/compare/);
    assert.equal(request.browserKey,state.auditReply.browserKey);
    assert.equal(state.auditReply.ok,true);
    assert.deepEqual(state.auditReply.result.audit.headings,[{level:1,text:'Shop'}]);
    assert.equal(state.auditReply.result.audit.private,undefined);
    assert.equal(await page.$eval(check,el=>el.checked),false);
    assert.deepEqual(state.errors,[]);
});

const opOpen='[data-wb-manage="operations"]',opRow='[data-operation-metric="netSalesCents"]';
async function showOperations(page){
    await page.click(opOpen);
    await page.waitForSelector('[data-drawer] [data-wb-operations]');
}
async function pickShop(page){
    await page.select('[data-wb-project-select]','p');
    await page.waitForSelector('[data-wb-site-select] option[value="y"]');
}
test('经营行动专家方案仅绑定到明确发送的方案任务，复查仅使用已启用工具',async t=>{
    const {page,state}=await start(t,true);
    await page.setViewport({width:390,height:844});
    state.opStage='reviewed';
    await pickShop(page);
    await showOperations(page);
    await page.click('[data-op-contributions] summary');
    assert.match(await page.$eval('[data-reviewed-expert="analyst"]',el=>el.innerText),/经营分析师/);
    assert.match(await page.$eval('[data-plan-by="analyst"]',el=>el.innerText),/经营分析师/);
    await page.click('[data-drawer-close]');
    await page.waitForSelector('[data-drawer][hidden]');
    await page.click('[data-wb-manage="tools"]');
    await page.waitForSelector('[data-tool-review] button');
    await page.click('[data-tool-review] button');
    await page.waitForSelector('[data-operation-review]');
    assert.match(await page.$eval('[data-operation-review]',el=>el.innerText),/核对到货周期再补货/);
    assert.equal(state.lastReview.toolKey,'my_review_outOfStock');
    assert.equal(state.lastReview.version,'2');
    assert.equal(state.lastReview.projectId,'p');
    assert.equal(state.submissions.length,0);
    await page.click('[data-drawer-close]');
    await page.waitForSelector('[data-drawer][hidden]');
    state.opStage='open';
    await showOperations(page);
    await page.select(opRow+' [data-op-expert]','analyst');
    await page.click(opRow+' [data-operation-assist="plan"]');
    await page.waitForSelector('[data-wb-operation]:not([hidden])');
    assert.match(await page.$eval('[data-wb-operation-label]',el=>el.textContent),/经营分析师/);
    assert.equal(state.submissions.length,0);
    await page.click('[data-wb-task-create]');
    await page.waitForSelector('[data-wb-task-detail][data-status="completed"]');
    assert.equal(state.submissions[0].operationMode,'plan');
    assert.equal(state.submissions[0].operationExpert,'analyst');
    assert.equal(state.submissions[0].specialist,undefined);
    assert.deepEqual(state.errors,[]);
});
test('经营行动全局引导、立项、记录人工处理、复用巡检，不需自动调用模型',async t=>{
    const {page,state}=await start(t,true);
    await page.setViewport({width:390,height:844});
    await showOperations(page);
    await page.click('[data-operation-choose]');
    await page.waitForSelector('[data-drawer][hidden]');
    assert.equal(await page.evaluate(()=>document.activeElement.hasAttribute('data-wb-project-select')),true,await page.evaluate(()=>document.activeElement.outerHTML.slice(0,250)));
    await pickShop(page);
    await showOperations(page);
    assert.match(await page.$eval(opRow,el=>el.textContent),/1200.99/);
    assert.ok(await page.$('[data-operation-gap]'));
    await page.click(opRow+' [value=start]');
    await page.waitForSelector(opRow+'[data-operation-state="open"]');
    assert.equal(state.opWrites[0].projectId,'p');
    assert.equal(state.opWrites[0].metric,'netSalesCents');
    await page.waitForFunction(()=>document.querySelector('#wb-operation-count').textContent==='1');
    await page.click(opRow+' .aop-note summary');
    await page.waitForSelector(opRow+' textarea:enabled');
    await page.type(opRow+' textarea','checked sales');
    await page.click('[data-manager-refresh]');
    assert.equal(await page.$eval(opRow+' textarea',el=>el.value),'checked sales');
    assert.equal(await page.$eval('[data-operation-error]',el=>el.hidden),false);
    await page.click(opRow+' [value=handled]');
    await page.waitForSelector(opRow+'[data-operation-state="reviewed"]');
    assert.equal(state.opWrites[1].note,'checked sales');
    assert.equal(state.opWrites[1].version,'7');
    assert.equal(await page.$('[data-wb-operations] script'),null);
    await page.click(opRow+' [data-operation-schedule]');
    await page.waitForSelector('[data-schedule-draft][open] textarea:enabled');
    assert.match(await page.$eval('[data-schedule-draft] textarea',el=>el.value),/净销售额.*\n.*复核/);
    assert.equal(await page.$eval('[data-schedule-draft] select',el=>el.value),'operations');
    assert.equal(state.submissions.length,0);
    assert.deepEqual(state.errors,[]);
});
test('经营行动预演不覆盖草稿，绑定版本与工程再显式发送，阻断跨范围与混合工具',async t=>{
    const {page,state}=await start(t,true);
    state.opStage='open';
    await pickShop(page);
    await page.type('[data-wb-task-input]','unsent');
    await showOperations(page);
    await page.click('[data-operation-assist="plan"]');
    assert.equal(await page.$eval('[data-wb-task-input]',el=>el.value),'unsent');
    await page.waitForSelector('[data-operation-error]:not([hidden])');
    await page.click('[data-drawer-close]');
    await page.waitForSelector('[data-drawer][hidden]');
    await page.$eval('[data-wb-task-input]',el=>el.value='');
    await showOperations(page);
    await page.click('.aop-preview summary');
    await page.type('[data-op-name]','First order');
    await page.type('[data-op-rate]','10');
    await page.select('[data-op-audience]','first');
    await page.click('[data-op-kind=discount] [data-operation-assist="preview"]');
    await page.waitForSelector('[data-wb-operation]:not([hidden])');
    assert.match(await page.$eval('[data-wb-task-input]',el=>el.value),/净销售额.*\n.*First order.*10%.*仅首单/);
    assert.equal(await page.$eval('[data-wb-workflow="operations"]',el=>el.disabled),true);
    assert.equal(await page.$eval('[data-wb-assist="team"]',el=>el.disabled),true);
    await page.select('[data-wb-project-select]','q');
    assert.equal(await page.$eval('[data-wb-project-select]',el=>el.value),'p');
    assert.equal(state.submissions.length,0);
    await page.click('[data-wb-task-create]');
    await page.waitForSelector('[data-wb-task-detail][data-status="waiting_confirm"]');
    const req=state.submissions[0];
    assert.equal(req.operationId,'3be12f8d-f79f-4ab6-821f-5420809e22ef');
    assert.equal(req.operationVersion,7);
    assert.equal(req.operationMode,'preview');
    assert.equal(req.operationKind,'discount');
    assert.deepEqual(JSON.parse(req.operationBody),{name:'First order',firstOrder:true,percentOff:10});
    assert.equal(await page.$eval('[data-wb-task-create]',el=>el.disabled),true);
    await page.click('[data-operation-return]');
    await page.waitForSelector(opRow+'[data-operation-state=open]',{timeout:4000});
    assert.equal(req.executionMode,'confirm');
    assert.equal(req.taskId,undefined);
    assert.equal(req.projectId,'p');
    assert.equal(req.siteId,undefined);
    assert.equal(req.browserKey,undefined);
    assert.equal(req.input,undefined);
    assert.equal(req.model,undefined);
    assert.ok(await page.$('.ai-wb-confirm-card [data-ok]'));
    assert.equal(state.attempts,0);
    assert.deepEqual(state.errors,[]);
});

test('经营行动刷新已打开的抽屉保持工程范围，能继续立项、关闭和再次打开',async t=>{
    const {page,state}=await start(t,true);
    await pickShop(page);
    await showOperations(page);
    assert.equal(new URL(page.url()).searchParams.get('project'),'p');
    await page.reload({waitUntil:'networkidle2'});
    await page.waitForSelector('[data-wb-operations][data-project=p]',{timeout:4000});
    await page.click(opRow+' [value=start]');
    await page.waitForSelector(opRow+'[data-operation-state=open]',{timeout:4000});
    await page.click('[data-drawer-close]');
    await page.waitForSelector('[data-drawer][hidden]');
    await showOperations(page);
    assert.ok(await page.$(opRow+'[data-operation-state=open]'));
    assert.equal(state.submissions.length,0);
    assert.deepEqual(state.errors,[]);
});

test('经营行动折扣草稿确认卡展示实际参数，其他条件保留原始明细',async t=>{
    const {page,state}=await start(t);
    const discount={actionId:'change',summary:'待确认',method:'POST',path:'/api/v1/discounts/drafts',diffPreview:{name:'<b>活动</b>',projectId:'p',firstOrder:true,percentOff:10}};
    state.previewHistory=true;
    state.pendingCards=[discount,{...discount,actionId:'extra',diffPreview:{...discount.diffPreview,code:'other'}}];
    await pickShop(page);
    await page.click('[data-wb-rail-toggle]');
    await page.waitForSelector('[data-task-id=b]');
    await page.click('[data-task-id=b]');
    await page.waitForSelector('.ai-wb-draft',{timeout:4000});
    assert.equal(await page.$eval('[data-wb-task-goal]',el=>el.textContent),'预演折扣草稿');
    assert.equal(await page.$eval('[data-task-id=b] .ai-wb-task-goal',el=>el.textContent),'预演折扣草稿');
    assert.doesNotMatch(await page.$eval('[data-wb-task-detail]',el=>el.textContent),/operation:discount:preview/);
    assert.match(await page.$eval('.ai-wb-draft',el=>el.textContent),/甲.*p.*<b>活动<.b>.*10%.*仅首单/s);
    assert.equal(await page.$('.ai-wb-draft b'),null);
    assert.equal(await page.$('.ai-wb-draft [data-all]'),null);
    assert.equal(await page.$eval('.ai-wb-draft-params',el=>el.open),false);
    assert.match(await page.$eval('.ai-wb-confirm-card > pre',el=>el.textContent),/other/);
    await page.click('.ai-wb-draft-params summary');
    assert.deepEqual(await page.$eval('.ai-wb-draft-params pre',el=>JSON.parse(el.textContent)),discount.diffPreview);
    assert.equal(state.attempts,0);
    assert.deepEqual(state.errors,[]);
});

const sampleProduct = '33333333-3333-4333-8333-333333333333';
const sampleOrder = {
    sourceId:'11111111-1111-4111-8111-111111111111',
    warehouseId:'22222222-2222-4222-8222-222222222222',
    code:'PO-QW-1', skuCode:'STOCK-1', unitPrice:'10.50', quantity:3, currency:'CNY'
};
for (const [kind,fields] of Object.entries({
    product:{productId:sampleProduct, subtitle:'Sunny window'},
    seo:{productId:sampleProduct, seoTitle:'Sunny',seoDescription:'Light and shade'},
    purchase:sampleOrder,
})) {
    test('经营行动预演 '+kind+' 只提交选中草稿的锁定参数',async t=>{
        const {page,state}=await start(t,true);
        state.opStage='open';
        state.noModel=kind!=='product';
        await pickShop(page);
        await showOperations(page);
        const group='[data-op-kind="'+kind+'"]';
        const make=group+' [data-operation-assist=preview]';
        const field=key=>group+' [data-op-field="'+key+'"]';
        await page.click(group+' summary');
        await page.click(make);
        assert.equal(await page.$eval('[data-wb-operation]',el=>el.hidden),true);
        for(const [key,value] of Object.entries(fields)) {
            if(kind==='seo'&&key==='productId'){
                await page.select(field(key),'manual');
                await page.waitForSelector(group+' [data-op-manual] input:enabled');
                await page.type(group+' [data-op-manual] input',value);
            }else if(key.endsWith('Id')){
                await page.select(field(key),value);
            }else {
                await page.type(field(key),key==='currency'?value.toLowerCase():String(value));
            }
        }
        if(kind==='seo'){
            await page.type(field('seoDescription'),'<b>');
            await page.click(make);
            assert.equal(await page.$eval(field('seoDescription'),el=>el.validity.customError),true);
            assert.equal(await page.$eval('[data-wb-operation]',el=>el.hidden),true);
            await page.$eval(field('seoDescription'),el=>el.value=el.value.replace('<b>',''));
        }
        if(kind==='purchase'){
            assert.equal(await page.$eval(group+' [data-warehouse]',el=>el.disabled),false);
        }
        await page.click(make);
        await page.waitForSelector('[data-wb-operation]:not([hidden]) [data-op-locked]:not([hidden])',{timeout:3500});
        assert.equal(state.submissions.length,0);
        const original=await page.$eval('[data-op-values]',el=>el.textContent);
        assert.match(original,kind==='purchase'?/10\.50/:/Sunny/);
        assert.equal(await page.$eval('[data-wb-task-input]',el=>el.readOnly),true);
        assert.equal(await page.$eval('[data-wb-send-label]',el=>el.textContent),'发起预演');
        await page.waitForSelector('[data-op-preview-hint]:not([hidden])');
        await page.type('[data-wb-task-input]',' Extra');
        await page.keyboard.press('Enter');
        assert.equal(await page.$eval('[data-wb-task-input]',el=>el.value),original);
        assert.equal(state.submissions.length,0);
        assert.equal(await page.$eval('[data-op-values]',el=>el.textContent),original);
        await page.click('[data-wb-task-create]');
        await page.waitForSelector('[data-wb-task-detail][data-status="waiting_confirm"]');
        const req=state.submissions[0];
        assert.deepEqual(Object.keys(req).sort(),['executionMode','operationBody','operationId','operationKind','operationMode','operationVersion','projectId']);
        assert.equal(state.attempts,0);
        assert.ok(await page.$('.ai-wb-confirm-card [data-ok]'));
        assert.equal(req.operationKind,kind);
        assert.equal(req.operationMode,'preview');
        assert.equal(req.executionMode,'confirm');
        assert.deepEqual(JSON.parse(req.operationBody),fields);
        assert.deepEqual(state.errors,[]);
    });
}

test('经营行动草稿确认卡核对商品前后差异、采购原价，未知字段不折叠',async t=>{
    const {page,state}=await start(t);
    const product={projectId:'p',name:'草稿',productId:sampleProduct,revision:'abc'};
    const copy={summary:'核对',method:'POST',path:'/api/v1/products/draft-copy'};
    const seo={...product,before:{seoTitle:'旧标题',seoDescription:'旧文案'},after:{seoTitle:'新标题',seoDescription:'新文案'}};
    state.pendingCards=[
        {...copy,actionId:'product',diffPreview:{...product,before:{subtitle:''},after:{subtitle:'<b>文字</b>'}}},
        {...copy,actionId:'seo',diffPreview:seo},
        {...copy,actionId:'purchase',path:'/api/v1/purchase/drafts',summary:'测试供应商，广州仓',diffPreview:{...sampleOrder,projectId:'p',remark:''}},
        {...copy,actionId:'extra',diffPreview:{...seo,after:{...seo.after,unknown:'extra'}}},
    ];
    await pickShop(page);
    await page.click('[data-wb-rail-toggle]');
    await page.waitForSelector('[data-task-id=b]');
    await page.click('[data-task-id=b]');
    await page.waitForSelector('.ai-wb-draft',{timeout:3500});
    const cards=await page.$$eval('.ai-wb-draft',nodes=>nodes.map(n=>n.innerText));
    assert.equal(cards.length,3);
    assert.match(cards[0],/草稿.*abc.*原副标题.*—.*新副标题.*<b>文字<.b>/s);
    assert.match(cards[1],/旧标题.*新标题.*旧文案.*新文案/s);
    assert.match(cards[2],/PO-QW-1.*STOCK-1.*3.*CNY 10\.50/s);
    assert.equal(await page.$('.ai-wb-draft b'),null);
    assert.match(await page.$eval('.ai-wb-confirm-card > pre',el=>el.textContent),/unknown/);
    assert.equal(state.attempts,0);
    assert.deepEqual(state.errors,[]);
});

test('个人角色切换范围即时清理，手选提交身份和版本，自动命中展示实际来源',async t=>{
    const {page,state}=await start(t,true);
    await pickShop(page);
    const select='[data-wb-specialist]';
    await page.waitForSelector(select+' option[data-version]');
    await page.select(select, personal.id);
    assert.equal(await page.$eval('[data-wb-skill-open]',el=>el.disabled),true);
    await page.select('[data-wb-site-select]','y');
    assert.equal(await page.$(select+' option[data-version]'),null);
    await page.waitForSelector('[data-wb-site-select]:enabled');
    await page.select('[data-wb-site-select]','');
    await page.waitForSelector(select+' option[data-version]');
    await page.select(select,personal.id);
    state.roleResult={base:'market_jp',name:personal.name,source:'manual',reason:'profile',skillKey:'knowledge_search'};
    await page.type('[data-wb-task-input]','写标题');
    await page.click('[data-wb-task-create]');
    await page.waitForSelector('[data-wb-turns] [data-role-name]');
    assert.deepEqual(state.submissions.map(s=>[s.expertId,s.expertVersion,s.specialist,s.executionMode]),[[personal.id,3,undefined,'readonly']]);
    assert.equal(await page.$eval('[data-wb-turns] [data-role-reason]',el=>el.textContent),'手动指定');
    assert.equal(await page.$eval('[data-wb-turns] [data-role-skill-label]',el=>el.textContent),'知识检索');
    await page.click('[data-wb-role-reset]');
    state.roleResult={base:'market_jp',name:personal.name,source:'auto',reason:'profile'};
    await page.type('[data-wb-task-input]','日本站商品标题');
    await page.click('[data-wb-task-create]');
    await page.waitForFunction(()=>document.querySelectorAll('[data-wb-turns] [data-role-reason]').length===2);
    assert.equal(await page.$$eval('[data-wb-turns] [data-role-reason]',els=>els.at(-1).textContent),'命中个人角色的匹配词');
    await page.click('[data-wb-auto-role]');
    await page.type('[data-wb-task-input]','只读');
    await page.click('[data-wb-task-create]');
    await page.waitForFunction(()=>document.querySelectorAll('[data-wb-turns] [data-role-reason]').length===3);
    assert.equal(state.submissions.at(-1).disableAutoRole,true);
    assert.deepEqual(state.errors,[]);
});

test('角色管理试匹配不发送模型请求，预览粘贴内容后编辑保存并刷新工作台',async t=>{
    const {page,state}=await start(t,true);
    await page.setViewport({width:390,height:844});
    await pickShop(page);
    await page.type('[data-wb-task-input]','日本站商品标题');
    await page.click('[data-wb-manage="experts"]');
    await page.waitForSelector('[data-expert-try]');
    assert.equal(await page.$eval('[data-expert-try] [name=input]',el=>el.value),'日本站商品标题');
    assert.ok(state.seen.some(s=>s.includes('/manage/experts?projectId=p&siteId=')&&!s.includes('input=')));
    await page.click('[data-expert-try] [type=submit]');
    await page.waitForSelector('[data-expert-match-result]');
    assert.equal(await page.$eval('[data-experts] article [name=base]',el=>el.value),'market_jp');
    assert.equal(await page.$eval('[data-experts] article [name=reviewer]',el=>el.value),'quality');
    await page.click('[data-expert-import] > summary');
    await page.click('[data-expert-import] details > summary');
    await page.type('#expert-markdown','# 隐私审查');
    await page.click('[data-expert-import] details [type=submit]');
    const preview='[data-expert-preview]';
    await page.waitForSelector(preview);
    assert.deepEqual(state.roleWrites.map(([name,data])=>[name,data.projectId]),[['match','p'],['preview','p']]);
    assert.equal(state.roleWrites[1][1].markdown,'# 隐私审查');
    assert.equal(await page.$eval(preview+' [name=enabled]',el=>el.checked),false);
    assert.equal(await page.$eval(preview+' [name=base]',el=>el.value),'privacy');
    await page.focus(preview+' [name=name]');
    await page.keyboard.press('End');
    await page.keyboard.type('员');
    const count=state.seen.filter(s=>s.startsWith('/bootstrap')).length;
    await page.click(preview+' button[type=submit]');
    await page.waitForSelector(preview,{hidden:true});
    await page.waitForSelector('[data-wb-specialist]:enabled');
    assert.ok(state.seen.filter(s=>s.startsWith('/bootstrap')).length>count);
    assert.equal(state.roleWrites[2][1].name,'隐私审查员');
    assert.equal(state.roleWrites[2][1].enabled,undefined);
    await page.click('[data-experts] article [value=disable]');
    await page.waitForFunction(()=>document.querySelector('[data-wb-specialist]').disabled===false);
    assert.equal(state.roleWrites.at(-1)[1].action,'disable');
    assert.equal(state.roleWrites.at(-1)[1].version,'3');
    assert.deepEqual(state.submissions,[]);
    assert.deepEqual(state.errors,[]);
});

test('单人角色只读，示例仅填入空白提问，继续对话保留，切换会话清除',async t=>{
    const {page,state}=await start(t,true);
    await page.setViewport({width:390,height:844});
    const select='[data-wb-specialist]';
    await page.waitForSelector(select+':enabled');
    const roles=await page.$$eval(select+' option[value]:not([value=""])',opts=>opts.map(o=>[o.value,o.text,o.dataset.example]));
    assert.equal(new Set(roles.map(([id])=>id)).size,21);
    assert.ok(roles.every(([,name,example])=>name&&example));
    await page.select(select,'security');
    await page.waitForSelector('[data-wb-role-limit]',{visible:true});
    assert.equal(await page.$eval('[data-wb-mode-label]',el=>el.closest('button').disabled),true);
    assert.equal(await page.$eval('[data-wb-workflow="seo"]',el=>el.disabled),true);
    await page.focus('[data-wb-role-example]');
    await page.keyboard.press('Enter');
    const query=await page.$eval('[data-wb-task-input]',el=>el.value);
    assert.match(query,/脱敏/);
    assert.equal(await page.$eval('[data-wb-role-example]',el=>el.disabled),true);
    assert.deepEqual(state.submissions,[]);
    await page.click('[data-wb-task-create]');
    await page.waitForSelector('[data-wb-task-detail][data-status="completed"]');
    assert.deepEqual(state.submissions.map(s=>[s.assistMode,s.executionMode,s.specialist,s.input]),[['standard','readonly','security',query]]);
    assert.equal(await page.$eval(select,el=>el.value),'security');
    await page.click('[data-wb-new-task]');
    await page.waitForSelector(select+':enabled');
    assert.equal(await page.$eval(select,el=>el.value),'');
    await page.select(select,'market_jp');
    await page.type('[data-wb-task-input]','我的草稿');
    await page.click('[data-wb-role-reset]');
    assert.equal(await page.$eval(select,el=>el.value),'');
    assert.equal(await page.$eval('[data-wb-task-input]',el=>el.value),'我的草稿');
    assert.equal(await page.$eval('[data-wb-mode-label]',el=>el.closest('button').disabled),false);
    assert.deepEqual(state.errors,[]);
});

test('团队安全角色与业务来源互斥，切换范围不沿用角色',async t=>{
    const {page,state}=await start(t,true);
    await pickShop(page);
    await page.click('[data-wb-assist="team"]');
    await page.select('[data-wb-specialist]','privacy');
    assert.equal(await page.$eval('[data-wb-research]',el=>el.disabled),true);
    assert.equal(await page.$eval('[data-wb-skill-open]',el=>el.disabled),true);
    await page.select('[data-wb-specialist]','market_de');
    await page.select('[data-wb-research]','latest');
    assert.equal(await page.$eval('[data-wb-specialist] option[value="incident"]',el=>el.disabled),true);
    await page.select('[data-wb-site-select]','y');
    await page.waitForSelector('[data-wb-specialist]:enabled');
    assert.equal(await page.$eval('[data-wb-specialist]',el=>el.value),'');
    assert.equal(await page.$eval('[data-wb-research]',el=>el.value),'');
    assert.deepEqual(state.submissions,[]);
    assert.deepEqual(state.errors,[]);
});

test('从关键词报告进入专家分析不自动提交，仅本轮使用报告并锁定只读',async t=>{
    const {page,state}=await start(t,true);
    await page.goto('http://app.test/admin?tab=ai&project=p&research=9007199254740993',{waitUntil:'networkidle2'});
    await page.waitForSelector('[data-wb-task-create]:enabled');
    assert.equal(await page.$eval('[data-wb-research-id]',el=>el.value),'9007199254740993');
    assert.equal(await page.$eval('[data-wb-specialist]',el=>el.value),'strategy_seo');
    assert.equal(await page.$eval('[data-wb-task-input]',el=>el.value),await page.$eval('[data-wb-experts]',el=>el.dataset.prompt));
    assert.equal(state.submissions.length,0);
    await page.select('[data-wb-specialist]','analyst');
    await page.click('[data-wb-task-create]');
    await page.waitForSelector('[data-wb-task-detail][data-status="completed"]');
    assert.deepEqual(state.submissions.map(s=>[s.assistMode,s.executionMode,s.projectId,s.researchId,s.specialist]),[['team','readonly','p','9007199254740993','analyst']]);
    assert.equal(await page.$eval('[data-wb-research]',el=>el.value),'');
    assert.deepEqual(state.errors,[]);
});
test('专家切换站点后不沿用工程报告',async t=>{
    const {page,state}=await start(t,true);
    await pickShop(page);
    await page.click('[data-wb-assist="team"]');
    await page.select('[data-wb-research]','latest');
    await page.select('[data-wb-site-select]','y');
    await page.waitForSelector('[data-wb-research]:disabled');
    assert.equal(await page.$eval('[data-wb-research]',el=>el.value),'');
    assert.deepEqual(state.errors,[]);
});

const seoCopy = {reportId:'42',projectId:'p',title:'Garden & sun',description:'Choose your planter.'};
const seoCard = '[data-wb-seo-suggestion]';
const seoApply = seoCard+' [data-wb-seo-apply]';
const seoRow = '[data-operation-metric="draftProducts"]';
const seoPreview = seoRow+' [data-op-kind="seo"]';
const copyField = name => seoPreview+' [data-op-field="'+name+'"]';
async function submitReport(page,state,copy=seoCopy) {
    state.seoSuggestion=copy;
    await pickShop(page);
    await page.click('[data-wb-assist="team"]');
    await page.select('[data-wb-research]','id');
    await page.type('[data-wb-research-id]','42');
    await page.type('[data-wb-task-input]','请根据报告起草标题');
    await page.click('[data-wb-task-create]');
    await page.waitForSelector('[data-wb-task-detail][data-status="completed"]',{timeout:4000});
}
test('SEO 建议在移动端人工立项后带入，编辑、选商品、主动预演保持七个字段', async t=>{
    const {page,state}=await start(t,true);
    await page.setViewport({width:390,height:844});
    await submitReport(page,state);
    assert.equal(await page.$eval(seoCard+' [data-wb-seo-title]',el=>el.textContent),seoCopy.title);
    assert.equal(new URL(await page.$eval(seoCard+' a',el=>el.href)).searchParams.get('id'),'42');
    await page.click(seoApply);
    await page.waitForSelector(seoRow+' [data-op-suggestion]:not([hidden])',{timeout:4000});
    assert.equal(state.opWrites,undefined);
    assert.equal(state.submissions.length,1);
    await page.click(seoRow+' button[value="start"]');
    await page.waitForSelector(seoPreview+'[open]',{timeout:4000});
    assert.deepEqual(state.opWrites.map(w=>[w.action,w.metric]),[['start','draftProducts']]);
    assert.equal(await page.$eval(seoRow+' [data-report-number]',el=>el.textContent),'42');
    assert.equal(await page.$eval(copyField('productId'),el=>el.value),'');
    assert.equal(await page.$eval(copyField('seoTitle'),el=>el.value),seoCopy.title);
    assert.equal(await page.$eval(copyField('seoDescription'),el=>el.value),seoCopy.description);
    await page.select(copyField('productId'),sampleProduct);
    await page.type(copyField('seoTitle'),' 2');
    await page.click(seoPreview+' [data-operation-assist="preview"]');
    assert.equal(state.submissions.length,1);
    await page.click('[data-wb-task-create]');
    await page.waitForSelector('.ai-wb-confirm-card [data-ok]',{timeout:4000});
    assert.equal(Object.keys(state.submissions[1]).length,7);
    assert.deepEqual(JSON.parse(state.submissions[1].operationBody),{productId:sampleProduct,seoTitle:seoCopy.title+' 2',seoDescription:seoCopy.description});
    assert.equal(state.attempts,0);
    assert.deepEqual(state.errors,[]);
});
test('SEO 建议历史按工程恢复，保护未发送内容，无资格和手动重开不会带入',async t=>{
    const {page,state}=await start(t);
    state.restoreSeo=seoCopy;
    state.running=false;
    state.opStage='pending';
    await page.click('[data-wb-rail-toggle]');
    await page.waitForSelector('[data-task-id=a]');
    await page.click('[data-task-id=a]');
    await page.waitForSelector(seoApply,{timeout:4000});
    await page.waitForSelector('[data-wb-site-select] option[value="y"]');
    await page.type('[data-wb-task-input]','未发出的任务');
    await page.click(seoApply);
    assert.equal(await page.$eval('[data-wb-seo-error]',el=>el.hidden),false);
    assert.equal(await page.$eval('[data-wb-task-input]',el=>el.value),'未发出的任务');
    await page.$eval('[data-wb-task-input]',el=>el.value='');
    await page.click(seoApply);
    await page.waitForSelector('[data-operation-error]:not([hidden])',{timeout:4000});
    assert.match(await page.$eval('[data-operation-error]',el=>el.textContent),/未带入/);
    await page.click('[data-drawer-close]');
    await page.waitForSelector('[data-drawer][hidden]');
    state.opStage='open';
    await page.click(seoApply);
    await page.waitForSelector(seoPreview+'[open]',{timeout:4000});
    assert.equal(await page.$eval(copyField('seoTitle'),el=>el.value),seoCopy.title);
    await page.click('[data-drawer-close]');
    await page.waitForSelector('[data-drawer][hidden]');
    await showOperations(page);
    assert.equal(await page.$eval(copyField('seoTitle'),el=>el.value),'');
    assert.equal(state.opWrites,undefined);
    assert.equal(state.submissions.length,0);
    assert.deepEqual(state.errors,[]);
});
test('SEO 建议抽屉关闭后迟到响应不带入，跨工程返回的建议不展示',async t=>{
    const {page,state}=await start(t,true);
    await submitReport(page,state);
    state.opStage='open';
    state.holdPanel=true;
    await page.click(seoApply);
    await page.waitForSelector('[data-drawer]:not([hidden])');
    await page.click('[data-drawer-close]');
    await page.waitForSelector('[data-drawer][hidden]');
    state.holdPanel=false;
    await state.releasePanel?.();
    await showOperations(page);
    assert.equal(await page.$eval(copyField('seoTitle'),el=>el.value),'');
    await page.click('[data-drawer-close]');
    await page.waitForSelector('[data-drawer][hidden]');
    await page.goto('http://app.test/admin?tab=ai',{waitUntil:'networkidle2'});
    await submitReport(page,state,{...seoCopy,projectId:'q'});
    assert.equal(await page.$(seoCard),null);
    assert.deepEqual(state.errors,[]);
});
test('SEO 建议与请求编号不符或文案非法时，保留主答并忽略建议',async t=>{
    const {page,state}=await start(t,true);
    for (const extra of [{reportId:'43'},{description:'<script>unsafe()</script>'}]) {
        await page.goto('http://app.test/admin?tab=ai',{waitUntil:'networkidle2'});
        await submitReport(page,state,{...seoCopy,...extra});
        assert.equal(await page.$(seoCard),null);
        assert.match(await page.$eval('.ai-wb-answer',el=>el.textContent),/正文中的其他描述/);
    }
    assert.deepEqual(state.errors,[]);
});
test('SEO 建议不能带入站点范围的历史会话', async t=>{
    const {page,state}=await start(t);
    state.running=false;
    state.restoreSeo=seoCopy;
    state.site='y';
    await page.click('[data-wb-rail-toggle]');
    await page.waitForSelector('[data-task-id=a]');
    await page.click('[data-task-id=a]');
    await page.waitForSelector('.ai-wb-answer',{timeout:4000});
    assert.equal(await page.$(seoCard),null);
    assert.deepEqual(state.errors,[]);
});

test('新对话从授权菜单找功能，保留原问题并支持直接询问模型，后续对话不截留', async t => {
    const {page,state}=await start(t,true);
    const input='[data-wb-task-input]', send='[data-wb-task-create]';
    await page.evaluate(()=>{
        const nav=document.createElement('script');
        nav.type='application/json';
        nav.id='admin-command-data';
        nav.textContent=JSON.stringify([{zh:'电商',children:[
            {zh:'商品管理',path:'/admin/products'}, {zh:'库存预警',path:'/admin/inventory/alerts'},
            {zh:'商品管理',path:'//bad.test/redirect'}, {zh:'多语言',path:'/admin/translations'}
        ]}]);
        document.body.append(nav);
    });
    await page.select('[data-wb-project-select]','p');
    await page.waitForSelector('[data-wb-site-select]:enabled');
    for (const [query,kind] of [['我要上线一个新商品'],['我想上架新品'],['How do I launch a new product?'],
        ['翻译这篇文章','article'],['翻译这个商品','product'],['Translate this page','page'],['翻译这个区块','block'],
        ['帮我把这个商品翻译成英文','product'],['把这篇文章翻译成英语','article'],
        ['这个页面翻译成所有语言','page'],['翻译这个页面到法语','page']]) {
        await page.type(input,query);
        await page.keyboard.press('Enter');
        await page.waitForSelector('[data-wb-guide][open]');
        assert.deepEqual(await page.$$eval('[data-wb-guide-links] a',a=>a.map(link=>link.getAttribute('href'))),[kind?'/admin/translations?projectId=p&type='+kind:'/admin/products?project=p']);
        assert.equal(state.submissions.length,0);
        await page.click('[data-wb-guide-close]');
        await page.waitForFunction(()=>!document.querySelector('[data-wb-guide]').open && !document.querySelector('[data-wb-guide-search]').value);
        await page.$eval(input, el=>{el.value=''; el.dispatchEvent(new Event('input',{bubbles:true}));});
    }
    await page.type(input,'我想添加商品');
    await page.keyboard.press('Enter');
    await page.waitForSelector('[data-wb-guide][open]');
    assert.deepEqual(await page.$$eval('[data-wb-guide-links] a',a=>a.map(link=>link.getAttribute('href'))),['/admin/products?project=p']);
    assert.equal(state.submissions.length,0);
    await page.keyboard.press('Escape');
    await page.waitForFunction(()=>!document.querySelector('[data-wb-guide]').open && !document.querySelector('[data-wb-guide-search]').value);
    assert.equal(await page.$eval(input,el=>el.value),'我想添加商品');
    await page.click(send);
    await page.waitForSelector('[data-wb-guide-model]', {visible:true});
    await page.click('[data-wb-guide-model]');
    await page.waitForFunction(()=>document.querySelector('[data-home-tabs]').dataset.currentTask==='c');
    assert.equal(state.submissions[0].input,'我想添加商品');
    await page.waitForSelector(send+':enabled');
    await page.type(input,'库存预警在哪');
    await Promise.all([page.waitForResponse(resp=>new URL(resp.url()).pathname==='/stream'),page.click(send)]);
    assert.equal(state.submissions[1].input,'库存预警在哪');
    assert.deepEqual(state.errors,[]);
});

test('没有可用模型仍能找入口，点击后只暂存导航标记', async t => {
    const {page,state}=await start(t,true);
    state.noModel=true;
    await page.reload({waitUntil:'networkidle2'});
    await page.waitForSelector('[data-wb-first-model]',{visible:true});
    await page.evaluate(()=>{
        const nav=document.createElement('script');
        nav.type='application/json';
        nav.id='admin-command-data';
        nav.textContent=JSON.stringify([{zh:'库存预警',path:'/admin/inventory/alerts'}]);
        nav.dataset.guideStorage='test.guide';
        document.body.append(nav);
    });
    await page.type('[data-wb-task-input]','库存预警在哪');
    await page.click('[data-wb-task-create]');
    await page.waitForSelector('[data-wb-guide][open]');
    assert.equal(await page.$eval('[data-wb-guide] footer',el=>el.hidden),true);
    await Promise.all([page.waitForNavigation(),page.click('[data-wb-guide-links] a')]);
    assert.equal(new URL(page.url()).pathname,'/admin/inventory/alerts');
    const record=await page.evaluate(()=>JSON.parse(sessionStorage.getItem('test.guide')));
    assert.equal(record.path,'/admin/inventory/alerts');
    assert.deepEqual(Object.keys(record).sort(),['at','checkScope','create','path']);
    assert.equal(state.submissions.length,0);
    assert.deepEqual(state.errors,[]);
});

test('智能协作显示费用与跨领域分工，和显式技能互斥，试匹配沿用所选模式',async t=>{
    const {page,state}=await start(t,true);
    await pickShop(page);
    const smart='[data-wb-assist="smart"]';
    await page.click(smart);
    assert.match(await page.$eval('[data-wb-help]',el=>el.textContent),/3 次模型/);
    assert.equal(await page.$eval('[data-wb-skill-open]',el=>el.disabled),true);
    assert.equal(await page.$eval('[data-wb-workflow="seo"]',el=>el.disabled),true);
    await page.type('[data-wb-task-input]','分析库存风险和营销策略');
    state.roleResult={plan:'cross',source:'auto',reason:'builtin',base:'marketing',reviewer:'supply'};
    await page.click('[data-wb-task-create]');
    await page.waitForSelector('[data-wb-turns] [data-role-plan]',{visible:true});
    assert.equal(state.submissions.at(-1).assistMode,'smart');
    assert.match(await page.$eval('[data-wb-turns] [data-role-plan]',el=>el.innerText),/跨领域/);
    assert.match(await page.$eval('[data-wb-turns] [data-role-reviewer]',el=>el.innerText),/库存/);
    await page.click(smart);
    await page.click('[data-wb-manage="experts"]');
    await page.waitForSelector('[data-expert-try]');
    assert.equal(await page.$eval('[data-expert-try] [name=assistMode]',el=>el.value),'smart');
    assert.deepEqual(state.errors,[]);
});

test('主动经营未读提醒按范围读取，手动已读不重拉指标，预填巡检须确认费用',async t=>{
    const {page,state}=await start(t,false,false,true);
    const capture=async name=>{
        if(!process.env.GOWP_PROACTIVE_SHOTS)return;
        await page.evaluate(async()=>{
            await document.fonts.ready;
            await new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)));
            await Promise.allSettled(document.getAnimations().filter(a=>a.effect.getTiming().iterations!==Infinity).map(a=>a.finished));
        });
        await page.screenshot({path:path.join(process.env.GOWP_PROACTIVE_SHOTS,name+'.png')});
    };
    await page.setViewport({width:1440,height:960});
    await page.waitForSelector('[data-op-unread-count]',{visible:true});
    assert.equal(state.seen.filter(u=>u.includes('/manage/operations?')).length,0);
    await capture('workbench');
    await showOperations(page);
    // 抽屉入场和窄屏重排会移动按钮。等点击目标稳定，并只核对本条提醒的已读状态。
    const noticeID='acac4567-1111-4444-8888-0123456789ab';
    const notice=`[data-op-notice="${noticeID}"]`;
    const alert=notice+'[data-op-unread="yes"]';
    await page.waitForSelector(alert+' [data-op-report]',{visible:true});
    await page.locator(alert+' summary').click();
    const snapshot=await page.$eval(alert+' [data-op-review-values]',el=>el.innerText);
    assert.match(snapshot,/立项时[\s\S]*2[\s\S]*复查时[\s\S]*7/);
    assert.doesNotMatch(snapshot,/41\.67/);
    await capture('inbox');
    await page.locator(alert+' summary').click();
    await page.setViewport({width:390,height:844});
    await page.waitForSelector(alert);
    await capture('inbox-mobile');
    assert.ok(await page.$eval('#ai-operations',el=>el.scrollWidth<=el.clientWidth+1));
    await page.locator(alert+' [data-op-read] button').click();
    await page.waitForSelector(notice+'[data-op-unread="no"] [data-op-read-done]',{visible:true});
    await page.waitForFunction(()=>!document.querySelector('[data-op-unread-count]'));
    assert.equal(state.opWrites.length,1);
    assert.equal(state.opWrites[0].action,'read');
    assert.equal(state.opWrites[0].noticeId,noticeID);
    assert.equal(state.seen.filter(u=>u.includes('/manage/operations?')).length,1);
    await page.click('[data-op-jump="paidOrders"]');
    await page.waitForFunction(()=>document.activeElement.dataset.operationMetric==='paidOrders');
    await page.setViewport({width:1440,height:960});
    await page.click('[data-operation-schedule="proactive"]');
    await page.waitForSelector('[data-plan-terms]',{visible:true});
    assert.equal(await page.$eval('[data-plan-fields] [name="workflow"]',el=>el.value),'proactive');
    assert.ok(await page.$eval('[data-plan-expert]',el=>el.hidden));
    await capture('plan');
    await page.click('[data-schedule-draft] [type="submit"]');
    await page.waitForFunction(()=>document.body.innerText.includes('保存主动经营巡检？'));
    assert.equal(state.plan,undefined);
    assert.equal(state.submissions.length,0);
    assert.deepEqual(state.errors,[]);
});

test('主动经营未读随工程切换，切走不拉取明细',async t=>{
    const {page,state}=await start(t,false,false,true);
    await page.waitForSelector('[data-op-unread-count]',{visible:true});
    await page.select('[data-wb-project-select]','q');
    await page.waitForSelector('[data-wb-site-select] option[value="z"]');
    await page.waitForFunction(()=>!document.querySelector('[data-op-unread-count]') && document.querySelector('#wb-operation-count').textContent.includes('待处理'));
    await page.select('[data-wb-project-select]','p');
    await page.waitForSelector('[data-op-unread-count]',{visible:true});
    assert.equal(state.seen.filter(u=>u.includes('/manage/operations?')).length,0);
    assert.ok(state.seen.some(u=>u.includes('/manage/operation-count?projectId=q')));
    assert.deepEqual(state.errors,[]);
});

test('个人空间无工程也能从技能入口检索，不重复请求工程目录', async t=>{
    const {page,state}=await start(t,false,false,'personal');
    await page.setViewport({width:1440,height:960});
    await page.waitForSelector('[data-wb-skill-open]:enabled');
    await page.click('[data-wb-skill-open]');
    const skill='[data-skill-key="knowledge_search"]';
    await page.waitForSelector(skill,{visible:true});
    assert.equal(await page.evaluate(()=>!document.querySelector('[data-op-inbox]:not([hidden])')),true);
    if(process.env.GOWP_TARGET_SHOTS){
        await page.evaluate(async()=>{
            await document.fonts.ready;
            await new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)));
            await Promise.allSettled(document.getAnimations().filter(a=>a.effect.getTiming().iterations!==Infinity).map(a=>a.finished));
        });
        await page.screenshot({path:path.join(process.env.GOWP_TARGET_SHOTS,'personal-skills.png')});
    }
    await page.click(skill);
    await page.type('[data-wb-task-input]','帮我查产品特点');
    await page.click('[data-wb-task-create]');
    await page.waitForNetworkIdle({idleTime:300});
    await page.waitForSelector('[data-wb-task-detail][data-status="completed"]');
    assert.deepEqual(state.submissions.map(v=>[v.projectId,v.siteId,v.skillKey]),[['','','knowledge_search']]);
    assert.equal(state.seen.filter(s=>s.endsWith('/bootstrap')).length,1);
    assert.equal(state.targets,undefined);
    assert.deepEqual(state.errors,[]);
});

test('个人空间识别只读站点，自动选中后只发送一次', async t=>{
    const {page,state}=await start(t,false,false,'optional');
    await page.setViewport({width:1440,height:960});
    await page.type('[data-wb-task-input]','分析旧店订单');
    await page.click('[data-wb-task-create]');
    await page.waitForNetworkIdle({idleTime:300});
    await page.waitForSelector('[data-wb-task-detail][data-status="completed"]');
    assert.deepEqual(state.submissions.map(v=>[v.projectId,v.siteId,v.executionMode]),[['p','x','readonly']]);
    assert.equal(state.targets.length,1);
    assert.equal(await page.$eval('[data-wb-site-select]',el=>el.value),'x');
    if(process.env.GOWP_TARGET_SHOTS)await page.screenshot({path:path.join(process.env.GOWP_TARGET_SHOTS,'site-read.png')});
    assert.deepEqual(state.errors,[]);
});

test('个人空间冲突、切换期间的迟到响应和变更操作均不主动发送', async t=>{
    const {page,state}=await start(t,false,false,'optional');
    const input='[data-wb-task-input]',send='[data-wb-task-create]',scope='[data-wb-project-select]';
    const goal='更新旧店产品介绍';
    await page.type(input,goal);
    state.conflict=true;
    await page.click(send);
    await page.waitForFunction(()=>document.querySelector('[data-wb-flow-error]').textContent==='范围冲突');
    assert.equal(await page.$eval(input,el=>el.value),goal);
    state.conflict=false;
    state.holdTarget=true;
    const pending=page.waitForRequest(r=>r.url().endsWith('/target'));
    await page.click(send);
    await pending;
    await page.select(scope,'q');
    await page.waitForSelector('[data-wb-site-select] option[value="z"]');
    await state.releaseTarget();
    await page.waitForNetworkIdle({idleTime:100});
    assert.equal(await page.$eval(scope,el=>el.value),'q');
    await page.select(scope,'');
    state.holdTarget=false;state.change=true;
    await page.waitForSelector(send+':enabled');
    await page.click(send);
    await page.waitForSelector('[data-wb-site-select] option[value="x"]');
    await page.waitForFunction(()=>document.querySelector('[data-wb-flow-error]').textContent.includes('再次发送'));
    assert.equal(await page.$eval(input,el=>el.value),goal);
    assert.equal(state.submissions.length,0);
    assert.deepEqual(state.errors,[]);
});
