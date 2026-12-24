const test = require('node:test');
const assert = require('node:assert/strict');
// 在没有 DOM 的 Node 环境加载真实模块及其词库、目录依赖。
const core = require('./core.js');

test.afterEach(() => {
    delete globalThis.document;
    delete globalThis.sessionStorage;
});

/**
 * 按用例设置令牌环境，使用真实模块导出。
 *
 * @param {object} opts
 * @param {string|null} opts.metaContent  <meta name="csrf-token"> 的 content（null = 没有这个标签）
 * @param {string|null} opts.sessionToken sessionStorage 里的 csrf_token（null = 未设置）
 */
function load(opts = {}) {
    const { metaContent = null, sessionToken = null } = opts;

    // 最小 DOM：只需 querySelector('meta[name="csrf-token"]') 一条查询。
    const document = {
        querySelector(sel) {
            if (sel !== 'meta[name="csrf-token"]') return null;
            if (metaContent === null) return null;
            return { getAttribute: (name) => (name === 'content' ? metaContent : null) };
        },
    };

    const store = new Map();
    if (sessionToken !== null) store.set('csrf_token', sessionToken);
    const sessionStorage = {
        getItem: (k) => (store.has(k) ? store.get(k) : null),
        setItem: (k, v) => store.set(k, String(v)),
    };

    globalThis.document = document;
    globalThis.sessionStorage = sessionStorage;
    return core;
}

// ── CSRF ────────────────────────────────────────────────────────────────────

test('CSRF：优先取 meta 里的 token（每次渲染新鲜）', () => {
    const wb = load({ metaContent: 'meta-token', sessionToken: 'session-token' });
    // meta 必须赢：它是服务端本次渲染注入的；sessionStorage 里那份可能来自上一次登录，
    // 会话续期后可能已过期。取错的后果是 /api 组 403，而页面只显示一句通用失败。
    assert.equal(wb.getCSRFToken(), 'meta-token');
});

test('CSRF：meta 缺失时回退 sessionStorage', () => {
    const wb = load({ metaContent: null, sessionToken: 'session-token' });
    assert.equal(wb.getCSRFToken(), 'session-token');
});

test('CSRF：两处都没有时返回空串，不返回 undefined / null', () => {
    const wb = load({ metaContent: null, sessionToken: null });
    // 返回 undefined 会让 csrfHeaders 里的 `if (t)` 也走同一分支，但调用方若直接
    // 拼 header 就会得到 "undefined" 字符串。空串是这里唯一安全的零值。
    assert.equal(wb.getCSRFToken(), '');
});

test('CSRF：meta 存在但 content 为空串时继续回退', () => {
    const wb = load({ metaContent: '', sessionToken: 'session-token' });
    // 空 content 是「模板渲染了标签但没取到 token」的形态，等同于没有。
    assert.equal(wb.getCSRFToken(), 'session-token');
});

test('csrfHeaders：有 token 时附加 X-CSRF-Token', () => {
    const wb = load({ metaContent: 'tok' });
    const h = wb.csrfHeaders();
    assert.equal(h['X-CSRF-Token'], 'tok');
});

test('csrfHeaders：保留调用方已有的头（不覆盖 Content-Type）', () => {
    const wb = load({ metaContent: 'tok' });
    const h = wb.csrfHeaders({ 'Content-Type': 'application/json' });
    assert.equal(h['Content-Type'], 'application/json');
    assert.equal(h['X-CSRF-Token'], 'tok');
});

test('csrfHeaders：没有 token 时不写 X-CSRF-Token（写空值会被服务端当成「提供了错误 token」）', () => {
    const wb = load({ metaContent: null, sessionToken: null });
    const h = wb.csrfHeaders({ 'Content-Type': 'application/json' });
    assert.equal('X-CSRF-Token' in h, false);
    assert.equal(h['Content-Type'], 'application/json');
});

test('csrfHeaders：无参调用也返回可写对象（不返回 null / undefined）', () => {
    const wb = load({ metaContent: 'tok' });
    const h = wb.csrfHeaders();
    assert.equal(typeof h, 'object');
    assert.notEqual(h, null);
});

// ── 路径判定 ────────────────────────────────────────────────────────────────

test('wbInternalPathOf：站内相对路径原样保留', () => {
    const wb = load();
    assert.equal(wb.wbInternalPathOf('/about'), '/about');
    assert.equal(wb.wbInternalPathOf('/products/phone'), '/products/phone');
});

test('wbInternalPathOf：查询串被清洗成路径字符（不是原样保留）', () => {
    const wb = load();
    // ? 与 = 不在路径白名单里，会被替换成 "-" —— 这个函数的产物是**路径**，
    // 不是完整 URL：它要能安全拼进 href 与选择器，查询串不属于那里。
    assert.equal(wb.wbInternalPathOf('/products/phone?v=1'), '/products/phone-v-1');
});

