/** 画布由自然流决定，脱流组件与其后代不扩大自由定位边界。 */
export function flowHeight(doc: Document): number {
  const win = doc.defaultView!;
  let bottom = doc.documentElement.clientHeight;
  for (const el of Array.from(doc.body.querySelectorAll<HTMLElement>("*"))) {
    if (
      el.closest(
        "[data-wb-geometry],[data-wb-ruler],[data-wb-guides],[data-wb-geometry-readout],.sky-lightbox",
      )
    )
      continue;
    let flow = true;
    for (
      let p: HTMLElement | null = el;
      p && p !== doc.body;
      p = p.parentElement
    ) {
      const cs = win.getComputedStyle(p);
      if (
        cs.position === "absolute" ||
        cs.position === "fixed" ||
        cs.display === "none"
      ) {
        flow = false;
        break;
      }
    }
    if (flow) {
      const r = el.getBoundingClientRect();
      bottom = Math.max(bottom, r.bottom + win.scrollY);
    }
  }
  return bottom;
}
