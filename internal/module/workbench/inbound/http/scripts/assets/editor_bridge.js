// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function eventElement(target) {
  return target instanceof Element ? target : null;
}
(function() {
  var editorState = { nodes: [], preview: false };
  var WB_SKY_PREFIX = "sky-c-";
  document.querySelectorAll("[class]").forEach(function(el) {
    el.classList.forEach(function(cls) {
      if (cls.indexOf(WB_SKY_PREFIX) !== 0) return;
      el.setAttribute("data-sky-id", cls.slice(WB_SKY_PREFIX.length));
    });
  });
  document.querySelectorAll("[id]").forEach(function(el) {
    if (!el.getAttribute("data-sky-id")) el.setAttribute("data-sky-id", el.id);
  });
  document.querySelectorAll("[data-sky-id]").forEach(function(el) {
    el.setAttribute("draggable", "true");
  });
  document.querySelectorAll("[data-sky-slot], [data-sky-slot-frame]").forEach(function(el) {
    el.setAttribute("draggable", "false");
    el.classList.add("wb-slot");
  });
  var dropCtx = null;
  function clearDropMarks() {
    document.querySelectorAll(".wb-drop-before,.wb-drop-after,.wb-drop-inside").forEach(function(el) {
      el.classList.remove("wb-drop-before", "wb-drop-after", "wb-drop-inside");
    });
  }
  document.addEventListener("dragstart", function(ev) {
    var el = eventElement(ev.target);
    if (editorState.preview || !el || el.closest('[data-wb-locked="true"]')) {
      ev.preventDefault();
      return;
    }
    if (el.closest("[data-sky-slot]")) return;
    var target = el.closest("[data-sky-id]");
    if (!target || !ev.dataTransfer) return;
    ev.dataTransfer.effectAllowed = "move";
    ev.dataTransfer.setData("application/x-wb-node", target.getAttribute("data-sky-id") || "");
    target.style.opacity = "0.4";
    setTimeout(function() {
      target.style.opacity = "";
    }, 0);
  }, true);
  document.addEventListener("dragover", function(ev) {
    var el = eventElement(ev.target);
    if (editorState.preview || !el || el.closest('[data-wb-locked="true"]')) return;
    if (el.closest("[data-sky-slot]")) {
      clearDropMarks();
      dropCtx = null;
      return;
    }
    var target = el.closest("[data-sky-id]");
    clearDropMarks();
    if (!target) return;
    ev.preventDefault();
    var rect = target.getBoundingClientRect();
    var offset = ev.clientY - rect.top;
    var inMiddle = offset > rect.height * 0.3 && offset < rect.height * 0.7;
    var placement = inMiddle ? "inside" : offset < rect.height / 2 ? "before" : "after";
    target.classList.add(placement === "inside" ? "wb-drop-inside" : placement === "before" ? "wb-drop-before" : "wb-drop-after");
    dropCtx = { targetID: target.getAttribute("data-sky-id"), placement, inMiddle, hasChildren: target.children.length > 0 };
  });
  document.addEventListener("dragleave", function(ev) {
    if (!ev.relatedTarget) {
      clearDropMarks();
      dropCtx = null;
    }
  });
  document.addEventListener("drop", function(ev) {
    if (editorState.preview) return;
    ev.preventDefault();
    clearDropMarks();
    if (!ev.dataTransfer) return;
    var componentType = ev.dataTransfer.getData("application/x-wb-component");
    if (componentType) {
      return;
    }
    var nodeID = ev.dataTransfer.getData("application/x-wb-node");
    if (!nodeID) return;
    var ctx = dropCtx || { targetID: null, placement: "", inMiddle: false, hasChildren: false };
    dropCtx = null;
    parent.postMessage({
      type: "wb-canvas-drop",
      nodeID,
      targetID: ctx.targetID || "",
      placement: ctx.placement || "after",
      inMiddle: !!ctx.inMiddle,
      hasChildren: !!ctx.hasChildren
    }, location.origin);
  });
  var style = document.createElement("style");
  style.textContent = [
    "[data-sky-id]:hover{outline:1px solid rgba(24,24,27,.4);outline-offset:-1px;cursor:pointer;}",
    "[data-sky-id].wb-selected{outline:2px solid #18181b;outline-offset:-2px;}",
    ".wb-bridge-insert{",
    "  position:absolute;z-index:99998;left:50%;transform:translateX(-50%);",
    "  padding:4px 12px;font-size:12px;line-height:1.6;white-space:nowrap;",
    "  color:#fff;background:#18181b;border:none;border-radius:999px;cursor:pointer;",
    "  box-shadow:0 2px 10px rgba(24,24,27,.4);",
    "}",
    ".wb-bridge-insert:hover{background:#38383d;}",
    "[data-sky-id].wb-drop-before{box-shadow:0 -3px 0 0 #18181b;}",
    "[data-sky-id].wb-drop-after{box-shadow:0 3px 0 0 #18181b;}",
    "[data-sky-id].wb-drop-inside{outline:2px dashed #18181b;outline-offset:-2px;}",
    // 结构槽位：紫色虚线边界，与普通组件的蓝色区分开 —— 它不是本页的节点。
    "[data-sky-slot].wb-slot{outline:1px dashed rgba(124,58,237,.5);outline-offset:-1px;}",
    "[data-sky-slot].wb-slot:hover{outline:2px dashed #7c3aed;}",
    "[data-sky-slot].wb-selected{outline:2px solid #7c3aed;outline-offset:-2px;}"
  ].join("");
  document.head.appendChild(style);
  document.addEventListener("click", function(ev) {
    if (editorState.preview) return;
    var clickEl = eventElement(ev.target);
    var slotEl = clickEl ? clickEl.closest("[data-sky-slot]") : null;
    if (slotEl) {
      ev.preventDefault();
      ev.stopPropagation();
      parent.postMessage({
        type: "wb-slot-select",
        slot: slotEl.getAttribute("data-sky-slot") || "",
        ref: slotEl.getAttribute("data-sky-slot-ref") || slotEl.getAttribute("data-sky-ref") || "",
        refKind: slotEl.getAttribute("data-sky-slot-ref-kind") || "",
        id: slotEl.getAttribute("data-sky-id") || ""
      }, location.origin);
      return;
    }
    var target = clickEl ? clickEl.closest("[data-sky-id]") : null;
    if (!target) return;
    ev.preventDefault();
    ev.stopPropagation();
    if (target.closest('[data-wb-locked="true"]')) return;
    parent.postMessage({ type: "wb-select", id: target.getAttribute("data-sky-id") }, location.origin);
  }, true);
  var insertBtn = document.createElement("button");
  insertBtn.type = "button";
  insertBtn.className = "wb-bridge-insert";
  insertBtn.textContent = "+ {{bridge.insert}}";
  insertBtn.style.display = "none";
  document.body.appendChild(insertBtn);
  insertBtn.addEventListener("click", function(ev) {
    ev.preventDefault();
    ev.stopPropagation();
    var id = insertBtn.getAttribute("data-target-id") || "";
    if (id) parent.postMessage({ type: "wb-insert-here", id }, location.origin);
  });
  window.addEventListener("message", function(ev) {
    if (ev.origin !== location.origin || ev.source !== parent || !ev.data) return;
    if (ev.data.type === "wb-mark-selected" && !editorState.preview) {
      var prev = document.querySelector("[data-sky-id].wb-selected");
      if (prev) prev.classList.remove("wb-selected");
      var el = ev.data.id ? document.querySelector('[data-sky-id="' + ev.data.id + '"]') : null;
      if (el) {
        el.classList.add("wb-selected");
        var rect = el.getBoundingClientRect();
        if (el.hasAttribute("data-sky-slot")) {
          insertBtn.style.display = "none";
        } else {
          insertBtn.style.display = "block";
          insertBtn.setAttribute("data-target-id", ev.data.id);
          insertBtn.style.top = rect.bottom + window.scrollY + 4 + "px";
        }
      } else {
        insertBtn.style.display = "none";
      }
    }
  });
  document.addEventListener("dblclick", function(ev) {
    var dblEl = eventElement(ev.target);
    if (editorState.preview || !dblEl || dblEl.closest('[data-wb-locked="true"]')) return;
    if (dblEl.closest("[data-sky-slot]")) return;
    var found = dblEl.closest("[data-sky-id]");
    if (!found) return;
    if (!/^(H[1-6]|P|A|BUTTON|BLOCKQUOTE|SPAN)$/.test(found.tagName) || found.querySelector("[data-sky-id]")) return;
    const target = found;
    ev.preventDefault();
    ev.stopPropagation();
    if (target.isContentEditable) return;
    var originalHTML = target.innerHTML;
    var originalText = target.textContent;
    var selection = window.getSelection();
    var originalRange = selection && selection.rangeCount ? selection.getRangeAt(0).cloneRange() : null;
    var finished = false;
    target.setAttribute("contenteditable", "plaintext-only");
    target.setAttribute("draggable", "false");
    target.focus();
    var range = document.createRange();
    range.selectNodeContents(target);
    var sel = window.getSelection();
    if (sel) {
      sel.removeAllRanges();
      sel.addRange(range);
    }
    target.classList.add("wb-editing");
    function finish(save) {
      if (finished) return;
      finished = true;
      target.removeAttribute("contenteditable");
      target.classList.remove("wb-editing");
      target.removeEventListener("blur", onBlur);
      target.removeEventListener("keydown", onKey);
      target.setAttribute("draggable", "true");
      if (save && target.textContent !== originalText) {
        parent.postMessage({
          type: "wb-edit-text",
          id: target.getAttribute("data-sky-id"),
          text: target.textContent
        }, location.origin);
      } else {
        target.innerHTML = originalHTML;
        if (originalRange && selection) {
          try {
            selection.removeAllRanges();
            selection.addRange(originalRange);
          } catch (_) {
          }
        }
      }
    }
    function onBlur() {
      finish(true);
    }
    function onKey(e) {
      if (e.isComposing) return;
      if (e.key === "Enter" && !e.shiftKey) {
        e.preventDefault();
        target.blur();
      }
      if (e.key === "Escape") {
        e.preventDefault();
        finish(false);
      }
    }
    target.addEventListener("blur", onBlur);
    target.addEventListener("keydown", onKey);
  });
  var ctxMenu = null;
  function closeCtxMenu() {
    if (ctxMenu) {
      ctxMenu.remove();
      ctxMenu = null;
    }
  }
  document.addEventListener("contextmenu", function(ev) {
    var ctxEl = eventElement(ev.target);
    if (!ctxEl) return;
    if (editorState.preview || ctxEl.closest('[data-wb-locked="true"]')) return;
    var slotHit = ctxEl.closest("[data-sky-slot]");
    closeCtxMenu();
    if (slotHit) {
      ev.preventDefault();
      ev.stopPropagation();
      parent.postMessage({
        type: "wb-slot-select",
        slot: slotHit.getAttribute("data-sky-slot") || "",
        ref: slotHit.getAttribute("data-sky-slot-ref") || slotHit.getAttribute("data-sky-ref") || "",
        refKind: slotHit.getAttribute("data-sky-slot-ref-kind") || "",
        id: slotHit.getAttribute("data-sky-id") || ""
      }, location.origin);
      return;
    }
    var target = ctxEl.closest("[data-sky-id]");
    if (!target) return;
    ev.preventDefault();
    ev.stopPropagation();
    var id = target.getAttribute("data-sky-id");
    parent.postMessage({ type: "wb-select", id }, location.origin);
    ctxMenu = document.createElement("div");
    ctxMenu.className = "wb-ctx-menu";
    function item(label, action) {
      var b = document.createElement("button");
      b.type = "button";
      b.textContent = label;
      b.addEventListener("click", function(e) {
        e.stopPropagation();
        closeCtxMenu();
        action();
      });
      ctxMenu.appendChild(b);
    }
    function separator() {
      var s = document.createElement("div");
      s.className = "wb-ctx-sep";
      ctxMenu.appendChild(s);
    }
    function send(msg) {
      parent.postMessage(msg, location.origin);
    }
    item("✏️ {{bridge.editText}}", function() {
      var el = document.querySelector('[data-sky-id="' + id + '"]');
      if (el) {
        var d = new MouseEvent("dblclick", { bubbles: true });
        el.dispatchEvent(d);
      }
    });
    item("⧉ {{bridge.copy}}", function() {
      send({ type: "wb-ctx", id, op: "copy" });
    });
    item("✂ {{bridge.cut}}", function() {
      send({ type: "wb-ctx", id, op: "cut" });
    });
    item("📋 {{bridge.pasteInside}}", function() {
      send({ type: "wb-ctx", id, op: "paste-inside" });
    });
    separator();
    item("↑ {{bridge.moveUp}}", function() {
      send({ type: "wb-ctx", id, op: "move-up" });
    });
    item("↓ {{bridge.moveDown}}", function() {
      send({ type: "wb-ctx", id, op: "move-down" });
    });
    separator();
    var anim = document.createElement("div");
    anim.className = "wb-ctx-group";
    anim.textContent = "✨ {{bridge.entranceGroup}}";
    ctxMenu.appendChild(anim);
    ["fade-in-up", "zoom-in", "slide-in-up", "blur-in"].forEach(function(eff) {
      item("　" + eff, function() {
        send({ type: "wb-ctx", id, op: "entrance", value: eff });
      });
    });
    item("🌀 {{bridge.hoverLift}}", function() {
      send({ type: "wb-ctx", id, op: "hover", value: "lift" });
    });
    separator();
    item("🗑 {{bridge.delete}}", function() {
      send({ type: "wb-ctx", id, op: "delete" });
    });
    document.body.appendChild(ctxMenu);
    var x = Math.min(ev.pageX, window.innerWidth - 180);
    var y = Math.min(ev.pageY, window.innerHeight - 320);
    ctxMenu.style.left = x + "px";
    ctxMenu.style.top = y + "px";
  });
  document.addEventListener("click", function(ev) {
    if (ctxMenu && !ctxMenu.contains(ev.target)) closeCtxMenu();
  }, true);
  var quickBar = document.createElement("div");
  quickBar.className = "wb-quick-bar";
  quickBar.style.display = "none";
  var quickLabel = document.createElement("span");
  quickLabel.className = "wb-quick-label";
  quickBar.appendChild(quickLabel);
  document.body.appendChild(quickBar);
  function positionQuickBar(el) {
    var rect = el.getBoundingClientRect();
    quickBar.style.display = "flex";
    quickBar.style.left = Math.max(0, Math.min(rect.left, window.innerWidth - quickBar.offsetWidth)) + "px";
    quickBar.style.top = Math.max(0, rect.top - 30) + window.scrollY + "px";
    quickBar.setAttribute("data-target-id", el.getAttribute("data-sky-id") || "");
    var info = editorState.nodes.find(function(node) {
      return node.id === el.getAttribute("data-sky-id");
    });
    quickLabel.textContent = info ? info.name : el.tagName.toLowerCase();
  }
  window.addEventListener("message", function(ev) {
    if (ev.origin !== location.origin || ev.source !== parent || !ev.data) return;
    if (ev.data.type === "wb-mark-selected" && !editorState.preview) {
      var el = ev.data.id ? document.querySelector('[data-sky-id="' + ev.data.id + '"]') : null;
      if (el && !el.hasAttribute("data-sky-slot")) positionQuickBar(el);
      else quickBar.style.display = "none";
    }
  });
  [
    ["✏️", "{{bridge.editText}}", function() {
      var el = document.querySelector('[data-sky-id="' + quickBar.getAttribute("data-target-id") + '"]');
      if (el) el.dispatchEvent(new MouseEvent("dblclick", { bubbles: true }));
    }],
    ["⧉", "创建副本", function() {
      send2({ type: "wb-ctx", id: quickBar.getAttribute("data-target-id"), op: "duplicate" });
    }],
    ["🗑", "{{bridge.delete}}", function() {
      send2({ type: "wb-ctx", id: quickBar.getAttribute("data-target-id"), op: "delete" });
    }]
  ].forEach(function(t) {
    var b = document.createElement("button");
    b.type = "button";
    b.textContent = t[0];
    b.title = t[1];
    b.setAttribute("aria-label", t[1]);
    b.addEventListener("click", function(e) {
      e.stopPropagation();
      t[2]();
    });
    quickBar.appendChild(b);
  });
  function send2(msg) {
    parent.postMessage(msg, location.origin);
  }
  var directStyle = document.createElement("style");
  directStyle.textContent = [
    "[data-sky-id].wb-editing{outline:2px solid #3d444f !important;cursor:text;}",
    "[contenteditable]{outline-offset:-2px;}",
    ".wb-ctx-menu{position:absolute;z-index:99999;min-width:160px;background:#fff;",
    "  border:1px solid #e5e7eb;border-radius:8px;box-shadow:0 8px 24px rgba(0,0,0,.14);",
    "  padding:4px;font-size:13px;color:#1a1d21;}",
    ".wb-ctx-menu button{display:block;width:100%;text-align:left;padding:6px 10px;",
    "  border:none;background:none;cursor:pointer;border-radius:6px;font-size:13px;color:inherit;}",
    ".wb-ctx-menu button:hover{background:#eceef1;}",
    ".wb-ctx-sep{height:1px;background:#e5e7eb;margin:4px 0;}",
    ".wb-ctx-group{padding:6px 10px 2px;font-size:11px;color:#6b7280;font-weight:600;}",
    ".wb-quick-bar{position:absolute;z-index:99998;display:none;gap:2px;",
    "  background:#1a1d21;border-radius:6px;padding:3px;box-shadow:0 4px 12px rgba(0,0,0,.25);}",
    ".wb-quick-bar button{border:none;background:none;cursor:pointer;font-size:13px;",
    "  padding:4px 8px;border-radius:4px;color:#fff;}",
    ".wb-quick-bar button:hover{background:rgba(255,255,255,.15);}"
  ].join("");
  document.head.appendChild(directStyle);
  window.addEventListener("message", function(ev) {
    if (ev.origin !== location.origin || !ev.data || ev.data.type !== "wb-patch") return;
    var el = document.querySelector('[data-sky-id="' + ev.data.id + '"]');
    if (el && ev.data.html) {
      var tmp = document.createElement("div");
      tmp.innerHTML = ev.data.html;
      var fresh = tmp.firstElementChild;
      if (fresh) {
        fresh.setAttribute("data-sky-id", ev.data.id);
        fresh.setAttribute("draggable", "true");
        if (el.classList.contains("wb-selected")) fresh.classList.add("wb-selected");
        el.replaceWith(fresh);
        applyEditorState();
      }
    }
    if (typeof ev.data.css === "string") {
      var st = document.getElementById("wb-live-css");
      if (!st) {
        st = document.createElement("style");
        st.id = "wb-live-css";
        document.head.appendChild(st);
      }
      st.textContent = ev.data.css;
    }
  });
  function applyEditorState() {
    document.documentElement.toggleAttribute("data-wb-preview", !!editorState.preview);
    document.querySelectorAll("[class]").forEach(function(element) {
      element.classList.forEach(function(cls) {
        if (cls.indexOf(WB_SKY_PREFIX) === 0) element.dataset.skyId = cls.slice(WB_SKY_PREFIX.length);
      });
    });
    editorState.nodes.forEach(function(node) {
      document.querySelectorAll('[data-sky-id="' + node.id + '"]').forEach(function(element) {
        var el = element;
        el.dataset.wbLocked = String(node.locked);
        el.dataset.wbHidden = String(node.hidden);
        el.draggable = !editorState.preview && !node.locked;
        element.classList.toggle("wb-empty-container", node.type === "core.container" && !element.querySelector("[data-sky-id]") && !element.textContent.trim());
        element.classList.toggle("wb-selected", !editorState.preview && node.id === editorState.selectedId);
      });
    });
    var selected = editorState.selectedId ? document.querySelector('[data-sky-id="' + editorState.selectedId + '"]') : null;
    if (!editorState.preview && selected && selected.dataset.wbLocked !== "true") positionQuickBar(selected);
    else quickBar.style.display = "none";
    if (editorState.preview) {
      insertBtn.style.display = "none";
      closeCtxMenu();
      clearDropMarks();
    }
  }
  var stateStyle = document.createElement("style");
  stateStyle.textContent = [
    ".wb-quick-label{color:#fff!important;font:500 11px/28px system-ui,sans-serif;padding:0 8px;max-width:180px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis;}",
    ".wb-quick-bar{background:#18181b!important;border-radius:5px!important;gap:0!important;}",
    ".wb-quick-bar button{color:#fff!important;min-width:28px;height:28px;}",
    'html:not([data-wb-preview]) [data-wb-hidden="true"]{display:block!important;opacity:.35;}',
    "html:not([data-wb-preview]) .wb-empty-container{min-height:96px;outline:1px dashed #bbb;outline-offset:-1px;position:relative;}",
    'html:not([data-wb-preview]) .wb-empty-container::after{content:"+ {{bridge.insert}}";position:absolute;inset:0;display:grid;place-items:center;font:12px system-ui;color:#888;pointer-events:none;}',
    "[data-wb-preview] [data-sky-id],[data-wb-preview] [data-sky-slot]{outline:none!important;cursor:revert!important;}",
    "[data-wb-preview] .wb-bridge-insert,[data-wb-preview] .wb-quick-bar,[data-wb-preview] .wb-ctx-menu{display:none!important;}"
  ].join("");
  document.head.appendChild(stateStyle);
  window.addEventListener("message", function(event) {
    if (event.origin !== location.origin || event.source !== parent || !event.data || event.data.type !== "wb-editor-state") return;
    editorState = event.data;
    applyEditorState();
  });
  window.addEventListener("scroll", function() {
    var selected = document.querySelector("[data-sky-id].wb-selected");
    if (selected && !editorState.preview) positionQuickBar(selected);
  }, { passive: true });
  window.addEventListener("resize", applyEditorState);
})();
