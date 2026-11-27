// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function clipRect(rect, clips) {
  const r = {
    left: rect.left,
    top: rect.top,
    right: rect.right,
    bottom: rect.bottom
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
function clientRect(el) {
  const r = el.getBoundingClientRect();
  const sx = el.offsetWidth ? r.width / el.offsetWidth : 1, sy = el.offsetHeight ? r.height / el.offsetHeight : 1;
  const left = r.left + el.clientLeft * sx, top = r.top + el.clientTop * sy;
  return {
    left,
    top,
    right: left + el.clientWidth * sx,
    bottom: top + el.clientHeight * sy
  };
}
function visibleRect(el, rect = el.getBoundingClientRect(), text = false) {
  const win = el.ownerDocument.defaultView;
  if (win.getComputedStyle(el).visibility !== "visible") return null;
  const clips = [];
  for (let ancestor = el; ancestor; ancestor = ancestor.parentElement) {
    const style = win.getComputedStyle(ancestor);
    if (style.display === "none" || Number(style.opacity) === 0) return null;
    const clipsBox = style.display !== "contents" && (style.display !== "inline" || /^(IMG|VIDEO|IFRAME|CANVAS|OBJECT|EMBED|INPUT|TEXTAREA|SELECT)$/.test(
      ancestor.tagName
    ));
    if ((text || ancestor !== el) && clipsBox) {
      const x = /^(hidden|clip|auto|scroll)$/.test(style.overflowX), y = /^(hidden|clip|auto|scroll)$/.test(style.overflowY);
      if (x || y)
        clips.push({ rect: clientRect(ancestor), x, y });
    }
  }
  return clipRect(rect, clips);
}
function rectOverflow(rect, width, height, scrollY = 0) {
  return rect ? [
    Math.max(0, -rect.left),
    Math.max(0, -rect.top - scrollY),
    Math.max(0, rect.right - width),
    Math.max(0, rect.bottom + scrollY - height)
  ] : [0, 0, 0, 0];
}
function visibleOverflow(root, width, height, scrollY = 0) {
  let result = rectOverflow(
    root.getBoundingClientRect(),
    width,
    height,
    scrollY
  );
  const merge = (rect) => {
    const overflow = rectOverflow(rect, width, height, scrollY);
    result = result.map((n, i) => Math.max(n, overflow[i]));
  };
  for (const el of [root, ...Array.from(root.querySelectorAll("*"))]) {
    if (el.closest(
      ".sky-lightbox,svg,.sky-bg-layer,.sky-shape,[data-wb-geometry]"
    ))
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
export {
  clientRect,
  clipRect,
  rectOverflow,
  visibleOverflow,
  visibleRect
};
