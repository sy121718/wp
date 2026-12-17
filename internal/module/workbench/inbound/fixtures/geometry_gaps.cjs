const assert = require("node:assert/strict");
module.exports = async function gaps(h) {
  const {
    page,
    browser,
    origin,
    ready,
    select,
    point,
    rect,
    drag,
    settle,
    getFrame,
  } = h;
  await page.setViewport({ width: 1440, height: 1800 });
  const frame = () => getFrame();
  const visibility = await frame().evaluate(async () => {
    const g = await import("/static/js/editor/geometry-visibility.js");
    const host = document.createElement("div");
    host.style.cssText =
      "position:absolute;left:20px;top:20px;width:100px;height:100px;box-sizing:content-box;overflow:hidden;transform:scale(2);transform-origin:0 0;border:5px solid transparent";
    const child = document.createElement("div");
    child.style.cssText =
      "position:absolute;left:-40px;top:10px;width:60px;height:20px;white-space:nowrap";
    child.textContent = "裁剪文本裁剪文本裁剪文本";
    host.append(child);
    document.body.append(host);
    const clipped = g.visibleRect(child),
      outer = g.clientRect(host),
      r = child.getBoundingClientRect();
    const result = {
      scaled:
        clipped.left === outer.left &&
        Math.abs(outer.right - outer.left - 200) < 1,
      partial: !!clipped && clipped.right < r.right + 1,
    };
    host.style.boxSizing = "border-box";
    const borderClip = g.clientRect(host);
    result.borderBox = Math.abs(borderClip.right - borderClip.left - 180) < 1;
    host.style.boxSizing = "content-box";
    const range = document.createRange();
    range.selectNodeContents(child);
    result.text =
      g.visibleRect(child, range.getBoundingClientRect(), true).left ===
      outer.left;
    child.style.left = "-200px";
    result.empty = g.visibleRect(child) === null;
    result.textEmpty =
      g.visibleRect(child, range.getBoundingClientRect(), true) === null;
    host.style.overflow = "visible";
    result.visible =
      g.visibleRect(child).left < 0 &&
      g.visibleOverflow(host, innerWidth, innerHeight)[0] > 0;
    host.style.overflowX = "clip";
    host.style.overflowY = "visible";
    child.style.left = "0";
    child.style.top = "-40px";
    result.single = g.visibleRect(child).top < outer.top;
    host.style.opacity = "0";
    result.opacity = g.visibleRect(child) === null;
    host.style.opacity = "1";
    host.style.visibility = "hidden";
    child.style.visibility = "visible";
    result.visibility = !!g.visibleRect(child);
    host.style.left = "-300px";
    result.root = g.visibleOverflow(host, innerWidth, innerHeight)[0] > 0;
    host.remove();
    const inline = document.createElement("span");
    inline.style.cssText = "overflow:hidden";
    inline.textContent = "行内真实可见文本";
    document.body.append(inline);
    const ir = document.createRange();
    ir.selectNodeContents(inline);
    result.inline = !!g.visibleRect(inline, ir.getBoundingClientRect(), true);
    inline.style.display = "contents";
    result.contents = !!g.visibleRect(inline, ir.getBoundingClientRect(), true);
    inline.style.cssText =
      "display:inline-block;overflow:hidden;width:1px;white-space:nowrap";
    const inlineBox = g.visibleRect(inline, ir.getBoundingClientRect(), true);
    result.inlineBlock = !!inlineBox && inlineBox.right - inlineBox.left <= 1.1;
    inline.style.display="block";inline.style.width="0";result.zeroBlock=g.visibleRect(inline,ir.getBoundingClientRect(),true)===null;
    inline.remove();
    return result;
  });
  assert.deepEqual(visibility, {
    scaled: true,
    partial: true,
    text: true,
    empty: true,
    textEmpty: true,
    visible: true,
    single: true,
    opacity: true,
    visibility: true,
    root: true,
    inline: true,
    contents: true,
    inlineBlock: true,
    borderBox: true,
    zeroBlock:true,
  });
  console.log("GAPS-VISIBILITY-DOM-OK");
  const model = () => page.evaluate(() => JSON.stringify(window.__wb.doc));
  const history = () => page.evaluate(() => window.__wb.undoStack.length);
  async function load(kind) {
    await page.goto(origin + "/geometry?case=" + kind, {
      waitUntil: "networkidle0",
    });
    try {
      await ready();
    } catch (error) {
      console.log(
        "GAPS-LOAD-FAILED",
        kind,
        h.errors,
        await page.evaluate(() => ({
          doc: window.__wb?.doc,
          body: document
            .querySelector("#wb-canvas")
            ?.contentDocument?.body.innerHTML.slice(0, 5000),
        })),
      );
      throw error;
    }
  }
  async function click(selector) {
    const p = await point(selector);
    await page.mouse.click(p.x, p.y);
    await page.evaluate(
      () =>
        new Promise((r) =>
          requestAnimationFrame(() => requestAnimationFrame(r)),
        ),
    );
  }
  async function nav(id, index, nativeExclusive = false) {
    console.log("GAPS-NAV", page.url(), id, index);
    await select(id);
    const type = await page.evaluate((id) => window.__wb.findNode(id).type, id);
    if (type === "core.tabs") {
      await click(
        ".sky-c-" +
          id +
          " > .sky-tabs-nav > label:nth-of-type(" +
          (index + 1) +
          ")",
      );
      assert.deepEqual(
        await frame().$eval(
          ".sky-c-" + id,
          (el, i) => ({
            checked: el.querySelectorAll(":scope > .sky-tabs-nav > input")[i]
              .checked,
            visible:
              getComputedStyle(
                el.querySelectorAll(":scope > .sky-tab-panel")[i],
              ).display !== "none",
          }),
          index,
        ),
        { checked: true, visible: true },
      );
    } else {
      const selector =
        ".sky-c-" + id + " > details:nth-of-type(" + (index + 1) + ")";
      const peers = await frame().$eval(
        ".sky-c-" + id,
        (e, index) =>
          Array.from(e.querySelectorAll(":scope > details")).flatMap((d, i) =>
            i !== index && d.open ? [i] : [],
          ),
        index,
      );
      for (const peer of nativeExclusive ? [] : peers)
        await click(
          ".sky-c-" +
            id +
            " > details:nth-of-type(" +
            (peer + 1) +
            ") > summary",
        );
      const before = await frame().$eval(selector, (e) => e.open);
      await click(selector + " > summary");
      assert.equal(
        await frame().$eval(selector, (e) => e.open),
        !before,
        JSON.stringify({
          selector,
          before,
          info: await frame().$eval(selector + " > summary", (e) => {
            const r = e.getBoundingClientRect();
            return {
              rect: { x: r.x, y: r.y, w: r.width, h: r.height },
              hit: document
                .elementFromPoint(r.x + r.width / 2, r.y + r.height / 2)
                ?.outerHTML.slice(0, 500),
              ancestor: e.parentElement.parentElement.closest("details")?.open,
              panels: [
                ...document.querySelectorAll(
                  ".sky-c-outer-one,.sky-c-outer-two,.sky-c-inner,.sky-c-inner-one,.sky-c-inner-two",
                ),
              ].map((n) => {
                const q = n.getBoundingClientRect(),
                  s = getComputedStyle(n);
                return {
                  class: n.className,
                  y: q.y,
                  height: q.height,
                  display: s.display,
                  position: s.position,
                };
              }),
            };
          }),
        }),
      );
      if (before) await click(selector + " > summary");
      assert.equal(await frame().$eval(selector, (e) => e.open), true);
      assert.equal(
        await frame().$eval(
          selector + " > .sky-accordion-body",
          (e) => e.getBoundingClientRect().height > 0,
        ),
        true,
      );
    }
  }
  async function structure(id) {
    const expected = await page.evaluate((id) => {
      const n = window.__wb.findNode(id);
      return {
        type: n.type,
        children: n.children.map((x) => x.id),
        items: n.props[n.type === "core.tabs" ? "tabs" : "items"],
      };
    }, id);
    const actual = await frame().$eval(
      ".sky-c-" + id,
      (el, type) => {
        const wrappers = Array.from(
          el.querySelectorAll(
            type === "core.tabs"
              ? ":scope > .sky-tab-panel"
              : ":scope > .sky-accordion-item > .sky-accordion-body",
          ),
        );
        return {
          ids: wrappers.map(
            (w) => w.querySelector("[data-sky-id]")?.dataset.skyId,
          ),
          count: el.querySelectorAll(
            type === "core.tabs"
              ? ":scope > .sky-tabs-nav > label"
              : ":scope > .sky-accordion-item > summary",
          ).length,
        };
      },
      expected.type,
    );
    assert.deepEqual(actual.ids, expected.children);
    assert.equal(actual.count, expected.items.length);
    return expected;
  }
  async function referenceRestored() {
    const current = () => frame().$eval(".sky-c-a .sky-ifc-dot.is-active", (e) => e.dataset.goto);
    assert.equal(await current(), "0");
    await click(".sky-c-a [data-next]");
    assert.equal(await current(), "1");
    await click(".sky-c-a [data-prev]");
    assert.equal(await current(), "0");
  }
  async function restored() {
    if (await frame().$(".sky-c-a [data-imgcarousel]"))
      await referenceRestored();
    const structures = await page.evaluate(() => {
      const result = [];
      const walk = (nodes) =>
        nodes.forEach((n) => {
          if (n.type === "core.tabs" || n.type === "core.accordion")
            result.push({ id: n.id, one: n.props.oneOpen });
          walk(n.children || []);
        });
      walk(window.__wb.doc.root);
      return result;
    });
    for (const item of structures) {
      await structure(item.id);
      if (item.one)
        assert.ok(
          await frame().$eval(
            ".sky-c-" + item.id,
            (e) => e.querySelectorAll(":scope > details[open]").length <= 1,
          ),
        );
    }
  }
  async function transfer(id, target, root = false, verify) {
    await select(id);
    const before = await model(),
      count = await history(),
      from = await point("[data-wb-geometry-move-badge]"),
      start = await rect(id),
      destination = await rect(target);
    const to = root
      ? { x: 0, y: 0 }
      : {
          x: from.x + destination.x + 35 - start.x,
          y: from.y + destination.y + 65 - start.y,
        };
    if (root) {
      const f = await page.$eval("#wb-canvas", (e) => {
        const r = e.getBoundingClientRect();
        return { x: r.x, y: r.y };
      });
      to.x = f.x + destination.x + 250;
      to.y = f.y + destination.y + 22;
    }
    await frame().evaluate(() => {
      window.__gapIdentity = Array.from(document.querySelectorAll("[class]"))
        .filter((e) =>
          Array.from(e.classList).some((c) => c.startsWith("sky-c-")),
        )
        .map((e) => [
          Array.from(e.classList).find((c) => c.startsWith("sky-c-")),
          e,
        ]);
    });
    await page.keyboard.down("Alt");
    await page.mouse.move(from.x, from.y);
    await page.mouse.down();
    await page.mouse.move(to.x, to.y, { steps: 16 });
    assert.equal(
      await frame().$eval("[data-wb-geometry-drop]", (e) => e.dataset.skyId),
      target,
      JSON.stringify({ id, target, from, to, start, destination }),
    );
    await page.mouse.up();
    await page.keyboard.up("Alt");
    await settle();
    assert.equal(
      await page.evaluate((id) => window.__wb.findParent(id)?.id, id),
      target,
      JSON.stringify({id,target,start,destination,notice:await page.evaluate(()=>window.__wb.notice),after:await rect(id),history:await history(),count}),
    );
    assert.equal(await history(), count + 1);
    if (verify) await verify();
    assert.equal(
      await frame().evaluate(() =>
        window.__gapIdentity.every(
          ([cls, e]) => document.querySelector("." + cls) === e,
        ),
      ),
      true,
      "必须复用所有已有组件根",
    );
    const after = await model();
    await page.evaluate(() => window.__wb.undo());
    await settle();
    assert.equal(await model(), before);
    await restored();
    await page.evaluate(() => window.__wb.redo());
    await settle();
    assert.equal(await model(), after);
    await restored();
  }
  function projection(doc) {
    const fields = [
      "position",
      "offsetX",
      "offsetY",
      "offsetXDir",
      "offsetYDir",
      "width",
      "height",
      "minWidth",
      "maxWidth",
      "minHeight",
      "maxHeight",
      "aspectRatio",
    ];
    const walk = (ns) =>
      ns.map((n) => ({
        id: n.id,
        type: n.type,
        geometry: Object.fromEntries(
          fields
            .filter((k) => n.props?.advanced?.[k] !== undefined)
            .map((k) => [k, n.props.advanced[k]]),
        ),
        items:
          n.type === "core.tabs"
            ? n.props.tabs
            : n.type === "core.accordion"
              ? n.props.items
              : undefined,
        children: walk(n.children || []),
      }));
    return walk(doc.root);
  }
  async function savedPublished(kind, ids) {
    const expected = projection(JSON.parse(await model()));
    assert.equal(await page.evaluate(() => window.__wb.saveDraft()), true);
    await page.goto(origin + "/geometry", { waitUntil: "networkidle0" });
    await ready();
    assert.deepEqual(projection(JSON.parse(await model())), expected);
    const live = {};
    for (const id of ids) live[id] = await rect(id);
    const view = await frame().evaluate(() => ({
      w: innerWidth,
      h: innerHeight,
    }));
    const published = await browser.newPage();
    await published.setViewport({ width: view.w, height: view.h });
    const response = await published.goto(origin + "/published", {
      waitUntil: "networkidle0",
    });
    assert.equal(response.status(), 200);
    for (const id of ids) {
      const actual = await published.$eval(".sky-c-" + id, (e) => {
        const r = e.getBoundingClientRect();
        return { x: r.x, y: r.y, width: r.width, height: r.height };
      });
      for (const key of Object.keys(actual))
        assert.ok(
          Math.abs(actual[key] - live[id][key]) < 2,
          JSON.stringify({ kind, id, key, actual, live: live[id] }),
        );
    }
    assert.equal(
      await published.$$eval(
        "[data-wb-geometry],[data-wb-geometry-toolbar],[data-wb-ruler],[data-wb-guide],[data-wb-geometry-readout],[data-wb-geometry-layer],.wb-quick-bar",
        (es) => es.length,
      ),
      0,
    );
    await published.close();
    await page.bringToFront();
    await page.screenshot({
      path: process.cwd() + "/../../../../../tmp/wp-geometry-" + kind + ".png",
    });
  }
  async function resize(id, verify) {
    await select(id);
    const count = await history(),
      before = await model(),
      start = await rect(id);
    await page.keyboard.down("Alt");
    await drag("[data-wb-geometry-move-badge]", 11, 7);
    await page.keyboard.up("Alt");
    await settle();
    const moved = await rect(id);
    assert.ok(Math.abs(moved.x - start.x - 11) < 2);
    assert.ok(Math.abs(moved.y - start.y - 7) < 2);
    assert.equal(await history(), count + 1);
    await select(id);
    await page.keyboard.down("Alt");
    const handle = await point('[data-wb-geometry-handle="se"]');
    await page.mouse.move(handle.x, handle.y);
    await page.mouse.down();
    await page.mouse.move(handle.x + 18, handle.y + 12, { steps: 8 });
    const descendants = await frame().$eval(".sky-c-" + id, (e) =>
      Array.from(e.querySelectorAll("*"))
        .map((n) => {
          const r = n.getBoundingClientRect(),
            s = getComputedStyle(n);
          return {
            tag: n.tagName,
            class: n.className,
            x: r.x,
            y: r.y,
            w: r.width,
            h: r.height,
            overflow: s.overflow,
            visibility: s.visibility,
            display: s.display,
          };
        })
        .filter(
          (n) =>
            n.x < 0 || n.y < 0 || n.x + n.w > innerWidth || n.y + n.h > 1400,
        ),
    );
    await page.mouse.up();
    await page.keyboard.up("Alt");
    await settle();
    const end = await rect(id);
    assert.ok(
      Math.abs(end.width - moved.width - 18) < 2,
      JSON.stringify({
        id,
        moved,
        end,
        descendants,
        notice: await page.evaluate(() => window.__wb.notice),
        model: await model(),
      }),
    );
    assert.ok(
      Math.abs(end.height - moved.height - 12) < 2,
      JSON.stringify({
        id,
        moved,
        end,
        descendants,
        notice: await page.evaluate(() => window.__wb.notice),
        model: await model(),
      }),
    );
    assert.equal(await history(), count + 2);
    if (verify) await verify();
    const after = await model();
    await page.evaluate(() => window.__wb.undo());
    await settle();
    await page.evaluate(() => window.__wb.undo());
    await settle();
    assert.equal(await model(), before);
    await restored();
    await page.evaluate(() => window.__wb.redo());
    await settle();
    await page.evaluate(() => window.__wb.redo());
    await settle();
    assert.equal(await model(), after);
    await restored();
  }
  for (const outer of ["tabs", "accordion"])
    for (const inner of ["tabs", "accordion"]) {
      const kind = "gaps-nested-" + outer + "-" + inner;
      await load(kind);
      await nav("outer", 1);
      await nav("outer", 0);
      await nav("inner", 1);
      await nav("inner", 0);
      await transfer("a", "inner-one");
      await structure("inner");
      await structure("outer");
      await nav("inner", 1);
      await nav("inner", 0);
      await transfer("a", "out");
      await structure("inner");
      await transfer("inner", "out");
      await structure("outer");
      await nav("inner", 1);
      await nav("inner", 0);
      await transfer("inner", "outer-one");
      await structure("outer");
      await structure("inner");
      await savedPublished(kind, ["a", "outer", "inner"]);
      console.log("GAPS-NESTED-OK " + kind);
    }
  await load("gaps-oneopen");
  await frame().evaluate(() => {
    window.__oneOpenViolations = [];
    window.__oneOpenWatch = new MutationObserver(() => {
      const e = document.querySelector(".sky-c-outer");
      if (e && e.querySelectorAll(":scope > details[open]").length > 1)
        window.__oneOpenViolations.push(e.outerHTML);
    });
    window.__oneOpenWatch.observe(document.body, {
      attributes: true,
      subtree: true,
      childList: true,
      attributeFilter: ["open"],
    });
  });
  await nav("outer", 1, true);
  const openIds = () =>
    frame().$eval(".sky-c-outer", (el) =>
      Array.from(el.querySelectorAll(":scope > details[open]")).map(
        (e) =>
          e.querySelector(".sky-accordion-body > [data-sky-id]")?.dataset.skyId,
      ),
    );
  assert.deepEqual(await openIds(), ["outer-two"]);
  await transfer("outer-one", "out", false, async () =>
    assert.deepEqual(await openIds(), ["outer-two"]),
  );
  await structure("outer");
  await nav("outer", 0, true);
  await transfer("outer-one", "outer", true, async () => {
    assert.deepEqual(await openIds(), ["outer-two"]);
  });
  await structure("outer");
  assert.equal(
    await page.evaluate(
      () => window.__wb.findNode("outer").props.items.at(-1).open,
    ),
    true,
    "插入的真实结构条目必须默认展开",
  );
  assert.equal((await openIds()).length, 1);
  await nav("outer", 0, true);
  assert.equal((await openIds()).length, 1);
  await nav("outer", 1, true);
  assert.equal((await openIds()).length, 1);
  assert.deepEqual(
    await frame().evaluate(() => window.__oneOpenViolations || []),
    [],
  );
  await savedPublished("gaps-oneopen", ["outer"]);
  console.log("GAPS-ONEOPEN-OK");
  for (const kind of ["gaps-globalref", "gaps-globalref-missing"]) {
    await load(kind);
    if (kind === "gaps-globalref") {
      await click(".sky-c-a [data-next]");
      await frame().evaluate(() => {
        window.__refBefore = document.querySelector(
          ".sky-c-a [data-imgcarousel]",
        );
        window.__refIndex = document.querySelector(
          ".sky-c-a .sky-ifc-dot.is-active",
        ).dataset.goto;
      });
    }
    await resize(
      "a",
      kind === "gaps-globalref"
        ? async () =>
            assert.equal(
              await frame().evaluate(
                () =>
                  window.__refBefore ===
                    document.querySelector(".sky-c-a [data-imgcarousel]") &&
                  window.__refIndex ===
                    document.querySelector(".sky-c-a .sky-ifc-dot.is-active")
                      .dataset.goto,
              ),
              true,
            )
        : undefined,
    );
    if (kind === "gaps-globalref") {
      assert.equal(
        await frame().$eval(".sky-c-a", (e) => e.children.length),
        2,
      );
      const ids = await frame().$$eval(".sky-c-a [data-sky-id]", (es) =>
        es.map((e) => e.dataset.skyId),
      );
      assert.ok(ids.length >= 2);
      const before = await model(),
        count = await history();
      const innerPoint = await point(".sky-c-a .sky-heading-main,.sky-c-a h2");
      await page.mouse.move(innerPoint.x, innerPoint.y);
      await page.mouse.down();
      await page.mouse.move(innerPoint.x + 20, innerPoint.y + 10, { steps: 8 });
      await page.mouse.up();
      await page.mouse.click(innerPoint.x, innerPoint.y, { clickCount: 2 });
      assert.equal(
        await frame().$$eval(".sky-c-a [contenteditable]", (es) => es.length),
        0,
      );
      assert.equal(await model(), before);
      assert.equal(await history(), count);
      assert.equal(
        await page.evaluate(
          (ids) => ids.some((id) => window.__wb.findNode(id)),
          ids,
        ),
        false,
      );
      await frame().evaluate(() => {
        window.__refCarousel = document.querySelector(
          ".sky-c-a [data-imgcarousel]",
        );
      });
      const next = await frame().$(".sky-c-a [data-next]");
      assert.ok(next);
      const indexBefore = await frame().$eval(
        ".sky-c-a .sky-ifc-dot.is-active",
        (e) => e.dataset.goto,
      );
      await click(".sky-c-a [data-next]");
      assert.notEqual(
        await frame().$eval(
          ".sky-c-a .sky-ifc-dot.is-active",
          (e) => e.dataset.goto,
        ),
        indexBefore,
      );
      assert.equal(await model(), before);
      assert.equal(await history(), count);
      assert.equal(
        await frame().evaluate(
          () =>
            document.querySelector(".sky-c-a [data-imgcarousel]") ===
            window.__refCarousel,
        ),
        true,
      );
    } else
      assert.equal(
        await frame().$eval(".sky-c-a", (e) => !!e.dataset.skyDegrade),
        true,
      );
    await savedPublished(kind, ["a"]);
    console.log("GAPS-REFERENCE-OK " + kind);
  }
  for (const typ of [
    "image",
    "video",
    "button",
    "icon",
    "spacer",
    "divider",
    "shapedivider",
  ]) {
    const kind = "gaps-special-" + typ;
    await load(kind);
    await resize("a");
    if (typ === "image" || typ === "video")
      assert.equal(
        await frame().$eval(".sky-c-a", (e) => {
          const r = e.getBoundingClientRect(),
            m = e.querySelector("img,video").getBoundingClientRect(),
            c =
              e.querySelector("figcaption")?.getBoundingClientRect().height ||
              0;
          return (
            Math.abs(r.width - m.width) < 2 &&
            Math.abs(r.height - m.height - c) < 2
          );
        }),
        true,
      );
    await savedPublished(kind, ["a"]);
    console.log("GAPS-SPECIAL-OK " + typ);
  }
  for (const row of ["top", "middle", "bottom"])
    for (const col of ["left", "center", "right"]) {
      const kind = "gaps-heading-" + row + "-" + col;
      await load(kind);
      await resize("a");
      assert.equal(
        await frame().$eval(".sky-c-a", (e) => {
          const r = e.getBoundingClientRect();
          return [
            ...e.querySelectorAll(".sky-heading-main,.sky-heading-sub"),
          ].every((x) => {
            const q = x.getBoundingClientRect();
            return (
              q.left >= r.left - 1 &&
              q.top >= r.top - 1 &&
              q.right <= r.right + 1 &&
              q.bottom <= r.bottom + 1
            );
          });
        }),
        true,
      );
      await savedPublished(kind, ["a"]);
      console.log("GAPS-HEADING-OK " + kind);
    }
  await load("gaps-slot");
  const before = await model(),
    count = await history();
  const slot = await frame().$("[data-sky-slot=header]");
  assert.ok(slot);
  await page.evaluate(() => {
    window.__slotMessages = [];
    window.addEventListener("message", (e) => {
      if (
        e.origin === location.origin &&
        e.source === document.querySelector("#wb-canvas").contentWindow &&
        e.data?.type === "wb-slot-select"
      )
        window.__slotMessages.push(e.data);
    });
  });
  await click("[data-sky-slot=header]");
  await page.waitForFunction(() => window.__slotMessages.length > 0);
  assert.deepEqual(await page.evaluate(() => window.__slotMessages[0]), {
    type: "wb-slot-select",
    slot: "header",
    ref: "geometry-shared",
    refKind: "block",
    id: "slot",
  });
  const b = await slot.boundingBox();
  await page.mouse.move(b.x + 20, b.y + 20);
  await page.mouse.down();
  await page.mouse.move(b.x + 70, b.y + 40, { steps: 8 });
  await page.mouse.up();
  await page.mouse.click(b.x + 20, b.y + 20, { clickCount: 2 });
  assert.equal(await model(), before);
  assert.equal(await history(), count);
  assert.equal(
    await page.$eval(
      "[data-wb-geometry-toolbar]",
      (e) => getComputedStyle(e).display === "none",
    ),
    true,
  );
  assert.equal(
    await frame().$$eval("[contenteditable=plaintext-only]", (es) => es.length),
    0,
  );
  await savedPublished("gaps-slot", ["a"]);
  console.log("GAPS-SLOT-OK");
};
