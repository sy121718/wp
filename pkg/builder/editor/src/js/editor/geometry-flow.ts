/** 画布由自然流决定；绝对定位的组件根也计入，允许往下拖出画布后继续扩展。 */
export function flowHeight(doc: Document): number {
  const win = doc.defaultView!;
  let bottom = doc.documentElement.clientHeight;
  for (const el of Array.from(doc.body.querySelectorAll<HTMLElement>("*"))) {
    if (
      el.closest(
        "[data-wb-geometry],[data-wb-layout-tool],[data-wb-ruler],[data-wb-guides],[data-wb-geometry-readout],.sky-lightbox",
      )
    )
      continue;
    let flow = true,
      fixed = false;
    for (
      let p: HTMLElement | null = el;
      p && p !== doc.body;
      p = p.parentElement
    ) {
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
    // 固定定位不参与画布高度；绝对定位只让组件根节点扩展画布，
    // 内部装饰元素仍跟随组件边界，不单独撑高。
    if (fixed) continue;
    if (flow || el.hasAttribute("data-sky-id")) {
      const r = el.getBoundingClientRect();
      bottom = Math.max(bottom, r.bottom + win.scrollY);
    }
  }
  return bottom;
}
