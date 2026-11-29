// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function flowHeight(doc) {
  const win = doc.defaultView;
  let bottom = doc.documentElement.clientHeight;
  for (const el of Array.from(doc.body.querySelectorAll("*"))) {
    if (el.closest(
      "[data-wb-geometry],[data-wb-ruler],[data-wb-guides],[data-wb-geometry-readout],.sky-lightbox"
    ))
      continue;
    let flow = true, fixed = false;
    for (let p = el; p && p !== doc.body; p = p.parentElement) {
      const cs = win.getComputedStyle(p);
      if (cs.position === "fixed") {
        fixed = true;
        break;
      }
      if (cs.position === "absolute") flow = false;
      if (cs.display === "none") {
        flow = false;
        break;
      }
    }
    if (fixed) continue;
    if (flow || el.hasAttribute("data-sky-id")) {
      const r = el.getBoundingClientRect();
      bottom = Math.max(bottom, r.bottom + win.scrollY);
    }
  }
  return bottom;
}
export {
  flowHeight
};
