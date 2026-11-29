// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function eventElement(target) {
  return target instanceof Element ? target : null;
}
(function() {
  var editorState = { nodes: [], preview: false };
  var WB_SKY_PREFIX = "sky-c-";
  var ICON_SVG = {
    pencil: '<path d="M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z"/><path d="m15 5 4 4"/>',
    copy: '<rect width="14" height="14" x="8" y="8" rx="2" ry="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>',
    // 与 copy 区分：右键菜单里「复制到剪贴板」和「创建副本」相邻，同图标会误点。
    "copy-plus": '<rect width="14" height="14" x="8" y="8" rx="2" ry="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/><path d="M15 12v6"/><path d="M12 15h6"/>',
    scissors: '<circle cx="6" cy="6" r="3"/><path d="M8.12 8.12 12 12"/><path d="M20 4 8.12 15.88"/><circle cx="6" cy="18" r="3"/><path d="M14.8 14.8 20 20"/>',
    clipboard: '<path d="M11 14h10"/><path d="M16 4h2a2 2 0 0 1 2 2v1.344"/><path d="m17 18 4-4-4-4"/><path d="M8 4H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 1.793-1.113"/><rect x="8" y="2" width="8" height="4" rx="1"/>',
    "arrow-up": '<path d="m5 12 7-7 7 7"/><path d="M12 19V5"/>',
    "arrow-down": '<path d="M12 5v14"/><path d="m19 12-7 7-7-7"/>',
    sparkles: '<path d="M11.017 2.814a1 1 0 0 1 1.966 0l1.051 5.558a2 2 0 0 0 1.594 1.594l5.558 1.051a1 1 0 0 1 0 1.966l-5.558 1.051a2 2 0 0 0-1.594 1.594l-1.051 5.558a1 1 0 0 1-1.966 0l-1.051-5.558a2 2 0 0 0-1.594-1.594l-5.558-1.051a1 1 0 0 1 0-1.966l5.558-1.051a2 2 0 0 0 1.594-1.594z"/><path d="M20 2v4"/><path d="M22 4h-4"/><circle cx="4" cy="20" r="2"/>',
    pointer: '<path d="M14 4.1 12 6"/><path d="m5.1 8-2.9-.8"/><path d="m6 12-1.9 2"/><path d="M7.2 2.2 8 5.1"/><path d="M9.037 9.69a.498.498 0 0 1 .653-.653l11 4.5a.5.5 0 0 1-.074.949l-4.349 1.041a1 1 0 0 0-.74.739l-1.04 4.35a.5.5 0 0 1-.95.074z"/>',
    trash: '<path d="M10 11v6"/><path d="M14 11v6"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M3 6h18"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>'
  };
  function iconSvg(name) {
    return '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + (ICON_SVG[name] || "") + "</svg>";
  }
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
  window.__WB_CANVAS__ = true;
  ["data-autoplay", "data-countdown"].forEach(function(attr) {
    document.querySelectorAll("[" + attr + "]").forEach(function(el) {
      el.removeAttribute(attr);
    });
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
    "[data-sky-id]{cursor:pointer;}",
    "html.wb-geometry-sort [data-sky-id]{cursor:grab;}",
    // 悬停用点线 + 更低透明度，并且只落在**最内层**节点上（JS 见下方 mouseover）：
    // 纯 CSS :hover 会把整条祖先链都描一圈，视觉上就是「每层都有边框」。
    "[data-sky-id].wb-hover{outline:1px dashed rgba(59,130,246,.55);outline-offset:2px;}",
    ".wb-bridge-insert{",
    "  position:absolute;z-index:99998;left:50%;transform:translateX(-50%);",
    "  padding:4px 12px;font-size:12px;line-height:1.6;white-space:nowrap;",
    "  color:#fff;background:#18181b;border:none;border-radius:999px;cursor:pointer;",
    "  box-shadow:0 2px 10px rgba(24,24,27,.4);",
    "}",
    ".wb-bridge-insert:hover{background:#38383d;}",
    // 拖放落点：before/after 是贴着元素外侧的 3px 色条，inside 是外侧虚线框。
    "[data-sky-id].wb-drop-before{box-shadow:0 -3px 0 0 #3b82f6;}",
    "[data-sky-id].wb-drop-after{box-shadow:0 3px 0 0 #3b82f6;}",
    "[data-sky-id].wb-drop-inside{outline:2px dashed #3b82f6;outline-offset:2px;}",
    // 结构槽位（页眉 / 页脚）：紫色系，与普通节点的蓝区分开 —— 它不是本页的节点。
    // 选择器用 .wb-slot 而非 [data-sky-slot]，因为槽位框架（data-sky-slot-frame）也带这个类。
    ".wb-slot{outline:1px dashed rgba(139,92,246,.5);outline-offset:2px;}",
    ".wb-slot:hover{outline:2px dashed #8b5cf6;}",
    ".wb-slot[data-sky-degrade]{min-height:44px;box-sizing:border-box;}"
  ].join("");
  document.head.appendChild(style);
  var hoverEl = null;
  function setHover(el) {
    if (hoverEl === el) return;
    if (hoverEl) hoverEl.classList.remove("wb-hover");
    hoverEl = el;
    if (!el || editorState.preview) return;
    if (el.hasAttribute("data-sky-slot") || el.classList.contains("wb-selected")) return;
    el.classList.add("wb-hover");
  }
  document.addEventListener("mouseover", function(ev) {
    var overEl = eventElement(ev.target);
    setHover(editorState.preview || !overEl ? null : overEl.closest("[data-sky-id]"));
  }, true);
  document.addEventListener("mouseleave", function() {
    setHover(null);
  }, true);
  var REPLAY_MS = 2400;
  var replayTimer = 0;
  var replayEl = null;
  function replayAnimations(el) {
    if (!el || editorState.preview || el.hasAttribute("data-sky-slot")) return;
    if (typeof el.getAnimations !== "function") return;
    if (!el.getAnimations().length) return;
    window.clearTimeout(replayTimer);
    if (replayEl && replayEl !== el) replayEl.classList.remove("wb-anim-replay");
    replayEl = el;
    el.classList.add("wb-anim-replay");
    var inlineAnim = el.style.animation;
    el.style.animation = "none";
    void el.offsetWidth;
    el.style.animation = inlineAnim;
    replayTimer = window.setTimeout(function() {
      if (replayEl) replayEl.classList.remove("wb-anim-replay");
      replayEl = null;
    }, REPLAY_MS);
  }
  var CANVAS_INTERACTIVE = '[data-prev],[data-next],[data-goto],[data-slide-to],.gallery-prev,.gallery-next,.gallery-dot,.sky-slider-dot,.sky-ifc-dot,.sky-tabs > .sky-tabs-nav > label,.sky-tabs > .sky-tabs-nav > input,.sky-accordion > .sky-accordion-item > summary,button,summary,label,input,select,textarea,[role="switch"],[role="tab"],[role="radio"],[role="checkbox"],[role="slider"],[role="button"]';
  document.addEventListener("click", function(ev) {
    if (editorState.preview) return;
    var clickEl = eventElement(ev.target);
    if (clickEl?.closest("[data-wb-geometry],[data-wb-ruler],[data-wb-guides]")) return;
    if (clickEl && clickEl.closest(CANVAS_INTERACTIVE)) {
      var owner = clickEl.closest("[data-sky-id]");
      if (owner) parent.postMessage({ type: "wb-select", id: owner.getAttribute("data-sky-id") }, location.origin);
      return;
    }
    var slotEl = clickEl ? clickEl.closest("[data-sky-slot]") : null;
    if (slotEl) {
      ev.preventDefault();
      ev.stopPropagation();
      parent.postMessage({
        type: "wb-slot-select",
        slot: slotEl.getAttribute("data-sky-slot") || "",
        ref: slotEl.getAttribute("data-sky-slot-ref") || slotEl.getAttribute("data-sky-ref") || "",
        refKind: slotEl.getAttribute("data-sky-slot-ref-kind") || "",
        degrade: slotEl.getAttribute("data-sky-degrade") || "",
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
  document.addEventListener("submit", function(ev) {
    if (editorState.preview) return;
    ev.preventDefault();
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
  function visibleSlideOwner(container) {
    var viewport = container.querySelector("[data-viewport]");
    if (!viewport) return null;
    var slides = container.querySelectorAll(".sky-slide");
    if (!slides.length) return null;
    var base = viewport.getBoundingClientRect().left;
    var best = null;
    var bestDist = Infinity;
    for (var i = 0; i < slides.length; i++) {
      var d = Math.abs(slides[i].getBoundingClientRect().left - base);
      if (d < bestDist) {
        bestDist = d;
        best = slides[i];
      }
    }
    return best ? best.querySelector("[data-sky-id]") : null;
  }
  window.addEventListener("message", function(ev) {
    if (ev.origin !== location.origin || ev.source !== parent || !ev.data) return;
    if (ev.data.type === "wb-editor-refresh") {
      applyEditorState();
      return;
    }
    if (ev.data.type === "wb-mark-selected" && !editorState.preview) {
      var prev = document.querySelector("[data-sky-id].wb-selected");
      if (prev) prev.classList.remove("wb-selected");
      var el = ev.data.id ? document.querySelector('[data-sky-id="' + ev.data.id + '"]') : null;
      if (el) {
        el.classList.add("wb-selected");
        setHover(null);
        var rect = el.getBoundingClientRect();
        if (el.hasAttribute("data-sky-slot")) {
          insertBtn.style.display = "none";
        } else {
          insertBtn.style.display = "block";
          var slideOwner = visibleSlideOwner(el);
          insertBtn.setAttribute("data-target-id", slideOwner ? slideOwner.getAttribute("data-sky-id") || ev.data.id : ev.data.id);
          insertBtn.style.top = rect.bottom + window.scrollY + 4 + "px";
          insertBtn.style.left = rect.left + rect.width / 2 + window.scrollX + "px";
        }
      } else {
        insertBtn.style.display = "none";
      }
    }
    if (ev.data.type === "wb-replay-anim" && !editorState.preview) {
      var replayTarget = document.querySelector("[data-sky-id].wb-selected");
      if (replayTarget) replayAnimations(replayTarget);
    }
  });
  function normalizeFieldText(v) {
    return (v || "").replace(/\s+/g, " ").trim();
  }
  function startFieldEdit(target, owner) {
    if (target.isContentEditable) return;
    var field = target.getAttribute("data-wb-field") || "";
    var ownerId = owner.getAttribute("data-sky-id") || "";
    if (!field || !ownerId) return;
    var originalHTML = target.innerHTML;
    var originalText = normalizeFieldText(target.textContent);
    var selection = window.getSelection();
    var originalRange = selection && selection.rangeCount ? selection.getRangeAt(0).cloneRange() : null;
    var finished = false;
    target.setAttribute("contenteditable", "plaintext-only");
    target.setAttribute("draggable", "false");
    if (!target.textContent) target.innerHTML = "<br>";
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
      var next = normalizeFieldText(target.textContent);
      if (save && next !== originalText) {
        parent.postMessage({
          type: "wb-edit-field",
          id: ownerId,
          field,
          value: next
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
  }
  function enterTextEdit(id) {
    var el = document.querySelector('[data-sky-id="' + id + '"]');
    if (!el) return;
    var host = el.matches("[data-wb-field]") ? el : el.querySelector("[data-wb-field]");
    (host || el).dispatchEvent(new MouseEvent("dblclick", { bubbles: true }));
  }
  document.addEventListener("dblclick", function(ev) {
    var dblEl = eventElement(ev.target);
    if (editorState.preview || !dblEl || dblEl.closest('[data-wb-locked="true"]')) return;
    if (dblEl.closest("[data-sky-slot]")) return;
    var found = dblEl.closest("[data-sky-id]");
    if (!found) return;
    var nodeFact = editorState.nodes.find(function(node) {
      return node.id === found.dataset.skyId;
    });
    if (nodeFact && nodeFact.type === "core.text" && !nodeFact.locked) {
      ev.preventDefault();
      ev.stopPropagation();
      window.parent.postMessage({ type: "wb-open-text-panel", id: nodeFact.id }, window.location.origin);
      return;
    }
    var fieldEl = dblEl.closest("[data-wb-field]");
    if (fieldEl && fieldEl.closest("[data-sky-id]") === found) {
      ev.preventDefault();
      ev.stopPropagation();
      startFieldEdit(fieldEl, found);
      return;
    }
    var textTarget = /^(H[1-6]|P|A|BUTTON|BLOCKQUOTE|SPAN)$/.test(found.tagName) ? found : found.querySelector(".sky-heading-main");
    if (!textTarget || found.querySelector("[data-sky-id]")) return;
    const target = textTarget;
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
          id: found.getAttribute("data-sky-id"),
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
        degrade: slotHit.getAttribute("data-sky-degrade") || "",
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
    function item(icon, label, action) {
      var b = document.createElement("button");
      b.type = "button";
      var ico = document.createElement("span");
      ico.className = "wb-ctx-ico";
      if (icon) {
        ico.innerHTML = iconSvg(icon);
      }
      b.appendChild(ico);
      var text = document.createElement("span");
      text.textContent = label;
      b.appendChild(text);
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
    function submenu(icon, label, build) {
      var wrap = document.createElement("div");
      wrap.className = "wb-ctx-sub-wrap";
      var b = document.createElement("button");
      b.type = "button";
      b.className = "wb-ctx-parent";
      var ico = document.createElement("span");
      ico.className = "wb-ctx-ico";
      if (icon) ico.innerHTML = iconSvg(icon);
      b.appendChild(ico);
      var text = document.createElement("span");
      text.textContent = label;
      b.appendChild(text);
      var sub = document.createElement("div");
      sub.className = "wb-ctx-sub";
      function open() {
        wrap.classList.add("is-open");
        var r = sub.getBoundingClientRect();
        wrap.classList.toggle("is-flip", r.right > window.innerWidth - 8);
      }
      b.addEventListener("click", function(e) {
        e.stopPropagation();
        if (wrap.classList.contains("is-open")) wrap.classList.remove("is-open");
        else open();
      });
      b.addEventListener("pointerenter", open);
      wrap.addEventListener("pointerleave", function() {
        wrap.classList.remove("is-open");
      });
      build(function(icon2, label2, action2) {
        var sb = document.createElement("button");
        sb.type = "button";
        var si = document.createElement("span");
        si.className = "wb-ctx-ico";
        if (icon2) si.innerHTML = iconSvg(icon2);
        sb.appendChild(si);
        var st = document.createElement("span");
        st.textContent = label2;
        sb.appendChild(st);
        sb.addEventListener("click", function(e) {
          e.stopPropagation();
          closeCtxMenu();
          action2();
        });
        sub.appendChild(sb);
      });
      wrap.appendChild(b);
      wrap.appendChild(sub);
      ctxMenu.appendChild(wrap);
    }
    item("pencil", "{{bridge.editText}}", function() {
      enterTextEdit(id || "");
    });
    item("maximize", "适应内容大小", function() {
      document.dispatchEvent(new CustomEvent("wb-fit-content", { detail: { id } }));
    });
    item("palette", "样式", function() {
      send({ type: "wb-ctx", id, op: "style" });
    });
    item("move", "切换自由 / 排序模式", function() {
      send({ type: "wb-ctx", id, op: "geometry-mode" });
    });
    item("arrow-up", "按视觉整理顺序", function() {
      send({ type: "wb-ctx", id, op: "sort-visual" });
    });
    item("box", "包裹为容器", function() {
      send({ type: "wb-ctx", id, op: "wrap-container" });
    });
    separator();
    item("copy", "{{bridge.copy}}", function() {
      send({ type: "wb-ctx", id, op: "copy" });
    });
    item("copy-plus", DUPLICATE_LABEL, function() {
      send({ type: "wb-ctx", id, op: "duplicate" });
    });
    item("scissors", "{{bridge.cut}}", function() {
      send({ type: "wb-ctx", id, op: "cut" });
    });
    item("clipboard", "{{bridge.pasteInside}}", function() {
      send({ type: "wb-ctx", id, op: "paste-inside" });
    });
    separator();
    submenu("arrow-up", "排列", function(add) {
      add("arrow-up", "{{bridge.moveUp}}", function() {
        send({ type: "wb-ctx", id, op: "move-up" });
      });
      add("arrow-down", "{{bridge.moveDown}}", function() {
        send({ type: "wb-ctx", id, op: "move-down" });
      });
    });
    submenu("layers", "选择", function(add) {
      add("", "选择父级", function() {
        send({ type: "wb-ctx", id, op: "select-parent" });
      });
      add("", "选择内部组件", function() {
        send({ type: "wb-ctx", id, op: "select-inside" });
      });
      add("", "继承当前端几何", function() {
        send({ type: "wb-ctx", id, op: "reset-geometry" });
      });
    });
    submenu("move", "尺寸", function(add) {
      add("ruler", "切换宽度单位", function() {
        send({ type: "wb-ctx", id, op: "geometry-unit" });
      });
      add("maximize", "锁定缩放比例", function() {
        send({ type: "wb-ctx", id, op: "geometry-ratio" });
      });
    });
    submenu("sparkles", "入场动画", function(add) {
      ["fade-in-up", "zoom-in", "slide-in-up", "blur-in"].forEach(function(eff) {
        add("", eff, function() {
          send({ type: "wb-ctx", id, op: "entrance", value: eff });
        });
      });
    });
    item("pointer", "{{bridge.hoverLift}}", function() {
      send({ type: "wb-ctx", id, op: "hover", value: "lift" });
    });
    separator();
    item("trash", "{{bridge.delete}}", function() {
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
  var DUPLICATE_LABEL = "创建副本";
  var directStyle = document.createElement("style");
  directStyle.textContent = [
    "[data-sky-id].wb-editing{outline:2px solid #3b82f6 !important;outline-offset:2px;cursor:text;}",
    ".wb-ctx-menu{position:absolute;z-index:99999;min-width:160px;background:#fff;",
    "  border:1px solid #e5e7eb;border-radius:8px;box-shadow:0 8px 24px rgba(0,0,0,.14);",
    "  padding:4px;font-size:13px;color:#1a1d21;}",
    ".wb-ctx-menu button{display:flex;align-items:center;gap:8px;width:100%;text-align:left;padding:6px 10px;",
    "  border:none;background:none;cursor:pointer;border-radius:6px;font-size:13px;color:inherit;}",
    ".wb-ctx-menu button:hover{background:#eceef1;}",
    ".wb-ctx-ico{display:inline-flex;flex:none;width:15px;height:15px;color:#6b7280;}",
    ".wb-ctx-ico svg{width:15px;height:15px;display:block;}",
    ".wb-ctx-sep{height:1px;background:#e5e7eb;margin:4px 0;}",
    ".wb-ctx-sub-wrap{position:relative;}",
    '.wb-ctx-parent::after{content:"›";margin-left:auto;color:#9ca3af;font-size:14px;line-height:1;}',
    ".wb-ctx-sub{position:absolute;left:calc(100% + 4px);top:-4px;display:none;min-width:170px;background:#fff;",
    "  border:1px solid #e5e7eb;border-radius:8px;box-shadow:0 8px 24px rgba(0,0,0,.14);padding:4px;z-index:100000;}",
    ".wb-ctx-sub-wrap.is-open>.wb-ctx-sub{display:block;}",
    ".wb-ctx-sub-wrap.is-flip>.wb-ctx-sub{left:auto;right:calc(100% + 4px);}",
    ".wb-ctx-group{display:flex;align-items:center;gap:6px;padding:6px 10px 2px;font-size:11px;color:#6b7280;font-weight:600;}",
    ".wb-ctx-group svg{width:13px;height:13px;flex:none;}",
    "  background:#1a1d21;border-radius:6px;padding:3px;box-shadow:0 4px 12px rgba(0,0,0,.25);}",
    "  border:none;background:none;cursor:pointer;padding:5px 7px;border-radius:4px;color:#fff;}"
  ].join("");
  document.head.appendChild(directStyle);
  window.addEventListener("message", function(ev) {
    if (ev.origin !== location.origin || !ev.data || ev.data.type !== "wb-patch") return;
    if (typeof ev.data.css === "string") {
      var st = document.getElementById("wb-live-css");
      if (!st) {
        st = document.createElement("style");
        st.id = "wb-live-css";
        document.head.appendChild(st);
      }
      st.textContent = ev.data.css;
    }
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
        var reinit = window.__WB_REINIT_ENHANCE__;
        if (typeof reinit === "function") reinit();
      }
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
        element.classList.remove("wb-empty-placeholder");
        var styleMap = el.computedStyleMap?.();
        var authoredHeight = styleMap?.get("height")?.toString() || "auto";
        var minHeight = getComputedStyle(el).minHeight;
        element.classList.toggle("wb-empty-placeholder", el.classList.contains("wb-empty-container") && authoredHeight === "auto" && (minHeight === "0px" || minHeight === "auto"));
        element.classList.toggle("wb-selected", !editorState.preview && node.id === editorState.selectedId);
      });
    });
    var selected = editorState.selectedId ? document.querySelector('[data-sky-id="' + editorState.selectedId + '"]') : null;
    if (editorState.preview) {
      insertBtn.style.display = "none";
      closeCtxMenu();
      clearDropMarks();
      setHover(null);
    }
  }
  var stateStyle = document.createElement("style");
  stateStyle.textContent = [
    // 画布内重播动效用的临时类：只在选中 / 局部刷新后挂 2.4s，不写进发布产物。
    ".wb-anim-replay{animation-timeline:auto!important;animation-range:normal!important;}",
    'html:not([data-wb-preview]) [data-wb-hidden="true"]{display:block!important;opacity:.35;}',
    // 空容器占位：同样画在外侧；选中时让位给 .wb-selected 的实线轮廓（这条选择器权重更高）。
    "html:not([data-wb-preview]) .wb-empty-container:not(.wb-selected){outline:1px dashed rgba(59,130,246,.4);outline-offset:2px;}",
    ":where(html:not([data-wb-preview]) .wb-empty-placeholder){min-height:96px;}",
    'html:not([data-wb-preview]) .wb-empty-container::after{content:"+ {{bridge.insert}}";position:absolute;inset:0;display:grid;place-items:center;font:12px system-ui;color:#888;pointer-events:none;}',
    "[data-wb-preview] [data-sky-id],[data-wb-preview] [data-sky-slot]{outline:none!important;cursor:revert!important;}",
    "[data-wb-preview] .wb-bridge-insert,[data-wb-preview] .wb-ctx-menu{display:none!important;}"
  ].join("");
  document.head.appendChild(stateStyle);
  window.addEventListener("message", function(event) {
    if (event.origin !== location.origin || event.source !== parent || !event.data || event.data.type !== "wb-editor-state") return;
    editorState = event.data;
    applyEditorState();
  });
  document.addEventListener("scroll", function() {
    var selected = document.querySelector("[data-sky-id].wb-selected");
    if (!selected || editorState.preview) return;
  }, { capture: true, passive: true });
  window.addEventListener("resize", applyEditorState);
})();
