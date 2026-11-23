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
(function initListView() {
  "use strict";
  var root = document.documentElement;
  var cardsClass = "admin-list-view-cards";
  var listClass = "admin-list-view-list";
  var storageKey = "admin_list_view";
  var columnsKey = "admin_list_columns";
  var mobileQuery = window.matchMedia("(max-width: 720px)");
  var labels = {
    list: document.body.getAttribute("data-list-view-list") || "列表",
    cards: document.body.getAttribute("data-list-view-cards") || "卡片",
    toggle: document.body.getAttribute("data-list-view-toggle-label") || "切换视图",
    loading: document.body.getAttribute("data-list-view-loading") || "加载中"
  };
  var states = [];
  var scrollBound = false;
  function isCardMode() {
    return root.classList.contains(cardsClass);
  }
  function storedMode() {
    try {
      var saved = localStorage.getItem(storageKey);
      return saved === "cards" || saved === "list" ? saved : null;
    } catch (e) {
      return null;
    }
  }
  function syncToggles() {
    var text = isCardMode() ? labels.list : labels.cards;
    Array.prototype.forEach.call(document.querySelectorAll("[data-list-view-toggle]"), function(btn) {
      var label = btn.querySelector(".list-tool-label");
      if (label) {
        label.textContent = text;
      } else {
        btn.textContent = text;
      }
      btn.setAttribute("aria-label", labels.toggle);
      btn.setAttribute("title", labels.toggle);
    });
  }
  function setMode(next, persist) {
    root.classList.toggle(cardsClass, next === "cards");
    root.classList.toggle(listClass, next === "list");
    if (persist) {
      try {
        localStorage.setItem(storageKey, next);
      } catch (e) {
      }
    }
    syncToggles();
    states.forEach(updateInfiniteState);
    if (next === "cards") {
      scheduleScrollCheck();
    }
  }
  function tableRows(table) {
    var body = table.tBodies && table.tBodies[0];
    if (!body) {
      return [];
    }
    return Array.prototype.slice.call(body.rows);
  }
  function dataRows(table) {
    return tableRows(table).filter(function(row) {
      return !row.querySelector("td[colspan]");
    });
  }
  function headerCells(table) {
    var head = table.tHead && table.tHead.rows[0];
    if (!head) {
      return [];
    }
    return Array.prototype.slice.call(head.cells);
  }
  function markTitle(cells) {
    for (var i = 0; i < cells.length; i++) {
      if (cells[i].hasAttribute("data-list-view-title")) {
        return;
      }
    }
    var candidates = cells.filter(function(cell) {
      return !cell.classList.contains("col-check") && !cell.classList.contains("col-actions");
    });
    var title = candidates.filter(function(cell) {
      return !!cell.querySelector("a.row-title-link, a, strong");
    })[0];
    if (!title) {
      title = candidates.filter(function(cell) {
        return (cell.textContent || "").trim() !== "";
      })[0];
    }
    if (title) {
      title.setAttribute("data-list-view-title", "");
    }
  }
  function decorateRows(table) {
    var headers = headerCells(table).map(function(cell) {
      return (cell.textContent || "").trim();
    });
    dataRows(table).forEach(function(row) {
      var cells = Array.prototype.slice.call(row.cells);
      cells.forEach(function(cell, index) {
        if (!cell.hasAttribute("data-label")) {
          cell.setAttribute("data-label", headers[index] || "");
        }
      });
      markTitle(cells);
    });
  }
  function tableKey(table) {
    return location.pathname + "|" + (table.getAttribute("data-list-key") || "default");
  }
  function storedColumns(table) {
    try {
      var saved = localStorage.getItem(columnsKey + ":" + tableKey(table));
      if (!saved) {
        return [];
      }
      var parsed = JSON.parse(saved);
      return Array.isArray(parsed) ? parsed : [];
    } catch (e) {
      return [];
    }
  }
  function saveColumns(table, hidden) {
    try {
      localStorage.setItem(columnsKey + ":" + tableKey(table), JSON.stringify(hidden));
    } catch (e) {
    }
  }
  function applyHidden(table, hidden) {
    var heads = headerCells(table);
    heads.forEach(function(cell, index) {
      var off = hidden.indexOf(index) >= 0;
      cell.hidden = off;
      cell.classList.toggle("is-col-hidden", off);
    });
    tableRows(table).forEach(function(row) {
      Array.prototype.forEach.call(row.cells, function(cell, index) {
        var off = hidden.indexOf(index) >= 0;
        cell.hidden = off;
        cell.classList.toggle("is-col-hidden", off);
      });
    });
    Array.prototype.forEach.call(table.querySelectorAll("form.hidden-form, .list-view-appended-forms"), function() {
    });
  }
  function hideableColumns(table) {
    var out = [];
    headerCells(table).forEach(function(cell, index) {
      if (cell.classList.contains("col-check") || cell.classList.contains("col-actions")) {
        return;
      }
      if (!(cell.textContent || "").trim()) {
        return;
      }
      out.push(index);
    });
    return out;
  }
  function columnPanel(table, anchor) {
    var existing = document.querySelector("[data-list-columns-panel]");
    if (existing) {
      existing.remove();
    }
    var heads = headerCells(table);
    var hidden = storedColumns(table);
    var panel = document.createElement("div");
    panel.className = "list-columns-pop";
    panel.setAttribute("data-list-columns-panel", "");
    panel.setAttribute("role", "dialog");
    panel.setAttribute("aria-label", labels.toggle);
    hideableColumns(table).forEach(function(index) {
      var label = document.createElement("label");
      label.className = "list-columns-item";
      var box = document.createElement("input");
      box.type = "checkbox";
      box.checked = hidden.indexOf(index) < 0;
      box.addEventListener("change", function() {
        var next = storedColumns(table).filter(function(i) {
          return i !== index;
        });
        if (!box.checked) {
          next.push(index);
        }
        next.sort(function(a, b) {
          return a - b;
        });
        saveColumns(table, next);
        applyHidden(table, next);
      });
      var text = document.createElement("span");
      text.textContent = (heads[index] && heads[index].textContent || "").trim();
      label.appendChild(box);
      label.appendChild(text);
      panel.appendChild(label);
    });
    var wrap = anchor.closest(".list-card-tools") || anchor;
    wrap.appendChild(panel);
    function close(e) {
      var target = e.target;
      if (panel.contains(target) || anchor.contains(target)) {
        return;
      }
      panel.remove();
      document.removeEventListener("click", close, true);
      document.removeEventListener("keydown", onKey, true);
    }
    function onKey(e) {
      if (e.key === "Escape") {
        panel.remove();
        document.removeEventListener("click", close, true);
        document.removeEventListener("keydown", onKey, true);
        anchor.focus();
      }
    }
    setTimeout(function() {
      document.addEventListener("click", close, true);
      document.addEventListener("keydown", onKey, true);
    }, 0);
  }
  function nextHref(scope) {
    var pages = scope.querySelector("nav.pagination .pagination-pages");
    var last = pages && pages.lastElementChild;
    if (!last || last.tagName !== "A") {
      return null;
    }
    return last.getAttribute("href");
  }
  function createState(card, table) {
    var loader = document.createElement("div");
    loader.className = "list-view-loader";
    loader.textContent = labels.loading;
    loader.hidden = true;
    card.appendChild(loader);
    var initialNext = nextHref(card);
    return {
      card,
      table,
      initialNext,
      next: initialNext,
      loading: false,
      active: false,
      finished: false,
      appendedRows: [],
      formHost: null,
      loader
    };
  }
  function resetInfinite(st) {
    st.appendedRows.forEach(function(row) {
      row.remove();
    });
    st.appendedRows = [];
    if (st.formHost) {
      st.formHost.remove();
      st.formHost = null;
    }
    st.next = st.initialNext;
    st.finished = false;
    st.loading = false;
    st.loader.hidden = true;
    st.card.classList.remove("is-infinite");
  }
  function updateInfiniteState(st) {
    var infinite = isCardMode() && mobileQuery.matches && !!st.initialNext;
    st.active = infinite;
    if (!infinite) {
      resetInfinite(st);
      return;
    }
    st.card.classList.add("is-infinite");
    if (!st.finished) {
      st.next = st.next || st.initialNext;
    }
    st.loader.hidden = !st.loading;
    bindScroll();
  }
  function endInfinite(st) {
    st.finished = true;
    st.next = null;
    st.loading = false;
    st.loader.hidden = true;
  }
  function formHost(st) {
    if (st.formHost) {
      return st.formHost;
    }
    var host = document.createElement("div");
    host.className = "list-view-appended-forms";
    host.hidden = true;
    st.card.appendChild(host);
    st.formHost = host;
    return host;
  }
  function broadcastRescan(el) {
    document.dispatchEvent(new CustomEvent("wb:rescan", { detail: { el } }));
  }
  function appendNextPage(st, doc) {
    var remoteTable = doc.querySelector("table.data-table");
    if (!remoteTable) {
      endInfinite(st);
      return;
    }
    var rows = dataRows(remoteTable);
    if (!rows.length) {
      endInfinite(st);
      return;
    }
    var body = st.table.tBodies && st.table.tBodies[0];
    if (!body) {
      endInfinite(st);
      return;
    }
    var referenced = [];
    var appended = [];
    rows.forEach(function(row) {
      var id = row.getAttribute("form");
      if (id) {
        referenced.push(id);
      }
      Array.prototype.forEach.call(row.querySelectorAll("[form]"), function(el) {
        var formID = el.getAttribute("form");
        if (formID) {
          referenced.push(formID);
        }
      });
      var clone = document.importNode(row, true);
      clone.setAttribute("data-infinite-row", "");
      body.appendChild(clone);
      appended.push(clone);
      st.appendedRows.push(clone);
    });
    if (referenced.length) {
      var host = formHost(st);
      var unique = {};
      referenced.forEach(function(id) {
        if (unique[id] || document.getElementById(id)) {
          return;
        }
        unique[id] = true;
        var form = doc.getElementById(id);
        if (form) {
          host.appendChild(document.importNode(form, true));
        }
      });
      broadcastRescan(host);
    }
    decorateRows(st.table);
    applyHidden(st.table, storedColumns(st.table));
    appended.forEach(broadcastRescan);
    st.next = nextHref(doc);
    if (!st.next) {
      endInfinite(st);
    }
  }
  function loadNext(st) {
    if (!st.active || st.loading || st.finished || !st.next) {
      return;
    }
    if (!isCardMode() || !mobileQuery.matches) {
      return;
    }
    var url = st.next;
    st.loading = true;
    st.loader.hidden = false;
    fetch(url, { credentials: "same-origin", headers: { "Accept": "text/html" } }).then(function(res) {
      if (!res.ok) {
        throw new Error("HTTP " + res.status);
      }
      return res.text();
    }).then(function(html) {
      appendNextPage(st, new DOMParser().parseFromString(html, "text/html"));
    }).catch(function() {
    }).finally(function() {
      st.loading = false;
      st.loader.hidden = true;
    });
  }
  function checkScroll() {
    if (!isCardMode() || !mobileQuery.matches) {
      return;
    }
    var height = document.documentElement.scrollHeight;
    var progress = (window.scrollY + window.innerHeight) / Math.max(height, 1);
    if (progress < 0.8) {
      return;
    }
    states.forEach(function(st) {
      if (st.active && !st.loading && !st.finished && st.next) {
        loadNext(st);
      }
    });
  }
  function scheduleScrollCheck() {
    checkScroll();
  }
  function bindScroll() {
    if (scrollBound) {
      return;
    }
    scrollBound = true;
    window.addEventListener("scroll", scheduleScrollCheck, { passive: true });
    window.addEventListener("resize", scheduleScrollCheck, { passive: true });
  }
  function hasTools(card) {
    return !!card.querySelector("[data-list-view-toggle]");
  }
  function buildTools(card) {
    var tools = document.createElement("div");
    tools.className = "list-card-tools";
    if (!card.querySelector("[data-list-custom-view]")) {
      var toggle = document.createElement("button");
      toggle.type = "button";
      toggle.className = "list-tool-btn";
      toggle.setAttribute("data-list-view-toggle", "");
      var label = document.createElement("span");
      label.className = "list-tool-label";
      toggle.appendChild(label);
      tools.appendChild(toggle);
    }
    var cols = document.createElement("button");
    cols.type = "button";
    cols.className = "list-tool-btn";
    cols.setAttribute("data-list-columns-toggle", "");
    cols.setAttribute("aria-label", "字段显示");
    cols.setAttribute("title", "字段显示");
    cols.textContent = "▤";
    tools.appendChild(cols);
    var refresh = document.createElement("button");
    refresh.type = "button";
    refresh.className = "list-tool-btn";
    refresh.setAttribute("data-list-refresh", "");
    refresh.setAttribute("aria-label", "刷新");
    refresh.setAttribute("title", "刷新");
    refresh.textContent = "↻";
    tools.appendChild(refresh);
    return tools;
  }
  function initCard(card) {
    if (card.hasAttribute("data-list-view-ready")) {
      return;
    }
    var table = card.querySelector("table.data-table");
    if (!table) {
      return;
    }
    card.setAttribute("data-list-view-ready", "1");
    table.setAttribute("data-list-view-table", "");
    decorateRows(table);
    applyHidden(table, storedColumns(table));
    if (!hasTools(card)) {
      var actions = card.querySelector(":scope > .card-header > .list-card-actions");
      if (!actions) {
        actions = card.querySelector(":scope > .card-header") || card.querySelector(":scope > .list-toolbar");
      }
      if (actions && actions.classList.contains("list-card-actions")) {
        actions.appendChild(buildTools(card));
      } else if (actions) {
        var holder = document.createElement("div");
        holder.className = "list-card-actions";
        holder.appendChild(buildTools(card));
        actions.appendChild(holder);
      } else {
        var bar = document.createElement("div");
        bar.className = "list-card-head";
        bar.appendChild(buildTools(card));
        var anchor = table.closest(".table-wrap") || table;
        if (anchor.parentNode) {
          anchor.parentNode.insertBefore(bar, anchor);
        }
      }
    }
    var st = createState(card, table);
    states.push(st);
    updateInfiniteState(st);
  }
  document.addEventListener("click", function(e) {
    var target = e.target;
    if (!target) {
      return;
    }
    var toggle = target.closest("[data-list-view-toggle]");
    if (toggle) {
      e.preventDefault();
      setMode(isCardMode() ? "list" : "cards", true);
      return;
    }
    var columns = target.closest("[data-list-columns-toggle]");
    if (columns) {
      e.preventDefault();
      var card = columns.closest(".list-card");
      var table = card && card.querySelector("table.data-table");
      if (table) {
        columnPanel(table, columns);
      }
      return;
    }
    var refresh = target.closest("[data-list-refresh]");
    if (refresh) {
      e.preventDefault();
      location.reload();
    }
  });
  if (typeof mobileQuery.addEventListener === "function") {
    mobileQuery.addEventListener("change", function() {
      if (storedMode() === null) {
        setMode(mobileQuery.matches ? "cards" : "list", false);
      }
    });
  }
  function normalizeLegacyListPage(stack) {
    var head = stack.querySelector(":scope > .page-head");
    if (!head) {
      return;
    }
    var cards = Array.prototype.filter.call(stack.children, function(el) {
      return el.classList.contains("list-card") && !!el.querySelector("table.data-table");
    });
    if (!cards.length) {
      return;
    }
    var path = location.pathname;
    if (/(^|\/)(detail|edit|new|action|stock|adjust)(\/|$)/.test(path)) {
      return;
    }
    if (path === "/admin" || path === "/admin/settings" || path === "/admin/themes" || path === "/admin/system" || path === "/admin/workbench") {
      return;
    }
    var card = cards[0];
    if (card.hasAttribute("data-list-view-normalized")) {
      return;
    }
    card.setAttribute("data-list-view-normalized", "1");
    var filter = card.querySelector(":scope > .filter-bar");
    if (filter) {
      var filterCard = document.createElement("section");
      filterCard.className = "card filter-card";
      filterCard.appendChild(filter);
      card.parentNode?.insertBefore(filterCard, card);
    }
    var existingTitle = card.querySelector(":scope > .card-title");
    var header = card.querySelector(":scope > .card-header");
    if (!header) {
      header = document.createElement("header");
      header.className = "card-header list-card-head";
      if (existingTitle) {
        existingTitle.remove();
        header.appendChild(existingTitle);
      } else {
        var pageTitle = head && head.querySelector("h1");
        var title = document.createElement("h2");
        title.className = "card-title";
        title.textContent = (pageTitle && pageTitle.textContent || "").trim();
        header.appendChild(title);
      }
      card.insertBefore(header, card.firstElementChild);
    }
    header.classList.add("list-card-head");
    var existing = header.querySelector(".list-card-actions");
    var actions = existing instanceof HTMLElement ? existing : document.createElement("div");
    if (!existing) {
      actions.className = "list-card-actions";
      Array.prototype.slice.call(header.children).forEach(function(child) {
        if (child.classList.contains("card-title")) {
          return;
        }
        actions.appendChild(child);
      });
      header.appendChild(actions);
    }
    if (head) {
      var pageActions = head.querySelector(".page-actions");
      if (pageActions) {
        while (pageActions.firstChild) {
          actions.insertBefore(pageActions.firstChild, actions.firstChild);
        }
      }
      removeDuplicateEmptyActions(card, actions);
      head.remove();
    }
    if (!hasTools(card)) {
      actions.appendChild(buildTools(card));
    }
    var children = Array.prototype.slice.call(stack.children);
    var index = children.indexOf(card);
    children.slice(0, index).forEach(function(el) {
      if (!el.classList.contains("card") || el.classList.contains("stat-card") || el.classList.contains("filter-card")) {
        return;
      }
      if (el.querySelector(".filter-bar")) {
        return;
      }
      stack.insertBefore(el, card.nextElementSibling);
    });
    collapseSecondaryLists(stack, card);
  }
  function collapseSecondaryLists(stack, primary) {
    var lists = Array.prototype.filter.call(stack.children, function(el) {
      return el.classList.contains("list-card") && !!el.querySelector("table.data-table");
    });
    lists.forEach(function(list) {
      if (list === primary || list.closest("details.secondary-list-fold")) {
        return;
      }
      var titleEl = list.querySelector(".card-title");
      var title = (titleEl && titleEl.textContent || "").trim() || "更多列表";
      var fold = document.createElement("details");
      fold.className = "card section-fold secondary-list-fold";
      var summary = document.createElement("summary");
      var label = document.createElement("span");
      label.className = "fold-title";
      label.textContent = title;
      summary.appendChild(label);
      var body = document.createElement("div");
      body.className = "fold-body";
      list.parentNode?.insertBefore(fold, list);
      fold.appendChild(summary);
      fold.appendChild(body);
      body.appendChild(list);
    });
  }
  function removeDuplicateEmptyActions(card, actions) {
    var texts = [];
    Array.prototype.forEach.call(actions.querySelectorAll("a, button"), function(el) {
      var text = (el.textContent || "").replace(/^[＋+\s]+/, "").trim();
      if (text) {
        texts.push(text);
      }
    });
    Array.prototype.forEach.call(card.querySelectorAll(".empty-actions"), function(box) {
      Array.prototype.forEach.call(box.querySelectorAll("a, button"), function(el) {
        var text = (el.textContent || "").replace(/^[＋+\s]+/, "").trim();
        if (texts.indexOf(text) >= 0) {
          el.remove();
        }
      });
      if (!box.querySelector("a, button")) {
        box.remove();
      }
    });
  }
  function liftFilterBar(card) {
    var filter = card.querySelector(":scope > .filter-bar");
    if (!filter) {
      return;
    }
    var filterCard = document.createElement("section");
    filterCard.className = "card filter-card";
    filterCard.appendChild(filter);
    card.parentNode?.insertBefore(filterCard, card);
  }
  function normalizeLegacyListPages() {
    Array.prototype.forEach.call(document.querySelectorAll(".list-card"), liftFilterBar);
    Array.prototype.forEach.call(document.querySelectorAll(".stack"), function(stack) {
      normalizeLegacyListPage(stack);
    });
    Array.prototype.forEach.call(document.querySelectorAll(".filter-card"), setupMobileFilter);
  }
  function setupMobileFilter(filterCard) {
    if (filterCard.hasAttribute("data-mobile-filter-ready")) {
      return;
    }
    var card = filterCard.nextElementSibling;
    if (!card || !card.classList.contains("list-card")) {
      return;
    }
    var actions = card.querySelector(".list-card-actions");
    if (!actions) {
      return;
    }
    filterCard.setAttribute("data-mobile-filter-ready", "1");
    document.body.classList.add("mobile-filter-ready");
    var submit = filterCard.querySelector('.filter-actions button, button[type="submit"]');
    var label = (submit && submit.textContent || "").trim() || "筛选";
    var btn = document.createElement("button");
    btn.type = "button";
    btn.className = "btn btn-sm btn-ghost list-filter-toggle";
    btn.setAttribute("data-mobile-filter-toggle", "");
    btn.setAttribute("aria-haspopup", "dialog");
    btn.setAttribute("aria-expanded", "false");
    btn.textContent = label;
    actions.insertBefore(btn, actions.firstChild);
    var scrim = document.createElement("div");
    scrim.className = "mobile-filter-scrim";
    scrim.hidden = true;
    var drawer = document.createElement("aside");
    drawer.className = "mobile-filter-drawer";
    drawer.setAttribute("role", "dialog");
    drawer.setAttribute("aria-modal", "true");
    drawer.setAttribute("aria-label", label);
    drawer.hidden = true;
    var head = document.createElement("header");
    head.className = "mobile-filter-head";
    var title = document.createElement("span");
    title.textContent = label;
    var close = document.createElement("button");
    close.type = "button";
    close.className = "btn btn-sm btn-ghost";
    close.setAttribute("data-mobile-filter-close", "");
    close.textContent = "关闭";
    head.appendChild(title);
    head.appendChild(close);
    var body = document.createElement("div");
    body.className = "mobile-filter-body";
    drawer.appendChild(head);
    drawer.appendChild(body);
    document.body.appendChild(scrim);
    document.body.appendChild(drawer);
    var bar = filterCard.querySelector(".filter-bar");
    function open() {
      if (!bar || !mobileQuery.matches) {
        return;
      }
      body.appendChild(bar);
      scrim.hidden = false;
      drawer.hidden = false;
      document.body.classList.add("mobile-filter-open");
      btn.setAttribute("aria-expanded", "true");
      var first = drawer.querySelector("input, select, textarea, button");
      if (first instanceof HTMLElement) {
        first.focus();
      }
    }
    function closeDrawer() {
      if (!bar) {
        return;
      }
      filterCard.appendChild(bar);
      scrim.hidden = true;
      drawer.hidden = true;
      document.body.classList.remove("mobile-filter-open");
      btn.setAttribute("aria-expanded", "false");
    }
    btn.addEventListener("click", open);
    close.addEventListener("click", closeDrawer);
    scrim.addEventListener("click", closeDrawer);
    document.addEventListener("keydown", function(e) {
      if (e.key === "Escape" && !drawer.hidden) {
        closeDrawer();
      }
    });
    mobileQuery.addEventListener("change", function() {
      if (!mobileQuery.matches) {
        closeDrawer();
      }
    });
  }
  function initAll() {
    normalizeLegacyListPages();
    Array.prototype.forEach.call(document.querySelectorAll(".list-card"), initCard);
    syncToggles();
    if (isCardMode()) {
      states.forEach(updateInfiniteState);
    }
  }
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", initAll);
  } else {
    initAll();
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
