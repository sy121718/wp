const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { launch } = require('./puppeteer.cjs');
(async () => {
  const out = path.resolve("../../../../../tmp/repeater-browser");
  fs.mkdirSync(out, { recursive: true });
  const browser = await launch({
    headless: true,
    args: ["--no-sandbox", "--disable-gpu"],
  });
  const page = await browser.newPage();
  await page.setViewport({ width: 1280, height: 1100 });
  page.setDefaultTimeout(15000);
  const errors = [];
  const results = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("console", (m) => {
    if (m.type() === "error") errors.push(m.text());
  });
  page.on("response", (r) => {
    if (r.status() >= 400) errors.push(r.status() + " " + r.url());
  });
  const state = async () => {
    await page.evaluate(() => window.__repeater.settle());
    return page.evaluate(() => window.__repeater.state());
  };
  const ready = async () => {
    await page.waitForFunction(
      () =>
        document.querySelector("[data-wb-rep-input]") &&
        !document.querySelector("#qa-error").textContent,
    );
  };
  const record = (name) => {
    results.push(name);
    console.log("PASS " + name);
  };
  async function aligned() {
    const s = await state();
    assert.equal(s.node.children.length, s.node.props[s.key].length);
    assert.deepEqual(
      s.inputs,
      s.node.props[s.key].map((x) => x[s.field]),
    );
    return s;
  }
  async function title(value) {
    await page.focus('[data-wb-rep-input="0"]');
    await page.keyboard.down("Control");
    await page.keyboard.press("a");
    await page.keyboard.up("Control");
    await page.type('[data-wb-rep-input="0"]', value);
    await page.keyboard.press("Tab");
    await page.waitForFunction(
      (v) =>
        window.__repeater.state().node.props[window.__repeater.state().key][0][
          window.__repeater.state().field
        ] === v,
      {},
      value,
    );
  }
  async function action(selector, count) {
    await page.click(selector);
    await page.waitForFunction(
      (n) => window.__repeater.state().node.children.length === n,
      {},
      count,
    );
    await ready();
    await page.waitForFunction(
      () =>
        document.querySelectorAll("[data-wb-rep-input]").length ===
        window.__repeater.state().node.children.length,
    );
  }
  try {
    await page.goto(process.env.GOWP_REPEATER_URL, {
      waitUntil: "networkidle0",
    });
    await ready();
    for (const type of ["tabs", "accordion"]) {
      await page.click("#" + type);
      await ready();
      await page.waitForFunction(
        (t) => window.__repeater.state().node.type === "core." + t,
        {},
        type,
      );
      let start = await aligned();
      const first = start.node.children[0].id;
      await page.click("#rebind");
      await page.click("#rebind");
      await title("first edit");
      let s = await aligned();
      assert.equal(s.undo.length, 1);
      assert.deepEqual(s.undo[0].root[0], start.node);
      record(type + ": title snapshot before mutation");
      // 同一字段在合并窗口内连续编辑只产生一步，这里验证独立的第二次修改。
      await page.waitForFunction(() => Date.now() - (window.__repeater.wb.undoStack.at(-1)?.at || 0) > 500);
      await title("second edit");
      s = await aligned();
      assert.equal(s.undo.length, 2);
      assert.equal(s.undo[1].root[0].props[s.key][0][s.field], "first edit");
      record(type + ": consecutive title edit");
      const beforeAdd = s.undo.length;
      await action('[data-wb-rep-op="add"]', start.node.children.length + 1);
      s = await aligned();
      assert.equal(s.undo.length, beforeAdd + 1);
      record(type + ": rebind add exactly once");
      const count = s.node.children.length;
      const beforeMove = s.undo.length;
      await page.click(
        '[data-wb-rep-op="move"][data-wb-rep-index="0"][data-wb-rep-to="1"]',
      );
      await page.waitForFunction(
        (id) => window.__repeater.state().node.children[1].id === id,
        {},
        first,
      );
      await ready();
      await page.waitForFunction(
        () =>
          document.querySelector('[data-wb-rep-input="1"]').value ===
          "second edit",
      );
      s = await aligned();
      assert.equal(s.undo.length, beforeMove + 1);
      assert.equal(s.node.props[s.key][1][s.field], "second edit");
      record(type + ": reorder preserves child/title pairing");
      const beforeRemove = s.node;
      const history = s.undo.length;
      await action(
        '[data-wb-rep-op="remove"][data-wb-rep-index="1"]',
        count - 1,
      );
      s = await aligned();
      assert.equal(s.undo.length, history + 1);
      const afterRemove = s.node;
      record(type + ": remove model/DOM synchronized");
      await page.click("#undo");
      await page.waitForFunction(
        (n) => window.__repeater.wb.undoStack.length === n,
        {},
        history,
      );
      await ready();
      assert.deepEqual((await aligned()).node, beforeRemove);
      record(type + ": real state undo");
      await page.click("#redo");
      await page.waitForFunction(
        (n) => window.__repeater.wb.undoStack.length === n,
        {},
        history + 1,
      );
      await ready();
      assert.deepEqual((await aligned()).node, afterRemove);
      record(type + ": real state redo");
      await page.evaluate(() => window.__repeater.lockAncestor());
      const locked = await page.evaluate(() =>
        JSON.stringify(window.__repeater.wb.doc),
      );
      const lockedHistory = (await state()).undo.length;
      await page.click('[data-wb-rep-op="add"]');
      await page.evaluate(
        () =>
          new Promise((resolve) =>
            requestAnimationFrame(() => requestAnimationFrame(resolve)),
          ),
      );
      assert.equal(
        await page.evaluate(() => JSON.stringify(window.__repeater.wb.doc)),
        locked,
      );
      assert.equal((await state()).undo.length, lockedHistory);
      record(type + ": locked ancestor blocks structural mutation");
      await page.focus('[data-wb-rep-input="0"]');
      await page.keyboard.press("End");
      await page.keyboard.type(" locked edit");
      await page.keyboard.press("Tab");
      await state();
      assert.equal(
        await page.evaluate(() => JSON.stringify(window.__repeater.wb.doc)),
        locked,
      );
      assert.equal((await state()).undo.length, lockedHistory);
      record(type + ": locked ancestor blocks title mutation");
      await page.evaluate(() => window.__repeater.wb.toggleLocked("locked-parent"));
      await title("editable again");
      const unlocked = await aligned();
      assert.equal(unlocked.node.props[unlocked.key][0][unlocked.field], "editable again");
      record(type + ": unlock restores title editing");
      await page.screenshot({
        path: path.join(out, type + ".png"),
        fullPage: true,
      });
    }
    await page.click("#qa-ui summary");
    await page.waitForSelector("#qa-native");
    await page.focus("#qa-native-text");
    await page.keyboard.press("End");
    await page.keyboard.press("Backspace");
    await page.keyboard.press("Delete");
    assert.equal(await page.evaluate(() => window.__repeater.ui().deleted), 0);
    record("native text keyboard does not delete nodes");
    await page.focus("#qa-native");
    await page.keyboard.press("Delete");
    await page.keyboard.press("Backspace");
    assert.equal(await page.evaluate(() => window.__repeater.ui().deleted), 0);
    record("native select keyboard does not delete nodes");
    await page.select("#qa-native", "z");
    assert.equal(await page.$eval("#qa-native", (e) => e.value), "z");
    await page.click('#qa-ui-form button[type="reset"]');
    await page.waitForFunction(
      () => document.querySelector("#qa-native").value === "a",
    );
    record("native select change/reset");
    await page.click("#qa-set");
    await page.waitForFunction(() => window.__repeater.ui().value === "z");
    await page.click("#qa-replace");
    await page.waitForFunction(
      () => !!document.querySelector("#qa-dynamic select"),
    );
    const changes = await page.evaluate(() => window.__repeater.ui().changes);
    await page.click("#qa-dynamic .wbs-trigger");
    await page.waitForSelector("#qa-dynamic .wbs.is-open");
    await page.click('#qa-dynamic .wbs-option[data-index="0"]');
    await page.waitForFunction(() => window.__repeater.ui().value === "a");
    assert.equal(
      await page.evaluate(() => window.__repeater.ui().changes),
      changes + 1,
    );
    record("dynamic select rebuild/visible click/single snapshot");
    await page.focus("#qa-dynamic .wbs-trigger");
    await page.keyboard.press("Delete");
    await page.keyboard.press("Backspace");
    assert.equal(await page.evaluate(() => window.__repeater.ui().deleted), 0);
    record("dynamic select keyboard does not delete nodes");
    assert.deepEqual(errors, []);
    assert.equal(await page.$eval("#qa-error", (e) => e.textContent), "");
    fs.writeFileSync(
      path.join(out, "result.json"),
      JSON.stringify({ passed: results, errors }, null, 2),
    );
    console.log("REPEATER_BROWSER_OK " + results.length);
  } catch (e) {
    await page.screenshot({
      path: path.join(out, "failure.png"),
      fullPage: true,
    });
    fs.writeFileSync(
      path.join(out, "failure.json"),
      JSON.stringify(
        {
          error: e.stack,
          errors,
          state: await state().catch(() => null),
          html: await page.content(),
        },
        null,
        2,
      ),
    );
    throw e;
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
