// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
const devices = ["desktop", "tablet", "mobile"];
function effectiveWithSource(value, device) {
  if (!value || typeof value !== "object") return { value: "", source: "" };
  const r = value;
  for (let i = devices.indexOf(device); i >= 0; i--) {
    const v = r[devices[i]];
    if (v) return { value: v, source: devices[i] };
  }
  return { value: "", source: "" };
}
function effective(value, device) {
  return effectiveWithSource(value, device).value;
}
function override(value, device, text) {
  const next = {};
  if (value && typeof value === "object")
    for (const d of devices) {
      const v = value[d];
      if (typeof v === "string" && v) next[d] = v;
    }
  if (text) next[device] = text;
  else delete next[device];
  return next;
}
function round(n) {
  return Math.round(n * 1e3) / 1e3;
}
function length(px, original, basis, definite = true) {
  if (original.endsWith("%") && definite && basis > 0)
    return round(px / basis * 100) + "%";
  return round(px) + "px";
}
function resize(start, delta, handle, limits, ratio = 0) {
  if (handle === "move")
    return { ...start, x: start.x + delta.x, y: start.y + delta.y };
  const west = handle.includes("w"), north = handle.includes("n");
  let width = start.width + (west ? -delta.x : handle.includes("e") ? delta.x : 0), height = start.height + (north ? -delta.y : handle.includes("s") ? delta.y : 0);
  if (ratio > 0) {
    if (handle === "n" || handle === "s") width = height * ratio;
    else if (handle === "e" || handle === "w") height = width / ratio;
    else if (Math.abs(width - start.width) > Math.abs((height - start.height) * ratio))
      height = width / ratio;
    else width = height * ratio;
    const min = Math.max(limits.minWidth, limits.minHeight * ratio), max = Math.min(limits.maxWidth, limits.maxHeight * ratio);
    if (min > max) return { ...start };
    width = Math.max(min, Math.min(max, width));
    height = width / ratio;
  } else {
    width = Math.max(limits.minWidth, Math.min(limits.maxWidth, width));
    height = Math.max(limits.minHeight, Math.min(limits.maxHeight, height));
  }
  return {
    x: west ? start.x + start.width - width : start.x,
    y: north ? start.y + start.height - height : start.y,
    width,
    height
  };
}
function snap(rect, handle, targets, tolerance) {
  let out = { ...rect };
  const lines = [];
  for (const axis of ["x", "y"]) {
    const size = axis === "x" ? "width" : "height";
    const reverse = axis === "x" ? "w" : "n", forward = axis === "x" ? "e" : "s";
    const points = handle === "move" ? [out[axis], out[axis] + out[size] / 2, out[axis] + out[size]] : handle.includes(reverse) ? [out[axis]] : handle.includes(forward) ? [out[axis] + out[size]] : [];
    let best, correction = tolerance + 1;
    for (const target of targets) {
      if (target.axis !== axis || !Number.isFinite(target.position)) continue;
      for (const p of points) {
        const d = target.position - p;
        if (Math.abs(d) < Math.abs(correction)) {
          correction = d;
          best = target;
        }
      }
    }
    if (best && Math.abs(correction) <= tolerance) {
      if (handle === "move") out[axis] += correction;
      else if (handle.includes(reverse)) {
        out[axis] += correction;
        out[size] -= correction;
      } else out[size] += correction;
      lines.push(best);
    }
  }
  return { rect: out, lines };
}
function snapResize(start, rect, handle, targets, tolerance, limits, ratio = 0) {
  if (handle === "move") return snap(rect, handle, targets, tolerance);
  if (!ratio) {
    const result = snap(rect, handle, targets, tolerance);
    const r = result.rect;
    return r.width >= limits.minWidth && r.width <= limits.maxWidth && r.height >= limits.minHeight && r.height <= limits.maxHeight ? result : { rect, lines: [] };
  }
  let best = { rect, lines: [] }, distance = tolerance + 1;
  for (const guide of targets) {
    const horizontal = guide.axis === "x";
    const reverse = horizontal ? "w" : "n", forward = horizontal ? "e" : "s";
    if (!handle.includes(reverse) && !handle.includes(forward)) continue;
    const edge = horizontal ? handle.includes(reverse) ? rect.x : rect.x + rect.width : handle.includes(reverse) ? rect.y : rect.y + rect.height;
    const correction = guide.position - edge;
    if (!Number.isFinite(correction) || Math.abs(correction) > tolerance || Math.abs(correction) >= distance) continue;
    const width = horizontal ? rect.width + (handle.includes(reverse) ? -correction : correction) : (rect.height + (handle.includes(reverse) ? -correction : correction)) * ratio;
    const height = width / ratio;
    if (width < limits.minWidth || width > limits.maxWidth || height < limits.minHeight || height > limits.maxHeight) continue;
    best = { rect: { x: handle.includes("w") ? start.x + start.width - width : start.x, y: handle.includes("n") ? start.y + start.height - height : start.y, width, height }, lines: [guide] };
    distance = Math.abs(correction);
  }
  return best;
}
function toLocal(client, parent, scroll, border, scale) {
  return {
    x: (client.x - parent.x) / scale.x + scroll.x - border.x,
    y: (client.y - parent.y) / scale.y + scroll.y - border.y
  };
}
function solveGeometry(start, delta, handle, limits, bounds, targets, tolerance, ratio = 0, snapEnabled = true) {
  bounds = { x: Math.min(bounds.x, start.x), y: Math.min(bounds.y, start.y), width: Math.max(bounds.x + bounds.width, start.x + start.width) - Math.min(bounds.x, start.x), height: Math.max(bounds.y + bounds.height, start.y + start.height) - Math.min(bounds.y, start.y) };
  const right = bounds.x + bounds.width, bottom = bounds.y + bounds.height;
  const west = handle.includes("w"), north = handle.includes("n");
  const constrained = { ...limits };
  if (handle !== "move") {
    constrained.maxWidth = Math.min(limits.maxWidth, west ? start.x + start.width - bounds.x : right - start.x);
    constrained.maxHeight = Math.min(limits.maxHeight, north ? start.y + start.height - bounds.y : bottom - start.y);
    if (constrained.maxWidth < limits.minWidth || constrained.maxHeight < limits.minHeight) return { rect: { ...start }, lines: [] };
  }
  let rect = resize(start, delta, handle, constrained, ratio);
  const fit = (r) => r.x >= bounds.x - 1e-3 && r.y >= bounds.y - 1e-3 && r.x + r.width <= right + 1e-3 && r.y + r.height <= bottom + 1e-3;
  if (handle === "move") {
    const minX = Math.min(bounds.x, start.x), maxX = Math.max(right - start.width, start.x);
    const minY = Math.min(bounds.y, start.y), maxY = Math.max(bottom - start.height, start.y);
    rect.x = Math.max(minX, Math.min(maxX, rect.x));
    rect.y = Math.max(minY, Math.min(maxY, rect.y));
    if (start.width <= bounds.width) rect.x = Math.max(bounds.x, Math.min(right - start.width, rect.x));
    if (start.height <= bounds.height) rect.y = Math.max(bounds.y, Math.min(bottom - start.height, rect.y));
  }
  if (!snapEnabled) return { rect, lines: [] };
  const snapped = snapResize(start, rect, handle, targets, tolerance, constrained, ratio);
  return fit(snapped.rect) ? snapped : { rect, lines: [] };
}
export {
  devices,
  effective,
  effectiveWithSource,
  length,
  override,
  resize,
  round,
  snap,
  snapResize,
  solveGeometry,
  toLocal
};
