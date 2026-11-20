// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var views = /* @__PURE__ */ Object.create(null), preparations = /* @__PURE__ */ Object.create(null), previews = /* @__PURE__ */ Object.create(null), pending = /* @__PURE__ */ new Map(), ready = false;
  var selector = "[data-site-read][data-site-view]", sessionURL = "/api/site/user/session";
  views.visitorSession = function() {
  };
  function endpoint(raw) {
    var url = new URL(raw, global.location.href);
    if (url.origin !== global.location.origin || !url.pathname.startsWith("/api/site/")) throw new Error("无效的数据地址");
    return url.pathname + url.search;
  }
  function readError(message, status) {
    var error = new Error(message);
    error.status = Number(status) || 0;
    return error;
  }
  function request(url) {
    if (pending.has(url)) return pending.get(url);
    var session = global.WPSiteSession, token = session && session.csrfToken;
    var initial = url === sessionURL && !token;
    var work = global.fetch(url, { credentials: "same-origin", headers: { Accept: "application/json" }, redirect: "error" }).then(function(res) {
      var csrf = res.headers && res.headers.get("X-CSRF-Token");
      function acceptToken() {
        if (csrf && global.WPSiteSession === session && (!session || session.csrfToken === token)) {
          global.WPSiteSession = session || {};
          global.WPSiteSession.csrfToken = csrf;
        }
      }
      if (!initial) acceptToken();
      return res.json().catch(function() {
        throw readError("数据读取失败", res.status);
      }).then(function(body) {
        if (!res.ok || !body || body.code !== 0 && body.code !== 200) throw readError(body && body.message || "数据读取失败", res.status);
        if (initial) {
          acceptToken();
          if (!global.WPSiteSession?.csrfToken) throw readError("访客会话尚未就绪，请稍后重试");
        }
        return body.data;
      });
    });
    pending.set(url, work);
    work.finally(function() {
      if (pending.get(url) === work) pending.delete(url);
    }).catch(function() {
    });
    return work;
  }
  function refresh(el) {
    var target = el;
    var render = views[el.getAttribute("data-site-view")];
    if (!render || !el.isConnected) return Promise.resolve();
    var generation = (target._siteGeneration || 0) + 1;
    target._siteGeneration = generation;
    el.setAttribute("aria-busy", "true");
    return Promise.resolve().then(function() {
      var name = el.getAttribute("data-site-view");
      if (global.WPSitePreview && global.WPSitePreview.active) {
        el.setAttribute("data-site-simulated", "true");
        var preview = previews[name];
        if (preview) {
          var state = global.WPSitePreview.state;
          if (preview.states && preview.states.indexOf(state) === -1) state = "default";
          preview.render(el, state);
        }
        return null;
      }
      var prepare = preparations[name];
      if (prepare) prepare(el);
      var url = endpoint(el.getAttribute("data-site-read"));
      if (url !== sessionURL && !global.WPSiteSession?.csrfToken && global.document.querySelector?.('[data-write-session="visitor"]')) {
        return request(sessionURL).then(function() {
          if (el.isConnected && target._siteGeneration === generation && !global.WPSitePreview?.active) return request(url);
        });
      }
      return request(url);
    }).then(function(data) {
      if (!el.isConnected || target._siteGeneration !== generation) return;
      if (global.WPSitePreview && global.WPSitePreview.active) return;
      render(el, data);
      el.removeAttribute("data-site-error");
      el.dispatchEvent(new CustomEvent("site:data", { bubbles: true, detail: { data } }));
    }).catch(function(err) {
      if (!el.isConnected || target._siteGeneration !== generation) return;
      el.setAttribute("data-site-error", "true");
      var status = el.querySelector("[data-site-status]");
      if (status) status.textContent = err.message;
      el.dispatchEvent(new CustomEvent("site:data:error", { bubbles: true, detail: { message: err.message, status: Number(err.status) || 0 } }));
    }).finally(function() {
      if (target._siteGeneration === generation) el.removeAttribute("aria-busy");
    });
  }
  function mount(el) {
    var target = el;
    if (target._siteMounted || !views[el.getAttribute("data-site-view")]) return;
    target._siteMounted = true;
    refresh(el);
    var seconds = Number(el.getAttribute("data-site-poll"));
    if (seconds >= 30 && !(global.WPSitePreview && global.WPSitePreview.active)) {
      let poll = function() {
        if (!el.isConnected) return;
        if (global.document.visibilityState !== "hidden") refresh(el);
        global.setTimeout(poll, seconds * 1e3);
      };
      global.setTimeout(poll, seconds * 1e3);
    }
  }
  function scan(root) {
    var element = root instanceof Element ? root : null;
    if (element && element.matches(selector)) mount(element);
    root.querySelectorAll(selector).forEach(mount);
  }
  function start() {
    ready = true;
    scan(global.document);
    new MutationObserver(function(changes) {
      changes.forEach(function(change) {
        change.addedNodes.forEach(function(node) {
          if (node.nodeType === 1) scan(node);
        });
      });
    }).observe(global.document.documentElement, { childList: true, subtree: true });
  }
  global.WPSiteData = {
    register: function(name, render, prepare) {
      views[name] = render;
      preparations[name] = prepare;
      if (ready) scan(global.document);
    },
    registerPreview: function(name, render, states) {
      previews[name] = { render, states };
      if (ready && global.WPSitePreview && global.WPSitePreview.active) {
        var roots = global.document.querySelectorAll(selector);
        roots.forEach(function(root) {
          if (root.getAttribute("data-site-view") === name) refresh(root);
        });
      }
    },
    supportedPreviewStates: function(root) {
      var helper = global.WPSitePreview;
      if (!helper || !helper.active) return [];
      var previewHelper = helper;
      var present = /* @__PURE__ */ Object.create(null);
      var scope = root || global.document;
      var nodes = Array.from(scope.querySelectorAll(selector));
      if (scope instanceof Element && scope.matches(selector)) nodes.unshift(scope);
      nodes.forEach(function(node) {
        var preview = previews[node.getAttribute("data-site-view")];
        if (!preview || !Array.isArray(preview.states)) return;
        preview.states.forEach(function(state) {
          if (previewHelper.states.indexOf(state) !== -1) present[state] = true;
        });
      });
      return previewHelper.states.filter(function(state) {
        return present[state];
      });
    },
    refresh
  };
  if (global.document.readyState === "loading") global.document.addEventListener("DOMContentLoaded", start, { once: true });
  else Promise.resolve().then(start);
})(window);
