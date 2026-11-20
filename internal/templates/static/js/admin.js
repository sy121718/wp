// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  document.addEventListener("wbui:drawer-open", function(e) {
    var body = e.detail;
    if (!body || !body.body) return;
    applyParentFilter(body.body);
  });
  function applyParentFilter(scope) {
    var rawTypeSel = scope.querySelector('select[name="type"]');
    var rawParentSel = scope.querySelector('select[name="parent_id"]');
    if (!rawTypeSel || !rawParentSel) return;
    var typeSel = rawTypeSel;
    var parentSel = rawParentSel;
    var filter = function() {
      var t = parseInt(typeSel.value, 10);
      var allow = t === 1 ? ["1"] : t === 3 ? ["2"] : ["1", "2"];
      Array.prototype.forEach.call(parentSel.querySelectorAll("option"), function(o) {
        if (o.value === "0") return;
        var ok = o.getAttribute("data-self") !== "1" && allow.indexOf(o.getAttribute("data-type") || "") >= 0;
        o.hidden = !ok;
        o.disabled = !ok;
        if (!ok && o.selected) parentSel.value = "0";
      });
    };
    typeSel.addEventListener("change", filter);
    filter();
  }
  (function initSidebar() {
    var rail = document.querySelector(".rail");
    var subnav = document.querySelector(".subnav");
    if (!rail) return;
    const railEl = rail;
    var mobileNav = window.matchMedia("(max-width: 1023px)");
    var pinned = document.body.classList.contains("sidebar-pinned") || document.cookie.indexOf("sidebar_pinned=1") >= 0;
    function setCookie(name, value) {
      document.cookie = name + "=" + value + "; path=/; max-age=31536000; SameSite=Lax";
    }
    function setCollapsed(v) {
      if (mobileNav.matches) return;
      document.body.classList.toggle("sidebar-collapsed", v);
      setCookie("sidebar_open", v ? "0" : "1");
    }
    function labelOf(btn, key, fallback) {
      return btn && btn.dataset && btn.dataset[key] || fallback;
    }
    function applyPin() {
      document.body.classList.toggle("sidebar-pinned", pinned);
      var btn = document.getElementById("pinBtn");
      if (btn) {
        btn.classList.toggle("is-on", pinned);
        var txt = document.getElementById("pinText");
        if (txt) txt.textContent = labelOf(btn, pinned ? "labelPinned" : "labelPin", pinned ? "已固定" : "固定侧栏");
        var hint = document.getElementById("pinHint");
        if (hint) hint.textContent = labelOf(btn, pinned ? "hintPinned" : "hintUnpinned", pinned ? "导航后保持展开" : "点击菜单后收起");
      }
      setCookie("sidebar_pinned", pinned ? "1" : "0");
    }
    var activeGroup = document.querySelector(".subnav-group.is-active");
    var currentKey = activeGroup ? activeGroup.dataset.group : null;
    railEl.addEventListener("click", function(e) {
      var btn = e.target.closest(".rail-btn[data-group]");
      if (!btn) return;
      if (!document.querySelector(".subnav")) {
        var first = btn.getAttribute("data-first-url");
        if (first) location.href = first;
        return;
      }
      var key = btn.getAttribute("data-group");
      var collapsed = document.body.classList.contains("sidebar-collapsed");
      if (!mobileNav.matches && key === currentKey && !collapsed) {
        setCollapsed(true);
        return;
      }
      currentKey = key;
      Array.prototype.forEach.call(railEl.querySelectorAll(".rail-btn"), function(b) {
        b.classList.toggle("is-active", b === btn);
      });
      Array.prototype.forEach.call(document.querySelectorAll(".subnav-group"), function(g) {
        g.classList.toggle("is-active", g.getAttribute("data-group") === key);
      });
      setCollapsed(false);
    });
    if (subnav) subnav.addEventListener("click", function(e) {
      var toggle = e.target.closest(".tree-toggle");
      if (!toggle) return;
      e.preventDefault();
      e.stopPropagation();
      toggle.closest(".tree-node").classList.toggle("is-open");
    });
    if (subnav) subnav.addEventListener("click", function(e) {
      var link = e.target.closest("a.tree-link, a.subnav-overview");
      if (!link) return;
      if (pinned) return;
      setCollapsed(true);
    });
    var mainArea = document.querySelector(".admin-main");
    if (mainArea) {
      mainArea.addEventListener("click", function() {
        if (mobileNav.matches) return;
        if (pinned) return;
        if (document.body.classList.contains("sidebar-collapsed")) return;
        setCollapsed(true);
      });
    }
    document.addEventListener("keydown", function(e) {
      if (e.key !== "Escape") return;
      if (mobileNav.matches) return;
      if (pinned) return;
      if (document.body.classList.contains("drawer-open")) return;
      if (document.body.classList.contains("sidebar-collapsed")) return;
      setCollapsed(true);
    });
    var pinBtn = document.getElementById("pinBtn");
    if (pinBtn) {
      pinBtn.addEventListener("click", function(e) {
        e.stopPropagation();
        pinned = !pinned;
        applyPin();
        if (pinned) setCollapsed(false);
      });
    }
    applyPin();
  })();
  (function initNavDrawer() {
    var rawToggle = document.getElementById("navToggle");
    if (!rawToggle) return;
    const toggle = rawToggle;
    var scrim = document.querySelector("[data-nav-scrim]");
    var mq = window.matchMedia("(max-width: 1023px)");
    function label(key, fallback) {
      return toggle.dataset && toggle.dataset[key] || fallback;
    }
    function isOpen() {
      return document.body.classList.contains("nav-open");
    }
    function setOpen(open) {
      document.body.classList.toggle("nav-open", open);
      toggle.setAttribute("aria-expanded", open ? "true" : "false");
      var text = label(open ? "labelClose" : "labelOpen", open ? "关闭导航" : "打开导航");
      toggle.setAttribute("aria-label", text);
      toggle.title = text;
    }
    toggle.addEventListener("click", function() {
      setOpen(!isOpen());
    });
    if (scrim) scrim.addEventListener("click", function() {
      setOpen(false);
    });
    document.addEventListener("keydown", function(e) {
      if (e.key !== "Escape" || !isOpen()) return;
      e.stopPropagation();
      setOpen(false);
      toggle.focus();
    }, true);
    function onBreakpoint() {
      if (!mq.matches) setOpen(false);
    }
    if (mq.addEventListener) mq.addEventListener("change", onBreakpoint);
    else if (mq.addListener) mq.addListener(onBreakpoint);
  })();
})();
(function() {
  "use strict";
  function popOf(host) {
    return host.querySelector(".help-pop");
  }
  function btnOf(host) {
    return host.querySelector(".help-btn");
  }
  function close(host) {
    if (!host) return;
    host.removeAttribute("data-open");
    var b = btnOf(host);
    if (b) b.setAttribute("aria-expanded", "false");
  }
  function closeAll(except) {
    var open = document.querySelectorAll(".help[data-open]");
    for (var i = 0; i < open.length; i++) {
      if (open[i] !== except) close(open[i]);
    }
  }
  function align(host) {
    var pop = popOf(host);
    if (!pop) return;
    host.removeAttribute("data-align");
    var r = pop.getBoundingClientRect();
    if (r.right > window.innerWidth - 8) host.setAttribute("data-align", "end");
  }
  document.addEventListener("click", function(e) {
    var target = e.target;
    var host = target && target.closest ? target.closest(".help") : null;
    if (!host) {
      closeAll(null);
      return;
    }
    if (!target.closest(".help-btn")) {
      closeAll(host);
      return;
    }
    var on = host.hasAttribute("data-open");
    closeAll(host);
    if (on) {
      close(host);
      return;
    }
    host.setAttribute("data-open", "");
    var b = btnOf(host);
    if (b) b.setAttribute("aria-expanded", "true");
    align(host);
  });
  document.addEventListener("keydown", function(e) {
    if (e.key === "Escape" || e.key === "Esc") closeAll(null);
  });
  document.addEventListener("focusin", function(e) {
    var target = e.target;
    var host = target && target.closest ? target.closest(".help") : null;
    closeAll(host);
  });
  document.addEventListener("mouseover", function(e) {
    var target = e.target;
    var host = target && target.closest ? target.closest(".help") : null;
    if (!host || host.dataset.helpAligned) return;
    host.dataset.helpAligned = "1";
    const aligned = host;
    requestAnimationFrame(function() {
      align(aligned);
    });
  });
  window.addEventListener("resize", function() {
    var hosts = document.querySelectorAll(".help[data-help-aligned]");
    for (var i = 0; i < hosts.length; i++) delete hosts[i].dataset.helpAligned;
  });
})();
(function() {
  function refresh(el) {
    var out = document.querySelector('[data-counter-out="' + el.id + '"]');
    if (!out) return;
    var max = parseInt(el.getAttribute("data-counter") || "", 10) || 0;
    var n = (el.value || "").length;
    var tpl = out.getAttribute("data-counter-template") || "{n} / {max}";
    out.textContent = tpl.replace("{n}", String(n)).replace("{max}", String(max));
    out.classList.toggle("is-over", max > 0 && n > max);
  }
  document.addEventListener("input", function(e) {
    var t = e.target;
    if (t && t.hasAttribute && t.hasAttribute("data-counter")) refresh(t);
  });
  document.addEventListener("wbui:drawer-open", function() {
    Array.prototype.forEach.call(document.querySelectorAll("[data-counter]"), function(el) {
      refresh(el);
    });
  });
})();
(function() {
  function filterScope(el) {
    return el.closest && el.closest(".list-card, .card, form") || document;
  }
  function applyFilter(input) {
    var scope = filterScope(input);
    var raw = (input.value || "").trim().toLowerCase();
    var terms = raw ? raw.split(/\s+/) : [];
    var rows = scope.querySelectorAll("[data-filter-text]");
    var shown = 0;
    Array.prototype.forEach.call(rows, function(row) {
      var hay = (row.getAttribute("data-filter-text") || "").toLowerCase();
      var hit = true;
      for (var i = 0; i < terms.length; i++) {
        if (hay.indexOf(terms[i]) < 0) {
          hit = false;
          break;
        }
      }
      row.hidden = !hit;
      if (hit) shown++;
      if (!hit && row.querySelector) {
        var box = row.querySelector("[data-check-item]");
        if (box && box.checked) {
          box.checked = false;
          box.dispatchEvent(new Event("change", { bubbles: true }));
        }
      }
    });
    var note = scope.querySelector("[data-filter-empty]");
    if (note) note.hidden = !(terms.length > 0 && shown === 0);
  }
  document.addEventListener("input", function(e) {
    var t = e.target;
    if (t && t.hasAttribute && t.hasAttribute("data-filter-input")) applyFilter(t);
  });
  document.addEventListener("wbui:drawer-open", function() {
    Array.prototype.forEach.call(document.querySelectorAll("[data-filter-input]"), function(el) {
      applyFilter(el);
    });
  });
})();
(function() {
  function activate(root, target) {
    var tabs = root.querySelectorAll('[role="tab"]');
    Array.prototype.forEach.call(tabs, function(t) {
      var on = t === target;
      t.setAttribute("aria-selected", on ? "true" : "false");
      t.setAttribute("tabindex", on ? "0" : "-1");
      var id = t.getAttribute("aria-controls");
      var panel = id ? root.querySelector("#" + id) : null;
      if (panel) panel.hidden = !on;
    });
    document.dispatchEvent(new CustomEvent("wbui:tabs-change", {
      detail: { root, tab: target, panel: target.getAttribute("aria-controls") || "" }
    }));
  }
  function tabOf(node) {
    if (!node || !node.closest) return null;
    var tab = node.closest('[role="tab"]');
    return tab && tab.closest("[data-tabs]") ? tab : null;
  }
  document.addEventListener("click", function(e) {
    var tab = tabOf(e.target);
    if (!tab) return;
    activate(tab.closest("[data-tabs]"), tab);
    tab.focus();
  });
  document.addEventListener("keydown", function(e) {
    var tab = tabOf(e.target);
    if (!tab) return;
    var root = tab.closest("[data-tabs]");
    var tabs = Array.prototype.slice.call(root.querySelectorAll('[role="tab"]'));
    var i = tabs.indexOf(tab);
    var next = null;
    if (e.key === "ArrowRight") next = tabs[(i + 1) % tabs.length];
    else if (e.key === "ArrowLeft") next = tabs[(i - 1 + tabs.length) % tabs.length];
    else if (e.key === "Home") next = tabs[0];
    else if (e.key === "End") next = tabs[tabs.length - 1];
    if (!next) return;
    e.preventDefault();
    activate(root, next);
    next.focus();
  });
})();
(function() {
  var boxes = document.querySelectorAll("[data-check-all]");
  if (!boxes.length) return;
  function scopeOf(el) {
    return el.closest && el.closest("form") || document;
  }
  function isFilteredOut(el) {
    var tr = el && el.closest ? el.closest("tr") : null;
    return !!(tr && tr.hidden);
  }
  function refresh(scope) {
    var items = scope.querySelectorAll("[data-check-item]");
    var visible = 0;
    var checked = 0;
    Array.prototype.forEach.call(items, function(it) {
      var tr = it.closest ? it.closest("tr") : null;
      if (tr) tr.classList.toggle("is-selected", !!it.checked);
      if (isFilteredOut(it)) return;
      visible++;
      if (it.checked) checked++;
    });
    var box = scope.querySelector("[data-check-all]");
    if (box) {
      box.checked = checked > 0 && checked === visible;
      box.indeterminate = checked > 0 && checked < visible;
    }
    var bar = scope.querySelector("[data-bulk-bar]");
    if (bar) bar.hidden = checked === 0;
    var count = scope.querySelector("[data-bulk-count]");
    if (count) {
      var tpl = count.getAttribute("data-bulk-template") || "已选 {n} 项";
      count.textContent = tpl.replace("{n}", String(checked));
    }
  }
  Array.prototype.forEach.call(boxes, function(box) {
    box.addEventListener("change", function() {
      var scope = scopeOf(box);
      Array.prototype.forEach.call(scope.querySelectorAll("[data-check-item]"), function(it) {
        if (isFilteredOut(it)) return;
        it.checked = box.checked;
      });
      refresh(scope);
    });
  });
  document.addEventListener("change", function(e) {
    var t = e.target;
    if (!t || !t.hasAttribute || !t.hasAttribute("data-check-item")) return;
    refresh(scopeOf(t));
  });
  document.addEventListener("input", function(e) {
    var t = e.target;
    if (!t || !t.hasAttribute || !t.hasAttribute("data-filter-input")) return;
    Array.prototype.forEach.call(boxes, function(b) {
      refresh(scopeOf(b));
    });
  });
})();
(function() {
  var canHover = !!(window.matchMedia && window.matchMedia("(hover: hover)").matches);
  function closest(el, sel) {
    return el && el.closest ? el.closest(sel) : null;
  }
  function rootOf(el) {
    return closest(el, "[data-panel-preview]");
  }
  function setOpen(root, on) {
    var btn = root.querySelector("[data-panel-preview-toggle]");
    var pop = root.querySelector(".nav-panel-preview-pop");
    var frame = root.querySelector("[data-panel-preview-frame]");
    if (!btn || !pop || !frame) return;
    if (on && !frame.getAttribute("src")) {
      frame.setAttribute("src", btn.getAttribute("data-preview-src") || "");
    }
    pop.hidden = !on;
    btn.setAttribute("aria-expanded", on ? "true" : "false");
    root.classList.toggle("is-open", on);
  }
  function setPinned(root, on) {
    root.classList.toggle("is-pinned", on);
  }
  function close(root) {
    setPinned(root, false);
    setOpen(root, false);
  }
  function focusTrigger(root) {
    var btn = root.querySelector("[data-panel-preview-toggle]");
    if (btn) btn.focus();
  }
  function closeAll(except) {
    var open = document.querySelectorAll("[data-panel-preview].is-open, [data-panel-preview].is-pinned");
    Array.prototype.forEach.call(open, function(root) {
      if (root !== except) close(root);
    });
  }
  document.addEventListener("click", function(e) {
    var target = e.target;
    var root = rootOf(target);
    if (root) {
      if (closest(target, "[data-panel-preview-close]")) {
        e.preventDefault();
        close(root);
        focusTrigger(root);
        return;
      }
      if (closest(target, "[data-panel-preview-toggle]")) {
        e.preventDefault();
        if (root.classList.contains("is-pinned")) {
          close(root);
        } else {
          closeAll(root);
          setPinned(root, true);
          setOpen(root, true);
        }
        return;
      }
    }
    closeAll(root);
  });
  document.addEventListener("keydown", function(e) {
    if (e.key !== "Escape") return;
    var open = document.querySelector("[data-panel-preview].is-open");
    if (!open) return;
    e.preventDefault();
    e.stopPropagation();
    close(open);
    focusTrigger(open);
  }, true);
  if (canHover) {
    document.addEventListener("mouseover", function(e) {
      var root = rootOf(e.target);
      if (!root) return;
      closeAll(root);
      setOpen(root, true);
    });
    document.addEventListener("mouseout", function(e) {
      var root = rootOf(e.target);
      if (!root || !root.classList.contains("is-open")) return;
      if (root.classList.contains("is-pinned")) return;
      if (e.relatedTarget && root.contains(e.relatedTarget)) return;
      if (root.contains(document.activeElement)) return;
      setOpen(root, false);
    });
  }
})();
(function() {
  function autoOpen() {
    var btn = document.querySelector("[data-drawer-auto]");
    if (!btn || btn.getAttribute("data-drawer-auto-done")) return;
    btn.setAttribute("data-drawer-auto-done", "1");
    btn.click();
  }
  if (document.readyState === "complete") window.setTimeout(autoOpen, 0);
  else window.addEventListener("load", function() {
    window.setTimeout(autoOpen, 0);
  });
})();
