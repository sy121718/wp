// 桥接沙箱中的虚拟宿主与真实画布共用 body，按 body 复用同一个辅助层。
export function canvasChrome(body: HTMLElement): HTMLElement {
  const root = body.querySelector<HTMLElement>(":scope > [data-wb-chrome-root]");
  if (root) return root;
  const layer = body.ownerDocument.createElement("div");
  layer.dataset.wbChromeRoot = "";
  body.append(layer);
  return layer;
}
