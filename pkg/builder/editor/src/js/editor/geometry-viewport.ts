// 画布舞台视口：两侧拖拽拉宽手柄、实时宽度/断点提示与 50%~150% 预览缩放。
// 缩放只作用于外层预览容器，不改 iframe 内部坐标系与几何换算。
import type { EditorInstance } from "./instance.ts";
import { wbText, wbFormat } from "./i18n.js";
import { onCanvasMessage, postToCanvas } from "./bridge-channel.js";

// 父页画布外侧留白里的 18px 标尺与角块。几何控制器运行在沙箱画布 iframe（不透明源）内，
// 不能操作父页 DOM：父页订阅桥的 wb-ruler-state（已过来源 / 信封 / 令牌校验）渲染刻度，
// 拖参考线经既有 wb-geometry-command 回传，不进入页面文档、不覆盖画布内容。
interface RulerState {
    visible: boolean;
    enabled: boolean;
    step: number;
    scrollX: number;
    scrollY: number;
    width: number;
    height: number;
}

let installed = false;

function readState(raw: Record<string, unknown>): RulerState | null {
    const num = (value: unknown, fallback: number): number => {
        const n = Number(value);
        return Number.isFinite(n) ? n : fallback;
    };
    const width = num(raw.width, 0);
    const height = num(raw.height, 0);
    if (width <= 0 || height <= 0) return null;
    return {
        visible: raw.visible === true,
        enabled: raw.enabled !== false,
        step: Math.max(1, Math.min(200, Math.round(num(raw.step, 10)))),
        scrollX: num(raw.scrollX, 0),
        scrollY: num(raw.scrollY, 0),
        width,
        height,
    };
}

function drawTicks(
    r: HTMLElement,
    axis: "x" | "y",
    step: number,
    scroll: number,
    size: number,
    scale: number,
): void {
    const safeStep = Math.max(1, Math.round(step));
    const majorEvery = safeStep * 10;
    const mediumEvery = safeStep * 5;
    const key = scroll + ":" + size + ":" + scale + ":" + safeStep;
    if (r.dataset.origin === key) return;
    r.dataset.origin = key;
    const fragment = document.createDocumentFragment();
    const first = Math.floor(scroll / safeStep) * safeStep;
    for (let value = first, count = 0; value <= scroll + size && count < 1200; value += safeStep, count++) {
        const tick = document.createElement("span");
        const major = value % majorEvery === 0;
        const medium = value % mediumEvery === 0;
        const position = (value - scroll) * scale;
        tick.dataset.wbRulerTick = String(value);
        tick.style.cssText = "position:absolute;pointer-events:none;box-sizing:border-box;";
        if (axis === "x") {
            tick.style.cssText +=
                "left:" + position + "px;bottom:0;height:" +
                (major ? 10 : medium ? 7 : 4) +
                "px;border-left:1px solid var(--sky-c-text-mute);";
        } else {
            tick.style.cssText +=
                "top:" + position + "px;right:0;width:" +
                (major ? 10 : medium ? 7 : 4) +
                "px;border-top:1px solid var(--sky-c-text-mute);";
        }
        if (major) {
            const label = document.createElement("span");
            label.textContent = String(value);
            label.style.cssText =
                "position:absolute;pointer-events:none;" +
                (axis === "x"
                    ? "left:2px;top:-8px;"
                    : "left:-7px;top:2px;writing-mode:vertical-rl;");
            tick.append(label);
        }
        fragment.append(tick);
    }
    r.replaceChildren(fragment);
}