test('wbInternalPathOf：外链被归一成站内路径（不是原样保留）', () => {
    const wb = load();
    // 设计意图：编辑器画布上点链接**不能跳出编辑器**（草稿会丢），所以外链的
    // path 部分被取出来当作站内路径处理。把外链原样返回才是缺陷。
    assert.equal(wb.wbInternalPathOf('https://example.com/a'), '/a');
    // 没有任何 path 的外链 → 根路径。
    assert.equal(wb.wbInternalPathOf('https://example.com'), '/');
});

test('wbInternalPathOf：非法字符被归一成连字符并截断', () => {
    const wb = load();
    // 路径要能安全拼进 URL/选择器：空格、引号、尖括号一律换成 "-"。
    assert.equal(wb.wbInternalPathOf('/a b'), '/a-b');
    const long = wb.wbInternalPathOf('/' + 'a'.repeat(300));
    assert.ok(long.length <= 200, `超长路径应被截断到 200，实际 ${long.length}`);
});

test('wbInternalPathOf：空值给根路径而不是空串', () => {
    const wb = load();
    // 始终返回一个能用的路径：调用方拿它去 fetch / 填 href，空串会让请求打到当前页。
    assert.equal(wb.wbInternalPathOf(''), '/');
    assert.equal(wb.wbInternalPathOf(null), '/');
});

test('wbInternalPathOf：纯锚点被当成路径段（# 前缀被剥掉）', () => {
    const wb = load();
    // 调用方若想要「只要锚点」应该用 wbAnchorIDOf；本函数一律产出路径。
    assert.equal(wb.wbInternalPathOf('#section'), '/section');
});

// ── 锚点 ID ─────────────────────────────────────────────────────────────────

test('wbAnchorIDOf：合法标识符原样返回（含 # 前缀）', () => {
    const wb = load();
    assert.equal(wb.wbAnchorIDOf('team'), 'team');
    assert.equal(wb.wbAnchorIDOf('#team'), 'team');
});

test('wbAnchorIDOf：路径取末段派生，且清洗成合法 id', () => {
    const wb = load();
    // 路径末段被当作 id 派生来源（弹窗/锚点目标可以直接填一条路径）。
    assert.equal(wb.wbAnchorIDOf('/about'), 'about');
    assert.equal(wb.wbAnchorIDOf('/a/b/team'), 'team');
    // 非标识符字符被清掉；清完不合法则返回空串（宁可没有 id，也不给一个非法 id）。
    assert.equal(wb.wbAnchorIDOf('1-bad-start'), '');
    assert.equal(wb.wbAnchorIDOf('/a b'), 'ab');
});

// ── 动作值 ──────────────────────────────────────────────────────────────────

test('wbActionValue：internal 动作返回 { value, hint } 结构', () => {
    const wb = load();
    const r = wb.wbActionValue('internal', '/x');
    // 返回的是联动结果对象（供 wbLinkedPatch 写回字段 + 给面板提示），不是裸值。
    assert.equal(r.value, '/x');
    assert.equal(r.hint, '');
});

test('wbActionValue：internal 动作对非法路径归一', () => {
    const wb = load();
    assert.equal(wb.wbActionValue('internal', 'no-slash').value, '/no-slash');
});

// ── clone ───────────────────────────────────────────────────────────────────

test('clone：深拷贝，改副本不影响原件', () => {
    const wb = load();
    const src = { a: { b: [1, 2] } };
    const copy = wb.clone(src);
    assert.deepEqual(copy, src);
    copy.a.b.push(3);
    assert.deepEqual(src.a.b, [1, 2]);
});

test('clone：undefined 保持 undefined（不是 JSON.stringify 的 null）', () => {
    const wb = load();
    // JSON.parse(JSON.stringify(undefined)) 会抛错；这里必须短路。
    assert.equal(wb.clone(undefined), undefined);
});

// ── 标签回退 ────────────────────────────────────────────────────────────────

test('controlLabel：未登记的 key 原样返回（不返回 undefined）', () => {
    const wb = load();
    // 返回 undefined 会让检查器渲染出 "undefined" 字样 —— 静默的界面缺陷。
    assert.equal(wb.controlLabel('some.unknown.label'), 'some.unknown.label');
});

test('optionLabel：未登记的 value 原样返回', () => {
    const wb = load();
    assert.equal(wb.optionLabel('some-unknown-option'), 'some-unknown-option');
});

// ── 无 DOM 环境 ─────────────────────────────────────────────────────────────

test('无 DOM 环境不抛错，且纯函数照常可用', () => {
    assert.equal(typeof document, 'undefined');
    assert.equal(core.wbInternalPathOf('/x'), '/x');
    // 读取令牌依赖 document，空文档中应返回空串。
    const wb = load();
    assert.equal(typeof wb.getCSRFToken, 'function');
    assert.equal(wb.getCSRFToken(), '');
    assert.equal(wb.wbInternalPathOf('/x'), '/x');
});
