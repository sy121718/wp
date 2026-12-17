// 几何局部预览接管：只替换变化节点 DOM/样式，不重载 iframe。
import type { EditorInstance } from "./instance.ts";
import type { ComponentNode } from "./contracts.ts";
import { wbText, wbFormat } from "./i18n.js";

export const provisional = new WeakMap<HTMLElement, string | null>();

/** 几何改变立即编译；只由匹配的文档、设备和请求序号接管最终预览。 */
export function presentGeometry(
  self: EditorInstance,
  frame: HTMLIFrameElement,
): void {
  const model = self.doc,
    device = self.device,
    seq = ++self._patchSeq,
    oldDoc = frame.contentDocument,
    fingerprint = JSON.stringify(self.doc);
  if (self._canvasTimer) {
    clearTimeout(self._canvasTimer);
    self._canvasTimer = undefined;
  }
  self._geometryPendingPatch = seq;
  const started = performance.now();
  self
    .fetchCanvasHTML()
    .then((html) => {
      if (
        self.doc !== model ||
        JSON.stringify(self.doc) !== fingerprint ||
        self.device !== device ||
        self._patchSeq !== seq ||
        frame.contentDocument !== oldDoc ||
        !oldDoc
      )
        return;
      const compiled = new DOMParser().parseFromString(html, "text/html");
      const nodes: ComponentNode[] = [];
      const collect = (list: ComponentNode[]) => {
        for (const n of list) {
          nodes.push(n);
          collect(n.children || []);
        }
      };
      collect(model.root);
      const live = new Map<string, HTMLElement>();
      for (const n of nodes) {
        const el = oldDoc.querySelector<HTMLElement>(".sky-c-" + n.id);
        if (!el || !compiled.querySelector(".sky-c-" + n.id))
          throw Error(wbFormat(wbText('wbGeo081', '几何预览缺少组件根:{id}'), { id: n.id }));
        live.set(n.id, el);
      }
      // 结构变化只重建导航与包装；子组件根始终复用，保留增强实例和事件。
      for (const n of nodes) {
        if (n.type !== "core.tabs" && n.type !== "core.accordion") continue;
        const el = live.get(n.id)!;
        const tabs = n.type === "core.tabs";
        const wrappers = Array.from(
          el.querySelectorAll<HTMLElement>(
            tabs ? ":scope > .sky-tab-panel" : ":scope > .sky-accordion-item",
          ),
        );
        const ids = wrappers.map(
          (wrapper) =>
            wrapper.querySelector<HTMLElement>("[data-sky-id]")?.dataset
              .skyId || "",
        );
        const children = n.children || [];
        if (
          JSON.stringify(ids) ===
          JSON.stringify(children.map((child) => child.id))
        )
          continue;
        const active = new Set(
          ids.filter((_, index) =>
            tabs
              ? !!el.querySelectorAll<HTMLInputElement>(
                  ":scope > .sky-tabs-nav > input",
                )[index]?.checked
              : wrappers[index].hasAttribute("open"),
          ),
        );
        const shell = compiled
          .querySelector(".sky-c-" + n.id)!
          .cloneNode(true) as HTMLElement;
        for (const child of children) {
          const placeholder = shell.querySelector(".sky-c-" + child.id);
          if (!placeholder) throw Error(wbFormat(wbText('wbGeo082', '几何预览缺少结构槽位:{id}'), { id: child.id }));
          placeholder.replaceWith(live.get(child.id)!);
        }
        el.replaceChildren(...Array.from(shell.childNodes));
        if (tabs) {
          const radios = Array.from(
            el.querySelectorAll<HTMLInputElement>(
              ":scope > .sky-tabs-nav > input",
            ),
          );
          const selected = children.findIndex((child) => active.has(child.id));
          radios.forEach((radio, index) => {
            radio.checked = index === (selected < 0 ? 0 : selected);
          });
        } else {
          const details = el.querySelectorAll<HTMLDetailsElement>(
            ":scope > .sky-accordion-item",
          );
          children.forEach((child, index) => {
            if (ids.includes(child.id))
              details[index].open = active.has(child.id);
          });
        }
      }
      // 编译树中的包装槽位决定挂载位置，只迁移原有节点，保留增强状态。
      for (const n of nodes) {
        const next = compiled.querySelector(".sky-c-" + n.id)!;
        const el = live.get(n.id)!;
        let ancestor = next.parentElement;
        const path: number[] = [];
        while (
          ancestor &&
          !Array.from(ancestor.classList).some((c) => c.startsWith("sky-c-"))
        ) {
          path.unshift(
            Array.from(ancestor.parentElement?.children || []).indexOf(
              ancestor,
            ),
          );
          ancestor = ancestor.parentElement;
        }
        if (ancestor) {
          const id = Array.from(ancestor.classList)
            .find((c) => c.startsWith("sky-c-"))!
            .slice(6);
          let target: Element | undefined = live.get(id);
          for (const index of path) target = target?.children[index];
          if (target && el.parentElement !== target) target.append(el);
        }
      }
      const style = compiled.querySelector("style");
      if (style) {
        let css = oldDoc.getElementById("wb-live-css");
        if (!css) {
          css = oldDoc.createElement("style");
          css.id = "wb-live-css";
          oldDoc.head.append(css);
        }
        css.textContent = style.textContent;
      }
      for (const el of live.values()) {
        if (provisional.has(el)) {
          const original = provisional.get(el);
          if (original === null) el.removeAttribute("style");
          else if (original !== undefined) el.style.cssText = original;
          provisional.delete(el);
        }
      }
      frame.dataset.geometryDocument = JSON.stringify(model);
      self._geometryPendingPatch = undefined;
      frame.contentWindow?.postMessage(
        { type: "wb-editor-refresh" },
        location.origin,
      );
      self.syncCanvasState();
      self.markTreeSelection();
      (frame as HTMLIFrameElement & { __wbGeometryController?: { refresh(): void } }).__wbGeometryController?.refresh();
      frame.dataset.geometryTiming = JSON.stringify({
        request: started,
        response: performance.now(),
        present: performance.now(),
      });
    })
    .catch((error) => {
      if (self._patchSeq === seq) {
        frame.dataset.geometryPresentError =
          error instanceof Error ? error.message : String(error);
        self._geometryPendingPatch = undefined;
        self.flushCanvas();
      }
    });
}