export function installGeometryRuler(): void {
    if (installed || typeof document === "undefined") return;
    const wrap = document.querySelector<HTMLElement>(".wb-canvas-wrap");
    const canvas = document.getElementById("wb-canvas") as HTMLIFrameElement | null;
    if (!wrap || !canvas) return;
    installed = true;
    if (window.getComputedStyle(wrap).position === "static") wrap.style.position = "relative";

    const host = document.createElement("div");
    host.dataset.wbRulerHost = "";
    host.style.cssText =
        "position:absolute;left:0;top:0;width:100%;height:100%;pointer-events:none;z-index:4;";
    const makeRuler = (axis: "x" | "y"): HTMLDivElement => {
        const r = document.createElement("div");
        r.dataset.wbRuler = axis;
        r.hidden = true;
        r.style.cssText =
            "position:absolute;pointer-events:auto;background:var(--sky-c-bg-hover);color:var(--sky-c-text-secondary);touch-action:none;font:9px monospace;box-sizing:border-box;overflow:hidden;" +
            (axis === "x" ? "border-bottom:1px solid var(--sky-c-border-strong);" : "border-right:1px solid var(--sky-c-border-strong);");
        r.setAttribute(
            "aria-label",
            axis === "x"
                ? wbText("wbGeo058", "水平标尺，拖出水平参考线")
                : wbText("wbGeo059", "垂直标尺，拖出垂直参考线"),
        );
        return r;
    };
    const rulerX = makeRuler("x");
    const rulerY = makeRuler("y");
    const rulerCorner = document.createElement("div");
    rulerCorner.dataset.wbRulerCorner = "";
    rulerCorner.hidden = true;
    rulerCorner.style.cssText =
        "position:absolute;width:18px;height:18px;background:var(--sky-c-bg-hover);border-right:1px solid var(--sky-c-border-strong);border-bottom:1px solid var(--sky-c-border-strong);box-sizing:border-box;pointer-events:none;";
    host.append(rulerX, rulerY, rulerCorner);
    wrap.append(host);

    let state: RulerState | null = null;

    const localPoint = (ev: { clientX: number; clientY: number }): { x: number; y: number } => {
        const rect = canvas.getBoundingClientRect();
        const width = state && state.width > 0 ? state.width : canvas.clientWidth || 1;
        const height = state && state.height > 0 ? state.height : canvas.clientHeight || 1;
        return {
            x: (ev.clientX - rect.left) / (rect.width / width || 1),
            y: (ev.clientY - rect.top) / (rect.height / height || 1),
        };
    };
    const sendDrag = (
        phase: "start" | "move" | "end" | "cancel",
        axis: "x" | "y",
        ev: { clientX: number; clientY: number },
    ): void => {
        const point = localPoint(ev);
        postToCanvas("wb-geometry-command", {
            op: "ruler-drag",
            value: { phase, axis, x: point.x, y: point.y },
        });
    };
    const bindRuler = (r: HTMLElement, axis: "x" | "y"): void => {
        r.addEventListener("pointerdown", (ev: PointerEvent) => {
            if (ev.button !== 0 || !state || !state.visible) return;
            ev.preventDefault();
            ev.stopPropagation();
            const pointerId = ev.pointerId;
            try {
                r.setPointerCapture(pointerId);
            } catch {
                /* 无指针捕获环境按普通移动 */
            }
            sendDrag("start", axis, ev);
            const finish = (phase: "end" | "cancel", e?: PointerEvent): void => {
                window.removeEventListener("pointermove", move, true);
                window.removeEventListener("pointerup", up, true);
                window.removeEventListener("pointercancel", cancel, true);
                window.removeEventListener("keydown", key, true);
                if (r.hasPointerCapture(pointerId)) {
                    try {
                        r.releasePointerCapture(pointerId);
                    } catch {
                        /* 已释放 */
                    }
                }
                sendDrag(phase, axis, e || ev);
            };
            const move = (e: PointerEvent): void => {
                if (e.pointerId === pointerId) sendDrag("move", axis, e);
            };
            const up = (e: PointerEvent): void => {
                if (e.pointerId === pointerId) finish("end", e);
            };
            const cancel = (e: PointerEvent): void => {
                if (e.pointerId === pointerId) finish("cancel", e);
            };
            const key = (e: KeyboardEvent): void => {
                if (e.key === "Escape") {
                    e.preventDefault();
                    finish("cancel", ev);
                }
            };
            window.addEventListener("pointermove", move, true);
            window.addEventListener("pointerup", up, true);
            window.addEventListener("pointercancel", cancel, true);
            window.addEventListener("keydown", key, true);
        });
    };
    bindRuler(rulerX, "y");
    bindRuler(rulerY, "x");

    const render = (): void => {
        if (!state) return;
        const visible = state.visible && !document.querySelector(".wb-main.is-immersive");
        rulerX.hidden = rulerY.hidden = rulerCorner.hidden = !visible;
        wrap.classList.toggle("is-ruler-hidden", !visible);
        const toggle = document.getElementById("wb-ruler-toggle");
        if (toggle) {
            toggle.setAttribute("aria-pressed", String(state.enabled));
            const label = state.enabled
                ? wbText("wbGeo060", "隐藏刻度线")
                : wbText("wbGeo061", "显示刻度线");
            toggle.setAttribute("aria-label", label);
            toggle.title = label;
        }
        const stepWrap = document.getElementById("wb-ruler-step-wrap");
        if (stepWrap) stepWrap.hidden = !state.enabled || !state.visible;
        const wrapRect = wrap.getBoundingClientRect();
        const rect = canvas.getBoundingClientRect();
        const originX = rect.left - wrapRect.left - wrap.clientLeft + wrap.scrollLeft;
        const originY = rect.top - wrapRect.top - wrap.clientTop + wrap.scrollTop;
        rulerX.style.left = originX + "px";
        rulerX.style.top = originY - 18 + "px";
        rulerX.style.width = rect.width + "px";
        rulerX.style.height = "18px";
        rulerY.style.left = originX - 18 + "px";
        rulerY.style.top = originY + "px";
        rulerY.style.height = rect.height + "px";
        rulerY.style.width = "18px";
        rulerCorner.style.left = originX - 18 + "px";
        rulerCorner.style.top = originY - 18 + "px";
        if (!visible) return;
        const scaleX = rect.width / (state.width || 1) || 1;
        const scaleY = rect.height / (state.height || 1) || 1;
        drawTicks(rulerX, "x", state.step, state.scrollX, state.width, scaleX);
        drawTicks(rulerY, "y", state.step, state.scrollY, state.height, scaleY);
    };

    onCanvasMessage((d) => {
        if (d.type !== "wb-ruler-state") return;
        const next = readState(d as unknown as Record<string, unknown>);
        if (!next) return;
        state = next;
        render();
    });
    window.addEventListener("resize", render);
    window.addEventListener("wb-canvas-zoom", render);
    wrap.addEventListener("scroll", render, { passive: true });
    canvas.addEventListener("load", render);
    if (typeof ResizeObserver !== "undefined") {
        const observer = new ResizeObserver(() => render());
        observer.observe(canvas);
        observer.observe(wrap);
    }
    const main = wrap.closest(".wb-main");
    if (main && typeof MutationObserver !== "undefined") {
        new MutationObserver(() => render()).observe(main, {
            attributes: true,
            attributeFilter: ["class"],
        });
    }
}

