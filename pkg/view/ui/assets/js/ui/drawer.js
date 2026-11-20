// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  var drawer = null, mask = null, body = null, titleEl = null;
  var returnFocus = null, inertSiblings = [];
  var historyApi = global.history;
  var locationApi = global.location;
  var current = null;
  var restoring = false;
  var popping = false;
  var pendingBack = false;
  var pendingOpen = null;
  var INVALID = "抽屉链接已失效，已返回列表";
  function canHistory() {
    return !!(historyApi && locationApi && historyApi.pushState);
  }
  function drawerState() {
    var state = historyApi && historyApi.state;
    return state && state.wbDrawer ? state.wbDrawer : null;
  }
  function cleanState(state) {
    var next = {};
    if (state && typeof state === "object") {
      var src = state;
      Object.keys(src).forEach(function(key) {
        if (key !== "wbDrawer" && key !== "htmx") next[key] = src[key];
      });
    }
    return next;
  }
  function writeState(entry, url, replace) {
    if (!canHistory()) return;
    var state = cleanState(historyApi.state);
    if (entry) state.wbDrawer = entry;
    var next = url || locationApi.pathname + locationApi.search + locationApi.hash;
    if (replace) historyApi.replaceState(state, "", next);
    else historyApi.pushState(state, "", next);
  }
  function drawerURL(identity, remote) {
    var url = new URL(locationApi.href);
    url.searchParams.delete("drawer");
    url.searchParams.delete("drawer-url");
    url.searchParams.set(remote ? "drawer-url" : "drawer", identity);
    return url.pathname + url.search + url.hash;
  }
  function clearURL() {
    var url = new URL(locationApi.href);
    url.searchParams.delete("drawer");
    url.searchParams.delete("drawer-url");
    return url.pathname + url.search + url.hash;
  }
  function restoreEntry() {
    if (!locationApi) return null;
    var params = new URLSearchParams(locationApi.search);
    var local = params.get("drawer");
    if (local) return { identity: local, remote: false, pushed: false };
    var remote = params.get("drawer-url");
    if (remote) return { identity: remote, remote: true, pushed: false };
    return null;
  }
  function findOpener(entry) {
    if (!entry || !entry.identity || !document.querySelectorAll) return null;
    if (entry.remote) {
      var openers = document.querySelectorAll("[data-drawer-open][hx-get]");
      for (var i = 0; i < openers.length; i++) {
        if (openers[i].getAttribute("hx-get") === entry.identity) return openers[i];
      }
      return null;
    }
    var local = document.querySelectorAll("[data-drawer-open]:not([hx-get])");
    for (var j = 0; j < local.length; j++) {
      if (local[j].getAttribute("data-drawer-open") === entry.identity) return local[j];
    }
    return null;
  }
  function notifyInvalid() {
    document.dispatchEvent(new CustomEvent("wbui:drawer-invalid"));
    if (typeof WBUI.toast === "function") WBUI.toast(INVALID, { type: "error", duration: 6e3 });
  }
  function clearInvalid() {
    current = null;
    if (canHistory()) writeState(null, clearURL(), true);
    notifyInvalid();
  }
  function discard(entry) {
    if (!entry || !entry.remote) return;
    document.dispatchEvent(new CustomEvent("wbui:drawer-discard", { detail: { opener: entry.opener } }));
  }
  function resetBody() {
    var next = body.cloneNode(false);
    next.removeAttribute("aria-busy");
    body.replaceWith(next);
    body = next;
    var status = drawer.querySelector("[data-write-status]");
    if (status) {
      status.replaceChildren();
      status.hidden = true;
      status.removeAttribute("data-tone");
    }
  }
  function focusableElements() {
    return Array.prototype.filter.call(drawer.querySelectorAll(
      "a[href], button, input:not([type=hidden]), select, textarea, [tabindex], [contenteditable=true]"
    ), function(el) {
      var item = el;
      return !item.disabled && item.tabIndex >= 0 && !item.closest("[hidden], [inert]") && item.getClientRects().length > 0;
    });
  }
  function requestHtmxScan(el) {
    document.dispatchEvent(new CustomEvent("wb:rescan", { detail: { el } }));
  }
  function activateDrawer(tplSel) {
    if (WBUI.scan) WBUI.scan(body);
    document.dispatchEvent(new CustomEvent("wbui:drawer-open", { detail: { body, template: tplSel } }));
    var first = focusableElements().find(function(el) {
      return body.contains(el);
    });
    (first || drawer).focus();
  }
  function openDrawer(opener, opts) {
    opts = opts || {};
    var remote = opener.hasAttribute("hx-get");
    var tplSel = opener.getAttribute("data-drawer-open");
    var tpl = null;
    if (!remote && tplSel) {
      try {
        tpl = document.querySelector(tplSel);
      } catch (error) {
        tpl = null;
      }
    }
    if (!tpl && !remote) {
      notifyInvalid();
      return;
    }
    return remote ? openRemote(opener, opts) : openLocal(opener, tpl, tplSel, opts);
  }
  function openRemote(opener, opts) {
    var identity = opener.getAttribute("hx-get");
    if (!identity) {
      notifyInvalid();
      return;
    }
    commit(opener, identity, true, opts);
    drawer.focus();
  }
  function openLocal(opener, tpl, tplSel, opts) {
    if (!tplSel) {
      notifyInvalid();
      return;
    }
    commit(opener, tplSel, false, opts);
    body.appendChild(tpl.content.cloneNode(true));
    requestHtmxScan(body);
    activateDrawer(tplSel);
  }
  function commit(opener, identity, remote, opts) {
    if (current && current.remote && current.identity !== identity) discard(current);
    var wasHidden = drawer.hidden;
    if (wasHidden) returnFocus = document.activeElement;
    resetBody();
    setTitle(opener);
    var state = drawerState();
    var mode = popping || restoring ? "none" : opts.history || (wasHidden ? "push" : "replace");
    var pushed = mode === "push" ? true : mode === "replace" ? state ? !!state.pushed : !!(current && current.pushed) : !!state;
    current = { opener, identity, remote, pushed };
    if (mode !== "none" && canHistory()) {
      historyApi.replaceState(cleanState(state), "", locationApi.href);
      writeState(
        { identity, remote, pushed },
        drawerURL(identity, remote),
        mode === "replace"
      );
    }
    showDrawer();
  }
  function setTitle(opener) {
    if (titleEl) titleEl.textContent = opener.getAttribute("data-drawer-title") || "";
  }
  function showDrawer() {
    var wasHidden = drawer.hidden;
    drawer.hidden = false;
    drawer.setAttribute("aria-hidden", "false");
    if (wasHidden) {
      Array.prototype.forEach.call(drawer.parentElement.children, function(el) {
        var sibling = el;
        if (sibling !== drawer && sibling !== mask && !sibling.inert && !sibling.matches("script, style, link, template")) {
          sibling.inert = true;
          inertSiblings.push(sibling);
        }
      });
    }
    mask.hidden = false;
    document.body.classList.add("drawer-open");
  }
  function closeDrawer(opts) {
    if (!drawer || drawer.hidden) return;
    var immediate = !!(opts && opts.immediate);
    if (pendingBack && !immediate) return;
    var entry = drawerState();
    if (!immediate && canHistory() && entry && entry.pushed && !popping) {
      pendingBack = true;
      historyApi.back();
      return;
    }
    if (canHistory() && !popping) writeState(null, clearURL(), true);
    finishClose();
  }
  function finishClose() {
    if (!drawer || drawer.hidden) return;
    if (current && current.remote) discard(current);
    current = null;
    resetBody();
    inertSiblings.forEach(function(el) {
      el.inert = false;
    });
    inertSiblings = [];
    if (returnFocus && returnFocus.isConnected) returnFocus.focus();
    returnFocus = null;
    drawer.hidden = true;
    drawer.setAttribute("aria-hidden", "true");
    mask.hidden = true;
    document.body.classList.remove("drawer-open");
    document.dispatchEvent(new CustomEvent("wbui:drawer-close"));
  }
  function restoreFrom(entry) {
    var opener = findOpener(entry);
    if (!opener) {
      clearInvalid();
      return;
    }
    if (!drawer.hidden && current && current.identity === entry.identity) return;
    if (current && current.remote && current.identity !== entry.identity) discard(current);
    if (opener.hasAttribute("hx-get")) {
      restoring = true;
      try {
        opener.click();
      } finally {
        restoring = false;
      }
    } else {
      openDrawer(opener, { history: "none" });
    }
  }
  function reopenQueued(queued) {
    if (!queued || !queued.opener) return;
    var opener = queued.opener;
    if (opener.isConnected) {
      opener.click();
      return;
    }
    var remote = opener.hasAttribute("hx-get");
    if (remote) {
      var found = findOpener({ identity: opener.getAttribute("hx-get"), remote: true });
      if (found) {
        found.click();
        return;
      }
      notifyInvalid();
      return;
    }
    openDrawer(opener, queued.opts || {});
  }
  function onPopState() {
    popping = true;
    pendingBack = false;
    var queued = pendingOpen;
    pendingOpen = null;
    try {
      var entry = drawerState() || restoreEntry();
      if (entry) restoreFrom(entry);
      else if (!drawer.hidden) finishClose();
    } finally {
      popping = false;
    }
    if (queued) setTimeout(function() {
      reopenQueued(queued);
    }, 0);
  }
  function restoreOnLoad() {
    if (!drawer.hidden) return;
    var entry = drawerState() || restoreEntry();
    if (entry) {
      var restored = entry;
      setTimeout(function() {
        if (drawer.hidden) restoreFrom(restored);
      }, 0);
    }
  }
  WBUI.register(function() {
    var el = document.querySelector("[data-drawer]");
    var mk = document.querySelector("[data-drawer-mask]");
    if (!el || !mk || !el.querySelector("[data-drawer-body]")) return;
    if (!WBUI.markOnce(el, "Drawer")) return;
    drawer = el;
    mask = mk;
    body = drawer.querySelector("[data-drawer-body]");
    titleEl = drawer.querySelector("[data-drawer-title]");
    drawer.setAttribute("role", "dialog");
    drawer.setAttribute("aria-modal", "true");
    drawer.setAttribute("tabindex", "-1");
    if (titleEl) {
      if (!titleEl.id) titleEl.id = "wbui-drawer-title";
      drawer.setAttribute("aria-labelledby", titleEl.id);
    }
    document.addEventListener("click", function(e) {
      var target = e.target;
      var opener = target.closest("[data-drawer-open]");
      if (!opener) return;
      if (pendingBack) {
        pendingOpen = { opener, opts: {} };
        e.preventDefault();
        e.stopImmediatePropagation();
        return;
      }
      if (!opener.hasAttribute("hx-get")) e.preventDefault();
      openDrawer(opener);
    }, true);
    if (global.addEventListener) global.addEventListener("popstate", onPopState);
    if (WBUI.ready) WBUI.ready(restoreOnLoad);
    document.addEventListener("click", function(e) {
      var target = e.target;
      if (target.closest("[data-drawer-close]") || target === mask) {
        e.preventDefault();
        closeDrawer();
      }
    });
    document.addEventListener("wb:content-ready", function(e) {
      if (!drawer.hidden && e.detail.el === body) activateDrawer(null);
    });
    document.addEventListener("keydown", function(e) {
      if (drawer.hidden || e.defaultPrevented) return;
      if (e.key === "Escape") {
        e.preventDefault();
        closeDrawer();
        return;
      }
      if (e.key !== "Tab") return;
      var fields = focusableElements();
      var first = fields[0], last = fields[fields.length - 1];
      if (!first) {
        e.preventDefault();
        drawer.focus();
        return;
      }
      if (e.shiftKey && (document.activeElement === first || !fields.includes(document.activeElement))) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && (document.activeElement === last || !fields.includes(document.activeElement))) {
        e.preventDefault();
        first.focus();
      }
    });
  });
  WBUI.closeDrawer = closeDrawer;
})(window);
