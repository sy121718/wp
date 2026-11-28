// 视频组件验收：真实工作台 + 真实三端 + 逐笔历史 + 真发布 + 静态回读。
//
// 六条缺陷各自有对应的浏览器断言：
//   1 包含块：作者把公共定位切到 static 后，.sky-video-frame 与根的盒必须重合；
//   2 圆角：只在高级面板设一个角，另三角 computed 必须是 0；
//   3 平台归一：shorts 与 vimeo 频道页在发布产物里是 iframe，不是不可播放的 video；
//   4 缺省控件：文档没有 controls 字段，发布产物仍有 controls；
//   5 iframe 加固：referrerpolicy 与 sandbox 四个许可真实存在；
//   6 取词：Go 不再产出中文成品句，模板兜底文案三端一致。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

// 预览页里的本地视频：给真实字节，避免把媒体加载失败混进网络错误。
const CLIP = Buffer.from('AAAAIGZ0eXBpc29tAAACAGlzb21pc28yYXZjMW1wNDEAAAOwbW9vdgAAAGxtdmhkAAAAAAAAAAAAAAAAAAAD6AAAAZAAAQAAAQAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAgAAAtt0cmFrAAAAXHRraGQAAAADAAAAAAAAAAAAAAABAAAAAAAAAZAAAAAAAAAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAABAAAAAABAAAAAQAAAAAAAkZWR0cwAAABxlbHN0AAAAAAAAAAEAAAGQAAAEAAABAAAAAAJTbWRpYQAAACBtZGhkAAAAAAAAAAAAAAAAAAAyAAAAFABVxAAAAAAALWhkbHIAAAAAAAAAAHZpZGUAAAAAAAAAAAAAAABWaWRlb0hhbmRsZXIAAAAB/m1pbmYAAAAUdm1oZAAAAAEAAAAAAAAAAAAAACRkaW5mAAAAHGRyZWYAAAAAAAAAAQAAAAx1cmwgAAAAAQAAAb5zdGJsAAAAvnN0c2QAAAAAAAAAAQAAAK5hdmMxAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAAAABAAEABIAAAASAAAAAAAAAABFExhdmM2My4xLjEwMiBsaWJ4MjY0AAAAAAAAAAAAAAAAGP//AAAANGF2Y0MBZAAK/+EAF2dkAAqs2V7ARAAAAwAEAAADAMg8SJZYAQAGaOvjyyLA/fj4AAAAABBwYXNwAAAAAQAAAAEAAAAUYnRydAAAAAAAAEDsAAAAAAAAABhzdHRzAAAAAAAAAAEAAAAKAAACAAAAABRzdHNzAAAAAAAAAAEAAAABAAAAYGN0dHMAAAAAAAAACgAAAAEAAAQAAAAAAQAACgAAAAABAAAEAAAAAAEAAAAAAAAAAQAAAgAAAAABAAAKAAAAAAEAAAQAAAAAAQAAAAAAAAABAAACAAAAAAEAAAQAAAAAHHN0c2MAAAAAAAAAAQAAAAEAAAAKAAAAAQAAADxzdHN6AAAAAAAAAAAAAAAKAAACxQAAAAwAAAAMAAAADAAAAAwAAAASAAAADgAAAAwAAAAMAAAAEgAAABRzdGNvAAAAAAAAAAEAAAPgAAAAYXVkdGEAAABZbWV0YQAAAAAAAAAhaGRscgAAAAAAAAAAbWRpcmFwcGwAAAAAAAAAAAAAAAAsaWxzdAAAACSpdG9vAAAAHGRhdGEAAAABAAAAAExhdmY2My4xLjEwMgAAAAhmcmVlAAADR21kYXQAAAKuBgX//6rcRem95tlIt5Ys2CDZI+7veDI2NCAtIGNvcmUgMTY1IHIzMjIyIGIzNTYwNWEgLSBILjI2NC9NUEVHLTQgQVZDIGNvZGVjIC0gQ29weWxlZnQgMjAwMy0yMDI1IC0gaHR0cDovL3d3dy52aWRlb2xhbi5vcmcveDI2NC5odG1sIC0gb3B0aW9uczogY2FiYWM9MSByZWY9MyBkZWJsb2NrPTE6MDowIGFuYWx5c2U9MHgzOjB4MTEzIG1lPWhleCBzdWJtZT03IHBzeT0xIHBzeV9yZD0xLjAwOjAuMDAgbWl4ZWRfcmVmPTEgbWVfcmFuZ2U9MTYgY2hyb21hX21lPTEgdHJlbGxpcz0xIDh4OGRjdD0xIGNxbT0wIGRlYWR6b25lPTIxLDExIGZhc3RfcHNraXA9MSBjaHJvbWFfcXBfb2Zmc2V0PS0yIHRocmVhZHM9MSBsb29rYWhlYWRfdGhyZWFkcz0xIHNsaWNlZF90aHJlYWRzPTAgbnI9MCBkZWNpbWF0ZT0xIGludGVybGFjZWQ9MCBibHVyYXlfY29tcGF0PTAgY29uc3RyYWluZWRfaW50cmE9MCBiZnJhbWVzPTMgYl9weXJhbWlkPTIgYl9hZGFwdD0xIGJfYmlhcz0wIGRpcmVjdD0xIHdlaWdodGI9MSBvcGVuX2dvcD0wIHdlaWdodHA9MiBrZXlpbnQ9MjUwIGtleWludF9taW49MjUgc2NlbmVjdXQ9NDAgaW50cmFfcmVmcmVzaD0wIHJjX2xvb2thaGVhZD00MCByYz1jcmYgbWJ0cmVlPTEgY3JmPTIzLjAgcWNvbXA9MC42MCBxcG1pbj0wIHFwbWF4PTY5IHFwc3RlcD00IGlwX3JhdGlvPTEuNDAgYXE9MToxLjAwAIAAAAAPZYiEADf//vbw/gU2VgTBAAAACEGaJGxDf/7gAAAACEGeQniF/8GBAAAACAGeYXRCv8SAAAAACAGeY2pCv8SBAAAADkGaaEmoQWiZTAhf//7hAAAACkGehkURLC//wYEAAAAIAZ6ldEK/xIEAAAAIAZ6nakK/xIAAAAAOQZqpSahBbJlMCFf//sA=', 'base64');