// 与 core/css.go 中的 @media 一致。设备按钮是作者选择的编辑端，断点则取决于 iframe 的实际宽度。
export function canvasBreakpoint(width: number): 'desktop' | 'tablet' | 'mobile' {
    return width <= 767 ? 'mobile' : width <= 1024 ? 'tablet' : 'desktop';
}

export function updateColumnBreakpoint(width: number): void {
    if (!width) return;
    const panel = document.getElementById('inspector-panel');
    if (!panel) return;
    const device = canvasBreakpoint(width);
    for (const input of panel.querySelectorAll<HTMLInputElement>('[data-wb-column-device]')) {
        if (input.dataset.wbColumnDevice === device) input.setAttribute('aria-current', 'true');
        else input.removeAttribute('aria-current');
    }
    const group = panel.querySelector<HTMLElement>('[data-wb-section=feedColumns]');
    const badge = group?.querySelector<HTMLElement>('summary .wb-source-summary');
    const count = group?.querySelector<HTMLInputElement>('[data-wb-column-device=desktop]');
    if (!badge || !count) return;
    const name = device === 'mobile' ? wbText('wbCtl011','手机') :
        device === 'tablet' ? wbText('wbCtl010','平板') : wbText('wbCtl009','桌面');
    badge.textContent = count.closest('[data-wb-per-view]')
        ? wbFormat(wbText('wbFeedDeskHint','仅桌面 · {min}–{max}'), {min:count.min, max:count.max})
        : wbFormat(wbText('wbFeedColHint','{width}px 按{device}预览 · {min}–{max}'), {width, device:name, min:count.min, max:count.max});
}

export function installStageViewport(self: EditorInstance): void {
  const wrap = document.querySelector<HTMLElement>(".wb-canvas-wrap");
  const frame = document.getElementById("wb-canvas-frame") as HTMLElement | null;
  const shell = frame?.closest<HTMLElement>("[data-wb-viewport-shell]");
  if (!wrap || !frame || !shell || shell.querySelector("[data-wb-width-handle]")) return;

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
  // 移动已加载的 iframe 会重新请求预览并丢失桥接状态。
  shell.prepend(leftHandle);
  shell.append(rightHandle);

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
    b.className = "wb-btn wb-btn-sm wb-btn-secondary";
  });
  zoomBox.append(zoomOut, zoomLabel, zoomIn, zoomReset);
  if (tools) {
    tools.insertBefore(info, tools.firstChild);
    tools.insertBefore(zoomBox, info.nextSibling);
  } else {
    wrap.parentElement?.append(info, zoomBox);
  }

  let zoom = 1;
  const currentWidth = (): number => {
    const raw = parseFloat(frame.style.width || "");
    if (Number.isFinite(raw) && raw > 0) return Math.round(raw);
    const rect = frame.getBoundingClientRect();
    return Math.round(rect.width / zoom) || frame.clientWidth || 0;
  };
  const updateInfo = (): void => {
    const width = document.getElementById('wb-canvas')?.clientWidth || currentWidth();
    const device = canvasBreakpoint(width);
    const bp = device === 'mobile' ? wbText('wbGeo090', '手机断点') :
        device === 'tablet' ? wbText('wbGeo091', '平板断点') : wbText('wbGeo092', '桌面断点');
    info.textContent = width ? wbFormat(wbText('wbGeo093', '宽 {width} px · {bp}'), {width,bp}) : "";
    updateColumnBreakpoint(width);
  };
  const applyZoom = (): void => {
    zoomLabel.textContent = Math.round(zoom * 100) + "%";
    frame.style.transformOrigin = "top center";
    frame.style.transform = zoom === 1 ? "" : "scale(" + zoom + ")";
    // 标尺在父页外侧留白渲染，缩放后需要重新贴合 iframe 的可见矩形。
    window.dispatchEvent(new CustomEvent("wb-canvas-zoom"));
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
