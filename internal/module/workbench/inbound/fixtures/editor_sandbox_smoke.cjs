const { launch } = require('./puppeteer.cjs');

(async () => {
  const browser = await launch({ headless: true, args: ['--no-sandbox', '--disable-gpu'] });
  const page = await browser.newPage();
  await page.setViewport({ width: 1440, height: 1000 });
  page.setDefaultTimeout(12000);
  const errors = [];
  page.on('pageerror', e => errors.push('pageerror:' + e.message));
  page.on('console', msg => { if (msg.type() === 'error') errors.push('console:' + msg.text()); });
  page.on('response', r => { if (r.status() >= 400) errors.push('http:' + r.status() + ' ' + r.url()); });
  const origin = process.env.GOWP_EDITOR_BASE_URL;

  await page.goto(origin + '/editor', { waitUntil: 'networkidle0' });
  await page.waitForFunction(() => window.__wb && window.__wb.doc && window.__wb.doc.root.length > 0);

  let frame = null;
  for (let i = 0; i < 120 && !frame; i++) {
    const f = page.frames().find(x => x.url().includes('/workbench/preview'));
    if (f) {
      try {
        const ok = await f.evaluate(() => !!document.querySelector('[data-sky-id="n1"]') && !!document.querySelector('[data-wb-geometry]'));
        if (ok) frame = f;
      } catch (e) { /* 文档仍在加载 */ }
    }
    if (!frame) await new Promise(r => setTimeout(r, 100));
  }
  if (!frame) throw new Error('预览帧未就绪或几何层未安装（桥/几何控制器未在沙箱 iframe 内运行）');

  await frame.evaluate(() => {
    window.__csp = [];
    document.addEventListener('securitypolicyviolation', e => window.__csp.push(e.violatedDirective));
  });

  // 1) 画布内点击 → wb-select → 父页选中联动
  await frame.click('[data-sky-id="n1"]');
  await page.waitForFunction(() => window.__wb.selectedId === 'n1');

  // 2) 局部回写（wb-patch）：父页改文档 → patchCanvas（节点端点失败→整页 HTML 回退）→ 画布文本更新
  await page.evaluate(() => {
    const wb = window.__wb;
    wb.snapshot();
    wb.doc.root[0].props.text = '沙箱内更新';
    wb.backupDoc();
    wb.patchCanvas('n1');
    wb.renderUI();
  });
  await frame.waitForFunction(() => document.body.textContent.includes('沙箱内更新'), { timeout: 12000 });
  const patched = true;

  // 3) 撤销 → 文档与画布都回到原文
  await page.evaluate(() => { window.__wb.undo(); });
  await frame.waitForFunction(() => document.body.textContent.includes('你好'), { timeout: 12000 });
  const undone = await page.evaluate(() => window.__wb.doc.root[0].props.text === '你好');

  // 4) 设备切换（状态消息同步到画布桥）
  await page.click('#wb-device-mobile');
  await page.waitForFunction(() => window.__wb.device === 'mobile');

  // 5) 几何层在 iframe 内安装且选中后显示（选择框叠层）
  await page.evaluate(() => window.__wb.select('n1'));
  await frame.waitForFunction(() => {
    const o = document.querySelector('[data-wb-geometry]');
    return o && o.style.display === 'block' && o.dataset.node === 'n1';
  }, { timeout: 12000 });

  // 6) 父页不可读画布文档（sandbox 不透明源）
  const isolated = await page.evaluate(() => {
    const f = document.getElementById('wb-canvas');
    try { return f.contentDocument === null; } catch (e) { return true; }
  });

  const csp = await frame.evaluate(() => window.__csp || []);
  const result = {
    errors: errors,
    csp: csp,
    isolated: isolated,
    selected: await page.evaluate(() => window.__wb.selectedId),
    device: await page.evaluate(() => window.__wb.device),
    patched: patched,
    undone: undone,
  };
  console.log('SANDBOX-SMOKE ' + JSON.stringify(result));
  await browser.close();
  if (result.errors.length || result.csp.length) process.exit(2);
})().catch(e => {
  console.error('SANDBOX-SMOKE-ERROR ' + ((e && e.stack) || e));
  process.exit(1);
});
