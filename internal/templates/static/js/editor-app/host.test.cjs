const test = require("node:test");

function stripModuleSyntax(src) {
    const exported = [];
    const body = src
        .replace(/\bimport\s*\{([\s\S]*?)\}\s*from\s*["'][^"']+["']\s*;?/g, function (_, bindings) {
            return bindings.split(',').map(function (part) {
                const m = part.trim().match(/^([A-Za-z_$][\w$]*)\s+as\s+([A-Za-z_$][\w$]*)$/);
                return m ? 'var ' + m[2] + ' = typeof ' + m[1] + ' !== "undefined" ? ' + m[1] + ' : undefined;' : '';
            }).join('');
        })
        .replace(/\bexport\s*\{([\s\S]*?)\}\s*;?/g, function (_, list) {
            list.split(',').forEach(function (part) {
                const m = part.trim().match(/^([A-Za-z_$][\w$]*)\s+as\s+([A-Za-z_$][\w$]*)$/);
                if (m) exported.push([m[2], m[1]]);
                else if (part.trim()) exported.push([part.trim(), part.trim()]);
            });
            return '';
        })
        .replace(/\bexport\s+(?=(?:async\s+)?(?:function|const|var|let|class)\b)/g, '');
    const assign = exported.map(function (pair) {
        return 'globalThis[' + JSON.stringify(pair[0]) + ']=' + pair[1] + ';';
    }).join('');
    return '(function(){\n' + body + '\n' + assign + '\n})();';
}
const assert = require("node:assert/strict");