(async () => {
  const browser = await puppeteer.launch({
    executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
    headless: true,
    args: ['--no-sandbox', '--disable-gpu'],
  });
  const page = await browser.newPage();
  const base = process.argv[2];
  const out = process.env.GOWP_VIDEO_SCREENSHOTS || '/home/sky/project/go/wp/tmp/polish-video-20261128/shots';
  fs.mkdirSync(out, {recursive: true});
  page.setDefaultTimeout(25000);

  const errors = [];
  const network = [];
  const records = [];
  const probes = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
  page.on('requestfailed', (r) => network.push(r.url() + ': ' + ((r.failure() && r.failure().errorText) || '')));
  page.on('response', (r) => { if (r.status() >= 400) network.push(r.status() + ' ' + r.url()); });

  // 外部平台（YouTube/Vimeo）的 iframe 与 example.test 的媒体不出网：
  // 内部宿主一律 200，走真实路由。
  await page.setRequestInterception(true);
  page.on('request', (request) => {
    const url = request.url();
    if (!url.startsWith(base)) {
      if (url.indexOf('example.test/clip.mp4') >= 0) {
        request.respond({status: 200, contentType: 'video/mp4', body: CLIP}).catch(() => {});
      } else {
        request.respond({status: 200, contentType: 'text/html; charset=utf-8', body: '<!doctype html><html><body></body></html>'}).catch(() => {});
      }
      return;
    }
    request.continue().catch(() => {});
  });

  const DEVICE_WIDTH = {desktop: 1096, tablet: 768, mobile: 375};
  const FRAME = '#wb-canvas';
  const ROOT = '.sky-c-vid.sky-video';
  let activeDevice = 'desktop';

  await page.setViewport({width: 1440, height: 1000});

  const settled = async () => {
    await page.waitForFunction(() => {
      const frame = document.querySelector('#wb-canvas');
      const doc = frame && frame.contentDocument;
      return !!doc && !!doc.querySelector('.sky-c-vid.sky-video') && !frame.dataset.geometryValidating && !window.__wb._geometryPendingPatch;
    });
    await page.waitForNetworkIdle({idleTime: 180, timeout: 3000}).catch(()=>{});
  };

  async function checkDevice(label) {
    const width = DEVICE_WIDTH[activeDevice];
    await page.waitForFunction(
      (device, w) => window.__wb && window.__wb.device === device && document.querySelector('#wb-canvas').contentWindow.innerWidth === w,
      {}, activeDevice, width,
    );
    const actual = await page.evaluate(() => ({
      device: window.__wb.device,
      width: document.querySelector('#wb-canvas').contentWindow.innerWidth,
      shell: innerWidth,
    }));
    assert.deepEqual(actual, {device: activeDevice, width, shell: 1440}, label + ' 真实设备与外壳');
    records.push({label, actual});
  }

  async function switchDevice(device, label) {
    activeDevice = device;
    await page.click('#wb-device-' + device);
    await settled();
    await checkDevice(label);
  }

  const state = () => page.evaluate(() => {
    const node = window.__wb.findNode('vid');
    return {node: structuredClone(node), undo: window.__wb.undoStack.length};
  });

  async function openTab(tab) {
    await page.evaluate((t) => {
      window.__wb.select('vid');
      window.__wb.tab = t;
      window.__wb.syncInspector();
    }, tab);
    await settled();
    await checkDevice('tab-' + tab + '-' + activeDevice);
    await page.waitForSelector('#wb-inspector .wb-field');
  }

  async function fieldRow(label) {
    const handle = await page.evaluateHandle((text) => {
      const rows = [...document.querySelectorAll('#wb-inspector .wb-field')];
      return rows.find((r) => [...r.querySelectorAll('label')].some((l) => l.textContent.trim() === text)) || null;
    }, label);
    const el = handle.asElement();
    assert.ok(el, '真实字段 ' + label + '，现有标签 ' + JSON.stringify(await page.$$eval('#wb-inspector .wb-field label', (a) => a.map((e) => e.textContent.trim()))));
    return el;
  }

  async function assertHistory(label, before, after) {
    assert.notDeepEqual(after.node, before.node, label + ' 修改未落到文档 ' + JSON.stringify({before: before.node.props, after: after.node.props}).slice(0, 600));
    assert.equal(after.undo, before.undo + 1, label + ' 一次动作必须恰好一条历史');
    await page.click('#wb-undo');
    await settled();
    assert.deepEqual((await state()).node, before.node, label + ' undo 未还原');
    await page.click('#wb-redo');
    await settled();
    assert.deepEqual((await state()).node, after.node, label + ' redo 未重放');
    console.log('HISTORY-OK ' + activeDevice + ' ' + label + ' delta=1');
  }

  // 单值文本字段：三端共用一份值，只在桌面写一次。
  async function editField(label, value, tab) {
    await openTab(tab);
    const before = await state();
    const row = await fieldRow(label);
    const el = await row.$('input:not([type=hidden]):not([type=range]):not([type=checkbox]):not([type=url]), textarea')
      || await row.$('input:not([type=hidden]):not([type=range]):not([type=checkbox]), textarea');
    assert.ok(el, label + ' 行内没有可输入控件');
    await el.click();
    await page.keyboard.down('Control');
    await page.keyboard.press('A');
    await page.keyboard.up('Control');
    await page.keyboard.sendCharacter(String(value));
    await page.keyboard.press('Tab');
    await settled();
    const after = await state();
    await assertHistory(label, before, after);
    return after.node.props;
  }

  // 三端下拉：点触发器展开菜单，点真实选项。
  async function selectOption(label, optionText, tab, verify) {
    await openTab(tab);
    const before = await state();
    const row = await fieldRow(label);
    const trigger = await row.$('.wbs-trigger');
    assert.ok(trigger, label + ' 不是下拉控件');
    await trigger.click();
    await page.waitForFunction((r) => {
      const menu = r.querySelector('.wbs-menu');
      return !!menu && !menu.hidden;
    }, {}, row);
    const options = await row.$$('.wbs-option');
    let picked = false;
    for (const option of options) {
      const text = await (await option.getProperty('textContent')).jsonValue();
      if (text.trim() !== optionText) continue;
      await option.click();
      picked = true;
      break;
    }
    assert.ok(picked, label + ' 下拉里没有 ' + optionText + '，现有 ' + JSON.stringify(await row.$$eval('.wbs-option', (a) => a.map((e) => e.textContent.trim()))));
    await settled();
    const after = await state();
    await assertHistory(label + '=' + optionText, before, after);
    if (verify) verify(after.node);
    return after.node.props;
  }

  // 圆角四角：槽位内四个输入，顺序 topLeft/topRight/bottomRight/bottomLeft。
  async function setCorner(index, value) {
    await openTab('style');
    const slot = '[data-wb-slot="advanced.radius.desktop.topLeft"]';
    await page.waitForSelector(slot + ' .wb-margin-side input');
    const before = await state();
    const inputs = await page.$$(slot + ' .wb-margin-side input');
    assert.equal(inputs.length, 4, '圆角四角输入');
    const el = inputs[index];
    await el.click();
    await el.focus();
    await page.keyboard.down('Control');
    await page.keyboard.press('A');
    await page.keyboard.up('Control');
    await page.keyboard.sendCharacter(value);
    await page.keyboard.press('Tab');
    await settled();
    const after = await state();
    await assertHistory('圆角 topLeft', before, after);
    assert.equal(after.node.props.advanced.radius.desktop.topLeft, value, '圆角写入 props.advanced.radius.desktop.topLeft');
    console.log('RADIUS-OK topLeft=' + value);
  }

  // 编辑器画布内：根盒、比例框盒、四角 computed、iframe 加固属性、兜底标题。
  async function measure(label) {
    const frame = await (await page.$(FRAME)).contentFrame();
    const m = await frame.evaluate((rootSelector) => {
      const root = document.querySelector(rootSelector);
      const box = (el) => {
        if (!el) return null;
        const r = el.getBoundingClientRect();
        return {left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, height: r.height};
      };
      const frameBox = root && root.querySelector('.sky-video-frame');
      const cs = root ? getComputedStyle(root) : null;
      const shortFrame = document.querySelector('.sky-c-short iframe');
      const sandbox = shortFrame ? (shortFrame.getAttribute('sandbox') || '').split(/\s+/).filter(Boolean).sort() : [];
      return {
        root: box(root),
        frame: box(frameBox),
        rootPosition: cs ? cs.position : null,
        framePosition: frameBox ? getComputedStyle(frameBox).position : null,
        radius: cs ? [cs.borderTopLeftRadius, cs.borderTopRightRadius, cs.borderBottomRightRadius, cs.borderBottomLeftRadius].map((v) => String(v).split(' ')[0]) : null,
        page: document.documentElement.scrollWidth,
        width: innerWidth,
        controls: !!(root && root.querySelector('video') && root.querySelector('video').hasAttribute('controls')),
        title: shortFrame ? shortFrame.getAttribute('title') : null,
        referrerpolicy: shortFrame ? shortFrame.getAttribute('referrerpolicy') : null,
        sandbox: sandbox,
      };
    }, ROOT);
    records.push({label, ...m});
    assert.ok(m.root && m.frame, label + ' 比例框或根缺失');
    assert.ok(m.page <= m.width + 1, label + ' 出现横向滚动');
    assert.ok(Math.abs(m.frame.width - m.root.width) <= 1, label + ' 比例框宽度未跟随根: frame=' + m.frame.width + ' root=' + m.root.width);
    assert.ok(Math.abs(m.frame.height - m.root.height) <= 1, label + ' 比例框高度未跟随根: frame=' + m.frame.height + ' root=' + m.root.height);
    assert.ok(m.frame.left >= m.root.left - 1 && m.frame.right <= m.root.right + 1, label + ' 比例框横向溢出根');
    assert.ok(m.frame.top >= m.root.top - 1 && m.frame.bottom <= m.root.bottom + 1, label + ' 比例框纵向溢出根');
    assert.equal(m.controls, true, label + ' 缺 controls 字段时视频没有播放控件');
    assert.equal(m.referrerpolicy, 'strict-origin-when-cross-origin', label + ' iframe 缺 referrerpolicy');
    assert.deepEqual(m.sandbox, ['allow-popups', 'allow-presentation', 'allow-same-origin', 'allow-scripts'], label + ' iframe sandbox 权限');
    assert.equal(m.title, '视频', label + ' 兜底标题不是模板文案');
    return m;
  }

  function assertRadius(m, label) {
    assert.deepEqual(m.radius, ['8px', '0px', '0px', '0px'], label + ' 圆角四角 computed');
  }

  // 构建期校验：危险协议与非媒体链接必须报出节点与原因，而不是发布出去。
  async function probe(doc, flags) {
    const result = await page.evaluate(async (payload) => {
      const r = await fetch('/fixture/probe', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: payload});
      return {status: r.status, text: await r.text()};
    }, JSON.stringify(doc));
    records.push({label: 'probe', ...result});
    probes.push(result);
    for (const flag of flags) {
      assert.ok(result.text.indexOf(flag) >= 0, '构建期错误缺少 ' + flag + ': ' + result.status + ' ' + result.text.slice(0, 300));
    }
    assert.equal(result.status, 422, '构建期校验状态码');
    console.log('PROBE-REJECTED ' + result.status + ' ' + flags.join(','));
    return result;
  }

  try {
    await page.goto(base + '/editor');
    assert.equal(await page.evaluate(async () => {
      const r = await fetch('/fixture/reset', {method: 'POST'});
      await r.arrayBuffer();
      return r.status;
    }), 204);
    await page.reload();
    await settled();

    // 桌面：三笔真实字段编辑（单值 + 分端继承），每笔恰一条历史。
    await switchDevice('desktop', 'before-edit-desktop');
    await editField('字幕名称', '中文说明', 'content');
    await selectOption('定位', '正常流', 'layout', (node) => {
      assert.equal(node.props.advanced.position.desktop, 'static', '定位没有写进 desktop');
    });
    await setCorner(0, '8px');

    let m = await measure('editor-desktop');
    assertRadius(m, 'editor-desktop');
    assert.equal(m.rootPosition, 'static', '根仍不是作者选的 static');
    assert.equal(m.framePosition, 'relative', '比例框没有自己建立包含块（依赖根的 position）');
    console.log('EDITOR-FRAME-BOX desktop frame=' + JSON.stringify([m.frame.width, m.frame.height]) + ' root=' + JSON.stringify([m.root.width, m.root.height]));
    await page.screenshot({path: out + '/editor-desktop.png'});

    for (const device of ['tablet', 'mobile']) {
      await switchDevice(device, 'switch-' + device);
      await openTab('layout');
      m = await measure('editor-' + device);
      assertRadius(m, 'editor-' + device);
      assert.equal(m.rootPosition, 'static', device + ' 定位没有按端继承');
      assert.equal(m.framePosition, 'relative', device + ' 比例框没有自己建立包含块');
      console.log('EDITOR-FRAME-BOX ' + device + ' frame=' + JSON.stringify([m.frame.width, m.frame.height]) + ' root=' + JSON.stringify([m.root.width, m.root.height]));
      await page.screenshot({path: out + '/editor-' + device + '.png'});
    }

    // 保存重开：文档逐字一致，定位与圆角都留在文档里。
    const savedJSON = await page.evaluate(() => JSON.stringify(window.__wb.doc));
    const saveResponse = page.waitForResponse((r) => r.url().endsWith('/api/page/draft/save'));
    await page.click('#wb-save-draft');
    assert.equal((await saveResponse).status(), 200, '保存草稿');
    await page.reload();
    await settled();
    assert.equal(await page.evaluate(() => JSON.stringify(window.__wb.doc)), savedJSON, '保存重开 JSON 逐字一致');
    await switchDevice('desktop', 'reopened-desktop');
    const reopened = await page.evaluate(() => {
      const node = window.__wb.findNode('vid');
      return {position: node.props.advanced.position, radius: node.props.advanced.radius, controls: node.props.controls};
    });
    assert.equal(reopened.position.desktop, 'static', '重开后定位丢失');
    assert.equal(reopened.radius.desktop.topLeft, '8px', '重开后圆角丢失');
    assert.equal(reopened.controls, undefined, '文档本就不该有 controls 字段');
    m = await measure('reopened-desktop');
    assertRadius(m, 'reopened-desktop');
    console.log('SAVE-REOPEN-OK');

    // 构建期拒绝：危险协议与非媒体扩展名各一条，错误必须带节点与原因。
    await probe({settings: {layout: {mode: 'full'}}, root: [{id: 'bad', type: 'core.video', props: {url: 'javascript:alert(1)'}}]}, ['bad', 'javascript']);
    await probe({settings: {layout: {mode: 'full'}}, root: [{id: 'bad', type: 'core.video', props: {url: 'data:video/mp4;base64,AAAA'}}]}, ['bad', 'data:']);
    await probe({settings: {layout: {mode: 'full'}}, root: [{id: 'bad', type: 'core.video', props: {url: 'https://example.test/page.html'}}]}, ['bad', '不是可播放的视频文件']);
    await probe({settings: {layout: {mode: 'full'}}, root: [{id: 'bad', type: 'core.video', props: {url: 'https://vimeo.com/showcase/123'}}]}, ['bad', 'Vimeo']);

    // 发布：真实编译 → LocalStore → LocalPublicationStore → ActiveArtifact 静态回读。
    assert.equal(await page.evaluate(async () => {
      const r = await fetch('/fixture/publish', {method: 'POST'});
      await r.text();
      return r.status;
    }), 204, '发布失败');

    const titles = [];
    for (const pair of [['desktop', 1440], ['tablet', 768], ['mobile', 375]]) {
      const device = pair[0];
      const width = pair[1];
      await page.setViewport({width, height: 1000, isMobile: width === 375, hasTouch: width === 375});
      const resp = await page.goto(base + '/published');
      assert.equal(resp.status(), 200, device + ' 静态页状态');
      assert.equal(resp.headers()['x-compile-delta'], '0', device + ' 静态回读触发了重新编译');
      const view = await page.evaluate(() => {
        const box = (el) => {
          if (!el) return null;
          const r = el.getBoundingClientRect();
          return {left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, height: r.height};
        };
        const root = document.querySelector('.sky-c-vid.sky-video');
        const frameBox = root && root.querySelector('.sky-video-frame');
        const cs = root ? getComputedStyle(root) : null;
        const videoEl = root && root.querySelector('video');
        const shortFrame = document.querySelector('.sky-c-short iframe');
        const vimeoFrame = document.querySelector('.sky-c-vimeo iframe');
        const sandbox = shortFrame ? (shortFrame.getAttribute('sandbox') || '').split(/\s+/).filter(Boolean).sort() : [];
        return {
          root: box(root),
          frame: box(frameBox),
          radius: cs ? [cs.borderTopLeftRadius, cs.borderTopRightRadius, cs.borderBottomRightRadius, cs.borderBottomLeftRadius].map((v) => String(v).split(' ')[0]) : null,
          controls: !!(videoEl && videoEl.hasAttribute('controls')),
          shortTag: shortFrame ? shortFrame.tagName.toLowerCase() : null,
          shortSrc: shortFrame ? shortFrame.getAttribute('src') : null,
          vimeoTag: vimeoFrame ? vimeoFrame.tagName.toLowerCase() : null,
          vimeoSrc: vimeoFrame ? vimeoFrame.getAttribute('src') : null,
          title: shortFrame ? shortFrame.getAttribute('title') : null,
          referrerpolicy: shortFrame ? shortFrame.getAttribute('referrerpolicy') : null,
          sandbox: sandbox,
          hasBridge: document.querySelectorAll('[data-wb-field],[data-wb-bridge],#wb-inspector').length,
          page: document.documentElement.scrollWidth,
          width: innerWidth,
        };
      });
      records.push({label: 'published-' + device, ...view});
      assert.equal(view.hasBridge, 0, device + ' 发布页残留编辑器桥');
      assert.ok(view.page <= view.width + 1, device + ' 发布页横向滚动');
      assert.equal(view.controls, true, device + ' 历史文档缺 controls 时发布页没有播放控件');
      assert.equal(view.shortTag, 'iframe', device + ' shorts 链接没有归一成 iframe');
      assert.equal(view.shortSrc, 'https://www.youtube.com/embed/dQw4w9WgXcQ', device + ' shorts 播放地址');
      assert.equal(view.vimeoTag, 'iframe', device + ' vimeo 频道页没有归一成 iframe');
      assert.equal(view.vimeoSrc, 'https://player.vimeo.com/video/76979871', device + ' vimeo 播放地址');
      assert.equal(view.referrerpolicy, 'strict-origin-when-cross-origin', device + ' 发布页 iframe 缺 referrerpolicy');
      assert.deepEqual(view.sandbox, ['allow-popups', 'allow-presentation', 'allow-same-origin', 'allow-scripts'], device + ' 发布页 iframe sandbox');
      assert.deepEqual(view.radius, ['8px', '0px', '0px', '0px'], device + ' 发布页圆角四角');
      assert.ok(Math.abs(view.frame.width - view.root.width) <= 1, device + ' 发布页比例框宽度未跟随根: frame=' + view.frame.width + ' root=' + view.root.width);
      assert.ok(view.frame.left >= view.root.left - 1 && view.frame.right <= view.root.right + 1, device + ' 发布页比例框横向溢出根');
      titles.push(view.title);
      console.log('PUBLISHED-OK ' + device + ' controls=' + view.controls + ' shorts=' + view.shortSrc + ' vimeo=' + view.vimeoSrc + ' radius=' + JSON.stringify(view.radius) + ' frame=' + view.frame.width + '/' + view.root.width);
      await page.screenshot({path: out + '/published-' + width + '.png'});
    }
    // 单值文案：三端同一句兜底，不按端写。
    assert.deepEqual([...new Set(titles)], ['视频'], '三端兜底标题不一致: ' + JSON.stringify(titles));
    console.log('TITLE-CONSISTENT ' + JSON.stringify(titles));

    // 四次构建期探针是主动制造的 422：控制台与网络里只允许恰好这几条，
    // 别的 4xx/5xx 仍然要红。
    const probeConsole = 'status of 422 (Unprocessable Entity)';
    assert.equal(errors.filter((e) => e.includes(probeConsole)).length, probes.length, '构建期 422 之外还有控制台错误: ' + JSON.stringify(errors));
    assert.deepEqual(errors.filter((e) => !e.includes(probeConsole)), [], '控制台错误');
    assert.deepEqual(network.filter((e) => !(e.startsWith('422 ') && e.endsWith('/fixture/probe'))), [], '网络错误');
    assert.equal(network.length, probes.length, '构建期探针之外还有网络错误: ' + JSON.stringify(network));
    console.log('NETWORK-ERRORS [] probes=' + probes.length);
    console.log('VIDEO-POLISH-OK');
  } catch (e) {
    try {
      await page.screenshot({path: out + '/failure.png', fullPage: true});
      console.log('FAIL-DOM ' + JSON.stringify(await page.evaluate(() => ({device: window.__wb && window.__wb.device, inspector: document.querySelector('#wb-inspector') && document.querySelector('#wb-inspector').innerText, notice: window.__wb && window.__wb.notice}))));
    } catch (ignored) { /* 页面已关时不再盖住原始错误 */ }
    console.log('FAIL-RECORDS ' + JSON.stringify(records));
    throw e;
  } finally {
    fs.writeFileSync(out + '/records.json', JSON.stringify({records, errors, network}, null, 2));
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
