// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function openPalette(opts) {
  var o = opts || {};
  closePalette();
  var layer = document.createElement("div");
  layer.className = "auto-palette-pop";
  layer.setAttribute("role", "menu");
  layer.setAttribute("data-auto-palette", "1");
  if (o.title) {
    var head = document.createElement("p");
    head.className = "auto-palette-title";
    head.textContent = o.title;
    layer.appendChild(head);
  }
  var buttons = [];
  (o.types || []).forEach(function(t) {
    var btn = document.createElement("button");
    btn.type = "button";
    btn.className = "auto-palette-item";
    btn.setAttribute("role", "menuitem");
    btn.setAttribute("data-type", t.value);
    btn.disabled = !!t.disabled;
    if (t.disabled) {
      btn.title = t.disabledReason || "";
      btn.setAttribute("aria-disabled", "true");
    }
    var label = document.createElement("span");
    label.className = "auto-palette-label";
    label.textContent = t.label || t.value;
    btn.appendChild(label);
    if (t.hint) {
      var hint = document.createElement("span");
      hint.className = "auto-palette-hint";
      hint.textContent = t.hint;
      btn.appendChild(hint);
    }
    btn.addEventListener("click", function() {
      close();
      if (o.onPick) {
        o.onPick(t.value);
      }
    });
    buttons.push(btn);
    layer.appendChild(btn);
  });
  layer.style.position = "fixed";
  layer.style.left = Math.max(8, o.x || 8) + "px";
  layer.style.top = Math.max(8, o.y || 8) + "px";
  document.body.appendChild(layer);
  var rect = layer.getBoundingClientRect();
  if (rect.right > window.innerWidth - 8) {
    layer.style.left = Math.max(8, window.innerWidth - rect.width - 8) + "px";
  }
  if (rect.bottom > window.innerHeight - 8) {
    layer.style.top = Math.max(8, window.innerHeight - rect.height - 8) + "px";
  }
  function onKey(ev) {
    if (ev.key === "Escape") {
      ev.preventDefault();
      close();
      return;
    }
    if (ev.key !== "ArrowDown" && ev.key !== "ArrowUp") {
      return;
    }
    ev.preventDefault();
    var enabled = buttons.filter(function(b) {
      return !b.disabled;
    });
    if (!enabled.length) {
      return;
    }
    var idx = enabled.indexOf(document.activeElement);
    var next = ev.key === "ArrowDown" ? (idx + 1) % enabled.length : idx <= 0 ? enabled.length - 1 : idx - 1;
    enabled[next].focus();
  }
  function onDocDown(ev) {
    if (ev.target instanceof Node && layer.contains(ev.target)) {
      return;
    }
    close();
  }
  document.addEventListener("keydown", onKey);
  document.addEventListener("pointerdown", onDocDown, true);
  var closed = false;
  function close() {
    if (closed) {
      return;
    }
    closed = true;
    document.removeEventListener("keydown", onKey);
    document.removeEventListener("pointerdown", onDocDown, true);
    if (layer.parentNode) {
      layer.parentNode.removeChild(layer);
    }
    var anchor = o.anchor;
    if (anchor && anchor.focus) {
      try {
        anchor.focus();
      } catch (e) {
      }
    }
  }
  var first = buttons.filter(function(b) {
    return !b.disabled;
  })[0];
  if (first) {
    first.focus();
  }
  return close;
}
function closePalette() {
  var existing = document.querySelectorAll('[data-auto-palette="1"]');
  for (var i = 0; i < existing.length; i++) {
    if (existing[i].parentNode) {
      existing[i].parentNode.removeChild(existing[i]);
    }
  }
}
function openEdgeMenu(opts) {
  var o = opts || {};
  closePalette();
  var layer = document.createElement("div");
  layer.className = "auto-edge-pop";
  layer.setAttribute("role", "menu");
  layer.setAttribute("data-auto-palette", "1");
  layer.style.position = "fixed";
  layer.style.left = Math.max(8, o.x || 8) + "px";
  layer.style.top = Math.max(8, o.y || 8) + "px";
  function mk(text, title, cls, fn) {
    var b = document.createElement("button");
    b.type = "button";
    b.className = "auto-edge-btn " + (cls || "");
    b.textContent = text;
    b.title = title || text;
    b.setAttribute("role", "menuitem");
    b.addEventListener("click", function() {
      close();
      fn();
    });
    return b;
  }
  layer.appendChild(mk("+", o.insertTitle || "+", "auto-edge-insert", o.onInsert || function() {
  }));
  layer.appendChild(mk("×", o.deleteTitle || "×", "auto-edge-delete", o.onDelete || function() {
  }));
  document.body.appendChild(layer);
  function onDocDown(ev) {
    if (ev.target instanceof Node && layer.contains(ev.target)) {
      return;
    }
    close();
  }
  function onKey(ev) {
    if (ev.key === "Escape") {
      ev.preventDefault();
      close();
    }
  }
  document.addEventListener("pointerdown", onDocDown, true);
  document.addEventListener("keydown", onKey);
  var closed = false;
  function close() {
    if (closed) {
      return;
    }
    closed = true;
    document.removeEventListener("pointerdown", onDocDown, true);
    document.removeEventListener("keydown", onKey);
    if (layer.parentNode) {
      layer.parentNode.removeChild(layer);
    }
  }
  var first = layer.querySelector("button");
  if (first) {
    first.focus();
  }
  return close;
}
export {
  closePalette,
  openEdgeMenu,
  openPalette
};
