// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
var wfScriptsBound = false;
var wfSubmitBindings = /* @__PURE__ */ new WeakMap();
var wfPendingSubmits = /* @__PURE__ */ new WeakMap();
function initWorkflows() {
  var scripts = wfToArray(document.querySelectorAll("script[data-wb-wf]"));
  if (!scripts.length) return;
  for (var i = 0; i < scripts.length; i++) {
    if (scripts[i].hasAttribute("data-wb-wf-preview")) return;
  }
  if (!wfScriptsBound) {
    wfScriptsBound = true;
    document.addEventListener("htmx:before:request", wfOnHtmxBeforeRequest);
    document.addEventListener("write:success", wfOnWriteSuccess);
    document.addEventListener("htmx:finally:request", wfOnHtmxFinallyRequest);
  }
  for (var s = 0; s < scripts.length; s++) {
    var script = scripts[s];
    if (script.getAttribute("data-wb-wf-bound") === "1") continue;
    script.setAttribute("data-wb-wf-bound", "1");
    var raw = script.textContent || "";
    var rules = wfParseRules(raw);
    if (!rules.length) continue;
    for (var r = 0; r < rules.length; r++) {
      wfBindRule(rules[r], script);
    }
  }
  window.__wbWorkflow = {
    init: initWorkflows,
    evaluate: wfMatchGroup,
    run: wfRunActions
  };
}
function wfParseRules(raw) {
  try {
    var parsed = JSON.parse(raw);
    if (!parsed || !parsed.rules || !parsed.rules.length) return [];
    return parsed.rules;
  } catch (_) {
    return [];
  }
}
function wfToArray(list) {
  return list ? [].slice.call(list) : [];
}
function wfBindRule(rule, script) {
  if (!rule || !rule.trigger || !rule.actions) return;
  var ctx = { el: wfTriggerElement(rule.trigger, script), form: null };
  ctx.form = ctx.el && ctx.el.closest ? ctx.el.closest("form") : null;
  var fired = false;
  function fire() {
    if (fired) return;
    if (!wfMatchGroup(rule.when, ctx)) return;
    if (rule.once) fired = true;
    wfRunActions(rule);
  }
  switch (rule.trigger.type) {
    case "load":
      fire();
      break;
    case "delay": {
      var seconds = parseFloat(rule.trigger.value || "");
      if (isNaN(seconds) || seconds < 0) return;
      setTimeout(fire, Math.round(seconds * 1e3));
      break;
    }
    case "click": {
      var clickEl = ctx.el;
      if (!clickEl) return;
      clickEl.addEventListener("click", function(ev) {
        if (fired) return;
        if (ev.defaultPrevented) return;
        if (ev.button && ev.button !== 0) return;
        if (ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.altKey) return;
        if (!wfMatchGroup(rule.when, ctx)) return;
        if (rule.trigger.block) ev.preventDefault();
        if (rule.once) fired = true;
        wfRunActions(rule);
      });
      break;
    }
    case "inview": {
      var target = ctx.el;
      if (!target) return;
      var pct = parseFloat(rule.trigger.value || "");
      var threshold = isNaN(pct) ? 0.25 : pct / 100;
      if (threshold < 0) threshold = 0;
      if (threshold > 1) threshold = 1;
      if (typeof IntersectionObserver !== "function") {
        fire();
        return;
      }
      var observer = new IntersectionObserver(function(entries) {
        for (var i = 0; i < entries.length; i++) {
          if (!entries[i].isIntersecting) continue;
          fire();
          if (rule.once) observer.disconnect();
        }
      }, { threshold });
      observer.observe(target);
      break;
    }
    case "submit": {
      var form = ctx.el && ctx.el.tagName === "FORM" ? ctx.el : ctx.el && ctx.el.closest ? ctx.el.closest("form") : null;
      if (!form) return;
      ctx.form = form;
      var htmx = form.hasAttribute("hx-post") || form.hasAttribute("hx-get") || form.hasAttribute("data-write");
      if (htmx) {
        var bindings = wfSubmitBindings.get(form) || [];
        bindings.push({ eligible: function() {
          return !fired && wfMatchGroup(rule.when, ctx);
        }, fire });
        wfSubmitBindings.set(form, bindings);
      }
      form.addEventListener("submit", function(ev) {
        if (fired || !wfMatchGroup(rule.when, ctx)) return;
        if (rule.trigger.block) ev.preventDefault();
        if (!htmx) fire();
      });
      break;
    }
    case "resize": {
      var band = wfBand();
      var onBandChange = function() {
        if (fired) return;
        var next = wfBand();
        if (next === band) return;
        band = next;
        fire();
      };
      window.addEventListener("resize", wfDebounce(onBandChange, 150));
      if (typeof window.matchMedia === "function") {
        var queries = [window.matchMedia("(max-width: 767px)"), window.matchMedia("(max-width: 1023px)")];
        for (var q = 0; q < queries.length; q++) {
          var mq = queries[q];
          if (typeof mq.addEventListener === "function") mq.addEventListener("change", onBandChange);
          else if (typeof mq.addListener === "function") mq.addListener(onBandChange);
        }
      }
      break;
    }
  }
}
function wfOnHtmxBeforeRequest(ev) {
  var requestCtx = ev.detail?.ctx;
  var owner = requestCtx?.request?.form;
  if (!owner || requestCtx.sourceEvent?.type !== "submit") return;
  var bindings = wfSubmitBindings.get(owner);
  if (!bindings) return;
  var eligible = bindings.filter(function(binding) {
    return binding.eligible();
  });
  if (eligible.length) wfPendingSubmits.set(requestCtx, { owner, bindings: eligible });
}
function wfOnWriteSuccess(ev) {
  var detail = ev.detail;
  if (!detail?.ctx) return;
  var pending = wfPendingSubmits.get(detail.ctx);
  if (!pending || pending.owner !== detail.owner) return;
  wfPendingSubmits.delete(detail.ctx);
  for (var i = 0; i < pending.bindings.length; i++) pending.bindings[i].fire();
}
function wfOnHtmxFinallyRequest(ev) {
  var requestCtx = ev.detail?.ctx;
  if (requestCtx) wfPendingSubmits.delete(requestCtx);
}
function wfTriggerElement(trigger, script) {
  if (trigger.target) {
    var found = wfFindNodes(trigger.target);
    return found.length ? found[0] : null;
  }
  var owner = wfFindNodes(script.getAttribute("data-wb-wf") || "");
  return owner.length ? owner[0] : null;
}
function wfFindNodes(id) {
  if (!id) return [];
  try {
    var out = wfToArray(document.querySelectorAll('[data-wb-wf-target="' + id + '"]'));
    if (out.length) return out;
    return wfToArray(document.querySelectorAll(".sky-c-" + id));
  } catch (_) {
    return [];
  }
}
function wfMatchGroup(group, ctx) {
  if (!group) return true;
  var leaves = group.leaves || [];
  var groups = group.groups || [];
  if (!leaves.length && !groups.length) return true;
  var any = group.match === "any";
  var result = any ? false : true;
  for (var i = 0; i < leaves.length; i++) {
    var hit = wfMatchLeaf(leaves[i], ctx);
    result = any ? result || hit : result && hit;
  }
  for (var g = 0; g < groups.length; g++) {
    var ghit = wfMatchGroup(groups[g], ctx);
    result = any ? result || ghit : result && ghit;
  }
  return group.negate ? !result : result;
}
function wfMatchLeaf(cond, ctx) {
  if (!cond) return false;
  var op = cond.op || "eq";
  switch (cond.source) {
    case "url": {
      var params = new URLSearchParams(location.search);
      var key = cond.key || "";
      if (op === "exists") return params.has(key);
      var values = params.getAll(key);
      var current = values.length ? values[0] : "";
      return wfCompare(current, op, cond.value || "", cond.value2 || "");
    }
    case "viewport":
      return wfCompareNumeric(window.innerWidth, op, cond.value || "", cond.value2 || "");
    case "device":
      var device = wfDevice();
      if (op === "in") return wfInList(device, cond.value || "");
      if (op === "ne") return device !== cond.value;
      return device === cond.value;
    case "time":
      return wfMatchTime(cond);
    case "field": {
      var field = [];
      if (ctx.form) {
        try {
          field = wfToArray(ctx.form.querySelectorAll('[name="' + wfEscapeAttr(cond.key || "") + '"]'));
        } catch (_) {
          field = [];
        }
      }
      var value = "";
      if (field.length) {
        var input = field[0];
        if (input.type === "checkbox" || input.type === "radio") value = input.checked ? input.value || "on" : "";
        else value = input.value || "";
      }
      if (op === "exists") return value.trim() !== "";
      return wfCompare(value, op, cond.value || "", cond.value2 || "");
    }
  }
  return false;
}
function wfMatchTime(cond) {
  var now = /* @__PURE__ */ new Date();
  if ((cond.key || "") === "weekday") {
    var iso = now.getDay() === 0 ? 7 : now.getDay();
    if (cond.op === "in") return wfInList(String(iso), cond.value || "");
    if (cond.op === "ne") return String(iso) !== cond.value;
    return String(iso) === cond.value;
  }
  var range = (cond.value || "").split("-");
  if (range.length !== 2) return false;
  var start = wfClockMinutes(range[0]);
  var end = wfClockMinutes(range[1]);
  if (start < 0 || end < 0) return false;
  var cur = now.getHours() * 60 + now.getMinutes();
  return start <= end ? cur >= start && cur <= end : cur >= start || cur <= end;
}
function wfClockMinutes(value) {
  var parts = (value || "").trim().split(":");
  if (parts.length !== 2) return -1;
  var h = parseInt(parts[0], 10);
  var m = parseInt(parts[1], 10);
  if (isNaN(h) || isNaN(m) || h < 0 || h > 23 || m < 0 || m > 59) return -1;
  return h * 60 + m;
}
function wfDevice() {
  var width = window.innerWidth;
  var coarse = typeof window.matchMedia === "function" && window.matchMedia("(pointer: coarse)").matches;
  if (width < 768 || coarse && width < 1024) return "mobile";
  if (width < 1024 || coarse) return "tablet";
  return "desktop";
}
function wfBand() {
  var width = window.innerWidth;
  if (width < 768) return "sm";
  if (width < 1024) return "md";
  return "lg";
}
function wfCompare(current, op, value, value2) {
  switch (op) {
    case "eq":
      return current === value;
    case "ne":
      return current !== value;
    case "contains":
      return current.indexOf(value) >= 0;
    case "exists":
      return current !== "";
    case "in":
      return wfInList(current, value);
    case "gt":
    case "lt":
    case "gte":
    case "lte":
    case "between":
      return wfCompareNumeric(current, op, value, value2);
  }
  return false;
}
function wfCompareNumeric(current, op, value, value2) {
  var a = typeof current === "number" ? current : parseFloat(current);
  var b = parseFloat(value);
  var c = parseFloat(value2);
  if (isNaN(a) || isNaN(b)) return false;
  switch (op) {
    case "eq":
      return a === b;
    case "ne":
      return a !== b;
    case "gt":
      return a > b;
    case "lt":
      return a < b;
    case "gte":
      return a >= b;
    case "lte":
      return a <= b;
    case "between":
      return !isNaN(c) && a >= b && a <= c;
  }
  return false;
}
function wfInList(current, list) {
  var items = (list || "").split(",");
  for (var i = 0; i < items.length; i++) {
    if (items[i].trim() === current) return true;
  }
  return false;
}
function wfRunActions(rule) {
  if (!rule || !rule.actions) return;
  for (var i = 0; i < rule.actions.length; i++) {
    var action = rule.actions[i];
    switch (action.type) {
      case "goto":
        if (wfSafeGoto(action.value || "")) location.assign((action.value || "").trim());
        break;
      case "settext": {
        var textTargets = wfFindNodes(action.target || "");
        for (var t = 0; t < textTargets.length; t++) {
          textTargets[t].textContent = action.value || "";
        }
        break;
      }
      case "addclass":
      case "removeclass": {
        var classTargets = wfFindNodes(action.target || "");
        var tokens = (action.value || "").split(/\s+/);
        for (var c = 0; c < classTargets.length; c++) {
          for (var k = 0; k < tokens.length; k++) {
            if (!tokens[k]) continue;
            if (action.type === "addclass") classTargets[c].classList.add(tokens[k]);
            else classTargets[c].classList.remove(tokens[k]);
          }
        }
        break;
      }
      case "scrollto": {
        var scrollTargets = wfFindNodes(action.target || "");
        for (var s = 0; s < scrollTargets.length; s++) {
          if (typeof scrollTargets[s].scrollIntoView === "function") {
            scrollTargets[s].scrollIntoView({ behavior: "smooth", block: "start" });
          }
        }
        break;
      }
      case "show":
      case "hide":
      case "toggle":
      case "load": {
        var visibilityTargets = wfFindNodes(action.target || "");
        for (var v = 0; v < visibilityTargets.length; v++) {
          var el = visibilityTargets[v];
          if (action.type === "hide") wfSetVisible(el, false);
          else if (action.type === "toggle") wfSetVisible(el, el.hasAttribute("hidden"));
          else wfSetVisible(el, true);
        }
        break;
      }
    }
  }
}
function wfSetVisible(el, visible) {
  if (visible) {
    el.removeAttribute("hidden");
    el.removeAttribute("data-wb-wf-lazy");
    return;
  }
  el.setAttribute("hidden", "");
}
function wfSafeGoto(raw) {
  var value = (raw || "").trim();
  if (!value) return false;
  var lower = value.toLowerCase();
  if (lower.indexOf("javascript:") === 0 || lower.indexOf("data:") === 0 || lower.indexOf("vbscript:") === 0) return false;
  if (value.indexOf("//") === 0) return false;
  return value.charAt(0) === "/" || lower.indexOf("https://") === 0 || lower.indexOf("http://") === 0;
}
function wfEscapeAttr(value) {
  return value.replace(/["\\]/g, "\\$&");
}
function wfDebounce(fn, wait) {
  var timer = 0;
  return function() {
    if (timer) clearTimeout(timer);
    timer = setTimeout(fn, wait);
  };
}
