export interface VisibleRect {
  left: number;
  top: number;
  right: number;
  bottom: number;
}
interface Clip {
  rect: VisibleRect;
  x: boolean;
  y: boolean;
}
export function clipRect(rect: VisibleRect, clips: Clip[]): VisibleRect | null {
  const r = {
    left: rect.left,
    top: rect.top,
    right: rect.right,
    bottom: rect.bottom,
  };
  for (const clip of clips) {
    if (clip.x) {
      r.left = Math.max(r.left, clip.rect.left);
      r.right = Math.min(r.right, clip.rect.right);
    }
    if (clip.y) {
      r.top = Math.max(r.top, clip.rect.top);
      r.bottom = Math.min(r.bottom, clip.rect.bottom);
    }
    if (r.right <= r.left || r.bottom <= r.top) return null;
  }
  return r.right > r.left && r.bottom > r.top ? r : null;
}
export function clientRect(el: HTMLElement): VisibleRect {
  const r = el.getBoundingClientRect();
  const sx = el.offsetWidth ? r.width / el.offsetWidth : 1,
    sy = el.offsetHeight ? r.height / el.offsetHeight : 1;
  const left = r.left + el.clientLeft * sx,
    top = r.top + el.clientTop * sy;
  return {
    left,
    top,
    right: left + el.clientWidth * sx,
    bottom: top + el.clientHeight * sy,
  };
}
export function visibleRect(
  el: Element,
  rect: VisibleRect = el.getBoundingClientRect(),
  text = false,
): VisibleRect | null {
  const win = el.ownerDocument.defaultView!;
  // visibility 可由子孙覆盖；display 和 opacity 则始终作用于整棵子树。
  if (win.getComputedStyle(el).visibility !== "visible") return null;
  const clips: Clip[] = [];
  for (
    let ancestor: Element | null = el;
    ancestor;
    ancestor = ancestor.parentElement
  ) {
    const style = win.getComputedStyle(ancestor);
    if (style.display === "none" || Number(style.opacity) === 0) return null;
    const clipsBox =
      style.display !== "contents" &&
      (style.display !== "inline" ||
        /^(IMG|VIDEO|IFRAME|CANVAS|OBJECT|EMBED|INPUT|TEXTAREA|SELECT)$/.test(
          ancestor.tagName,
        ));
    if ((text || ancestor !== el) && clipsBox) {
      const x = /^(hidden|clip|auto|scroll)$/.test(style.overflowX),
        y = /^(hidden|clip|auto|scroll)$/.test(style.overflowY);
      if (x || y)
        clips.push({ rect: clientRect(ancestor as HTMLElement), x, y });
    }
  }
  return clipRect(rect, clips);
}
export function rectOverflow(
  rect: VisibleRect | null,
  width: number,
  height: number,
  scrollY = 0,
): number[] {
  return rect
    ? [
        Math.max(0, -rect.left),
        Math.max(0, -rect.top - scrollY),
        Math.max(0, rect.right - width),
        Math.max(0, rect.bottom + scrollY - height),
      ]
    : [0, 0, 0, 0];
}
export function visibleOverflow(
  root: Element,
  width: number,
  height: number,
  scrollY = 0,
): number[] {
  let result = rectOverflow(
    root.getBoundingClientRect(),
    width,
    height,
    scrollY,
  );
  const merge = (rect: VisibleRect | null) => {
    const overflow = rectOverflow(rect, width, height, scrollY);
    result = result.map((n, i) => Math.max(n, overflow[i]));
  };
  for (const el of [root, ...Array.from(root.querySelectorAll("*"))]) {
    if (
      el.closest(
        ".sky-lightbox,svg,.sky-bg-layer,.sky-shape,[data-wb-geometry]",
      )
    )
      continue;
    if (el !== root) merge(visibleRect(el));
    for (const text of Array.from(el.childNodes)) {
      if (text.nodeType !== 3 || !text.textContent?.trim()) continue;
      const range = root.ownerDocument.createRange();
      range.selectNodeContents(text);
      for (const rect of Array.from(range.getClientRects()))
        merge(visibleRect(el, rect, true));
    }
  }
  return result;
}
