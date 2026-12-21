// 几何手柄渲染：只负责创建、定位与触屏热区，不参与拖拽算法。
import { handlePosition } from "./geometry-chrome.js";
import type { Handle, Rect } from "./geometry.js";
import { wbText, wbFormat } from "./i18n.js";

export const RESIZE_HANDLES: Handle[] = ["nw", "n", "ne", "e", "se", "s", "sw", "w"];

export interface HandleLayer {
  update(rect: Rect): void;
  setCoarse(coarse: boolean): void;
}

export function createHandleLayer(
  doc: Document,
  overlay: HTMLElement,
  onBegin: (e: PointerEvent, handle: Handle) => void,
  signal: AbortSignal,
): HandleLayer {
  let coarse = false;
  let last: Rect | null = null;
  const buttons = new Map<Handle, HTMLButtonElement>();

  const update = (rect: Rect): void => {
    last = rect;
    const base = coarse ? 22 : 14;
    for (const h of RESIZE_HANDLES) {
      const button = buttons.get(h);
      if (!button) continue;
      const p = handlePosition(h, rect.width, rect.height, Math.min(base, rect.width / 4, rect.height / 4));
      const hit = coarse ? 22 : Math.max(8, p.size);
      const extra = Math.max(0, hit - p.size);
      button.style.left = p.x - (h.includes("w") ? extra : h.includes("e") ? 0 : extra / 2) + "px";
      button.style.top = p.y - (h.includes("n") ? extra : h.includes("s") ? 0 : extra / 2) + "px";
      button.style.width = hit + "px";
      button.style.height = hit + "px";
    }
  };

  for (const h of RESIZE_HANDLES) {
    const handle = doc.createElement("button");
    handle.type = "button";
    handle.dataset.wbGeometryHandle = h;
    handle.setAttribute("aria-label", wbFormat(wbText('wbGeo064', '缩放 {h}'), { h: h }));
    handle.style.cssText =
      "position:absolute;padding:0;border:1px solid var(--wb-line,#08633e);border-radius:2px;background:var(--wb-surface,#fff);pointer-events:auto;touch-action:none;box-sizing:border-box;";
    handle.style.cursor = h + "-resize";
    handle.style.zIndex = h.length === 2 ? "2" : "1";
    handle.addEventListener("pointerdown", (e) => onBegin(e, h), { signal });
    overlay.append(handle);
    buttons.set(h, handle);
  }

  return {
    update,
    setCoarse(next: boolean) {
      coarse = next;
      if (last) update(last);
    },
  };
}
