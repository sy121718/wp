const assert = require("node:assert/strict");
const { launch } = require('./puppeteer.cjs');
(async () => {
  const browser = await launch({
    headless: true,
    args: ["--no-sandbox", "--disable-gpu"],
  });
  const page = await browser.newPage();
  await page.setViewport({ width: 1440, height: 1100 });
  page.setDefaultTimeout(10000);
  const errors = [];
  page.on("dialog", async (dialog) => {
    console.log("GEOMETRY-DIALOG " + dialog.type() + ":" + dialog.message());
    await dialog.accept();
  });
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("response", (r) => {
    if (r.status() >= 400) errors.push(r.status() + " " + r.url());
  });
  const origin = process.env.GOWP_EDITOR_BASE_URL;
  try {
    await page.goto(origin + "/geometry", { waitUntil: "networkidle0" });
    await page.waitForFunction(() => window.__wb?.doc.root.length === 2);
    let frame;
    async function findFrame() {
      for (let i = 0; i < 150; i++) {
        const f = page
          .frames()
          .find((x) => x.url().includes("/workbench/preview"));
        if (f) {
          try {
            const ok = await f.evaluate(
              () =>
                !!document.querySelector("[data-wb-geometry]") &&
                !!document.querySelector('[data-sky-id="a"]'),
            );
            if (ok) return f;
          } catch (e) {
            /* 文档仍在加载 */
          }
        }
        await new Promise((r) => setTimeout(r, 100));
      }
      throw new Error("预览帧未就绪或几何层未在画布桥内安装");
    }
    async function ready() {
      frame = await findFrame();
    }
    async function select(id) {
      await page.evaluate((id) => window.__wb.select(id), id);
      await frame.waitForFunction(
        (id) => {
          const overlay = document.querySelector("[data-wb-geometry]");
          return (
            overlay &&
            overlay.style.display === "block" &&
            overlay.dataset.node === id
          );
        },
        {},
        id,
      );
    }
    async function point(selector) {
      await frame.waitForFunction(() => {
        const now = performance.now(),
          value = scrollX + ":" + scrollY;
        const old = window.__scrollSettled;
        if (!old || old.value !== value) {
          window.__scrollSettled = { value, time: now };
          return false;
        }
        return now - old.time > 180;
      });
      // 几何层（工具条/标尺/参考线/叠层）都在沙箱画布 iframe 内，一律从 frame 取点。
      const el = await frame.$(selector);
      assert.ok(el, selector);
      const b = await el.boundingBox();
      assert.ok(b, selector);
      return { x: b.x + b.width / 2, y: b.y + b.height / 2 };
    }
    async function pagePoint(selector) {
      const el = await page.$(selector);
      assert.ok(el, selector);
      const b = await el.boundingBox();
      assert.ok(b, selector);
      return { x: b.x + b.width / 2, y: b.y + b.height / 2 };
    }
    async function rect(id) {
      return frame.$eval('[data-sky-id="' + id + '"]', (el) => {
        const r = el.getBoundingClientRect();
        return { x: r.x, y: r.y, width: r.width, height: r.height };
      });
    }
    async function drag(selector, dx, dy, cancel = false) {
      const p = await point(selector);
      await page.mouse.move(p.x, p.y);
      await page.mouse.down();
      await page.mouse.move(p.x + dx, p.y + dy, { steps: 8 });
      if (cancel) await page.keyboard.press("Escape");
      await page.mouse.up();
    }
    async function ctxAction(id, label, subLabel) {
      const targetPt = await frame.evaluate((id) => {
        const el = document.querySelector('[data-sky-id="' + id + '"]');
        if (!el) return null;
        const r = el.getBoundingClientRect();
        const pts = [
          [r.left + r.width / 2, r.top + r.height / 2],
          [r.right - 6, r.top + 6],
          [r.right - 6, r.bottom - 6],
          [r.left + 6, r.top + 6],
          [r.left + 6, r.bottom - 6],
        ];
        for (const [x, y] of pts) {
          const hit = document.elementFromPoint(x, y);
          if (hit && (hit === el || el.contains(hit))) return { x, y };
        }
        el.dispatchEvent(
          new MouseEvent("contextmenu", {
            bubbles: true,
            cancelable: true,
            clientX: r.left + 8,
            clientY: r.top + 8,
          }),
        );
        return { dispatched: true };
      }, id);
      assert.ok(targetPt, "ctx target " + id);
      if (!targetPt.dispatched) {
        const fb = await (await page.$("#wb-canvas")).boundingBox();
        await page.mouse.click(fb.x + targetPt.x, fb.y + targetPt.y, {
          button: "right",
        });
      }
      await frame.waitForSelector(".wb-ctx-menu");
      const clicked = await frame.evaluate(
        ({ label, subLabel }) => {
          const menu = document.querySelector(".wb-ctx-menu");
          if (!menu) return false;
          const items = Array.from(menu.querySelectorAll(":scope > button, :scope > .wb-ctx-sub-wrap > button"));
          const first = items.find((btn) => (btn.textContent || "").includes(label));
          if (!first) return false;
          first.click();
          if (!subLabel) return true;
          const wrap = first.closest(".wb-ctx-sub-wrap");
          if (!wrap) return false;
          const sub = Array.from(wrap.querySelectorAll(".wb-ctx-sub button")).find((btn) =>
            (btn.textContent || "").includes(subLabel),
          );
          if (!sub) return false;
          sub.click();
          return true;
        },
        { label, subLabel },
      );
      assert.ok(clicked, "ctxAction: " + label + (subLabel ? " -> " + subLabel : ""));
    }
    async function settle() {
      await page.evaluate(async () => {
        const { flushGeometryEdits } =
          await import("/static/js/editor/geometry-inspector.js");
        await Promise.race([
          flushGeometryEdits(window.__wb),
          new Promise((_, reject) =>
            setTimeout(
              () => reject(new Error("geometry flush timeout")),
              20000,
            ),
          ),
        ]);
      });
      try {
        await page.waitForFunction(
          () =>
            !document.querySelector("#wb-canvas").dataset.canvasLoading &&
            !window.__wb._canvasTimer &&
            !window.__wb._geometryPendingPatch &&
            !document.querySelector("#wb-canvas").dataset.geometryValidating,
        );
      } catch (e) {
        throw Error(
          JSON.stringify({
            parent: await page.evaluate(() => ({
              timer: !!window.__wb._canvasTimer,
              pending: window.__wb._geometryPendingPatch,
              seq: window.__wb._patchSeq,
              frame: { ...document.querySelector("#wb-canvas").dataset },
              notice: window.__wb.notice,
            })),
            roots: await frame.evaluate(() =>
              Array.from(document.querySelectorAll("[data-sky-id]")).map((e) => ({
                id: e.dataset.skyId,
                rect: JSON.stringify(e.getBoundingClientRect()),
              })),
            ),
          }),
        );
      }
      const deadline = Date.now() + 10000;
      while (true) {
        const expected = await page.evaluate(() =>
          JSON.stringify([window.__wb.doc.settings, window.__wb.doc.root]),
        );
        const datasetDoc = await page.evaluate(
          () => document.querySelector("#wb-canvas")?.dataset.geometryDocument || "",
        );
        let rawDoc = datasetDoc;
        if (!rawDoc) {
          const previewFrame = page
            .frames()
            .find((x) => x.url().includes("/workbench/preview"));
          if (previewFrame) {
            try {
              rawDoc =
                (await previewFrame.evaluate(
                  () => window.__geometryDocument || "",
                )) || "";
            } catch (e) {
              /* 整页重载期间 frame 可能正在切换 */
            }
          }
        }
        if (rawDoc) {
          try {
            const rendered = JSON.parse(rawDoc);
            if (
              JSON.stringify([rendered.settings, rendered.root]) === expected
            ) {
              break;
            }
          } catch (e) {
            /* 忽略不完整数据 */
          }
        }
        if (Date.now() > deadline) {
          throw new Error(
            "TimeoutError: settle 等待预览文档同步超时, rawDoc=" +
              rawDoc.slice(0, 200),
          );
        }
        await new Promise((r) => setTimeout(r, 50));
      }
      await ready();
    }
    await ready();
    async function naturalScrollCases() {
      await page.goto(origin + "/geometry?case=root", { waitUntil: "networkidle0" });
      await ready();
      await frame.evaluate(() => { document.body.style.minHeight = "117px"; });
      await select("q");
      // 临界高度下，选框、插入浮标、空容器提示都不能撑开文档。
      for (const delta of [-1, 0, 1, 350, 0]) {
        const state = await frame.evaluate(async delta => {
          const root = document.documentElement;
          const q = document.querySelector('[data-sky-id="q"]');
          q.style.height = (innerHeight + delta) + "px";
          scrollTo({ top: root.scrollHeight, behavior: "instant" });
          await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
          return {
            viewport: innerHeight, full: innerWidth, width: root.clientWidth,
            height: root.scrollHeight, scrollWidth: root.scrollWidth, y: scrollY,
            minHeight: document.body.style.minHeight,
            gutter: getComputedStyle(root).scrollbarGutter,
            bar: getComputedStyle(root).scrollbarWidth,
            insertBottom: document.querySelector(".wb-bridge-insert").getBoundingClientRect().bottom,
          };
        }, delta);
        const label = JSON.stringify({delta, state});
        assert.equal(state.height, state.viewport + Math.max(0, delta), label);
        assert.equal(state.y, Math.max(0, delta), label);
        assert.equal(state.scrollWidth, state.width, label);
        if (delta <= 0) assert.equal(state.width, state.full, label);
        assert.equal(state.gutter, "auto", label);
        assert.notEqual(state.bar, "none", label);
        assert.equal(state.minHeight, "117px", label);
        assert.ok(state.insertBottom > 0 && state.insertBottom <= state.viewport, label);
      }
      await select("a");
      await frame.$eval('[data-sky-id="q"]', el => { el.style.height = "0px"; });
      await frame.waitForFunction(() => document.querySelector('[data-wb-empty-owner="q"]')?.offsetHeight > 0);
      assert.equal((await rect("q")).height, 0);
      await frame.$eval('[data-sky-id="q"]', el => { el.style.height = ""; });
      const handle = "[data-wb-geometry-move-badge]";
      const start = await point(handle);
      const original = await rect("a");
      const before = await page.evaluate(() => JSON.stringify(window.__wb.doc));
      const box = await (await page.$("#wb-canvas")).boundingBox();
      const viewport = await frame.evaluate(() => innerHeight);
      // 同一位置连续拖动，第一次取消，第二次放到原视口以下。
      for (const cancel of [true, false]) {
        await page.mouse.move(start.x, start.y);
        await page.mouse.down();
        await page.mouse.move(start.x + 15, start.y + 30, { steps: 4 });
        assert.equal(await frame.evaluate(() => document.documentElement.scrollHeight), viewport);
        await page.mouse.move(start.x + 25, box.y + box.height - 10, { steps: 8 });
        await frame.waitForFunction(() => scrollY > 140 && !!document.querySelector('[data-wb-layout-tool="extension"]'));
        if (cancel) await page.keyboard.press("Escape");
        await page.mouse.up();
        if (cancel) {
          await frame.waitForFunction(() => {
            const root = document.documentElement;
            return !document.querySelector('[data-wb-layout-tool="extension"]') &&
              scrollY === 0 && root.scrollHeight === innerHeight && root.clientWidth === innerWidth;
          });
          assert.deepEqual(await point(handle), start);
          assert.deepEqual(await rect("a"), original);
          assert.equal(await page.evaluate(() => JSON.stringify(window.__wb.doc)), before);
          assert.equal(await frame.evaluate(() => document.body.style.minHeight), "117px");
        } else {
          await page.waitForFunction(h => parseFloat(window.__wb.doc.root[0].props.advanced.offsetY.desktop) > h, {}, viewport);
          await settle();
          const result = await frame.evaluate(() => ({
            marker: !!document.querySelector('[data-wb-layout-tool="extension"]'),
            bottom: document.querySelector('[data-sky-id="a"]').getBoundingClientRect().bottom + scrollY,
            height: document.documentElement.scrollHeight, viewport: innerHeight,
          }));
          assert.equal(result.marker, false);
          assert.ok(result.bottom > result.viewport && Math.abs(result.bottom - result.height) < 1, JSON.stringify(result));
        }
      }
      console.log("NATURAL-SCROLL-OK");
    }
    if (process.env.GOWP_GEOMETRY_SCROLL_ONLY) {
      await naturalScrollCases();
      assert.deepEqual(errors, []);
      console.log("GEOMETRY-BROWSER-OK scroll-only");
      return;
    }
    async function rulerCases() {
      const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
      const apart = (a, b) =>
        !a || !b ||
        Math.min(a.right, b.right) - Math.max(a.left, b.left) <= 0.75 ||
        Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) <= 0.75;
      async function readRulers() {
        const parent = await page.evaluate(() => {
          const box = (el) => {
            if (!el) return null;
            const r = el.getBoundingClientRect();
            return { left: r.left, top: r.top, right: r.right, bottom: r.bottom, width: r.width, height: r.height };
          };
          const ticks = (el) =>
            el
              ? Array.from(el.querySelectorAll("[data-wb-ruler-tick]")).map((t) => {
                  const r = t.getBoundingClientRect();
                  return { value: Number(t.dataset.wbRulerTick), left: r.left, top: r.top };
                })
              : [];
          const rx = document.querySelector('[data-wb-ruler="x"]');
          const ry = document.querySelector('[data-wb-ruler="y"]');
          const rc = document.querySelector('[data-wb-ruler-corner]');
          const wrap = document.querySelector(".wb-canvas-wrap");
          const canvas = document.getElementById("wb-canvas");
          const toggle = document.getElementById("wb-ruler-toggle");
          return {
            rulerX: box(rx), rulerY: box(ry), corner: box(rc),
            ticksX: ticks(rx), ticksY: ticks(ry),
            canvas: box(canvas),
            viewport: { w: canvas.clientWidth, h: canvas.clientHeight },
            hidden: { x: rx ? rx.hidden : true, y: ry ? ry.hidden : true, c: rc ? rc.hidden : true },
            pressed: toggle ? toggle.getAttribute("aria-pressed") : null,
            wrapClass: wrap ? wrap.className : "",
            wrapPadding: wrap ? getComputedStyle(wrap).padding : "",
            zoomLabel: (document.querySelector("[data-wb-canvas-zoom] output") || {}).textContent || "",
          };
        });
        const inner = await frame.evaluate(() => ({
          scrollX, scrollY, innerWidth, innerHeight,
        }));
        return Object.assign(parent, { inner });
      }
      function assertRulers(m, label) {
        assert.ok(m.rulerX && m.rulerY && m.corner, label + " 父页缺少标尺/角块");
        assert.ok(!m.hidden.x && !m.hidden.y && !m.hidden.c, label + " 标尺应可见");
        for (const [name, r] of [["x", m.rulerX], ["y", m.rulerY], ["corner", m.corner]]) {
          assert.ok(apart(r, m.canvas), label + " 标尺与画布重叠 " + name + " " + JSON.stringify({ r, canvas: m.canvas }));
        }
        const near = (a, b, what) =>
          assert.ok(Math.abs(a - b) < 1.25, label + " " + what + " " + a + " vs " + b);
        near(m.rulerX.left, m.canvas.left, "上标尺左边未对齐画布");
        near(m.rulerX.bottom, m.canvas.top, "上标尺底边未贴画布外侧");
        near(m.rulerX.width, m.canvas.width, "上标尺宽度未对齐画布");
        near(m.rulerY.top, m.canvas.top, "左标尺顶边未对齐画布");
        near(m.rulerY.right, m.canvas.left, "左标尺右边未贴画布外侧");
        near(m.rulerY.height, m.canvas.height, "左标尺高度未对齐画布");
        near(m.corner.right, m.canvas.left, "角块右边未对齐画布");
        near(m.corner.bottom, m.canvas.top, "角块底边未对齐画布");
        const sx = m.canvas.width / m.inner.innerWidth;
        const sy = m.canvas.height / m.inner.innerHeight;
        assert.ok(m.ticksX.length >= 3 && m.ticksY.length >= 3, label + " 刻度缺失 " + JSON.stringify({ x: m.ticksX.length, y: m.ticksY.length }));
        for (const t of m.ticksX) {
          const expected = m.canvas.left + (t.value - m.inner.scrollX) * sx;
          assert.ok(Math.abs(t.left - expected) < 1.6, label + " 水平刻度坐标错误 " + JSON.stringify({ t, expected, sx, scrollX: m.inner.scrollX }));
        }
        for (const t of m.ticksY) {
          const expected = m.canvas.top + (t.value - m.inner.scrollY) * sy;
          assert.ok(Math.abs(t.top - expected) < 1.6, label + " 垂直刻度坐标错误 " + JSON.stringify({ t, expected, sy, scrollY: m.inner.scrollY }));
        }
      }
      async function waitRulers(label) {
        const end = Date.now() + 6000;
        let last, error;
        while (Date.now() < end) {
          last = await readRulers();
          try {
            assertRulers(last, label);
            return last;
          } catch (e) {
            error = e;
          }
          await sleep(80);
        }
        throw new Error(label + " 标尺校验超时: " + (error && error.message) + " | " + JSON.stringify(last));
      }
      await page.goto(origin + "/geometry?case=ruler", { waitUntil: "networkidle0" });
      await ready();
      if (process.env.GOWP_RULER_SHOT) await page.screenshot({ path: process.env.GOWP_RULER_SHOT });
      const initial = await waitRulers("initial");
      assert.equal(await frame.$$eval("[data-wb-ruler]", (els) => els.length), 0);
      assert.equal(await frame.$$eval("[data-wb-ruler-corner]", (els) => els.length), 0);
      assert.equal(await page.$$eval("[data-wb-ruler]", (els) => els.length), 2);
      assert.equal(await page.$$eval("[data-wb-ruler-corner]", (els) => els.length), 1);
      const sx0 = initial.canvas.width / initial.inner.innerWidth;
      const sy0 = initial.canvas.height / initial.inner.innerHeight;
      const fx = (v) => initial.canvas.left + v * sx0;
      const fy = (v) => initial.canvas.top + v * sy0;
      const hit = await frame.evaluate(() => {
        const id = (e) => (e && e.closest("[data-sky-id]") ? e.closest("[data-sky-id]").dataset.skyId : "");
        return {
          topLeft: id(document.elementFromPoint(8, 8)),
          leftEdge: id(document.elementFromPoint(4, 40)),
          topEdge: id(document.elementFromPoint(40, 4)),
        };
      });
      assert.deepEqual(hit, { topLeft: "a", leftEdge: "a", topEdge: "a" });
      await page.mouse.click(fx(8), fy(8));
      await page.waitForFunction(() => window.__wb.selectedId === "a");
      console.log("RULER-EDGE-CLICK-OK");

      await frame.evaluate(() => scrollTo({ top: 120, left: 0, behavior: "instant" }));
      await waitRulers("scroll");
      await page.waitForFunction(() => {
        const t = document.querySelector('[data-wb-ruler="x"] [data-wb-ruler-tick="200"]');
        return !!t && Math.abs(t.getBoundingClientRect().top - document.getElementById("wb-canvas").getBoundingClientRect().top) < 40;
      });
      console.log("RULER-SCROLL-OK");

      await frame.evaluate(() => scrollTo({ top: 0, left: 0, behavior: "instant" }));
      await waitRulers("scroll-reset");
      const zoomButtons = await page.$$("[data-wb-canvas-zoom] button");
      assert.equal(zoomButtons.length, 3);
      await zoomButtons[1].click();
      await zoomButtons[1].click();
      await page.waitForFunction(() => (document.querySelector("[data-wb-canvas-zoom] output") || {}).textContent === "120%");
      const zoomed = await waitRulers("zoom");
      assert.ok(Math.abs(zoomed.canvas.width - zoomed.inner.innerWidth * 1.2) < 2.5, JSON.stringify({ canvas: zoomed.canvas, inner: zoomed.inner }));
      const zx0 = zoomed.ticksX.find((t) => t.value === 0), zx100 = zoomed.ticksX.find((t) => t.value === 100);
      assert.ok(zx0 && zx100, "缩放后缺 0/100 刻度");
      assert.ok(Math.abs(zx100.left - zx0.left - 120) < 1.6, JSON.stringify({ zx0, zx100 }));
      await zoomButtons[2].click();
      await page.waitForFunction(() => (document.querySelector("[data-wb-canvas-zoom] output") || {}).textContent === "100%");
      await waitRulers("zoom-reset");
      console.log("RULER-ZOOM-OK");

      await page.evaluate(() => window.__wb.setDevice("mobile"));
      await frame.waitForFunction(() => innerWidth === 375);
      const mobile = await waitRulers("mobile");
      assert.ok(Math.abs(mobile.canvas.width - 375) < 1.5, JSON.stringify(mobile.canvas));
      await page.setViewport({ width: 900, height: 700 });
      await page.waitForFunction(() => innerWidth === 900);
      await frame.waitForFunction(() => innerWidth === 375);
      await waitRulers("mobile-narrow");
      await page.setViewport({ width: 390, height: 800 });
      await page.waitForFunction(() => innerWidth === 390);
      const phone = await waitRulers("mobile-phone");
      assert.ok(phone.canvas.width <= 390 && phone.canvas.width > 200, JSON.stringify(phone.canvas));
      await page.setViewport({ width: 1440, height: 1100 });
      await page.waitForFunction(() => innerWidth === 1440);
      await page.evaluate(() => window.__wb.setDevice("desktop"));
      await frame.waitForFunction(() => innerWidth > 800);
      await waitRulers("desktop-restore");
      console.log("RULER-MOBILE-OK");

      const base = await waitRulers("guides-base");
      await page.mouse.move(base.rulerX.left + 80, base.rulerX.top + 9);
      await page.mouse.down();
      await page.mouse.move(base.canvas.left + 80, base.canvas.top + 100, { steps: 8 });
      await page.mouse.up();
      await page.waitForFunction(() => (window.__wb.doc.editor?.guides?.desktop?.length ?? 0) === 1);
      const horizontal = await page.evaluate(() => window.__wb.doc.editor.guides.desktop[0]);
      assert.equal(horizontal.axis, "y");
      assert.ok(Math.abs(horizontal.position - 100) < 2, JSON.stringify(horizontal));
      await page.mouse.move(base.rulerY.left + 9, base.rulerY.top + 120);
      await page.mouse.down();
      await page.mouse.move(base.canvas.left + 140, base.canvas.top + 120, { steps: 8 });
      await page.mouse.up();
      await page.waitForFunction(() => (window.__wb.doc.editor?.guides?.desktop?.length ?? 0) === 2);
      const vertical = await page.evaluate(() => window.__wb.doc.editor.guides.desktop.find((g) => g.axis === "x"));
      assert.ok(vertical && Math.abs(vertical.position - 140) < 2, JSON.stringify(vertical));
      await drag("[data-wb-guide]", 0, 25);
      await page.waitForFunction(() => {
        const g = window.__wb.doc.editor?.guides?.desktop?.find((v) => v.axis === "y");
        return g && Math.abs(g.position - 125) < 2;
      });
      await page.evaluate(() => {
        const wb = window.__wb;
        wb.doc.editor = Object.assign({}, wb.doc.editor, { guides: {} });
        wb.refreshCanvas();
      });
      await settle();
      console.log("RULER-GUIDE-OK");

      await page.click("#wb-ruler-toggle");
      await page.waitForFunction(() => {
        const rx = document.querySelector('[data-wb-ruler="x"]');
        const wrap = document.querySelector(".wb-canvas-wrap");
        return rx && rx.hidden && wrap.classList.contains("is-ruler-hidden");
      });
      const hidden = await readRulers();
      assert.equal(hidden.hidden.x, true);
      assert.equal(hidden.hidden.y, true);
      assert.equal(hidden.hidden.c, true);
      assert.equal(hidden.pressed, "false");
      assert.equal(hidden.wrapPadding, "0px");
      await page.click("#wb-ruler-toggle");
      await waitRulers("toggle-back");
      assert.equal((await readRulers()).pressed, "true");
      console.log("RULER-TOGGLE-OK");

      await page.evaluate(() => window.__wb.setPreviewMode(true));
      await page.waitForFunction(() => {
        const rx = document.querySelector('[data-wb-ruler="x"]');
        return document.getElementById("wb-main").classList.contains("is-immersive") && rx && rx.hidden;
      });
      assert.equal(await page.evaluate(() => getComputedStyle(document.querySelector(".wb-canvas-wrap")).padding), "0px");
      await page.evaluate(() => window.__wb.setPreviewMode(false));
      await waitRulers("immersive-off");
      console.log("RULER-IMMERSIVE-OK");
    }
    if (process.env.GOWP_GEOMETRY_RULER_ONLY) {
      await rulerCases();
      assert.deepEqual(errors, []);
      console.log("GEOMETRY-BROWSER-OK ruler-only");
      return;
    }
    async function structureCases() {
      for (const kind of ["tabs", "accordion"]) {
        await page.goto(origin + "/geometry?case=structure-" + kind, {
          waitUntil: "networkidle0",
        });
        await ready();
        const key = kind === "tabs" ? "tabs" : "items";
        async function assertNavigation(count) {
          const before = await page.evaluate(() => ({
            doc: JSON.stringify(window.__wb.doc),
            undo: window.__wb.undoStack.length,
          }));
          await select("structure");
          const selector =
            kind === "tabs"
              ? ".sky-c-structure > .sky-tabs-nav label"
              : ".sky-c-structure > .sky-accordion-item > summary";
          assert.equal(
            await frame.$$eval(selector, (els) => els.length),
            count,
          );
          if (kind === "tabs") {
            assert.equal(
              await frame.$$eval(
                ".sky-c-structure > .sky-tabs-nav > input:checked",
                (els) => els.length,
              ),
              1,
            );
            for (let index = count - 1; index >= 0; index--) {
              await frame.click(selector + ":nth-of-type(" + (index + 1) + ")");
              assert.deepEqual(
                await frame.$eval(
                  ".sky-c-structure",
                  (el, index) => ({
                    checked: el.querySelectorAll(
                      ":scope > .sky-tabs-nav > input",
                    )[index].checked,
                    visible:
                      getComputedStyle(
                        el.querySelectorAll(":scope > .sky-tab-panel")[index],
                      ).display !== "none",
                  }),
                  index,
                ),
                { checked: true, visible: true },
              );
            }
          } else {
            for (let index = 0; index < count; index++) {
              const item =
                ".sky-c-structure > .sky-accordion-item:nth-of-type(" +
                (index + 1) +
                ")";
              const before = await frame.$eval(item, (el) => el.open);
              // 相邻折叠项的 ::details-content 会改变当前标题的纵坐标。
              // 等本次展开和收起完成，再取下一行的实测点击位置。
              const toggle = async (expected) => {
                await frame.$eval(".sky-c-structure", async (el) => {
                  const motions = el.getAnimations({subtree:true}).filter(a => a.effect?.getComputedTiming().iterations !== Infinity);
                  await Promise.allSettled(motions.map(a => a.finished));
                });
                const pointOnTitle = await point(item + " > summary");
                await page.mouse.click(pointOnTitle.x, pointOnTitle.y);
                assert.equal(await frame.$eval(item, el => el.open), expected, "折叠项 " + index + " 点击状态");
              };
              await toggle(!before);
              if (before) await toggle(true);
              assert.equal(
                await frame.$eval(
                  item + " > .sky-accordion-body",
                  (el) => el.getBoundingClientRect().height > 0,
                ),
                true,
              );
            }
          }
          await page.evaluate(
            () =>
              new Promise((resolve) =>
                requestAnimationFrame(() => requestAnimationFrame(resolve)),
              ),
          );
          assert.deepEqual(
            await page.evaluate(() => ({
              doc: JSON.stringify(window.__wb.doc),
              undo: window.__wb.undoStack.length,
            })),
            before,
            "原生导航点击不得产生几何操作",
          );
        }
        const state = () =>
          page.evaluate((key) => {
            const w = window.__wb,
              s = w.findNode("structure");
            return {
              doc: JSON.stringify(w.doc),
              parent: w.findParent("a")?.id,
              children: s.children.map((n) => n.id),
              items: s.props[key],
              undo: w.undoStack.length,
            };
          }, key);
        async function mouseInto(id, target, root = false) {
          await select(id);
          const from = await point("[data-wb-geometry-move-badge]");
          const targetBox = await (
            await frame.$('[data-sky-id="' + target + '"]')
          ).boundingBox();
          const to = {
            x: targetBox.x + (root ? 250 : 100),
            y: targetBox.y + (root ? 20 : 125),
          };
          const start = await rect(id),
            destination = await rect(target),
            scale = await page.evaluate(() => {
              const f = document.querySelector("#wb-canvas");
              return f.getBoundingClientRect().width / f.clientWidth;
            });
          if (!root) {
            to.x =
              from.x +
              (destination.x + (id === "a" ? 40 : 4) - start.x) * scale;
            to.y =
              from.y +
              (destination.y + (id === "a" ? 70 : 60) - start.y) * scale;
          }
          const before = await page.evaluate(
            () => window.__wb.undoStack.length,
          );
          const beforeDoc = await page.evaluate(() =>
            JSON.stringify(window.__wb.doc),
          );
          await frame.evaluate(() => {
            window.__structureIdentity = [
              "structure",
              "a",
              "panel-one",
              "panel-two",
            ].map((id) => [id, document.querySelector(".sky-c-" + id)]);
          });
          await page.keyboard.down("Alt");
          await page.mouse.move(from.x, from.y);
          await page.mouse.down();
          await page.mouse.move(to.x, to.y, { steps: 16 });
          assert.equal(
            await frame.$eval(
              "[data-wb-geometry-drop]",
              (el) => el.dataset.skyId,
            ),
            target,
            JSON.stringify({
              id,
              target,
              from,
              to,
              start,
              destination,
              hit: await (async () => {
                const box = await (await page.$("#wb-canvas")).boundingBox();
                const scale = await page.evaluate(() => {
                  const el = document.querySelector("#wb-canvas");
                  return el ? el.getBoundingClientRect().width / el.clientWidth : 1;
                });
                return {
                  f: box,
                  hits: await frame.evaluate(
                    ({ x, y }) =>
                      document
                        .elementsFromPoint(x, y)
                        .map(
                          (e) =>
                            e.tagName + ":" + e.className + ":" + (e.dataset ? e.dataset.skyId : ""),
                        )
                        .slice(0, 8),
                    { x: (to.x - box.x) / scale, y: (to.y - box.y) / scale },
                  ),
                };
              })(),
            }),
          );
          await page.mouse.up();
          await page.keyboard.up("Alt");
          await settle();
          assert.equal(
            await frame.evaluate(() =>
              window.__structureIdentity.every(
                ([id, el]) => document.querySelector(".sky-c-" + id) === el,
              ),
            ),
            true,
            "结构接管必须保留组件根 identity",
          );
          assert.equal(
            await page.evaluate(() => window.__wb.undoStack.length),
            before + 1,
            JSON.stringify({
              before,
              after: await page.evaluate(() => ({
                notice: window.__wb.notice,
                node: window.__wb.findNode("a"),
                device: window.__wb.device,
                rejected:
                  document.querySelector("#wb-canvas").dataset.geometryRejected,
                source: window.__wb.findNode("panel-one"),
                parent: window.__wb.findParent("panel-one")?.id,
                stack: window.__wb.undoStack.map((x) =>
                  x && typeof x === "object"
                    ? { label: x.label, ops: x.operations?.length }
                    : String(x),
                ),
                currentParent: window.__wb.findParent("a")?.id,
              })),
            }),
          );
          assert.equal(
            await page.evaluate((id) => window.__wb.findParent(id)?.id, id),
            target,
          );
        }
        const initial = await state();
        console.log("STRUCTURE-STAGE " + kind + " enter");
        await mouseInto("a", "panel-one");
        let inside = await state();
        assert.deepEqual(inside.children, initial.children);
        assert.deepEqual(inside.items, initial.items);
        const r = await rect("a"),
          p = await rect("panel-one");
        assert.ok(
          r.x >= p.x - 1 &&
            r.y >= p.y - 1 &&
            r.x + r.width <= p.x + p.width + 1,
          JSON.stringify({ kind, r, p }),
        );
        await page.evaluate(() => window.__wb.undo());
        await settle();
        assert.equal((await state()).doc, initial.doc);
        await page.evaluate(() => window.__wb.redo());
        await settle();
        assert.equal((await state()).doc, inside.doc);
        await mouseInto("a", "out");
        const outside = await state();
        assert.deepEqual(outside.items, initial.items);
        await page.evaluate(() => window.__wb.undo());
        await settle();
        assert.equal((await state()).doc, inside.doc);
        await page.evaluate(() => window.__wb.redo());
        await settle();
        assert.equal((await state()).doc, outside.doc);
        // 移出整个面板，真实触发结构数组删除；拖回结构根触发数组插入。
        console.log("STRUCTURE-STAGE " + kind + " panel-out");
        await mouseInto("panel-one", "out");
        const removed = await state();
        assert.deepEqual(removed.children, ["panel-two"]);
        assert.deepEqual(removed.items, [initial.items[1]]);
        await assertNavigation(1);
        await page.evaluate(() => window.__wb.undo());
        await settle();
        assert.equal((await state()).doc, outside.doc);
        await assertNavigation(2);
        await page.evaluate(() => window.__wb.redo());
        await settle();
        assert.equal((await state()).doc, removed.doc);
        await assertNavigation(1);
        console.log("STRUCTURE-STAGE " + kind + " panel-in");
        await mouseInto("panel-one", "structure", true);
        console.log("STRUCTURE-STAGE " + kind + " returned");
        const returned = await state();
        console.log(
          "STRUCTURE-RETURNED-STATE " +
            JSON.stringify({
              kind,
              children: returned.children,
              items: returned.items,
            }),
        );
        assert.deepEqual(returned.children, ["panel-two", "panel-one"]);
        assert.equal(returned.items.length, 2);
        await assertNavigation(2);
        assert.deepEqual(returned.items[0], initial.items[1]);
        await page.evaluate(() => window.__wb.undo());
        await settle();
        assert.equal((await state()).doc, removed.doc);
        await assertNavigation(1);
        console.log("STRUCTURE-STAGE " + kind + " undo-returned");
        await page.evaluate(() => window.__wb.redo());
        await settle();
        assert.equal((await state()).doc, returned.doc);
        await assertNavigation(2);
        console.log("STRUCTURE-STAGE " + kind + " save");
        await page.evaluate(() => {
          window.__structureSaveDone = false;
          window.__structureSaveError = "";
          window.__wb.saveDraft().then(
            (v) => {
              window.__structureSaveDone = true;
              window.__structureSaveResult = v;
            },
            (e) => {
              window.__structureSaveDone = true;
              window.__structureSaveError = e.message;
            },
          );
        });
        console.log("STRUCTURE-SAVE-STARTED " + kind);
        await page.waitForFunction(() => window.__structureSaveDone, {
          timeout: 15000,
        });
        assert.deepEqual(
          await page.evaluate(() => ({
            ok: window.__structureSaveResult,
            error: window.__structureSaveError,
          })),
          { ok: true, error: "" },
        );
        console.log("STRUCTURE-SAVED " + kind);
        const saved = await page.evaluate(() =>
          JSON.parse(JSON.stringify(window.__wb.doc)),
        );
        console.log("STRUCTURE-REOPEN " + kind);
        await page.goto(origin + "/geometry", { waitUntil: "networkidle0" });
        await ready();
        console.log("STRUCTURE-REOPENED " + kind);
        assert.deepEqual(
          await page.evaluate(() => {
            const s = window.__wb.findNode("structure");
            return { children: s.children.map((n) => n.id), props: s.props };
          }),
          {
            children: returned.children,
            props: saved.root[0].children.find((n) => n.id === "structure")
              .props,
          },
        );
        console.log("STRUCTURE-COMPARED " + kind);
        const view = await frame.evaluate(() => ({
            width: innerWidth,
            height: innerHeight,
          })),
          live = await rect("a");
        const published = await browser.newPage();
        await published.setViewport(view);
        await published.goto(origin + "/published", {
          waitUntil: "networkidle0",
        });
        console.log("STRUCTURE-PUBLISHED " + kind);
        const actual = await published.$eval(".sky-c-a", (el) => {
          const r = el.getBoundingClientRect();
          return { x: r.x, y: r.y, width: r.width, height: r.height };
        });
        console.log("STRUCTURE-RECT " + JSON.stringify({ kind, actual, live }));
        for (const k of ["x", "y", "width", "height"])
          assert.ok(
            Math.abs(actual[k] - live[k]) < 1.1,
            JSON.stringify({ kind, actual, live }),
          );
        assert.equal(
          await published.$$eval(
            "[data-wb-geometry], [data-wb-geometry-toolbar], [data-wb-ruler]",
            (els) => els.length,
          ),
          0,
        );
        assert.equal(
          await published.$$eval(
            kind === "tabs" ? ".sky-tabs-nav label" : ".sky-accordion-head",
            (els) => els.length,
          ),
          2,
        );
        console.log("STRUCTURE-SCREENSHOT " + kind);
        await published.close();
        await page.bringToFront();
        await page.screenshot({
          path:
            "/home/sky/project/go/wp/tmp/wp-geometry-structure-" +
            kind +
            ".png",
        });
        console.log("STRUCTURE-MOUSE-OK " + kind);
      }
    }
    if (process.env.GOWP_GEOMETRY_GAPS_ONLY) {
      await require("./geometry_gaps.cjs")({page,browser,origin,ready,select,point,rect,drag,settle,getFrame:()=>frame,errors});
      assert.deepEqual(errors, []);console.log("GEOMETRY-BROWSER-OK gaps-only");return;
    }
    if (process.env.GOWP_GEOMETRY_STRUCTURE_ONLY) {
      await structureCases();
      assert.deepEqual(errors, []);
      console.log("GEOMETRY-BROWSER-OK structure-only");
      return;
    }
    if (!process.env.GOWP_GEOMETRY_BATCH_ONLY) {
      for (const axis of ["x", "y"]) {
        await page.waitForFunction(
          (name) => {
            const el = document.querySelector('[data-wb-ruler="' + name + '"]');
            return !!el && /[0-9]+/.test(el.textContent || "");
          },
          {},
          axis,
        );
      }
      const rulerOrigin = await page.$eval(
        '[data-wb-ruler="y"]',
        (el) => el.dataset.origin,
      );
      await frame.evaluate(() => scrollTo({ top: 60, behavior: "instant" }));
      await page.waitForFunction(
        (origin) =>
          document.querySelector('[data-wb-ruler="y"]').dataset.origin !==
          origin,
        {},
        rulerOrigin,
      );
      await frame.evaluate(() => scrollTo({ top: 0, behavior: "instant" }));
      assert.ok(Math.abs((await rect("p")).width - 400) < 1);
      assert.ok(Math.abs((await rect("q")).width - 700) < 1);
      await select("a");
      const initial = await rect("a"),
        before = await page.evaluate(() => JSON.stringify(window.__wb.doc));
      await drag("[data-wb-geometry-move-badge]", 24, 18, true);
      assert.equal(
        await page.evaluate(() => JSON.stringify(window.__wb.doc)),
        before,
      );
      assert.deepEqual(await rect("a"), initial);
      // 已发出的局部预览在手势取消后仍必须补绘最新模型。
      await page.evaluate(() => {
        const wb = window.__wb,
          origFetch = window.fetch.bind(window);
        wb.snapshot();
        wb.findNode("a").props.text = "在途响应恢复";
        let first = true;
        window.fetch = function (input, init) {
          const url = typeof input === "string" ? input : input?.url || "";
          const resp = origFetch(input, init);
          if (first && url.includes("/workbench/preview")) {
            first = false;
            return resp.then(
              (value) =>
                new Promise((resolve) => {
                  window.__releaseGeometryPatch = () => resolve(value);
                }),
            );
          }
          return resp;
        };
        wb.patchCanvas("a");
        window.__restoreGeometryFetch = () => {
          window.fetch = origFetch;
        };
      });
      await page.waitForFunction(
        () =>
          !!window.__releaseGeometryPatch &&
          !!window.__wb._geometryPendingPatch,
      );
      const pendingPoint = await point("[data-wb-geometry-move-badge]");
      await page.mouse.move(pendingPoint.x, pendingPoint.y);
      await page.mouse.down();
      await page.keyboard.press("Escape");
      assert.equal(
        await frame.$eval('[data-sky-id="a"]', (el) => el.hasPointerCapture(1)),
        false,
      );
      await page.mouse.up();
      await page.evaluate(() => {
        window.__restoreGeometryFetch();
        window.__releaseGeometryPatch();
      });
      await settle();
      assert.equal(
        await frame.$eval('[data-sky-id="a"]', (el) => el.textContent),
        "在途响应恢复",
      );
      await select("a");
      let undo = await page.evaluate(() => window.__wb.undoStack.length);
      await page.keyboard.down("Alt");
      await drag("[data-wb-geometry-move-badge]", 31, 23);
      await page.keyboard.up("Alt");
      await settle();
      assert.equal(
        await page.evaluate(() => window.__wb.undoStack.length),
        undo + 1,
      );
      let moved = await rect("a");
      assert.ok(
        Math.abs(moved.x - initial.x - 31) < 2,
        JSON.stringify({ initial, moved }),
      );
      assert.ok(Math.abs(moved.y - initial.y - 23) < 2);
      await select("a");
      const bodyBefore = await rect("a");
      await page.keyboard.down("Alt");
      await drag('[data-sky-id="a"]', 13, 9);
      await page.keyboard.up("Alt");
      await settle();
      const bodyAfter = await rect("a");
      assert.ok(
        Math.abs(bodyAfter.x - bodyBefore.x - 13) < 2,
        JSON.stringify({ bodyBefore, bodyAfter }),
      );
      assert.ok(Math.abs(bodyAfter.y - bodyBefore.y - 9) < 2);
      const childrenBefore = await page.evaluate(() =>
        JSON.stringify(window.__wb.doc.root[0].children),
      );
      await select("p");
      await drag("[data-wb-geometry-move-badge]", 17, 13);
      await settle();
      assert.equal(
        await page.evaluate(() =>
          JSON.stringify(window.__wb.doc.root[0].children),
        ),
        childrenBefore,
      );
      await select("a");
      const b = await rect("a");
      undo = await page.evaluate(() => window.__wb.undoStack.length);
      await drag('[data-wb-geometry-handle="se"]', 40, 20);
      await settle();
      const enlarged = await rect("a");
      assert.ok(enlarged.width > b.width + 30, JSON.stringify({ b, enlarged }));
      assert.equal(
        await page.evaluate(() => window.__wb.undoStack.length),
        undo + 1,
      );
      await page.evaluate(() => window.__wb.undo());
      await settle();
      assert.ok(Math.abs((await rect("a")).width - b.width) < 2);
      await page.evaluate(() => window.__wb.redo());
      await settle();
      await select("a");
      // 标尺拖出参考线：真实鼠标，元数据进入一次撤销快照。
      const ruler = await pagePoint('[data-wb-ruler="x"]');
      await page.mouse.move(ruler.x, ruler.y);
      await page.mouse.down();
      await page.mouse.move(ruler.x, ruler.y + 160, { steps: 5 });
      await page.mouse.up();
      await page.waitForFunction(
        () => (window.__wb.doc.editor?.guides?.desktop?.length ?? -1) === 1,
      );
      assert.equal(
        await page.evaluate(() => window.__wb.doc.editor.guides.desktop.length),
        1,
      );
      const guideBefore = await page.evaluate(
        () => window.__wb.doc.editor.guides.desktop[0].position,
      );
      await drag("[data-wb-guide]", 0, 25);
      await page.waitForFunction(
        (prev) =>
          (window.__wb.doc.editor?.guides?.desktop?.[0]?.position ?? prev) !==
          prev,
        {},
        guideBefore,
      );
      assert.ok(
        Math.abs(
          (await page.evaluate(
            () => window.__wb.doc.editor.guides.desktop[0].position,
          )) -
            guideBefore -
            25,
        ) < 2,
        JSON.stringify({
          guideBefore,
          after: await page.evaluate(
            () => window.__wb.doc.editor.guides.desktop[0].position,
          ),
        }),
      );
      const deleteGuide = await point("[data-wb-guide]");
      await page.mouse.click(deleteGuide.x, deleteGuide.y, { clickCount: 1 });
      await page.mouse.click(deleteGuide.x, deleteGuide.y, { clickCount: 2 });
      await page.waitForFunction(
        () => (window.__wb.doc.editor?.guides?.desktop?.length ?? -1) === 0,
      );
      assert.equal(
        await page.evaluate(() => window.__wb.doc.editor.guides.desktop.length),
        0,
      );
      const rulerAgain = await pagePoint('[data-wb-ruler="x"]');
      await page.mouse.move(rulerAgain.x, rulerAgain.y);
      await page.mouse.down();
      await page.mouse.move(rulerAgain.x, rulerAgain.y + 180, { steps: 5 });
      await page.mouse.up();
      await page.waitForFunction(
        () => (window.__wb.doc.editor?.guides?.desktop?.length ?? -1) === 1,
      );
      assert.equal(
        await page.evaluate(() => window.__wb.doc.editor.guides.desktop.length),
        1,
      );
      const snapBefore = await rect("a"),
        guidePosition = await page.evaluate(
          () => window.__wb.doc.editor.guides.desktop[0].position,
        );
      await drag(
        "[data-wb-geometry-move-badge]",
        0,
        guidePosition - snapBefore.y + 2,
      );
      await settle();
      assert.ok(
        Math.abs((await rect("a")).y - guidePosition) < 1.5,
        "用户参考线实际吸附",
      );
      await select("a");
      const ratioBefore = await rect("a");
      await ctxAction("a", "尺寸", "锁定缩放比例");
      await drag('[data-wb-geometry-handle="se"]', 24, 9);
      await settle();
      const ratioAfter = await rect("a");
      assert.ok(
        Math.abs(
          ratioAfter.width / ratioAfter.height -
            ratioBefore.width / ratioBefore.height,
        ) < 0.04,
        JSON.stringify({ ratioBefore, ratioAfter }),
      );
      // 设备切换只写当前端，随后恢复继承。
      const desktop = await page.evaluate(() =>
        JSON.stringify(window.__wb.findNode("a").props.advanced),
      );
      console.log("MOBILE-SWITCH");
      await page.evaluate(() => window.__wb.setDevice("mobile"));
      await frame.waitForFunction(() => innerWidth === 375);
      await frame.evaluate(
        () =>
          new Promise((resolve) =>
            requestAnimationFrame(() => requestAnimationFrame(resolve)),
          ),
      );
      await settle();
      await select("a");
      const mobileBefore = await rect("a");
      await drag('[data-wb-geometry-handle="w"]', -15, 0);
      await settle();
      assert.ok(
        await page.evaluate(
          () => !!window.__wb.findNode("a").props.advanced.width.mobile,
        ),
        JSON.stringify({
          mobileBefore,
          after: await rect("a"),
          debug: await page.$eval("#wb-canvas", (f) => ({
            finish: f.dataset.geometryFinish,
            pending: window.__wb._geometryPendingPatch,
          })),
          state: await page.evaluate(() => ({
            notice: window.__wb.notice,
            adv: window.__wb.findNode("a").props.advanced,
          })),
        }),
      );
      assert.equal(
        await page.evaluate(() =>
          JSON.stringify(
            Object.fromEntries(
              Object.entries(window.__wb.findNode("a").props.advanced).map(
                ([k, v]) => [k, v.desktop],
              ),
            ),
          ),
        ),
        JSON.stringify(
          Object.fromEntries(
            Object.entries(JSON.parse(desktop)).map(([k, v]) => [k, v.desktop]),
          ),
        ),
      );
      await ctxAction("a", "选择", "继承当前端几何");
      await settle();
      assert.equal(
        await page.evaluate(
          () => window.__wb.findNode("a").props.advanced.width.mobile,
        ),
        undefined,
      );
      await page.evaluate(() => window.__wb.setDevice("desktop"));
      await settle();
      await select("a");
      // 跨父级重算百分比并保持屏幕尺寸。
      const crossBefore = await rect("a"),
        target = await point('[data-sky-id="q"]');
      target.y -= (await rect("q")).height / 2 - 15;
      target.x -= (await rect("q")).width / 2 - 360;
      const move = await point("[data-wb-geometry-move-badge]");
      await frame.evaluate(() => {
        window.__crossTrace = [];
        for (const type of ["pointerdown", "pointerup"])
          document.addEventListener(
            type,
            (e) =>
              window.__crossTrace.push({
                type,
                target: e.target.outerHTML.slice(0, 250),
              }),
            { capture: true, once: true },
          );
      });
      await page.mouse.move(move.x, move.y);
      await page.mouse.down();
      await page.mouse.move(target.x, target.y, { steps: 12 });
      const crossPreview = await frame.evaluate(() => ({
        readout: document.querySelector("[data-wb-geometry-readout]")
          ?.textContent,
        rect: document
          .querySelector(".sky-c-a")
          .getBoundingClientRect()
          .toJSON(),
        scroll: [scrollX, scrollY],
        canvas: [innerWidth, innerHeight],
        drop: Array.from(
          document.querySelectorAll("[data-wb-geometry-drop]"),
        ).map((e) => e.dataset.skyId),
      }));
      await page.mouse.up();
      await settle();
      assert.equal(
        await page.evaluate(() => window.__wb.findParent("a").id),
        "q",
        JSON.stringify({
          crossPreview,
          move,
          target,
          crossBefore,
          state: await page.evaluate(() => ({
            notice: window.__wb.notice,
            rejection:
              document.querySelector("#wb-canvas").dataset.geometryRejected,
            advanced: window.__wb.findNode("a").props.advanced,
          })),
          trace: await frame.evaluate(() => window.__crossTrace),
        }),
      );
      const crossAfter = await rect("a");
      assert.ok(
        Math.abs(crossBefore.width - crossAfter.width) < 2,
        JSON.stringify({ crossBefore, crossAfter }),
      );
      // 保存走 ParsePage/Validate/Marshal；新宿主从保存文档重编译。
      const saved = await page.evaluate(() => JSON.stringify(window.__wb.doc));
      assert.equal(await page.evaluate(() => window.__wb.saveDraft()), true);
      await page.goto(origin + "/geometry", { waitUntil: "networkidle0" });
      await ready();
      const reopenedDoc = await page.evaluate(() => ({
        doc: window.__wb.doc,
        bootstrap: document.querySelector("#wb-bootstrap").textContent,
      }));
      assert.deepEqual(
        reopenedDoc.doc.editor,
        JSON.parse(saved).editor,
        JSON.stringify(reopenedDoc),
      );
      assert.deepEqual(
        reopenedDoc.doc.root.map((n) => ({
          id: n.id,
          props: n.props,
          children: n.children?.map((c) => ({ id: c.id, props: c.props })),
        })),
        JSON.parse(saved).root.map((n) => ({
          id: n.id,
          props: n.props,
          children: n.children?.map((c) => ({ id: c.id, props: c.props })),
        })),
      );
      const reopened = await rect("a");
      assert.ok(Math.abs(reopened.width - crossAfter.width) < 2);
      assert.equal(
        await page.evaluate(() => window.__wb.doc.editor.guides.desktop.length),
        1,
      );
      await select("a");
      await page.screenshot({
        path: "/tmp/wp-geometry-editor.png",
        fullPage: true,
      });
      const previewDocumentRect = await frame.$eval(
        '[data-sky-id="a"]',
        (el) => {
          const r = el.getBoundingClientRect();
          return { x: r.x + scrollX, y: r.y + scrollY, scrollY };
        },
      );
      const previewLayout = await frame.evaluate(() =>
        [
          document.documentElement,
          document.body,
          document.querySelector("main"),
          document.querySelector(".sky-c-q"),
        ]
          .filter(Boolean)
          .map((el) => {
            const r = el.getBoundingClientRect(),
              c = getComputedStyle(el);
            return {
              tag: el.tagName,
              cls: el.className,
              y: r.y,
              h: r.height,
              margin: c.margin,
              padding: c.padding,
              position: c.position,
              top: c.top,
            };
          }),
      );
      const publishWidth = await frame.evaluate(() => window.innerWidth);
      await page.setViewport({ width: publishWidth, height: 1100 });
      const published = await page.goto(origin + "/published", {
        waitUntil: "networkidle0",
      });
      assert.equal(published.status(), 200, await published.text());
      assert.equal(await page.$("[data-wb-geometry]"), null);
      assert.equal(await page.$("[data-wb-guide]"), null);
      const publishedRect = await page.$eval(".sky-c-a", (el) => {
        const r = el.getBoundingClientRect();
        return { x: r.x, y: r.y, width: r.width, height: r.height };
      });
      assert.ok(
        Math.abs(publishedRect.width - reopened.width) < 2,
        JSON.stringify({ publishedRect, reopened }),
      );
      assert.ok(Math.abs(publishedRect.height - reopened.height) < 2);
      assert.ok(Math.abs(publishedRect.x - reopened.x) < 2);
      const publishedDocumentRect = await page.evaluate(
        (r) => ({ x: r.x + scrollX, y: r.y + scrollY, scrollY }),
        publishedRect,
      );
      assert.ok(
        Math.abs(publishedDocumentRect.y - previewDocumentRect.y) < 2,
        JSON.stringify({
          publishedDocumentRect,
          previewDocumentRect,
          publishedRect,
          reopened,
          previewLayout,
          publishedLayout: await page.evaluate(() =>
            [
              document.documentElement,
              document.body,
              document.querySelector("main"),
              document.querySelector(".sky-c-q"),
            ]
              .filter(Boolean)
              .map((el) => {
                const r = el.getBoundingClientRect(),
                  c = getComputedStyle(el);
                return {
                  tag: el.tagName,
                  cls: el.className,
                  y: r.y,
                  h: r.height,
                  margin: c.margin,
                  padding: c.padding,
                  position: c.position,
                  top: c.top,
                };
              }),
          ),
        }),
      );
      await page.screenshot({
        path: "/tmp/wp-geometry-published.png",
        fullPage: true,
      });
      // 独立编译场景验证真实包含块与父级自动高度。
      for (const kind of [
        "fixed",
        "transformed",
        "autoheight",
        "root",
        "media",
      ]) {
        await page.setViewport({ width: 1440, height: 1100 });
        await page.goto(origin + "/geometry?case=" + kind, {
          waitUntil: "networkidle0",
        });
        await ready();
        await select("a");
        assert.ok(
          Math.abs((await rect("q")).height - 80) < 1,
          "作者80px空容器预览高度",
        );
        const beforeCase = await rect("a"),
          parentBefore = kind === "root" ? null : await rect("p");
        const parentProps = await page.evaluate(() =>
          JSON.stringify(window.__wb.findNode("p")?.props),
        );
        await page.keyboard.down("Alt");
        await drag("[data-wb-geometry-move-badge]", 19, 11);
        await page.keyboard.up("Alt");
        await settle();
        const afterMove = await rect("a");
        assert.ok(
          Math.abs(afterMove.x - beforeCase.x - 19) < 2,
          JSON.stringify({ kind, beforeCase, afterMove }),
        );
        assert.ok(
          Math.abs(afterMove.y - beforeCase.y - 11) < 2,
          JSON.stringify({ kind, beforeCase, afterMove }),
        );
        await select("a");
        await drag('[data-wb-geometry-handle="se"]', 20, 13);
        await settle();
        const resized = await rect("a");
        assert.ok(resized.width > afterMove.width + 15, kind);
        if (kind === "fixed" || kind === "transformed") {
          assert.equal(
            await frame.$eval(
              '[data-sky-id="a"]',
              (el) => getComputedStyle(el).position,
            ),
            "fixed",
          );
          assert.equal(
            await page.evaluate(() =>
              JSON.stringify(window.__wb.findNode("p").props),
            ),
            parentProps,
          );
        }
        if (kind === "autoheight")
          assert.ok((await rect("p")).height >= parentBefore.height - 1);
        if (kind === "media") {
          for (const id of ["a", "caption", "video"]) {
            const sizes = await frame.$eval(
              '[data-sky-id="' + id + '"]',
              (el) => {
                const r = el.getBoundingClientRect(),
                  m = el.querySelector("img,video"),
                  mr = m.getBoundingClientRect();
                return {
                  root: { w: r.width, h: r.height, x: r.x, y: r.y },
                  media: { w: mr.width, h: mr.height, x: mr.x, y: mr.y },
                  caption:
                    el.querySelector("figcaption")?.getBoundingClientRect()
                      .height || 0,
                };
              },
            );
            assert.ok(
              Math.abs(sizes.media.w - sizes.root.w) < 2,
              JSON.stringify({ id, sizes }),
            );
            assert.ok(
              Math.abs(sizes.media.h + sizes.caption - sizes.root.h) < 2,
              JSON.stringify({ id, sizes }),
            );
          }
        }
        assert.equal(await page.evaluate(() => window.__wb.saveDraft()), true);
        await page.goto(origin + "/geometry", { waitUntil: "networkidle0" });
        await ready();
        const reopenedCase = await rect("a");
        for (const key of ["x", "y", "width", "height"])
          assert.ok(
            Math.abs(reopenedCase[key] - resized[key]) < 2,
            JSON.stringify({ kind, key, resized, reopenedCase }),
          );
        if (kind === "media") {
          const emptyPreview = await rect("q");
          const response = await page.goto(origin + "/published", {
            waitUntil: "networkidle0",
          });
          assert.equal(response.status(), 200, await response.text());
          const emptyPublished = await page.$eval(
            ".sky-c-q",
            (el) => el.getBoundingClientRect().height,
          );
          assert.ok(
            Math.abs(emptyPublished - emptyPreview.height) < 1,
            JSON.stringify({ emptyPreview, emptyPublished }),
          );
        }
      }
    }
    // 第二批：新体验必须以真实鼠标和可见面板验证。
    if (!process.env.GOWP_GEOMETRY_FIT_ONLY) {
      await page.goto(origin + "/geometry?case=batch", {
        waitUntil: "networkidle0",
      });
      await ready();
      await select("a");
      assert.equal(
        await frame.$$eval("[data-wb-geometry]", (v) => v.length),
        1,
      );
      assert.equal(
        await frame.$$eval("[data-wb-geometry-toolbar]", (v) => v.length),
        1,
      );
      assert.equal(
        await frame.$$eval(
          ".wb-sel-ring,.wb-quickbar,.wb-quick-bar",
          (v) => v.length,
        ),
        0,
      );
      // 第三批：父文档唯一宿主、真实动作与零断点影响。
      const chromeMetrics = async () => {
        const parentInfo = await page.evaluate(() => {
          const f = document.querySelector("#wb-canvas");
          return { clientWidth: f.clientWidth, clientHeight: f.clientHeight };
        });
        const docInfo = await frame.evaluate(() => {
          const d = document,
            w = window,
            r = d.querySelector('[data-sky-id="a"]').getBoundingClientRect();
          return {
            innerWidth: w.innerWidth,
            innerHeight: w.innerHeight,
            padding: w.getComputedStyle(d.body).padding,
            rect: { x: r.x, y: r.y, width: r.width, height: r.height },
          };
        });
        return Object.assign({}, parentInfo, docInfo);
      };
      for (const device of ["desktop", "tablet", "mobile"]) {
        await page.evaluate((d) => window.__wb.setDevice(d), device);
        await select("a");
        const before = await chromeMetrics();
        const html = await page.evaluate(() => window.__wb.fetchCanvasHTML());
        // 几何控制器在桥内安装；这里重发状态触发一次几何刷新，验证刷新不改 chrome 度量。
        await page.evaluate(() => window.__wb.syncCanvasState());
        assert.deepEqual(await chromeMetrics(), before);
        assert.equal(
          await page.evaluate(() => window.__wb.fetchCanvasHTML()),
          html,
        );
        if (device !== "desktop") {
          assert.equal(before.clientWidth, device === "tablet" ? 768 : 375);
          assert.equal(before.innerWidth, before.clientWidth);
        }
        assert.equal(before.padding, "0px");
        assert.equal(
          await frame.$$eval("[data-wb-geometry-toolbar]", (v) => v.length),
          1,
        );
        assert.equal(await frame.$$eval("[data-wb-ruler]", (v) => v.length), 0);
        assert.equal(await page.$$eval("[data-wb-ruler]", (v) => v.length), 2);
        assert.equal(
          await frame.$$eval(".wb-quick-bar", (v) => v.length),
          0,
        );
        assert.equal(
          await page.$$eval("[data-wb-geometry-toolbar]", (v) => v.length),
          0,
        );
        if (device === "mobile")
          await page.screenshot({ path: "/tmp/wp-geometry-chrome-mobile.png" });
      }
      await page.evaluate(() => window.__wb.setDevice("desktop"));
      await select("a");
      await ctxAction("a", "编辑文本");
      await frame.waitForSelector('[contenteditable="plaintext-only"]');
      assert.ok(await frame.$('[contenteditable="plaintext-only"]'));
      await page.keyboard.press("Escape");
      await ctxAction("a", "样式");
      await page.waitForFunction(() => window.__wb.tab === "style");
      assert.equal(await page.evaluate(() => window.__wb.tab), "style");
      const oldIds = await page.evaluate(() =>
        window.__wb.doc.root[0].children.map((n) => n.id),
      );
      await ctxAction("a", "创建副本");
      await settle();
      const duplicate = await page.evaluate(() => window.__wb.selectedId);
      assert.ok(!oldIds.includes(duplicate));
      assert.equal(
        await page.evaluate(() => window.__wb.doc.root[0].children.length),
        oldIds.length + 1,
      );
      await select(duplicate);
      await ctxAction(duplicate, "删除");
      await settle();
      assert.equal(
        await page.evaluate((id) => window.__wb.findNode(id), duplicate),
        null,
      );
      await page.goto(origin + "/geometry?case=batch", {
        waitUntil: "networkidle0",
      });
      await ready();
      await select("a");
      await page.evaluate(() => window.__wb.setPreviewMode(true));
      assert.equal(
        await frame.$eval(
          "[data-wb-geometry-toolbar]",
          (el) => getComputedStyle(el).display,
        ),
        "none",
      );
      assert.equal(
        await page.$$eval("[data-wb-ruler]", (v) => v.length === 2 && v.every((el) => el.hidden)),
        true,
      );
      await page.evaluate(() => window.__wb.setPreviewMode(false));
      await select("a");
      await page.screenshot({ path: "/tmp/wp-geometry-chrome-desktop.png" });
      // 滚动后的父标尺仍存页面坐标；拖回外带删除。
      await frame.evaluate(() => scrollTo({ top: 60, behavior: "instant" }));
      const rp = await pagePoint('[data-wb-ruler="x"]'),
        fb = await (await page.$("#wb-canvas")).boundingBox();
      await page.mouse.move(rp.x, rp.y);
      await page.mouse.down();
      await page.mouse.move(rp.x, fb.y + 100, { steps: 5 });
      await page.mouse.up();
      await page.waitForFunction(
        () => (window.__wb.doc.editor?.guides?.desktop?.length ?? -1) === 1,
      );
      const gv = await page.evaluate(
          () => window.__wb.doc.editor.guides.desktop[0].position,
        ),
        scroll = await frame.evaluate(() => scrollY);
      assert.ok(
        Math.abs(gv - (100 + scroll)) < 1,
        JSON.stringify({ gv, scroll }),
      );
      const gp = await point("[data-wb-guide]");
      await page.mouse.move(gp.x, gp.y);
      await page.mouse.down();
      await page.mouse.move(gp.x, fb.y - 10, { steps: 5 });
      await page.mouse.up();
      await page.waitForFunction(
        () => (window.__wb.doc.editor?.guides?.desktop?.length ?? -1) === 0,
      );
      assert.equal(
        await page.evaluate(() => window.__wb.doc.editor.guides.desktop.length),
        0,
      );
      await frame.evaluate(() => scrollTo({ top: 0, behavior: "instant" }));
      await page.screenshot({ path: "/tmp/wp-geometry-chrome-desktop.png" });
      for (const kind of ["chrome-small", "chrome-half", "chrome-tiny"]) {
        await page.goto(origin + "/geometry?case=" + kind, {
          waitUntil: "networkidle0",
        });
        await ready();
        await select("a");
        const before = await rect("a");
        assert.ok(
          Math.abs(
            before.width -
              (kind === "chrome-half" ? 10 : kind === "chrome-tiny" ? 6 : 20),
          ) < 1,
          JSON.stringify({
            kind,
            before,
            doc: await page.evaluate(() => window.__wb.doc),
            html: await frame.$eval('[data-sky-id="a"]', (el) => el.outerHTML),
          }),
        );
        for (const h of ["nw", "ne", "sw", "se"]) {
          const hp = await point('[data-wb-geometry-handle="' + h + '"]');
          assert.equal(
            await frame.evaluate(
              ({ x, y }) =>
                document.elementFromPoint(x, y)?.dataset.wbGeometryHandle,
              {
                x: hp.x - (await (await page.$("#wb-canvas")).boundingBox()).x,
                y: hp.y - (await (await page.$("#wb-canvas")).boundingBox()).y,
              },
            ),
            h,
          );
        }
        await page.keyboard.down("Alt");
        await drag(
          '[data-wb-geometry-handle="' +
            (kind === "chrome-tiny" ? "se" : "e") +
            '"]',
          20,
          0,
        );
        await page.keyboard.up("Alt");
        await settle();
        const width = await page.evaluate(
          () => window.__wb.findNode("a").props.advanced.width.desktop,
        );
        assert.ok(
          Math.abs(
            parseFloat(width) -
              (kind === "chrome-half" ? 60 : kind === "chrome-tiny" ? 26 : 40),
          ) < 1,
          JSON.stringify({ kind, width, before, after: await rect("a") }),
        );
      }
      await page.goto(origin + "/geometry?case=chrome-full", {
        waitUntil: "networkidle0",
      });
      await ready();
      await select("p");
      const safeBar = await frame.$eval("[data-wb-geometry-toolbar]", (el) => ({
        display: getComputedStyle(el).display,
        node: el.dataset.node,
      }));
      assert.deepEqual(safeBar, { display: "none", node: "p" });
      const safeState = async () => ({
        margin: await page.evaluate(
          () => document.querySelector("#wb-canvas").parentElement.style.marginTop,
        ),
        badge: await frame.evaluate(() => {
          const b = document
            .querySelector("[data-wb-geometry-move-badge]")
            .getBoundingClientRect();
          return { x: b.x, y: b.y, width: b.width, height: b.height };
        }),
      });
      const safeBefore = await safeState();
      assert.ok(safeBefore.badge.width > 0 && safeBefore.badge.height > 0 && safeBefore.badge.x >= 0 && safeBefore.badge.y >= 0, JSON.stringify(safeBefore));
      await page.evaluate(async () => {
        for (let i = 0; i < 30; i++) await new Promise(requestAnimationFrame);
      });
      assert.deepEqual(await safeState(), safeBefore);
      assert.equal(
        await page.evaluate(() => {
          const f = document.querySelector("#wb-canvas"),
            r = f.getBoundingClientRect();
          return document.elementFromPoint(r.x + 0.5, r.y + 0.5) === f;
        }),
        true,
      );
      await page.screenshot({ path: "/tmp/wp-geometry-chrome-safe.png" });
      await page.goto(origin + "/geometry?case=batch", {
        waitUntil: "networkidle0",
      });
      await ready();
      await select("a");
      console.log("CHROME-ACTIONS-SIZES-OK");
      // 偏心抓取：down/noop 不浮动，首像素不向中心跳。
      for (const fraction of [0.1, 0.9])
        for (const alt of [false, true]) {
          const before = await rect("a"),
            el = await frame.$('[data-sky-id="a"]'),
            b = await el.boundingBox(),
            p = { x: b.x + b.width * fraction, y: b.y + b.height * 0.7 };
          if (alt) await page.keyboard.down("Alt");
          await page.mouse.move(p.x, p.y);
          await page.mouse.down();
          assert.deepEqual(await rect("a"), before);
          await page.mouse.move(p.x + 1, p.y);
          const first = await rect("a");
          assert.ok(
            Math.abs(first.x - before.x - 1) < 1.1,
            JSON.stringify({ fraction, alt, before, first }),
          );
          await page.keyboard.press("Escape");
          await page.mouse.up();
          if (alt) await page.keyboard.up("Alt");
          assert.deepEqual(await rect("a"), before);
        }
      // 轮播已增强；几何接管不得替换任一未改组件。
      await frame.evaluate(() => {
        window.__carousel = document.querySelector("[data-imgcarousel]");
        window.__a = document.querySelector('[data-sky-id="a"]');
        window.__carousel.querySelector("[data-next]").click();
      });
      assert.equal(
        await frame.$eval(
          "[data-imgcarousel] .sky-ifc-dot.is-active",
          (el) => el.dataset.goto,
        ),
        "1",
      );
      await page.evaluate(() => {
        const wb = window.__wb,
          original = wb.fetchCanvasHTML;
        window.__geometryReleases = [];
        window.__geometryOpen = false;
        wb.fetchCanvasHTML = function () {
          return original
            .call(this)
            .then((html) =>
              window.__geometryOpen
                ? html
                : new Promise((resolve) =>
                    window.__geometryReleases.push(() => resolve(html)),
                  ),
            );
        };
        window.__restoreBatch = () => (wb.fetchCanvasHTML = original);
      });
      await page.keyboard.down("Alt");
      await drag("[data-wb-geometry-move-badge]", 23, 12);
      await page.keyboard.up("Alt");
      try {
        await page.waitForFunction(() => window.__geometryReleases.length >= 1);
      } catch (e) {
        throw Error(
          JSON.stringify({
            parent: await page.evaluate(() => ({
              notice: window.__wb.notice,
              doc: window.__wb.doc,
              debug: { ...document.querySelector("#wb-canvas").dataset },
            })),
            held: await frame.evaluate(
              () => document.querySelector("[data-sky-id=a]").outerHTML,
            ),
          }),
        );
      }
      const held = await rect("a"),
        doc1 = await page.evaluate(() => JSON.stringify(window.__wb.doc));
      await frame.evaluate(
        () => new Promise((resolve) => setTimeout(resolve, 550)),
      );
      assert.deepEqual(await rect("a"), held);
      await page.keyboard.down("Alt");
      await drag("[data-wb-geometry-move-badge]", 10, 7, true);
      await page.keyboard.up("Alt");
      assert.equal(
        await page.evaluate(() => JSON.stringify(window.__wb.doc)),
        doc1,
      );
      assert.deepEqual(await rect("a"), held);
      await page.keyboard.down("Alt");
      await drag("[data-wb-geometry-move-badge]", 11, 8);
      await page.keyboard.up("Alt");
      const held2 = await rect("a");
      await page.waitForFunction(() => window.__geometryReleases.length >= 2);
      await page.evaluate(() => {
        window.__saveBatch = window.__wb.saveDraft();
      });
      await page.evaluate(() => {
        window.__geometryOpen = true;
        window.__restoreBatch();
        window.__geometryReleases.reverse().forEach((release) => release());
      });
      assert.equal(await page.evaluate(() => window.__saveBatch), true);
      await settle();
      assert.deepEqual(await rect("a"), held2);
      assert.equal(
        await frame.evaluate(
          () =>
            window.__carousel ===
              document.querySelector("[data-imgcarousel]") &&
            window.__a === document.querySelector('[data-sky-id="a"]'),
        ),
        true,
      );
      assert.equal(
        await frame.$eval(
          "[data-imgcarousel] .sky-ifc-dot.is-active",
          (el) => el.dataset.goto,
        ),
        "1",
      );
      await frame.evaluate(() =>
        window.__carousel.querySelector("[data-next]").click(),
      );
      assert.equal(
        await frame.$eval(
          "[data-imgcarousel] .sky-ifc-dot.is-active",
          (el) => el.dataset.goto,
        ),
        "2",
      );
      console.log("BATCH-CONTINUITY-OK");
      // 真实面板连续宽高输入，并立即保存，保存必须等待验证队列。
      await select("a");
      await page.evaluate(() => {
        window.__wb.tab = "layout";
        window.__wb.syncInspector();
      });
      try {
        await page.waitForFunction(() =>
          Array.from(
            document.querySelectorAll("#inspector-panel input.wb-size-value"),
          ).some((e) => e.getAttribute("aria-label")?.startsWith("宽度")),
        );
      } catch (error) {
        throw Error(
          JSON.stringify(
            await page.evaluate(() => ({
              tab: window.__wb.tab,
              selected: window.__wb.selectedId,
              slots: Array.from(
                document.querySelectorAll("#inspector-panel [data-wb-slot]"),
              ).map((e) => ({
                key: e.getAttribute("data-wb-slot"),
                html: e.innerHTML.slice(0, 180),
              })),
              labels: Array.from(
                document.querySelectorAll(
                  "#inspector-panel input.wb-size-value",
                ),
              ).map((e) => e.getAttribute("aria-label")),
              notice: window.__wb.notice,
            })),
          ),
        );
      }
      await page.evaluate(() => {
        const wb = window.__wb,
          original = wb.fetchCanvasHTML;
        window.__panelRelease = null;
        let gated = false;
        wb.fetchCanvasHTML = function () {
          return original
            .call(this)
            .then((html) =>
              !gated
                ? ((gated = true),
                  new Promise(
                    (resolve) => (window.__panelRelease = () => resolve(html)),
                  ))
                : html,
            );
        };
        window.__restorePanel = () => (wb.fetchCanvasHTML = original);
        const inputs = Array.from(
          document.querySelectorAll("#inspector-panel input.wb-size-value"),
        );
        for (const [label, value] of [
          ["宽度", "220px"],
          ["高度", "90px"],
        ]) {
          const e = inputs.find((e) =>
            e.getAttribute("aria-label")?.startsWith(label),
          );
          e.value = value;
          e.dispatchEvent(new Event("change", { bubbles: true }));
        }
        window.__savePanel = wb.saveDraft();
      });
      await page.waitForFunction(() => !!window.__panelRelease);
      await page.evaluate(() => {
        window.__restorePanel();
        window.__panelRelease();
      });
      assert.equal(await page.evaluate(() => window.__savePanel), true);
      await settle();
      assert.equal(
        await page.evaluate(
          () => window.__wb.findNode("a").props.advanced.width.desktop,
        ),
        "220px",
      );
      assert.equal(
        await page.evaluate(
          () => window.__wb.findNode("a").props.advanced.height.desktop,
        ),
        "90px",
      );
      await page.goto(origin + "/geometry", { waitUntil: "networkidle0" });
      await ready();
      assert.equal(
        await page.evaluate(
          () => window.__wb.findNode("a").props.advanced.width.desktop,
        ),
        "220px",
      );
      console.log("BATCH-PANEL-OK");
      await select("a");
      const legalDoc = await page.evaluate(() =>
        JSON.stringify(window.__wb.doc),
      );
      await page.evaluate(() => {
        window.__wb.tab = "layout";
        window.__wb.syncInspector();
      });
      await page.waitForFunction(() =>
        Array.from(
          document.querySelectorAll("#inspector-panel input.wb-size-value"),
        ).some((e) => e.getAttribute("aria-label")?.startsWith("宽度")),
      );
      await page.evaluate(() => {
        const input = Array.from(
          document.querySelectorAll("#inspector-panel input.wb-size-value"),
        ).find((e) => e.getAttribute("aria-label")?.startsWith("宽度"));
        // core.widthCap 对正像素宽度加 min(100%, Npx) 封顶，此处用 500% 触发桌面端越界回滚。
        input.value = "500%";
        input.dispatchEvent(new Event("change", { bubbles: true }));
      });
      await page.evaluate(() => window.__wb.saveDraft());
      await settle();
      assert.equal(
        await page.evaluate(() => JSON.stringify(window.__wb.doc)),
        legalDoc,
      );
      await select("a");
      const cancelRect = await rect("a"),
        cancelHistory = await page.evaluate(() => window.__wb.undoStack.length);
      for (const [dx, dy] of [
        [-3000, 0],
        [3000, 0],
        [0, -3000],
        [0, 3000],
      ]) {
        await page.keyboard.down("Alt");
        const p = await point("[data-wb-geometry-move-badge]");
        const bound = await frame.evaluate(() => ({
          width: document.documentElement.clientWidth,
          height: Math.max(
            innerHeight,
            document.querySelector('[data-sky-id="p"]').getBoundingClientRect()
              .bottom +
              document
                .querySelector('[data-sky-id="q"]')
                .getBoundingClientRect().height,
          ),
        }));
        await page.mouse.move(p.x, p.y);
        await page.mouse.down();
        await page.mouse.move(p.x + dx, p.y + dy, { steps: 8 });
        const live = await rect("a");
        assert.ok(
          live.x >= -1 &&
            live.y >= -1 &&
            live.x + live.width <= bound.width + 1 &&
            live.y + live.height <= bound.height + 1,
          JSON.stringify({ live, bound, dx, dy }),
        );
        await page.keyboard.press("Escape");
        await page.mouse.up();
        await page.keyboard.up("Alt");
        assert.deepEqual(await rect("a"), cancelRect);
        assert.equal(
          await page.evaluate(() => window.__wb.undoStack.length),
          cancelHistory,
        );
        assert.equal(
          await page.evaluate(() => JSON.stringify(window.__wb.doc)),
          legalDoc,
          JSON.stringify({
            dx,
            dy,
            node: await page.evaluate(() => window.__wb.findNode("a")),
            old: JSON.parse(legalDoc).root[0].children[0],
          }),
        );
      }

      console.log("BATCH-CANCEL-OK");
      // 桌面合法而窄端继承越界时，自动写入普通端级覆盖；一次撤销恢复。
      await page.evaluate(() => {
        const input = Array.from(
          document.querySelectorAll("#inspector-panel input.wb-size-value"),
        ).find((e) => e.getAttribute("aria-label")?.startsWith("宽度"));
        input.value = "400px";
        input.dispatchEvent(new Event("change", { bubbles: true }));
      });
      assert.equal(await page.evaluate(() => window.__wb.saveDraft()), true);
      await settle();
      const normalized = await page.evaluate(() => ({
        a: window.__wb.findNode("a").props.advanced,
        notice: window.__wb.notice,
      }));
      assert.equal(normalized.a.width.desktop, "400px");
      // core.widthCap 下 width: 400px 在手机端已被父容器 90% 封顶，仅因 offsetX 越界被自动收窄。
      assert.ok(
        parseFloat(normalized.a.offsetX.mobile) <
          parseFloat(normalized.a.offsetX.desktop),
        JSON.stringify(normalized),
      );
      assert.match(normalized.notice, /手机端.*offsetX/);
      console.log("NORMALIZED-THREE-ENDS", JSON.stringify(normalized));
      await page.evaluate(() => window.__wb.undo());
      await settle();
      assert.deepEqual(
        await page.evaluate(() => JSON.parse(JSON.stringify(window.__wb.doc))),
        JSON.parse(legalDoc),
      );
      await page.evaluate(() => window.__wb.setDevice("mobile"));
      await select("a");
      await page.evaluate(() => {
        window.__wb.tab = "layout";
        window.__wb.syncInspector();
      });
      await page.waitForFunction(() =>
        Array.from(
          document.querySelectorAll("#inspector-panel input.wb-size-value"),
        ).some((e) => e.getAttribute("aria-label")?.startsWith("宽度")),
      );
      await page.evaluate(() => {
        const e = Array.from(
          document.querySelectorAll("#inspector-panel input.wb-size-value"),
        ).find((e) => e.getAttribute("aria-label")?.startsWith("宽度"));
        e.value = "200px";
        e.dispatchEvent(new Event("change", { bubbles: true }));
      });
      assert.equal(await page.evaluate(() => window.__wb.saveDraft()), true);
      await settle();
      assert.equal(
        await page.evaluate(
          () => window.__wb.findNode("a").props.advanced.width.mobile,
        ),
        "200px",
      );
      console.log("MOBILE-OVERRIDE-OK");
      await page.evaluate(() => {
        const e = Array.from(
          document.querySelectorAll("#inspector-panel input.wb-size-value"),
        ).find((e) => e.getAttribute("aria-label")?.startsWith("宽度"));
        e.value = "";
        e.dispatchEvent(new Event("change", { bubbles: true }));
      });
      assert.equal(await page.evaluate(() => window.__wb.saveDraft()), true);
      await settle();
      assert.ok(Math.abs((await rect("a")).width - 220) < 1);
      assert.equal(
        await page.evaluate(
          () => window.__wb.findNode("a").props.advanced.width.mobile,
        ),
        undefined,
      );
      console.log("BATCH-BOUNDARY-MOBILE-OK");
      await page.evaluate(() => window.__wb.setDevice("desktop"));
      await select("a");
      const originDoc = await page.evaluate(() =>
        JSON.stringify(window.__wb.doc),
      );
      const history = await page.evaluate(() => window.__wb.undoStack.length);
      await page.keyboard.down("Alt");
      await drag("[data-wb-geometry-move-badge]", 260, 0);
      await page.keyboard.up("Alt");
      await settle();
      const first = await page.evaluate(() =>
        structuredClone(window.__wb.findNode("a").props.advanced),
      );
      assert.ok(first.offsetX.mobile, JSON.stringify(first));
      assert.ok(
        parseFloat(first.offsetX.desktop) > parseFloat(first.offsetX.mobile),
      );
      assert.equal(
        await page.evaluate(() => window.__wb.undoStack.length),
        history + 1,
      );
      await page.evaluate(() => window.__wb.setDevice("mobile"));
      await select("a");
      const beforeSecond = await rect("a");
      await page.keyboard.down("Alt");
      await drag("[data-wb-geometry-move-badge]", -15, 0);
      await page.keyboard.up("Alt");
      await settle();
      const second = await rect("a");
      assert.ok(
        Math.abs(second.x - (beforeSecond.x - 15)) <= 1,
        JSON.stringify({ beforeSecond, second }),
      );
      const final = await page.evaluate(() =>
        structuredClone(window.__wb.findNode("a").props.advanced),
      );
      assert.equal(final.offsetX.desktop, first.offsetX.desktop);
      assert.notEqual(final.offsetX.mobile, first.offsetX.mobile);
      assert.equal(
        await page.evaluate(() => window.__wb.undoStack.length),
        history + 2,
      );
      await page.evaluate(() => window.__wb.undo());
      await settle();
      assert.deepEqual(
        await page.evaluate(() => window.__wb.findNode("a").props.advanced),
        first,
      );
      await page.evaluate(() => window.__wb.undo());
      await settle();
      assert.deepEqual(
        await page.evaluate(() => JSON.parse(JSON.stringify(window.__wb.doc))),
        JSON.parse(originDoc),
      );
      console.log(
        "NORMALIZED-CONTINUOUS-HISTORY",
        JSON.stringify({ first, final, beforeSecond, second }),
      );
      await page.goto(origin + "/geometry?case=explicit", {
        waitUntil: "networkidle0",
      });
      await ready();
      await select("a");
      await page.evaluate(() => {
        window.__wb.tab = "layout";
        window.__wb.syncInspector();
      });
      await page.waitForFunction(() =>
        Array.from(
          document.querySelectorAll("#inspector-panel input.wb-size-value"),
        ).some((e) => e.getAttribute("aria-label")?.startsWith("宽度")),
      );
      const explicitDoc = await page.evaluate(() =>
        JSON.stringify(window.__wb.doc),
      );
      const explicitHistory = await page.evaluate(
        () => window.__wb.undoStack.length,
      );
      await page.evaluate(() => {
        const input = Array.from(
          document.querySelectorAll("#inspector-panel input.wb-size-value"),
        ).find((e) => e.getAttribute("aria-label")?.startsWith("宽度"));
        input.value = "400px";
        input.dispatchEvent(new Event("change", { bubbles: true }));
      });
      await settle();
      // f79c73f68 起，桌面端修改导致手机端显式 offsetX 越界时自动修正窄端并提示，一次撤销完整恢复。
      const explicitNext = await page.evaluate(() => ({
        a: window.__wb.findNode("a").props.advanced,
        history: window.__wb.undoStack.length,
        notice: window.__wb.notice,
      }));
      assert.equal(explicitNext.a.width.desktop, "400px");
      assert.ok(parseFloat(explicitNext.a.offsetX.mobile) < 250);
      assert.equal(explicitNext.history, explicitHistory + 1);
      assert.match(explicitNext.notice, /已自动调整继承值.*手机端.*offsetX.*250px/);
      await page.evaluate(() => window.__wb.undo());
      await settle();
      assert.deepEqual(
        await page.evaluate(() => JSON.parse(JSON.stringify(window.__wb.doc))),
        JSON.parse(explicitDoc),
      );
      console.log("EXPLICIT-MOBILE-AUTO-ADJUSTED", explicitNext.notice);
    }
    // 带背景容器按实际内容收紧，不按装饰背景盒计算。
    for (const kind of ["fit", "fit-half", "fit-double"]) {
      await page.goto(origin + "/geometry?case=" + kind, {
        waitUntil: "networkidle0",
      });
      await ready();
      await select("p");
      const originalFit = await page.evaluate(() =>
          JSON.stringify(window.__wb.doc),
        ),
        originalHistory = await page.evaluate(
          () => window.__wb.undoStack.length,
        );
      await frame.evaluate(() =>
        document.querySelector('[data-sky-id="p"]').dispatchEvent(
          new MouseEvent("contextmenu", {
            bubbles: true,
            clientX: 200,
            clientY: 120,
          }),
        ),
      );
      await frame.waitForFunction(() =>
        Array.from(document.querySelectorAll("button")).some((e) =>
          e.textContent.includes("适应内容"),
        ),
      );
      await frame.evaluate(() =>
        Array.from(document.querySelectorAll("button"))
          .find((e) => e.textContent.includes("适应内容"))
          .click(),
      );
      await settle();
      const width = await page.evaluate(
        () => window.__wb.findNode("p").props.advanced.width.desktop,
      );
      assert.ok(
        Math.abs(parseFloat(width) - 144) < 2,
        JSON.stringify({
          kind,
          width,
          notice: await page.evaluate(() => window.__wb.notice),
        }),
      );
      assert.equal(
        await page.evaluate(() => window.__wb.undoStack.length),
        originalHistory + 1,
      );
      const fitDoc = await page.evaluate(() => JSON.stringify(window.__wb.doc)),
        history = await page.evaluate(() => window.__wb.undoStack.length);
      await frame.evaluate(() =>
        document.querySelector('[data-sky-id="p"]').dispatchEvent(
          new MouseEvent("contextmenu", {
            bubbles: true,
            clientX: 200,
            clientY: 120,
          }),
        ),
      );
      await frame.waitForFunction(() =>
        Array.from(document.querySelectorAll("button")).some((e) =>
          e.textContent.includes("适应内容"),
        ),
      );
      await frame.evaluate(() =>
        Array.from(document.querySelectorAll("button"))
          .find((e) => e.textContent.includes("适应内容"))
          .click(),
      );
      await settle();
      assert.equal(
        await page.evaluate(() => JSON.stringify(window.__wb.doc)),
        fitDoc,
      );
      assert.equal(
        await page.evaluate(() => window.__wb.undoStack.length),
        history,
      );
      assert.equal(
        await page.evaluate(() => window.__wb.findNode("a").props.text),
        "短",
      );
      assert.equal(
        await page.evaluate(
          () => window.__wb.findNode("p").props.advanced.padding.desktop.left,
        ),
        "20px",
      );
      assert.equal(
        await page.evaluate(
          () => window.__wb.findNode("p").props.advanced.border.width,
        ),
        "2px",
      );
      await page.evaluate(() => window.__wb.undo());
      await settle();
      assert.deepEqual(
        await page.evaluate(() => JSON.parse(JSON.stringify(window.__wb.doc))),
        JSON.parse(originalFit),
      );
      await page.evaluate(() => window.__wb.redo());
      await settle();
      assert.deepEqual(
        await page.evaluate(() => JSON.parse(JSON.stringify(window.__wb.doc))),
        JSON.parse(fitDoc),
      );
      assert.equal(await page.evaluate(() => window.__wb.saveDraft()), true);
      await page.goto(origin + "/geometry", { waitUntil: "networkidle0" });
      await ready();
      assert.equal(
        await page.evaluate(
          () => window.__wb.findNode("p").props.advanced.width.desktop,
        ),
        width,
      );
      const reopened = await rect("p"),
        view = await frame.evaluate(() => ({
          width: innerWidth,
          height: innerHeight,
        }));
      const published = await browser.newPage();
      await published.setViewport(view);
      await published.goto(origin + "/published", {
        waitUntil: "networkidle0",
      });
      const output = await published.$eval(".sky-c-p", (e) => {
        const r = e.getBoundingClientRect();
        return { x: r.x, y: r.y, width: r.width, height: r.height };
      });
      for (const key of ["x", "y", "width", "height"])
        assert.ok(
          Math.abs(output[key] - reopened[key]) < 1.1,
          JSON.stringify({ kind, output, reopened }),
        );
      await published.close();
      console.log("BATCH-FIT-OK " + kind);
    }

    await rulerCases();
    await structureCases();
    await naturalScrollCases();
    assert.deepEqual(errors, []);
    console.log(
      "GEOMETRY-BROWSER-OK ruler-gutter ruler-ticks-scroll empty-height80 move body resize ratio cancel inflight-cancel nested cross-parent mobile inherit guide-create-move-delete-snap save reopen artifact-publish-rect fixed transformed autoheight root media one-undo",
    );
  } catch (e) {
    console.error("GEOMETRY-IMMEDIATE-ERROR", e.stack);
    throw e;
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e.stack);
  process.exitCode = 1;
});
