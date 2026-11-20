// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var HOST = "[data-wb-hover]";
  var TRIGGER = ".wb-hover-trigger";
  var PANEL = "template.wb-hover-panel";
  var GAP = 6;
  var EDGE = 8;
  var CLOSE_DELAY = 120;
  var layer = null;
  var current = null;
  var hideTimer = 0;
  function ensureLayer() {
    if (layer && layer.parentNode) {
      return layer;
    }
    layer = document.createElement("div");
    layer.className = "wb-hover-layer";
    layer.setAttribute("hidden", "");
    document.body.appendChild(layer);
    return layer;
  }
  function place(trigger, panel) {
    var t = trigger.getBoundingClientRect();
    var p = panel.getBoundingClientRect();
    var left = t.left;
    if (left + p.width > global.innerWidth - EDGE) {
      left = global.innerWidth - EDGE - p.width;
    }
    if (left < EDGE) {
      left = EDGE;
    }
    var top = t.bottom + GAP;
    if (top + p.height > global.innerHeight - EDGE) {
      top = t.top - GAP - p.height;
      if (top < EDGE) {
        top = Math.max(EDGE, global.innerHeight - EDGE - p.height);
      }
    }
    panel.style.left = Math.round(left) + "px";
    panel.style.top = Math.round(top) + "px";
  }
  function close() {
    clearTimeout(hideTimer);
    if (!current) {
      return;
    }
    current.host.removeAttribute("data-open");
    if (current.panel.parentNode) {
      current.panel.parentNode.removeChild(current.panel);
    }
    current = null;
    if (layer) {
      layer.setAttribute("hidden", "");
    }
  }
  function open(host) {
    var trigger = host.querySelector(TRIGGER);
    var tpl = host.querySelector(PANEL);
    if (!trigger || !tpl) {
      return;
    }
    close();
    var panel = document.createElement("div");
    panel.className = "wb-hover-card";
    panel.setAttribute("role", "tooltip");
    panel.appendChild(tpl.content.cloneNode(true));
    ensureLayer().appendChild(panel);
    layer.removeAttribute("hidden");
    place(trigger, panel);
    current = { host, panel, trigger };
    host.setAttribute("data-open", "");
  }
  function scheduleClose() {
    clearTimeout(hideTimer);
    hideTimer = setTimeout(close, CLOSE_DELAY);
  }
  function cancelClose() {
    clearTimeout(hideTimer);
  }
  function elementOf(target) {
    return target instanceof Element ? target : null;
  }
  function hostOf(node) {
    return node ? node.closest(HOST) : null;
  }
  function insidePanel(node) {
    return !!(current && node && current.panel.contains(node));
  }
  document.addEventListener("mouseover", function(e) {
    var target = elementOf(e.target);
    var host = hostOf(target);
    if (host) {
      cancelClose();
      if (!current || current.host !== host) {
        open(host);
      }
      return;
    }
    if (insidePanel(e.target)) {
      cancelClose();
      return;
    }
    if (current) {
      scheduleClose();
    }
  });
  document.addEventListener("focusin", function(e) {
    var target = elementOf(e.target);
    var host = hostOf(target);
    if (host) {
      open(host);
      return;
    }
    if (current && !insidePanel(e.target)) {
      close();
    }
  });
  document.addEventListener("click", function(e) {
    var target = elementOf(e.target);
    var host = hostOf(target);
    if (host) {
      if (host.getAttribute("data-wb-hover") === "hint") {
        close();
        return;
      }
      if (current && current.host === host) {
        close();
      } else {
        open(host);
      }
      return;
    }
    if (current && !insidePanel(e.target)) {
      close();
    }
  });
  document.addEventListener("keydown", function(e) {
    if (e.key === "Escape") {
      close();
    }
  });
  document.addEventListener("dragstart", function() {
    if (current && current.host.getAttribute("data-wb-hover") === "hint") {
      close();
    }
  });
  global.addEventListener("scroll", close, true);
  global.addEventListener("resize", close);
  global.WBHover = { open, close, get current() {
    return current;
  } };
})(window);
