export interface ChromeRect {
  x: number;
  y: number;
  width: number;
  height: number;
}
export function chromePlacement(
  target: ChromeRect,
  size: { width: number; height: number },
  viewport: ChromeRect,
  safe: ChromeRect,
  locked = false,
): ChromeRect & { placement: string } {
  const { width, height } = size,
    gap = 6;
  const clamp = (v: number, lo: number, hi: number) =>
    Math.max(lo, Math.min(v, hi));
  const x = clamp(target.x, viewport.x, viewport.x + viewport.width - width),
    y = clamp(target.y, viewport.y, viewport.y + viewport.height - height);
  const candidates = [
    { x, y: target.y - height - gap },
    { x: target.x + target.width + gap, y },
    { x: target.x - width - gap, y },
    { x, y: target.y + target.height + 40 },
  ];
  const fits = (r: ChromeRect) =>
    r.x >= viewport.x &&
    r.y >= viewport.y &&
    r.x + r.width <= viewport.x + viewport.width &&
    r.y + r.height <= viewport.y + viewport.height;
  const intersects = (r: ChromeRect) =>
    r.x < target.x + target.width &&
    r.x + r.width > target.x &&
    r.y < target.y + target.height &&
    r.y + r.height > target.y;
  if (locked) return { ...safe, width, height, placement: "safe" };
  for (const point of candidates) {
    const r = { ...point, width, height };
    if (fits(r) && !intersects(r)) return { ...r, placement: "outside" };
  }
  return { x: safe.x, y: safe.y, width, height, placement: "safe" };
}
export function framePoint(
  client: { x: number; y: number },
  frame: ChromeRect,
  width: number,
  height: number,
) {
  return {
    x: (client.x - frame.x) / (frame.width / width || 1),
    y: (client.y - frame.y) / (frame.height / height || 1),
  };
}
export function handlePosition(
  handle: string,
  width: number,
  height: number,
  size = Math.min(10, width / 4, height / 4),
) {
  return {
    size,
    x: handle.includes("w")
      ? 0
      : handle.includes("e")
        ? Math.max(0, width - size)
        : Math.max(0, (width - size) / 2),
    y: handle.includes("n")
      ? 0
      : handle.includes("s")
        ? Math.max(0, height - size)
        : Math.max(0, (height - size) / 2),
  };
}