// 应用宿主适配器：保存/发布/预览/冲突确认的实际载荷与拒绝语义。
function loadHost(meta, options = {}) {
  const backups = new Map();
  const requests = [];
  const confirmAnswer = options.confirm !== false;
  const navigations = [];
  // 对照 workbench/layout.html 的原生表单。实际四宿主的模板和请求由浏览器夹具覆盖。
  const base = meta.saveBase || 'page';
  const template = base === 'template' || base === 'instance';
  const fields = {editor:'', csrf_token:'', draftDocument:'', projectId:meta.projectId || '',lang:meta.lang || '',
    [base === 'instance' ? 'instance' : 'id']:meta.pageId || ''};
  if (!template) fields.expectedVersion = '';
  if (base !== 'page') Object.assign(fields,{entityType:'',entityId:''});
  const inputs=Object.fromEntries(Object.entries(fields).map(([key,value])=>[key,{value}]));
  const preview = {elements:{namedItem:name=>inputs[name]}, method:"POST",
    action:"/workbench/"+(template?"template/":base==="block"?"block/":"")+"preview",
    snapshot:()=>Object.fromEntries(Object.entries(inputs).map(([key,input])=>[key,input.value]))};
  const document = {
    getElementById(id) {
      return id === "wb-preview-form" ? preview : null;
    },
    createElement() {
      return { style: {}, elements: {}, appendChild() {} };
    },
    body: { appendChild() {} },
  };
  const window = {
    location: {
      href: "https://site.test/workbench?page=p1",
      origin: "https://site.test",
      pathname: "/workbench",
      search: "?page=p1",
      assign: (url) => navigations.push(url),
    },
    WBUI: { confirm(_message, accept, opts) { if (confirmAnswer) accept(); else opts.onCancel(); } },
  };
  window.addEventListener = document.addEventListener = () => {};
  new Function("window", "document", require("node:fs").readFileSync(
    __dirname + "/../../../../../pkg/view/ui/assets/js/ui/request.js", "utf8",
  ))(window, document);
  const request = async (url, body) => {
    requests.push({ url, body });
    const handler =
      options.respond && options.respond(url, body, requests.length);
    if (handler instanceof Error) throw handler;
    if (handler) return handler;
    return { version: 2 };
  };
  const csrfHeaders = (extra) =>
    Object.assign({ "X-CSRF-Token": "csrf" }, extra || {});
  const sourceMode = process.env.GOWP_TEST_SOURCE === "1";
  const raw = require("node:fs").readFileSync(
    __dirname +
      (sourceMode ? "/../../../src/js/editor-app/host.ts" : "/host.js"),
    "utf8",
  );
  const mod = sourceMode
    ? require("node:module").stripTypeScriptTypes(raw, { mode: "strip" })
        .replace(/import\s*\{[^}]*\}\s*from ['"]\.\.\/editor\/i18n\.js['"];?/, "")
        .replace(/import\s*\{[^}]*\}\s*from ['"]\.\.\/editor\/core\.js['"];?/, "")
        .replace(/import\s*\{[^}]*\}\s*from ['"]\.\/performance\.js['"];?/, "")
        .replace(/import\s*\{[^}]*\}\s*from ['"]\.\/audit\.js['"];?/, "")
        .replace(/export\s+function createEditorHost/, "function createEditorHost")
    : stripModuleSyntax(raw);
  const sandbox = {
    module: { exports: {} },
    exports: {},
    URLSearchParams,
    Promise,
    JSON,
  };
  const fn = new Function(
    "FormData",
    "module",
    "exports",
    "URL",
    "URLSearchParams",
    "Promise",
    "JSON",
    "window",
    "document",
    "fetch",
    "location",
    "localStorage",
    "wbText", "wbFormat", "auditPage", "draftBackupKey",
    mod +
      "\nmodule.exports.createEditorHost = createEditorHost;\nreturn module.exports;",
  );
  const {wbText, wbFormat} = require('../../../../../pkg/builder/editor/assets/js/editor/i18n.js');
  const {draftBackupKey} = require('../../../../../pkg/builder/editor/assets/js/editor/core.js');
  const audit = {};
  const rawAudit = require('node:fs').readFileSync(__dirname +
    (sourceMode ? '/../../../src/js/editor-app/audit.ts' : '/audit.js'), 'utf8');
  const auditCode = sourceMode
    ? require('node:module').stripTypeScriptTypes(rawAudit, {mode:'strip'}).replace(/export (async )?function/g, '$1function') + '\nglobalThis.auditPage = auditPage;'
    : rawAudit;
  new Function('globalThis','wbText','wbFormat',stripModuleSyntax(auditCode))(audit, wbText, wbFormat);
  const context = fn(
    class {constructor(form){this.form=form} forEach(fn){Object.entries(this.form.snapshot()).forEach(([key,value])=>fn(value,key))}},
    sandbox.module,
    sandbox.exports,
    URL,
    URLSearchParams,
    Promise,
    JSON,
    window,
    document,
    options.fetch ||
      (() => {
        throw new Error("unexpected fetch");
      }),
    window.location,
    { setItem: (k, v) => backups.set(k, v), removeItem: k => backups.delete(k) },
    wbText, wbFormat, audit.auditPage, draftBackupKey,
  );
  return {
    meta,
    host: context.createEditorHost({
      meta,
      request,
      csrfHeaders,
      csrfToken: () => "csrf",
      normalizeMedia: (v) => v,
      openBusinessPreset() {},
    }),
    context,
    backups,
    requests,
    navigations,
    window,
    document,
  };
}

test("槽位导航只解码结构模板引用且保持查询边界", () => {
  const { host } = loadHost(pageMeta());
  const cases = [
    ["template", "__structure_template__tp-1", "template", "tp-1"],
    ["template", "tp-plain", "template", "tp-plain"],
    [
      "block",
      "__structure_template__block",
      "block",
      "__structure_template__block",
    ],
    [
      "block",
      "block&template=other#part",
      "block",
      "block&template=other#part",
    ],
    [
      "template",
      "__structure_template__tp&block=other",
      "template",
      "tp&block=other",
    ],
    ["template", "__structure_template__", "template", ""],
    [
      "template",
      "other__structure_template__tp",
      "template",
      "other__structure_template__tp",
    ],
  ];
  for (const [refKind, ref, key, id] of cases) {
    const facts = host.slotFacts({}, { slot: "header", refKind, ref });
    const url = new URL(facts.editURL, "https://site.test");
    assert.equal(url.pathname, "/workbench");
    assert.equal(url.searchParams.get(key), id, ref);
    assert.equal(url.searchParams.get("returnUrl"), "/workbench?page=p1");
    assert.deepEqual([...url.searchParams.keys()], [key, "returnUrl"]);
    assert.equal(facts.ref, ref, "内部引用事实保持原编码");
  }
});

const pageMeta = () => ({
  pageId: "p1",
  draftPath: "/demo",
  target: {
    type: "page",
    save: { path: "/api/page/draft/save" },
    saveBody: { versionKey: "expectedVersion" },
  },
});

test("保存载荷只来自 meta 目标描述与当前版本，不猜路径", async () => {
  const { host, requests } = loadHost(pageMeta());
  const wb = { draftVersion: 1, doc: { root: [] } };
  const data = await host.save(wb, JSON.stringify(wb.doc));
  assert.equal(requests[0].url, "/api/page/draft/save");
  assert.equal(requests[0].body.expectedVersion, 1);
  assert.deepEqual(data, { version: 2 });
});

const instanceMeta = {
  pageId: "i1",
  projectId: "proj",
  target: { type: "instance", save: { path: "/api/instance/save" } },
};
const conflict = (message, data, status = 409) =>
  Object.assign(new Error(message), { status, data });

test("实例只按确认键提示，重复确认也仅携带 confirmDetach 重试一次", async () => {
  const error = conflict("此版本将转为独立文档", { errorKey: "ErrWbDetachOK" });
  const { host, requests, window, backups } = loadHost(instanceMeta, {
    respond: (url, body, n) => n === 1 ? error : { version: 3 },
  });
  window.WBUI.confirm = (message, accept) => {
    assert.equal(message, error.message);
    accept();
    accept();
  };
  const wb = { draftVersion: 1, doc: { root: [] } };
  const ok = await host.save(wb, JSON.stringify(wb.doc));
  assert.equal(requests.length, 2);
  assert.equal(requests[0].body.confirmDetach, undefined);
  assert.deepEqual(requests[1].body, { ...requests[0].body, confirmDetach: true });
  assert.equal(requests[1].body.freezeBindings, undefined);
  assert.equal(ok.version, 3);
  assert.equal(backups.size, 0);
});

test("实例取消确认或确认后再次冲突，原样返回错误并保留草稿", async () => {
  const first = conflict("Detach this entry?", { errorKey: "ErrWbDetachOK" });
  const second = conflict("Still needs confirmation", { errorKey: "ErrWbDetachOK" });
  for (const confirm of [false, true]) {
    const env = loadHost(instanceMeta, {
      confirm, respond: (url, body, n) => n === 1 ? first : second,
    });
    const wb = { draftVersion: 1, doc: { root: [] } };
    const raw = JSON.stringify(wb.doc);
    await assert.rejects(env.host.save(wb, raw), err => err === (confirm ? second : first));
    assert.equal(env.requests.length, confirm ? 2 : 1);
    assert.equal(env.requests[0].body.confirmDetach, undefined);
    assert.equal(env.backups.get("wb:draft:instance:i1:default"), raw);
  }
});

test("实例未知冲突、伪键与非 409 不弹窗、不读取对方版本、不重试且保留本地编辑", async () => {
  const errors = [
    undefined, null, "ErrWbDetachOK", { message: "ErrWbDetachOK" },
    { nested: { errorKey: "ErrDraftClash" } }, { errorKey: "ErrWbDetachOK-extra" },
    { errorKey: ["ErrWbDetachOK"] }, Object.create({ errorKey: "ErrWbDetachOK" }),
  ].map(data => conflict("转为独立文档", data));
  errors.push(conflict("版本冲突", { errorKey: "Unknown" }),
    conflict("Detach?", { errorKey: "ErrWbDetachOK" }, 403));
  for (const error of errors) {
    const env = loadHost(instanceMeta, { respond: () => error });
    env.window.WBUI.confirm = () => assert.fail("不应请求脱离确认");
    const wb = { draftVersion: 1, doc: { root: ["local"] } };
    const raw = JSON.stringify(wb.doc);
    await assert.rejects(env.host.save(wb, raw), err => err === error);
    assert.equal(env.requests.length, 1);
    assert.equal(env.backups.get("wb:draft:instance:i1:default"), raw);
    assert.deepEqual(wb, { draftVersion: 1, doc: { root: ["local"] } });
  }
});

test("实例按版本键、页面按原有 409 协议读取最新草稿并展示冲突对话框", async () => {
  for (const type of ["instance", "page"]) {
    const instance = type === "instance";
    const error = conflict("Edit conflict", instance ? { errorKey: "ErrDraftClash" } : undefined);
    const reads = [];
    const env = loadHost(instance ? instanceMeta : {
      pageId: "i1", projectId: "proj", target: { type, save: { path: "/api/page/save" } },
    }, {
      respond: () => error,
      fetch: async url => {
        reads.push(url);
        return { json: async () => ({ data: { draftVersion: 4 } }) };
      },
    });
    let dialogs = 0;
    env.document.createElement = tag => Object.assign(new EventTarget(), {
      style: {}, appendChild() {}, setAttribute() {},
      showModal() {
        assert.equal(tag, "dialog");
        dialogs++;
        this.dispatchEvent(new Event("cancel", { cancelable: true }));
      },
    });
    const wb = { draftVersion: 1, doc: { root: [] } };
    await assert.rejects(env.host.save(wb, JSON.stringify(wb.doc)), err => err === error);
    assert.equal(dialogs, 1);
    assert.equal(env.requests.length, 1);
    assert.deepEqual(reads, [instance ? "/api/presentation/get?id=i1&projectId=proj" : "/api/page/detail?id=i1&projectId=proj"]);
  }
});

test("区块保存后仅在文档未变且回跳安全时导航，请求期间输入不回跳", async () => {
  const meta = {
    pageId: "b1",
    returnUrl: "/admin/blocks?page=2",
    target: { type: "block", save: { path: "/admin/blocks/save" } },
  };
  const { host, navigations } = loadHost(meta);
  const wb = { draftVersion: 1, doc: { root: [{ props: { text: "原文" } }] } };
  host.afterSave(wb, JSON.stringify(wb.doc));
  assert.deepEqual(navigations, ["https://site.test/admin/blocks?page=2"]);
  wb.doc.root[0].props.text = "保存期间新输入";
  host.afterSave(wb, JSON.stringify({ root: [{ props: { text: "原文" } }] }));
  assert.equal(navigations.length, 1);
});

// 组合链路：工具的 saveDraft 真正调用应用宿主 save/afterSave。
// 两侧各自的单测都过，不代表钩子参数对得上——这里按真实调用顺序走一遍。
function loadToolApi({host, meta}, flushGeometryEdits = async () => true) {
  const fs = require("node:fs");
  const path = require("node:path");
  const vm = require("node:vm");
  const file = path.join(
    __dirname,
    "../../../../../pkg/builder/editor/assets/js/editor/methods/api.js",
  );
  const src = stripModuleSyntax(fs.readFileSync(file, "utf8"));
  const ctx = vm.createContext({
    getHost: () => host,
    meta,
    flushGeometryEdits,
    cancelGeometry() {},
    console,
    JSON,
    wbText(_key, fallback) { return fallback; },
    wbFormat(template, args) {
      return String(template).replace(/\{(\w+)\}/g, (m, k) =>
        Object.prototype.hasOwnProperty.call(args, k) ? String(args[k]) : m,
      );
    },
    setTimeout,
    clearTimeout,
    fetch() {
      throw new Error("工具不得直接 fetch 应用端点");
    },
  });
  vm.runInContext(src, ctx, { filename: "api.js" });
  return ctx.apiMethods;
}

function toolEditor(api) {
  return Object.assign(
    {
      doc: { root: [{ props: { text: "原文" } }] },
      draftVersion: 1,
      busy: false,
      notice: "",
      saveState: "",
      clearBackup() {
        this.backupCleared = true;
      },
      backupDoc() {
        this.backupPending = true;
      },
      renderUI() {},
      setNotice(text) {
        this.notice = text;
      },
    },
    api,
  );
}

test("工具 saveDraft 组合应用宿主：区块保存按本次快照回跳，页面保存不回跳", async () => {
  // 区块保存走页面协议（HTML 回执），不是 JSON 端点。
  const blockCalls = [];
  const block = loadHost(
    {
      pageId: "b1",
      returnUrl: "/admin/blocks?page=2",
      target: { type: "block", save: { path: "/b/save" } },
    },
    {
      fetch: async (url, options) => {
        blockCalls.push({ url, options });
        return { ok: true, status: 200, text: async () => "<p>已保存</p>" };
      },
    },
  );
  const blockEditor = toolEditor(loadToolApi(block));
  assert.equal(await blockEditor.saveDraft(), true);
  assert.equal(blockCalls.length, 1, "区块保存应发一次 HTML 端点请求");
  assert.equal(block.requests.length, 0, "区块保存不得走 JSON 端点");
  assert.deepEqual(
    block.navigations,
    ["https://site.test/admin/blocks?page=2"],
    "区块保存成功后必须回跳",
  );
  assert.equal(blockEditor.saveState, "saved");

  const page = loadHost(pageMeta());
  const pageEditor = toolEditor(loadToolApi(page));
  assert.equal(await pageEditor.saveDraft(), true);
  assert.deepEqual(page.navigations, [], "页面保存不导航");
});

test("不安全回跳不导航", async () => {
  for (const path of [
    "//evil.test/x",
    "https://evil.test/x",
    "/\\evil",
    "/admin\nblocks",
  ]) {
    const { host, navigations } = loadHost({
      pageId: "b",
      returnUrl: path,
      target: { type: "block", save: { path: "/b/save" } },
    });
    const wb = { draftVersion: 1, doc: { root: [] } };
    host.afterSave(wb, JSON.stringify(wb.doc));
    assert.equal(navigations.length, 0, path);
  }
});

test("发布按保存→构建→发布顺序，失败保留错误并恢复忙碌态", async () => {
  const { host, requests } = loadHost(pageMeta(), {
    respond: (url) =>
      url.includes("/build")
        ? Object.assign(new Error("构建失败"), { status: 500 })
        : { draftVersion: 2 },
  });
  const wb = {
    draftVersion: 1,
    doc: { root: [] },
    busy: false,
    saveState: "dirty",
    renderUI() {},
    setNotice(t) {
      this.notice = t;
    },
    persistDraft(doc) {
      return host.save(this, doc);
    },
    afterSave() {
      this.saveState = "saved";
    },
  };
  assert.equal(await host.publish(wb), false);
  assert.deepEqual(
    requests.map((r) => r.url),
    ["/api/page/draft/save", "/api/page/build"],
  );
  assert.equal(wb.busy, false);
  assert.equal(wb.saveState, "error");

  // 发布构建失败时若保存后又有新修改，不得用 error 覆盖 dirty（否则退出保护会误判为无未保存修改）。
  const dirtyWb = {
    draftVersion: 1,
    doc: { root: [] },
    busy: false,
    saveState: "dirty",
    renderUI() {},
    setNotice(t) {
      this.notice = t;
    },
    persistDraft(doc) {
      return host.save(this, doc);
    },
    afterSave() {
      this.saveState = "dirty";
    },
  };
  assert.equal(await host.publish(dirtyWb), false);
  assert.equal(dirtyWb.busy, false);
  assert.equal(dirtyWb.saveState, "dirty");
});

const complete = {passed:true, checks:8, htmlBytes:1024, resourceBytes:0, resources:0, geo:0, issues:[]};

test("只接受服务端通过且有效的静态报告，低 GEO 和普通提醒可发布，旧格式、坏字段和矛盾的阻断信息拒绝", async () => {
  const report = complete;
  const invalid = ['checks','htmlBytes','resources','resourceBytes','geo'].flatMap(key =>
    [undefined, -1, 0.5, '20', Number.MAX_SAFE_INTEGER+1].map(value => [{...report, [key]:value},false]));
  const issue = {category:'best-practices',kind:'network',blocking:true,resource:'missing.png'};
  for (const [performance, pass] of [
    [undefined,false], [null,false], ...invalid,
    [{scores:{performance:100},passed:true,issues:[]},false],
    [{...report,passed:false},false], [{...report,passed:'yes'},false],
    [{...report,checks:0},false], [{...report,htmlBytes:0},false],
    [{...report,geo:101},false], [{...report,issues:null},false],
    [{...report,issues:[issue]},false], [{...report,issues:[{...issue,blocking:undefined}]},false],
    [{...report,issues:[{kind:'error',category:'unknown',blocking:false}]},false],
    [{...report,issues:[{kind:'image',category:'performance',blocking:false,value:-1}]},false],
    [{...report,issues:[{kind:'external',category:'best-practices',blocking:false}]},true], [report,true],
  ]) {
    const {host, requests} = loadHost(pageMeta(), {respond: () => ({performance})});
    const wb = {
      draftVersion:1, doc:{root:[]}, busy:false, saveState:'dirty',
      renderUI(){}, setNotice(t){this.notice=t;},
      async saveDraft() {
        this.draftVersion = 2;
        this.saveState = 'saved';
        host.onSaved(this,{documentDigest:'saved-2'});
        return true;
      }
    };
    assert.equal(await host.publish(wb),pass,JSON.stringify(performance));
    assert.equal(wb.busy,false);
    assert.deepEqual(requests[0], {url:'/api/page/build',body:{
      id:'p1',expectedVersion:2,documentDigest:'saved-2',performance:true,
    }});
    assert.deepEqual(requests.slice(1),pass ? [
      {url:'/api/page/publish',body:{id:'p1',documentDigest:'saved-2'}},
    ] : []);
  }
});

test("页面构建与发布使用同一画布语种，无语种时不发送空字段", async () => {
  for (const lang of ['en-US','zh-CN','','  ',undefined]) {
    const {host, requests} = loadHost({...pageMeta(), lang}, {respond: () => ({
      performance: complete,
    })});
    const wb = {
      draftVersion:7, doc:{root:[]}, renderUI(){}, setNotice(){},
      async saveDraft(){host.onSaved(this,{documentDigest:'digest'});return true;},
    };
    assert.equal(await host.publish(wb),true);
    const expected = {id:'p1',documentDigest:'digest'};
    if (lang?.trim()) expected.lang=lang;
    assert.deepEqual(requests, [
      {url:'/api/page/build',body:{...expected, expectedVersion:7,performance:true}},
      {url:'/api/page/publish',body:expected},
    ]);
  }
});

test("模板/块发布退化为保存草稿", () => {
  const { host } = loadHost({
    pageId: "b",
    saveBase: "block",
    target: { type: "block", save: { path: "/b" } },
  });
  let saved = 0;
  host.confirmPublish(
    {
      saveDraft() {
        saved++;
      },
    },
    () => {},
  );
  assert.equal(saved, 1);
});

test("预览按宿主模式提交：页面/块走 preview 系，模板/实例走模板端点且状态只在 query", async () => {
  const cases = [
    { base: "page", url: "/workbench/preview", id: "p1" },
    { base: "block", url: "/workbench/block/preview", id: "b1" },
    { base: "template", url: "/workbench/template/preview", id: "t1" },
    { base: "instance", url: "/workbench/template/preview", id: "i1" },
  ];
  for (const c of cases) {
    const meta = {
      pageId: c.id,
      saveBase: c.base,
      projectId: "proj",
      entityType: "product",
      entityId: "prod",
    };
    let request;
    const { host } = loadHost(meta, {
      fetch: async (url, options) => {
        request = { url, options };
        return { ok: true, text: async () => "PREVIEW" };
      },
    });
    const wb = { previewState: "loading", draftVersion: 1, doc: { root: [] } };
    assert.equal(await host.fetchPreview(wb), "PREVIEW");
    assert.equal(request.url, c.url + "?previewState=loading");
    const body = new URLSearchParams(request.options.body);
    assert.equal(body.get("draftDocument"), JSON.stringify(wb.doc));
    assert.equal(body.get("csrf_token"), "csrf");
    if (c.base === "instance") assert.equal(body.get("instance"), c.id);
    else assert.equal(body.get("id"), c.id);
  }
});

test("已发布目标按工程与语言过滤，单侧失败仍保留另一侧", async () => {
  const meta = {
    pageId: "p",
    projectId: "proj",
    target: { type: "page", save: { path: "/p/save" } },
  };
  const published = (id, project, lang) => ({
    id,
    projectId: project,
    publications: [
      { lang, activePath: "/zh/" + id, artifactId: "a", artifactHash: "h" },
    ],
  });
  const fetchImpl = async (url) => {
    if (url.startsWith("/api/page/list"))
      return Response.json({ code: 200, message: "成功", data: [
        published("ok", "proj", "zh-CN"),
        published("other", "x", "zh-CN"),
      ] });
    return Response.json({ code: 403, message: "无权限" }, {status: 403});
  };
  const { host } = loadHost(meta, { fetch: fetchImpl });
  const result = await host.loadActionTargets({}, "zh-CN");
  assert.deepEqual(result.targets, [
    { kind: "page", id: "ok", label: "/zh/ok" },
  ]);
  assert.equal(result.failures, 1);
});

test("区块保存按页面协议读 HTML 回执，成功后跳回列表", async () => {
  const meta = {
    pageId: "b1",
    returnUrl: "/admin/blocks",
    target: {
      type: "block",
      save: { path: "/admin/blocks/save-content" },
      saveBody: {
        idKey: "id",
        documentKey: "document",
        versionKey: "expectedVersion",
      },
    },
  };
  const calls = [];
  const fetchImpl = async (url, options) => {
    calls.push({ url, options });
    return {
      ok: true,
      status: 200,
      text: async () => '<p role="status">块「x」已保存</p>',
    };
  };
  const { host, requests, navigations } = loadHost(meta, { fetch: fetchImpl });
  const wb = { draftVersion: 1, doc: { root: [] } };
  const data = await host.save(wb, JSON.stringify(wb.doc));

  assert.deepEqual(data, {}, "区块保存没有 JSON 数据可回填");
  assert.equal(requests.length, 0, "区块保存不得走 JSON 端点");
  assert.equal(calls[0].url, "/admin/blocks/save-content");
  assert.equal(calls[0].options.headers["Content-Type"], "application/json");
  assert.equal(calls[0].options.headers["X-CSRF-Token"], "csrf");
  assert.deepEqual(JSON.parse(calls[0].options.body).document, wb.doc);

  host.afterSave(wb, JSON.stringify(wb.doc));
  assert.deepEqual(navigations, ["https://site.test/admin/blocks"]);
});

test("区块保存失败按 HTTP 状态抛错，不当作成功", async () => {
  const meta = {
    pageId: "b1",
    target: { type: "block", save: { path: "/admin/blocks/save-content" } },
  };
  const { host } = loadHost(meta, {
    fetch: async () => ({
      ok: false,
      status: 400,
      text: async () => '<p role="alert">块名称不能为空</p>',
    }),
  });
  const wb = { draftVersion: 1, doc: { root: [] } };
  await assert.rejects(
    host.save(wb, JSON.stringify(wb.doc)),
    (error) => error.status === 400,
  );
});

test("工具与区块宿主组合等待几何验收，保存期间新输入不回跳", async () => {
  let validate;
  const validation = new Promise((r) => {
    validate = r;
  });
  let started;
  const requestStarted = new Promise((r) => {
    started = r;
  });
  let finish;
  const response = new Promise((r) => {
    finish = r;
  });
  const calls = [];
  const block = loadHost(
    {
      pageId: "b1",
      returnUrl: "/admin/blocks",
      target: {
        type: "block",
        save: { path: "/b/save" },
        saveBody: { documentKey: "document" },
      },
    },
    {
      fetch: async (url, options) => {
        calls.push({ url, options });
        started();
        await response;
        return { ok: true, status: 200, text: async () => "<p>已保存</p>" };
      },
    },
  );
  const wb = toolEditor(
    loadToolApi(
      block,
      () => validation,
    ),
  );
  const saving = wb.saveDraft();
  await Promise.resolve();
  assert.equal(calls.length, 0, "几何验收完成前不发送保存请求");
  wb.doc.root[0].props.text = "验收等待期间输入";
  validate(true);
  await requestStarted;
  assert.equal(
    JSON.parse(calls[0].options.body).document.root[0].props.text,
    "验收等待期间输入",
  );
  wb.doc.root[0].props.text = "保存请求期间输入";
  finish();
  assert.equal(await saving, true);
  assert.deepEqual(block.navigations, [], "迟到保存成功不得带走新输入");
  assert.equal(wb.saveState, "dirty");
  assert.equal(wb.doc.root[0].props.text, "保存请求期间输入");
  assert.equal(wb.backupCleared, undefined);
  assert.equal(wb.backupPending, true);
});

test("工具几何验收未通过时区块宿主仍按当前文档保存", async () => {
  const calls = [];
  const block = loadHost(
    {
      pageId: "b1",
      returnUrl: "/admin/blocks",
      target: {
        type: "block",
        save: { path: "/b/save" },
        saveBody: { documentKey: "document" },
      },
    },
    {
      fetch: async (url, options) => {
        calls.push({ url, options });
        return { ok: true, status: 200, text: async () => "<p>已保存</p>" };
      },
    },
  );
  const wb = toolEditor(
    loadToolApi(
      block,
      async () => false,
    ),
  );
  const before = JSON.stringify(wb.doc);
  assert.equal(await wb.saveDraft(), true);
  assert.equal(calls.length, 1);
  assert.equal(JSON.stringify(JSON.parse(calls[0].options.body).document), before);
  assert.deepEqual(block.navigations, ["https://site.test/admin/blocks"]);
  assert.equal(JSON.stringify(wb.doc), before);
  assert.equal(wb.busy, false);
});

test("预览错误保留HTTP状态与发送时文档身份，不引用后续修改", async () => {
  for (const status of [422, 500]) {
    let release;
    let sent;
    const gate = new Promise((r) => (release = r));
    const { host } = loadHost(pageMeta(), {
      fetch: async (url, options) => {
        sent = new URLSearchParams(options.body).get("draftDocument");
        await gate;
        return { ok: false, status };
      },
    });
    const wb = {
      doc: { root: [{ id: "faq", props: { answer: "" } }] },
      draftVersion: 1,
    };
    const request = host.fetchPreview(wb);
    const original = JSON.stringify(wb.doc);
    wb.doc.root[0].props.answer = "完整";
    release();
    await assert.rejects(
      request,
      (e) =>
        e.status === status &&
        e.documentFingerprint === original &&
        e.documentFingerprint === sent,
    );
  }
});
test("预览成功仍等待完整body，读取失败保留原网络错误", async () => {
  const failure = new Error("读取中断");
  const { host } = loadHost(pageMeta(), {
    fetch: async () => ({
      ok: true,
      status: 200,
      text: async () => {
        throw failure;
      },
    }),
  });
  await assert.rejects(
    host.fetchPreview({ doc: { root: [] }, draftVersion: 1 }),
    (e) => e === failure && !e.documentFingerprint,
  );
});

test("商品独立文档缺少交易组件时仅轻提示不阻断保存，补齐后不提示", () => {
  const { host } = loadHost({
    pageId: "i1",
    entityType: "product",
    target: { type: "instance", save: { path: "/workbench/instance/save" } },
  });
  let notices = [];
  const wbMissing = {
    doc: {
      root: [{ id: "h1", type: "core.heading", props: { text: "标题" } }],
    },
    setNotice(msg) {
      notices.push(msg);
    },
  };
  host.onSaved(wbMissing, { renderMode: "document" });
  assert.equal(notices.length, 1);
  assert.match(notices[0], /规格选择器/);
  assert.match(notices[0], /加入购物车/);

  notices = [];
  const wbComplete = {
    doc: {
      root: [
        { id: "sel", type: "core.productSelector", props: {} },
        { id: "atc", type: "core.addToCart", props: {} },
      ],
    },
    setNotice(msg) {
      notices.push(msg);
    },
  };
  host.onSaved(wbComplete, { renderMode: "document" });
  assert.equal(notices.length, 0);
});

test("浏览器契约读口拒绝非 2xx、坏信封、错误字段类型与缺失字段，空数组和 null 按约定处理", async () => {
  const mkRes = (status, body, badJSON = false) => ({
    headers: new Headers({"Content-Type": "application/json"}),
    ok: status >= 200 && status < 300,
    status,
    json: badJSON ? async () => { throw new SyntaxError("bad json"); } : async () => body,
  });

  // searchArticles
  let resp = mkRes(500, { code: 500, message: "服务不可用" });
  let { host } = loadHost({ projectId: "p1" }, { fetch: async () => resp });
  await assert.rejects(host.searchArticles({ q: "tea" }), /服务不可用/);
  resp = mkRes(200, null, true);
  await assert.rejects(host.searchArticles({ q: "tea" }), /文章搜索失败/);
  for (const data of [{message:"缺状态", data:[]}, {code:301, message:"错误状态", data:[]}, {code:200, data:[]}]) {
    resp = mkRes(200, data);
    await assert.rejects(host.searchArticles({ q: "tea" }), /文章搜索失败/);
  }
  for (const headers of [{"Content-Type":"text/html"}, {"Content-Type":"application/json", "X-UI-Action":"1"}]) {
    resp = mkRes(200, { code:200, message:"成功", data:[] });
    resp.headers = new Headers(headers);
    await assert.rejects(host.searchArticles({ q: "tea" }), /文章搜索失败/);
  }
  resp = mkRes(200, "not-an-object");
  await assert.rejects(host.searchArticles({ q: "tea" }), /文章搜索失败/);
  resp = mkRes(200, { code: "200", data: [] });
  await assert.rejects(host.searchArticles({ q: "tea" }), /文章搜索失败/);
  resp = mkRes(200, { code: 200, message: "成功", data: "not-array" });
  await assert.rejects(host.searchArticles({ q: "tea" }), /文章搜索返回格式异常/);
  resp = mkRes(200, { code: 200, message: "成功", data: [{ id: 123, title: "t", slug: "s", updatedAt: null }] });
  await assert.rejects(host.searchArticles({ q: "tea" }), /文章搜索返回格式异常/);
  resp = mkRes(200, { code: 200, message: "成功", data: [{ id: "a1", title: "T", slug: "s", updatedAt: "bad" }] });
  await assert.rejects(host.searchArticles({ q: "tea" }), /文章搜索返回格式异常/);
  resp = mkRes(200, { code: 200, message: "成功", data: null });
  assert.deepEqual(await host.searchArticles({ q: "tea" }), []);
  resp = mkRes(200, { code: 200, message: "成功", data: [{ id: "a1", title: "T", slug: "s", updatedAt: null }] });
  assert.deepEqual(await host.searchArticles({ q: "tea" }), [{ id: "a1", title: "T", slug: "s", updatedAt: 0 }]);

  // searchProducts
  resp = mkRes(403, { code: 403, message: "无权限" });
  ({ host } = loadHost({ projectId: "p1" }, { fetch: async () => resp }));
  await assert.rejects(host.searchProducts({ q: "cup" }), /无权限/);
  resp = mkRes(200, { code: 200, message: "成功", data: [{ id: "p1", name: "Cup", slug: "cup" }] });
  await assert.rejects(host.searchProducts({ q: "cup" }), /商品搜索返回格式异常/);
  const product={id:"p1",name:"Cup",slug:"cup",sku:"CUP-001",defaultImage:""};
  resp = mkRes(200, {code:200,message:"成功",data:[product]});
  assert.deepEqual(await host.searchProducts({ q:"CUP-001" }),[product]);
  resp = mkRes(200, {code:200,message:"成功",data:[{...product,sku:123}]});
  await assert.rejects(host.searchProducts({ q:"cup" }),/商品搜索返回格式异常/);
  resp = mkRes(200, { code: 200, message: "成功", data: null });
  assert.deepEqual(await host.searchProducts({ q: "cup" }), []);

  // fetchNodePreview
  const wb = { findNode: (id) => (id === "n1" ? { id: "n1", type: "core.text" } : null) };
  resp = mkRes(200, { code: 200, message: "成功", data: { html: "<p>ok</p>" } });
  ({ host } = loadHost({ projectId: "p1", draftPath: "/p", lang: "zh-CN" }, { fetch: async () => resp }));
  await assert.rejects(host.fetchNodePreview(wb, "n1"), /节点片段编译失败/);
  resp = mkRes(200, { code: 200, message: "成功", data: null });
  await assert.rejects(host.fetchNodePreview(wb, "n1"), /节点片段编译失败/);
  resp = mkRes(200, { code: 200, message: "成功", data: { html: "<p>ok</p>", css: ".a{}" } });
  assert.deepEqual(await host.fetchNodePreview(wb, "n1"), { html: "<p>ok</p>", css: ".a{}" });

  // createNavigation
  resp = mkRes(200, { code: 200, message: "成功", data: { id: "m1", title: "Home", path: "/", kind: "page" } });
  ({ host } = loadHost({ projectId: "p1" }, { fetch: async () => resp }));
  await assert.rejects(host.createNavigation({}, { title: "Home", path: "/", kind: "page" }), /新建失败/);
  resp = mkRes(200, { code: 200, message: "成功", data: { id: "m1", title: "Home", path: "/", kind: "page", label: "页面：Home" } });
  assert.deepEqual(await host.createNavigation({}, { title: "Home", path: "/", kind: "page" }), {
    id: "m1", title: "Home", path: "/", kind: "page", label: "页面：Home",
  });

  // collections
  resp = mkRes(503, { code: 503, message: "集合不可用" });
  ({ host } = loadHost({ projectId: "p1" }, { fetch: async () => resp }));
  await assert.rejects(host.collections(), /集合不可用/);
  resp = mkRes(200, { code: 200, message: "成功", data: { collections: "bad" } });
  await assert.rejects(host.collections(), /内容集合读取失败/);
  resp = mkRes(200, {code:200,message:"成功",data:{collections:[{Source:"page",Label:"页面",Fields:[5]}]}});
  await assert.rejects(host.collections(), /内容集合读取失败/);
  resp = mkRes(200, {code:200,message:"成功",data:{collections:null}});
  assert.deepEqual(await host.collections(), []);
  for (const row of [{id:5,projectId:"p1"}, {id:"id",projectId:"p1",publications:{}},
    {id:"id",projectId:"p1",publications:[{activePath:42,lang:"zh-CN",artifactId:"a",artifactHash:"h"}]}]) {
    resp = mkRes(200, {code:200,message:"成功",data:[row]});
    await assert.rejects(host.loadActionTargets({}, "zh-CN"), /目标读取失败/);
  }
});

test('属性面板只合并同一宿主的相同在途请求，旧请求完成不能清除新请求', async () => {
  const calls = [];
  const {host} = loadHost(pageMeta(), {fetch: (path, init) => new Promise(resolve => calls.push({path, init, resolve}))});
  const wb = {doc: {root: []}, device: 'desktop'};
  const read = () => host.fetchInspector(wb, {id: 'n1'});
  const html = text => new Response(text, {headers: {'Content-Type': 'text/html; charset=utf-8'}});
  const first = read();
  assert.equal(read(), first);
  wb.device = 'mobile';
  const second = read();
  assert.equal(calls.length, 2);
  calls[0].resolve(html('旧面板'));
  assert.equal(await first, '旧面板');
  assert.equal(read(), second);
  calls[1].resolve(html('新面板'));
  assert.equal(await second, '新面板');
  const invalid = read();
  calls[2].resolve(new Response('{}', {headers: {'Content-Type': 'application/json'}}));
  await assert.rejects(invalid, /面板请求失败/);
  const retry = read();
  wb.doc.root.push({id:'n2'});
  const edited = read();
  assert.equal(calls.length, 5);
  calls[3].resolve(html('重试'));
  calls[4].resolve(html('已编辑'));
  assert.deepEqual(await Promise.all([retry, edited]), ['重试', '已编辑']);
});

test("同一节点只切页签复用全量片段，文档、设备、节点变化及主动刷新重新读取", async () => {
  let count = 0;
  const {host} = loadHost(pageMeta(), {fetch: async () => new Response(String(++count), {headers: {"Content-Type":"text/html"}})});
  const wb = {doc:{root:[]}, device:"desktop"};
  const read = (id, reason) => host.fetchInspector(wb, {id}, reason);
  await read("a");
  for (const tab of ["layout","style","motion","logic"]) {
    wb.tab = tab;
    await read("a","tab");
  }
  assert.equal(count,1);
  wb.doc.root.push({id:"b"});
  assert.equal(await read("a","tab"),"2");
  wb.device = "tablet";
  assert.equal(await read("a","tab"),"3");
  assert.equal(await read("b","tab"),"4");
  assert.equal(await read("b"),"5");
});

test("面板请求迟到或刷新失败，切页签不会回退到旧片段", async () => {
  const calls = [];
  const {host} = loadHost(pageMeta(), {fetch: () => new Promise(resolve => calls.push(resolve))});
  const wb = {doc:{root:[]}, device:"desktop"};
  const read = (id,reason) => host.fetchInspector(wb,{id},reason);
  const html = text => new Response(text,{headers:{"Content-Type":"text/html"}});
  const older = read("a");
  const newer = read("b");
  calls[1](html("当前节点"));
  await newer;
  calls[0](html("上一次选中"));
  await older;
  const switched = read("b","tab");
  assert.equal(calls.length,2);
  assert.equal(await switched,"当前节点");
  const failed = read("b");
  calls[2](new Response("错误",{status:500}));
  await assert.rejects(failed,/面板请求失败/);
  const retry = read("b","tab");
  assert.equal(calls.length,4);
  calls[3](html("重试成功"));
  assert.equal(await retry,"重试成功");
});

test("新标签预览使用当前快照，后续画布提交恢复编辑桥和目标，不写入草稿", () => {
  for (const base of ["page","template","instance"]) {
    const meta = {pageId:"doc",saveBase:base,projectId:"proj",lang:"en-US",entityType:"product",entityId:"p1"};
    const {host,document,requests} = loadHost(meta);
    const submissions = [];
    const form = document.getElementById("wb-preview-form");
    form.submit = function() {
      submissions.push({target:this.target,rel:this.rel,action:this.action,method:this.method,fields:this.snapshot()});
    };
    const wb = {doc:{root:[]},draftVersion:7,previewState:"empty"};
    host.submitPreview(wb,{name:"wb-canvas"});
    wb.doc.root.push({id:"btn",type:"core.button",props:{text:"尚未保存"}});
    host.submitPreview(wb,null);
    wb.previewState="default";
    host.submitPreview(wb,{name:"wb-canvas"});
    assert.deepEqual(submissions.map(row => [row.target,row.rel,row.fields.editor]),[
      ["wb-canvas","","1"],["_blank","noopener","0"],["wb-canvas","","1"],
    ]);
    assert.equal(form.snapshot().draftDocument, "");
    assert.ok(!submissions[2].action.includes('previewState'));
    const standalone = submissions[1];
    assert.equal(standalone.method,"POST");
    assert.equal(standalone.action,"/workbench/"+(base==="page"?"":"template/")+"preview?previewState=empty");
    assert.equal(standalone.fields.draftDocument,JSON.stringify(wb.doc));
    assert.equal(standalone.fields.csrf_token,"csrf");
    assert.equal(standalone.fields.lang,"en-US");
    assert.equal(standalone.fields.projectId,"proj");
    assert.equal(standalone.fields[base==="instance"?"instance":"id"],"doc");
    if(base==="page") assert.equal(standalone.fields.expectedVersion,"7");
    else assert.equal(standalone.fields.entityId,"p1");
    assert.equal(requests.length,0);
    assert.equal(wb.draftVersion,7);
  }
});

test('依赖整页上下文的节点及容器直接触发完整预览，普通子树仍请求节点片段', async () => {
  const calls = [];
  const {host} = loadHost({projectId: 'project'}, {fetch: async (path, opts) => {
    calls.push(JSON.parse(opts.body).node);
    return Response.json({code: 200, message: '成功', data: {html: '<p>片段</p>', css: '.p{}'}});
  }});
  const preview = node => host.fetchNodePreview({findNode: () => node}, 'root');
  for (const type of ['core.checkoutForm','core.globalref','core.entityExtraSlot','core.languages','core.addToCart','core.productSelector','core.productGallery']) {
    const target = {type, props: {dataMode: 'current'}};
    assert.deepEqual(await preview(target), {html:'', css:''});
    assert.deepEqual(await preview({type:'core.container',children:[{type:'core.dialog',children:[target]}]}), {html:'', css:''});
  }
  assert.deepEqual(calls, []);
  const standalone = {type:'core.container',children:[{type:'core.productGallery',props:{dataMode:'static'}},{type:'core.text'}]};
  assert.deepEqual(await preview(standalone),{html:'<p>片段</p>',css:'.p{}'});
  assert.deepEqual(calls,[standalone]);
});
