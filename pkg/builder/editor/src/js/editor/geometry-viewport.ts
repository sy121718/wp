// 画布舞台视口：两侧拖拽拉宽手柄、实时宽度/断点提示与 50%~150% 预览缩放。
// 缩放只作用于外层预览容器，不改 iframe 内部坐标系与几何换算。
import type { EditorInstance } from "./instance.ts";
import { wbText, wbFormat } from "./i18n.js";

export function installStageViewport(self: EditorInstance): void {
  const wrap = document.querySelector<HTMLElement>(".wb-canvas-wrap");
  const frame = document.getElementById("wb-canvas-frame") as HTMLElement | null;
  if (!wrap || !frame || wrap.querySelector("[data-wb-viewport-shell]")) return;

  const shell = document.createElement("div");
  shell.dataset.wbViewportShell = "";
  shell.style.cssText =
    "position:relative;display:flex;align-items:center;justify-content:center;flex:0 0 auto;width:100%;height:100%;min-width:0;min-height:0;padding:0 12px;box-sizing:border-box;";
  frame.parentNode!.insertBefore(shell, frame);

  const makeHandle = (side: "left" | "right"): HTMLButtonElement => {
    const handle = document.createElement("button");
    handle.type = "button";
    handle.dataset.wbWidthHandle = side;
    handle.setAttribute("aria-label", side === "left" ? wbText('wbGeo083', '拖拽调整画布宽度（左侧）') : wbText('wbGeo084', '拖拽调整画布宽度（右侧）'));
    handle.title = wbText('wbGeo085', '拖拽调整画布宽度');
    handle.style.cssText =
      "position:absolute;top:50%;transform:translateY(-50%);z-index:2;width:10px;height:88px;padding:0;border:0;border-radius:6px;background:var(--sky-c-border,#cbd5e1);opacity:.75;cursor:ew-resize;touch-action:none;";
    if (side === "left") handle.style.left = "1px";
    else handle.style.right = "1px";
    return handle;
  };
  const leftHandle = makeHandle("left");
  const rightHandle = makeHandle("right");
  shell.append(leftHandle, frame, rightHandle);

  const tools = document.querySelector<HTMLElement>(".wb-canvas-tools");
  const info = document.createElement("span");
  info.dataset.wbViewportWidth = "";
  info.style.cssText = "font-variant-numeric:tabular-nums;white-space:nowrap;";
  const zoomBox = document.createElement("span");
  zoomBox.dataset.wbCanvasZoom = "";
  zoomBox.style.cssText = "display:inline-flex;align-items:center;gap:2px;white-space:nowrap;";
  const zoomOut = document.createElement("button");
  zoomOut.type = "button";
  zoomOut.textContent = "−";
  zoomOut.title = wbText('wbGeo086', '缩小预览');
  zoomOut.setAttribute("aria-label", wbText('wbGeo086', '缩小预览'));
  const zoomLabel = document.createElement("output");
  zoomLabel.textContent = "100%";
  zoomLabel.style.cssText = "min-width:44px;text-align:center;font-variant-numeric:tabular-nums;";
  const zoomIn = document.createElement("button");
  zoomIn.type = "button";
  zoomIn.textContent = "+";
  zoomIn.title = wbText('wbGeo087', '放大预览');
  zoomIn.setAttribute("aria-label", wbText('wbGeo087', '放大预览'));
  const zoomReset = document.createElement("button");
  zoomReset.type = "button";
  zoomReset.textContent = wbText('wbGeo088', '重置');
  zoomReset.title = wbText('wbGeo089', '重置画布缩放');
  zoomReset.setAttribute("aria-label", wbText('wbGeo089', '重置画布缩放'));
  [zoomOut, zoomIn, zoomReset].forEach((b) => {
    b.style.cssText = "border:1px solid var(--sky-c-border);background:var(--sky-c-surface);color:inherit;border-radius:4px;padding:2px 6px;cursor:pointer;font:inherit;";
  });
  zoomBox.append(zoomOut, zoomLabel, zoomIn, zoomReset);
  if (tools) {
    tools.insertBefore(info, tools.firstChild);
    tools.insertBefore(zoomBox, info.nextSibling);
  } else {
    wrap.parentElement?.append(info, zoomBox);
  }

  let zoom = 1;
  const breakpointOf = (width: number): string => {
    if (width <= 480) return wbText('wbGeo090', '手机断点');
    if (width <= 991) return wbText('wbGeo091', '平板断点');
    return wbText('wbGeo092', '桌面断点');
  };
  const currentWidth = (): number => {
    const raw = parseFloat(frame.style.width || "");
    if (Number.isFinite(raw) && raw > 0) return Math.round(raw);
    const rect = frame.getBoundingClientRect();
    return Math.round(rect.width / zoom) || frame.clientWidth || 0;
  };
  const updateInfo = (): void => {
    const width = currentWidth();
    info.textContent = width ? wbFormat(wbText('wbGeo093', '宽 {width} px · {bp}'), { width: width, bp: breakpointOf(width) }) : "";
  };
  const applyZoom = (): void => {
    zoomLabel.textContent = Math.round(zoom * 100) + "%";
    frame.style.transformOrigin = "top center";
    frame.style.transform = zoom === 1 ? "" : "scale(" + zoom + ")";
  };
  const setZoom = (next: number): void => {
    zoom = Math.max(0.5, Math.min(1.5, Math.round(next * 100) / 100));
    applyZoom();
    updateInfo();
  };
  zoomOut.addEventListener("click", () => setZoom(zoom - 0.1));
  zoomIn.addEventListener("click", () => setZoom(zoom + 0.1));
  zoomReset.addEventListener("click", () => setZoom(1));

  const beginResize = (handle: HTMLButtonElement, side: "left" | "right"): void => {
    handle.addEventListener("pointerdown", (event: PointerEvent) => {
      if (event.button !== 0) return;
      event.preventDefault();
      event.stopPropagation();
      handle.setPointerCapture(event.pointerId);
      const startX = event.clientX;
      const startWidth = currentWidth();
      const maxWidth = Math.max(320, wrap.clientWidth - 72);
      const move = (ev: PointerEvent): void => {
        if (ev.pointerId !== event.pointerId) return;
        const dx = ev.clientX - startX;
        const next = Math.max(320, Math.min(maxWidth, startWidth + (side === "left" ? -dx : dx) * 2));
        frame.style.width = Math.round(next) + "px";
        updateInfo();
      };
      const end = (ev: PointerEvent): void => {
        if (ev.pointerId !== event.pointerId) return;
        handle.removeEventListener("pointermove", move);
        handle.removeEventListener("pointerup", end);
        handle.removeEventListener("pointercancel", end);
        if (handle.hasPointerCapture(ev.pointerId)) handle.releasePointerCapture(ev.pointerId);
        updateInfo();
      };
      handle.addEventListener("pointermove", move);
      handle.addEventListener("pointerup", end);
      handle.addEventListener("pointercancel", end);
    });
  };
  beginResize(leftHandle, "left");
  beginResize(rightHandle, "right");

  if (typeof ResizeObserver !== "undefined") {
    const observer = new ResizeObserver(() => updateInfo());
    observer.observe(frame);
  }
  window.addEventListener("resize", updateInfo);
  applyZoom();
  updateInfo();
  void self;
}
