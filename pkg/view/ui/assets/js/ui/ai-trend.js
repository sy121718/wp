// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var ui = global.WBUI = global.WBUI || {};
  if (ui.aiTrend) {
    return;
  }
  var SVG_NS = "http://www.w3.org/2000/svg";
  var VIEW_W = 1e3;
  var VIEW_H = 200;
  var PAD_X = 6;
  var PAD_Y = 12;
  function num(v) {
    var n = Number(v);
    return isFinite(n) ? n : 0;
  }
  function valuesOf(raw) {
    var s = String(raw == null ? "" : raw).trim();
    if (s === "") {
      return [];
    }
    return s.split(/\s+/).map(num);
  }
  function pointsOf(values, peak) {
    var n = values.length;
    if (n === 0) {
      return [];
    }
    var top = num(peak);
    var out = [];
    for (var i = 0; i < n; i++) {
      var x = n === 1 ? VIEW_W / 2 : PAD_X + Math.round(i * (VIEW_W - 2 * PAD_X) / (n - 1));
      var y = VIEW_H - PAD_Y;
      if (top > 0) {
        y = VIEW_H - PAD_Y - Math.round(num(values[i]) * (VIEW_H - 2 * PAD_Y) / top);
      }
      out.push([x, y]);
    }
    return out;
  }
  function el(name) {
    return global.document.createElementNS(SVG_NS, name);
  }
  function render(svg) {
    if (!svg) {
      return false;
    }
    var legend = svg.closest ? svg.closest(".chart-trend") : null;
    var host = global.document.querySelector("[data-trend-legend]");
    if (!host) {
      return false;
    }
    if (legend) {
    }
    var peak = num(svg.getAttribute("data-trend-peak"));
    var rows = host.querySelectorAll("[data-trend-series]");
    while (svg.firstChild) {
      svg.removeChild(svg.firstChild);
    }
    for (var i = 0; i < rows.length; i++) {
      var pts = pointsOf(valuesOf(rows[i].getAttribute("data-values")), peak);
      if (pts.length === 0) {
        continue;
      }
      var color = "var(--chart-c" + (Number(rows[i].getAttribute("data-trend-series")) % 8 + 1) + ")";
      if (pts.length === 1) {
        var rect = el("rect");
        rect.setAttribute("class", "chart-trend-point");
        rect.setAttribute("x", String(pts[0][0]));
        rect.setAttribute("y", String(pts[0][1]));
        rect.setAttribute("width", "14");
        rect.setAttribute("height", "14");
        rect.setAttribute("rx", "3");
        rect.setAttribute("transform", "translate(-7,-7)");
        rect.setAttribute("style", "fill: " + color);
        svg.appendChild(rect);
        continue;
      }
      var line = el("polyline");
      line.setAttribute("class", "chart-trend-line");
      line.setAttribute("points", pts.map(function(p) {
        return p[0] + "," + p[1];
      }).join(" "));
      line.setAttribute("style", "stroke: " + color);
      svg.appendChild(line);
    }
    return true;
  }
  function renderAll() {
    var svgs = global.document.querySelectorAll("[data-trend-svg]");
    for (var i = 0; i < svgs.length; i++) {
      render(svgs[i]);
    }
    return svgs.length;
  }
  ui.aiTrend = { render, renderAll, valuesOf, pointsOf };
  var probe = global.document;
  if (probe.querySelectorAll) {
    renderAll();
  }
})(typeof window !== "undefined" ? window : globalThis);
