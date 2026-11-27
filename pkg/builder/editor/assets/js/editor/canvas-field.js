// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
const CAPTION_MAX = 100;
const CELL_MAX = 500;
function normalizeFieldValue(value) {
  return String(value == null ? "" : value).replace(/\s+/g, " ").trim();
}
function clipped(value, max) {
  return value.length > max ? value.slice(0, max) : value;
}
function applyCanvasField(node, field, value) {
  if (!node) return { ok: false, reason: "no-node" };
  if (!node.props) return { ok: false, reason: "no-props" };
  var parts = String(field || "").split(":");
  var kind = parts[0];
  var text = normalizeFieldValue(value);
  if (kind === "caption") {
    if (text === "") return { ok: false, reason: "empty-caption" };
    node.props.caption = clipped(text, CAPTION_MAX);
    return { ok: true };
  }
  if (kind === "header") {
    var headers = Array.isArray(node.props.headers) ? node.props.headers : [];
    var hi = Number(parts[1]);
    if (!Number.isInteger(hi) || hi < 0 || hi >= headers.length) return { ok: false, reason: "out-of-range" };
    if (text === "") return { ok: false, reason: "empty-header" };
    headers[hi] = clipped(text, CELL_MAX);
    node.props.headers = headers;
    return { ok: true };
  }
  if (kind === "cell") {
    var rows = Array.isArray(node.props.rows) ? node.props.rows : [];
    var ri = Number(parts[1]);
    var ci = Number(parts[2]);
    if (!Number.isInteger(ri) || ri < 0 || ri >= rows.length) return { ok: false, reason: "out-of-range" };
    var row = Array.isArray(rows[ri]) ? rows[ri] : [];
    if (!Number.isInteger(ci) || ci < 0 || ci >= row.length) return { ok: false, reason: "out-of-range" };
    row[ci] = clipped(text, CELL_MAX);
    rows[ri] = row;
    node.props.rows = rows;
    return { ok: true };
  }
  return { ok: false, reason: "unknown-field" };
}
export {
  applyCanvasField,
  normalizeFieldValue
};
