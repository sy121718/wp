// node --test internal/templates/static/js/track-browser.test.cjs
// 运行 assetbuild 产物，使用浏览器真实绘制、交互、后台切换和往返缓存。
const assert = require('node:assert/strict');
const test = require('node:test');
const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const http = require('node:http');
const {setTimeout: delay} = require('node:timers/promises');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || require.resolve('puppeteer-core',
  {paths: [process.cwd(), path.join(os.homedir(), '.dsh/profiles/desktop')]}));

test('正式发布脚本合并匿名体验指标并隔离每次访问', {timeout: 60000}, async t => {
  const script = fs.readFileSync(path.join(__dirname, 'track.js'));
  const posts = [];
  const version = 'f'.repeat(64) + '.' + 'X'.repeat(22);
  let scriptLoads = 0;
  const server = http.createServer(async (req, res) => {
    const url = new URL(req.url, 'http://localhost');
    if (url.pathname === '/analytics/collect') {
      let body = '';
      for await (const part of req) body += part;
      posts.push({method: req.method, type: req.headers['content-type'], data: Object.fromEntries(new URLSearchParams(body))});
      return res.writeHead(204).end();
    }
    if (url.pathname === '/track.js') {
      scriptLoads++;
      return res.writeHead(200, {'Content-Type': 'text/javascript', 'Cache-Control': 'public,max-age=31536000,immutable'}).end(script);
    }
    if (url.pathname === '/real') res.setHeader('Server-Timing', 'edge;dur=2, gwpub;desc="' + version + '"');
    if (url.pathname === '/direct') res.setHeader('Server-Timing', 'gwpub;desc="secret"');
    res.writeHead(200, {'Content-Type': 'text/html; charset=utf-8'});
    if (url.pathname === '/other' || url.pathname === '/away') return res.end('另一页');
    if (url.pathname === '/direct') return res.end(`<!doctype html><html><body>
      <h1>首访后直接跳转</h1>
      <script>window.__skyTrack={projectId:"project-1",lang:"zh-CN"}</script>
      <script defer src="/track.js"></script></body></html>`);
    if (url.pathname === '/clicked') return res.end(`<!doctype html><html><body>
      <h1>首访后交互再跳转</h1>
      <a href="/away" onclick="event.preventDefault();const end=performance.now()+80;while(performance.now()<end){};document.querySelector('h1').textContent='点击后的内容'">产品详情</a>
      <script>window.__skyTrack={projectId:"project-1",lang:"zh-CN"}</script>
      <script defer src="/track.js"></script></body></html>`);
    if (url.pathname === '/frame') return res.end('<iframe src="/embedded?utm_source=partner"></iframe>');
    res.end(`<!doctype html><html><head>
      ${url.pathname === '/preview' ? '<meta name="site-preview-mode" content="readonly">' : ''}
      <script>
        window.restored = false;
        addEventListener('pageshow', event => window.restored = event.persisted);
        ${url.pathname === '/off' ? '' : 'window.__skyTrack = {projectId:"project-1",lang:"zh-CN"};'}
        ${url.pathname === '/invalid' ? 'window.__skyTrack = {projectId:123};' : ''}
        ${url.pathname === '/unsupported' ? 'window.PerformanceObserver = undefined;' : ''}
        ${url.pathname === '/legacy' ? 'delete Document.prototype.visibilityState;' : ''}
        ${url.pathname === '/fallback' ? 'const original=navigator.sendBeacon.bind(navigator);navigator.sendBeacon=(u,b)=>b.get("kind")==="vitals"?false:original(u,b);' : ''}
      </script><script defer src="/track.js"></script>
      </head><body><div id="space"></div><h1 style="font-size:56px">真实的最大绘制文本</h1>
      <button onclick="const end=performance.now()+90;while(performance.now()<end){};this.textContent='完成'">开始</button>
      </body></html>`);
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  t.after(() => { server.closeAllConnections(); server.close(); });
  const origin = 'http://127.0.0.1:' + server.address().port;
  const browser = await puppeteer.launch({headless: true, executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
    ignoreDefaultArgs: ['--disable-back-forward-cache'], args: ['--no-sandbox', '--disable-gpu']});
  t.after(() => browser.close());
  const other = await browser.newPage();
  const page = await browser.newPage();
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  page.on('request', req => {
    if (!req.url().startsWith(origin + '/')) errors.push('意外的站外请求 ' + req.url());
  });
  const visit = async name => {
    await page.bringToFront();
    await page.goto(origin + name + '?utm_source=secret#hash', {waitUntil: 'load'});
  };
  const observe = type => page.evaluate(type => new Promise(resolve => {
    const observer = new PerformanceObserver(list => {
      if (list.getEntries().length) { observer.disconnect(); resolve(); }
    });
    observer.observe({type, buffered: true});
  }), type);
  const entries = (path, kind) => posts.map(p => p.data).filter(p => p.path === path && p.kind === kind);
  const vitals = path => entries(path, 'vitals');
  const waitFor = async (path, count) => {
    for (let i = 0; i < 100 && vitals(path).length < count; i++) await delay(30);
    assert.equal(vitals(path).length, count, JSON.stringify(posts));
    return vitals(path)[count - 1];
  };
  // 首次加载不主动观测绘制、不触发交互或切换标签。以接收端实际收到的 POST 为准。
  await page.goto(origin + '/direct', {waitUntil: 'load'});
  await delay(600);
  assert.equal(vitals('/direct').length, 0);
  await Promise.all([
    page.waitForNavigation({waitUntil: 'load'}),
    page.evaluate(() => { location.href = '/away'; }),
  ]);
  const direct = await waitFor('/direct', 1);
  assert.equal(entries('/direct').length, 1);
  assert.equal(direct.seq, '1');
  assert.match(direct.lcp, /^\d+$/);
  assert.equal(direct.cls, '0');
  assert.equal(direct.inp, undefined);

  // 页内发生布局移动和真实交互后直接离开，须等 INP 结算完再发唯一快照。
  await page.goto(origin + '/clicked', {waitUntil: 'load'});
  await delay(450);
  await page.evaluate(() => {
    const bar = document.createElement('div');
    bar.style.height = '180px';
    document.body.prepend(bar);
  });
  await delay(450);
  await page.click('a');
  await delay(550);
  await page.goto(origin + '/away');
  const clicked = await waitFor('/clicked', 1);
  assert.equal(clicked.seq, '1');
  assert.match(clicked.lcp, /^\d+$/);
  assert.ok(+clicked.cls > 0);
  assert.match(clicked.inp, /^\d+$/);

  await visit('/real');
  await observe('largest-contentful-paint');
  await other.bringToFront();
  const first = await waitFor('/real', 1);
  assert.match(first.viewId, /^[a-f0-9]{32}$/);
  assert.equal(first.seq, '1');
  assert.equal(first.cls, '0');
  assert.match(first.lcp, /^\d+$/);
  assert.equal(first.inp, undefined);
  await page.bringToFront();
  await page.evaluate(() => { document.querySelector('#space').style.height = '150px'; });
  await observe('layout-shift');
  await page.click('button');
  await observe('first-input');
  await other.bringToFront();
  const next = await waitFor('/real', 2);
  assert.equal(next.viewId, first.viewId);
  assert.equal(next.seq, '2');
  assert.equal(next.lcp, first.lcp);
  assert.match(next.inp, /^\d+$/);
  assert.ok(+next.cls > 0 && +next.cls < 1, next.cls);
  assert.match(next.cls, /^0\.\d{1,6}$/);
  await page.bringToFront();
  await page.goto(origin + '/other');
  await page.goBack({waitUntil: 'load'});
  assert.equal(await page.evaluate(() => window.restored), true, '往返缓存未生效');
  await page.evaluate(() => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(() => requestAnimationFrame(r)))));
  await other.bringToFront();
  const restored = await waitFor('/real', 3);
  assert.notEqual(restored.viewId, first.viewId);
  assert.equal(restored.seq, '1');
  assert.equal(restored.inp, undefined);
  assert.equal(restored.cls, '0');
  assert.match(restored.lcp, /^\d+$/);
  const pv = entries('/real');
  assert.equal(pv.length, 2);
  assert.equal(pv[0].projectId, 'project-1');
  assert.ok(pv[0].session && pv[0].visitor);
  assert.equal(pv[0].visitor, pv[1].visitor);
  assert.equal(pv[0].session, pv[1].session);
  assert.ok(!(await page.cookies()).some(c => c.value.includes(first.viewId)));
  await visit('/fallback');
  await observe('largest-contentful-paint');
  await page.goto(origin + '/other');
  const fallback = await waitFor('/fallback', 1);
  assert.match(fallback.lcp, /^\d+$/);
  assert.equal(fallback.inp, undefined);
  await visit('/legacy');
  assert.equal(await page.evaluate(() => 'visibilityState' in document), false);
  await observe('largest-contentful-paint');
  await page.goto(origin + '/other');
  const legacy = await waitFor('/legacy', 1);
  assert.match(legacy.lcp, /^\d+$/);
  const attribution = async () => {
    const cookies = Object.fromEntries((await page.cookies()).map(c => [c.name, c.value]));
    return new URLSearchParams(cookies.gw_src).get('s');
  };
  await page.deleteCookie(...await page.cookies());
  await visit('/preview');
  assert.equal(await attribution(), null);
  await visit('/off');
  assert.equal(await attribution(), 'secret', '缺少采集配置也应保留订单归因');
  await visit('/invalid');
  await visit('/frame');
  assert.equal(await attribution(), 'partner', '正式嵌入页应保留订单归因');
  await visit('/unsupported');
  await page.goto(origin + '/other');
  await delay(150);
  assert.deepEqual(errors, []);
  assert.equal(scriptLoads, 1, '重复访问应命中共享脚本缓存');
  assert.equal(entries('/embedded').length, 1, '嵌入页保留原 PV');
  assert.equal(vitals('/embedded').length, 0);
  assert.equal(entries('/unsupported').length, 1);
  assert.equal(vitals('/unsupported').length, 0);
  assert.equal(vitals('/fallback').length, 1);
  assert.equal(vitals('/legacy').length, 1);
  assert.equal(vitals('/direct').length, 1);
  assert.equal(vitals('/clicked').length, 1);
  assert.equal(vitals('/real').length, 3);
  for (const {method, type, data} of posts) {
    assert.equal(method, 'POST');
    assert.match(type, /^application\/x-www-form-urlencoded/i);
    assert.ok(['/direct', '/clicked', '/real', '/fallback', '/legacy', '/unsupported', '/embedded'].includes(data.path), JSON.stringify(data));
    assert.equal(data.version, data.kind === 'vitals' && data.path === '/real' ? version : undefined);
    if (data.kind !== 'vitals') continue;
    assert.ok(Object.keys(data).every(k => ['kind', 'path', 'viewId', 'seq', 'lcp', 'inp', 'cls', 'version'].includes(k)));
    assert.ok(!JSON.stringify(data).includes('secret'));
  }
});
