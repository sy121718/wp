// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function(global) {
  "use strict";
  var WBUI = global.WBUI || (global.WBUI = {});
  global.WBUI = WBUI;
  WBUI.controls = WBUI.controls || [];
  var OPEN_CLASS = "is-open";
  var EDGE = 12;
  var DESIGN_SINGLE = 300;
  var DESIGN_DOUBLE = 660;
  var WHEEL_LOCK_MS = 140;
  var openRoot = null;
  var instances = /* @__PURE__ */ new WeakMap();
  var nextId = 0;
  var weekdayCache = null;
  var formatters = {};
  function parseISO(value) {
    var m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(String(value == null ? "" : value).trim());
    if (!m) {
      return null;
    }
    return { y: +m[1], m: +m[2], d: +m[3] };
  }
  function pad(n) {
    return n < 10 ? "0" + n : String(n);
  }
  function toISO(p) {
    return p.y + "-" + pad(p.m) + "-" + pad(p.d);
  }
  function compare(a, b) {
    return a.y - b.y || a.m - b.m || a.d - b.d;
  }
  function daysInMonth(y, m) {
    return new Date(y, m, 0).getDate();
  }
  function weekdayIndex(y, m, d) {
    return new Date(y, m - 1, d).getDay();
  }
  function shiftMonth(p, delta) {
    var total = p.y * 12 + (p.m - 1) + delta;
    var y = Math.floor(total / 12);
    return { y, m: total - y * 12 + 1, d: 1 };
  }
  function shiftDay(p, delta) {
    var dt = new Date(p.y, p.m - 1, p.d + delta);
    return { y: dt.getFullYear(), m: dt.getMonth() + 1, d: dt.getDate() };
  }
  function sameDay(a, b) {
    return !!a && !!b && compare(a, b) === 0;
  }
  function today() {
    var dt = /* @__PURE__ */ new Date();
    return { y: dt.getFullYear(), m: dt.getMonth() + 1, d: dt.getDate() };
  }
  function halfYearAgo(p) {
    var t = shiftMonth(p, -6);
    return { y: t.y, m: t.m, d: Math.min(p.d, daysInMonth(t.y, t.m)) };
  }
  function rangeOf(key, base) {
    var t = base || today();
    switch (key) {
      case "today":
        return [toISO(t), toISO(t)];
      case "yesterday":
        var y = shiftDay(t, -1);
        return [toISO(y), toISO(y)];
      case "week":
        return [toISO(shiftDay(t, -((new Date(t.y, t.m - 1, t.d).getDay() + 6) % 7))), toISO(t)];
      case "month":
        return [toISO({ y: t.y, m: t.m, d: 1 }), toISO(t)];
      case "lastMonth":
        var first = shiftMonth(t, -1);
        return [toISO(first), toISO({ y: first.y, m: first.m, d: daysInMonth(first.y, first.m) })];
      case "halfYear":
        return [toISO(halfYearAgo(t)), toISO(t)];
      case "year":
        return [toISO({ y: t.y, m: 1, d: 1 }), toISO(t)];
      default:
        return null;
    }
  }
  function popMetrics(viewport) {
    var avail = Math.max(viewport - EDGE * 2, 0);
    var double = avail >= DESIGN_DOUBLE;
    return { width: Math.min(double ? DESIGN_DOUBLE : DESIGN_SINGLE, avail), months: double ? 2 : 1 };
  }
  function locale() {
    var lang = document.documentElement && document.documentElement.getAttribute("lang");
    if (lang) {
      return lang;
    }
    return global.navigator && global.navigator.language || "zh-CN";
  }
  function formatter(key, options) {
    if (!(key in formatters)) {
      var made = null;
      try {
        made = new Intl.DateTimeFormat(locale(), options);
      } catch (e) {
        made = null;
      }
      formatters[key] = made;
    }
    return formatters[key];
  }
  function monthLabel(ym) {
    var f = formatter("month", { year: "numeric", month: "long" });
    return f ? f.format(new Date(ym.y, ym.m - 1, 1)) : ym.y + "-" + pad(ym.m);
  }
  function dayLabel(p) {
    var f = formatter("day", { year: "numeric", month: "long", day: "numeric", weekday: "long" });
    return f ? f.format(new Date(p.y, p.m - 1, p.d)) : toISO(p);
  }
  function weekdayLabels() {
    if (weekdayCache) {
      return weekdayCache;
    }
    var f = formatter("weekday", { short: true, weekday: "short" });
    var out = [];
    for (var i = 0; i < 7; i++) {
      out.push(f ? f.format(new Date(2024, 0, 7 + i)) : "");
    }
    weekdayCache = out;
    return out;
  }
  function closeAll(except) {
    if (openRoot && openRoot !== except) {
      var api = instances.get(openRoot);
      if (api) {
        api.close();
      } else {
        openRoot = null;
      }
    }
    openRoot = except || null;
  }
  function ensureId(el, prefix) {
    if (!el.id) {
      el.id = prefix + ++nextId;
    }
    return el.id;
  }
  function enhance(root) {
    var inputs = root.querySelectorAll('input[type="date"]');
    if (inputs.length < 2) {
      return null;
    }
    var previous = instances.get(root);
    if (previous && root.contains(previous.trigger)) {
      return previous;
    }
    if (previous) {
      previous.destroy();
    }
    WBUI.each(Array.prototype.slice.call(root.children), function(child) {
      if (child.classList && (child.classList.contains("wbd-trigger") || child.classList.contains("wbd-pop"))) {
        root.removeChild(child);
      }
    });
    var from = inputs[0];
    var to = inputs[1];
    WBUI.each([from, to], function(input) {
      input.classList.add("wbd-native");
      input.setAttribute("tabindex", "-1");
      input.setAttribute("aria-hidden", "true");
    });
    WBUI.each(root.children, function(child) {
      if (child.hasAttribute && child.hasAttribute("data-wb-sep-toggle")) {
        child.hidden = true;
      }
    });
    root.classList.add("wbd");
    var placeholder = root.getAttribute("data-wb-placeholder") || "";
    var separator = root.getAttribute("data-wb-sep") || "至";
    var presetInput = root.querySelector("[data-wb-preset-value]");
    var labelIds = [];
    WBUI.each(root.querySelectorAll("label"), function(lab) {
      labelIds.push(ensureId(lab, "wbd-label-"));
    });
    var trigger = document.createElement("button");
    trigger.type = "button";
    trigger.className = "wbd-trigger";
    trigger.setAttribute("aria-haspopup", "dialog");
    trigger.setAttribute("aria-expanded", "false");
    if (labelIds.length) {
      trigger.setAttribute("aria-labelledby", labelIds.join(" "));
    }
    var value = document.createElement("span");
    value.className = "wbd-value";
    value.id = "wbd-value-" + ++nextId;
    trigger.appendChild(value);
    trigger.setAttribute("aria-describedby", value.id);
    var caret = document.createElement("span");
    caret.className = "wbd-caret";
    caret.setAttribute("aria-hidden", "true");
    trigger.appendChild(caret);
    var pop = document.createElement("div");
    pop.className = "wbd-pop";
    pop.id = "wbd-pop-" + ++nextId;
    pop.hidden = true;
    pop.setAttribute("role", "dialog");
    if (labelIds.length) {
      pop.setAttribute("aria-labelledby", labelIds.join(" "));
    }
    trigger.setAttribute("aria-controls", pop.id);
    var presetBox = root.querySelector("[data-wb-presets]");
    var presets = null;
    if (presetBox) {
      presets = document.createElement("div");
      presets.className = "wbd-presets";
      while (presetBox.firstChild) {
        presets.appendChild(presetBox.firstChild);
      }
      presetBox.parentNode.removeChild(presetBox);
      pop.appendChild(presets);
    }
    var body = document.createElement("div");
    body.className = "wbd-body";
    pop.appendChild(body);
    var months = document.createElement("div");
    months.className = "wbd-months";
    body.appendChild(months);
    var clearLabel = root.getAttribute("data-wb-clear");
    var clearBtn = null;
    if (clearLabel) {
      var foot = document.createElement("div");
      foot.className = "wbd-foot";
      clearBtn = document.createElement("button");
      clearBtn.type = "button";
      clearBtn.className = "wbd-clear";
      clearBtn.dataset.act = "clear";
      clearBtn.textContent = clearLabel;
      clearBtn.hidden = true;
      foot.appendChild(clearBtn);
      body.appendChild(foot);
    }
    root.insertBefore(trigger, from);
    root.appendChild(pop);
    var state = {
      left: null,
      // 左栏所在月（区间起点侧）
      right: null,
      // 右栏所在月（区间终点侧，两栏互不联动）
      start: parseISO(from.value),
      end: parseISO(to.value),
      hover: null,
      focus: null
    };
    if (state.start && state.end && compare(state.end, state.start) < 0) {
      var swap = state.start;
      state.start = state.end;
      state.end = swap;
    }
    var monthCount = 1;
    var wheelAt = 0;
    var opened = false;
    function sameMonth(a, b) {
      return !!a && !!b && a.y === b.y && a.m === b.m;
    }
    function setView(fromAnchor, toAnchor) {
      var left = { y: fromAnchor.y, m: fromAnchor.m, d: 1 };
      state.left = left;
      var right = toAnchor && !sameMonth(toAnchor, fromAnchor) ? toAnchor : shiftMonth(left, 1);
      state.right = { y: right.y, m: right.m, d: 1 };
    }
    function sideOf(p) {
      return sameMonth(p, state.right) ? "right" : "left";
    }
    function rangeEnds() {
      if (state.start && state.end) {
        return [state.start, state.end];
      }
      if (state.start && state.hover) {
        return compare(state.hover, state.start) < 0 ? [state.hover, state.start] : [state.start, state.hover];
      }
      return null;
    }
    function buildDay(p) {
      var btn = document.createElement("button");
      btn.type = "button";
      btn.className = "wbd-day";
      btn.dataset.date = toISO(p);
      btn.textContent = String(p.d);
      btn.setAttribute("aria-label", dayLabel(p));
      btn.tabIndex = -1;
      return btn;
    }
    function buildMonth(ym) {
      var grid = document.createElement("div");
      grid.className = "wbd-grid";
      WBUI.each(weekdayLabels(), function(name) {
        var cell = document.createElement("span");
        cell.className = "wbd-weekday";
        cell.setAttribute("aria-hidden", "true");
        cell.textContent = name;
        grid.appendChild(cell);
      });
      var lead = weekdayIndex(ym.y, ym.m, 1);
      for (var i = 0; i < lead; i++) {
        var blank = document.createElement("span");
        blank.className = "wbd-blank";
        grid.appendChild(blank);
      }
      var total = daysInMonth(ym.y, ym.m);
      for (var d = 1; d <= total; d++) {
        grid.appendChild(buildDay({ y: ym.y, m: ym.m, d }));
      }
      var tail = (7 - (lead + total) % 7) % 7;
      for (var k = 0; k < tail; k++) {
        var pad2 = document.createElement("span");
        pad2.className = "wbd-blank";
        grid.appendChild(pad2);
      }
      return grid;
    }
    function paint() {
      var range = rangeEnds();
      var now = today();
      WBUI.each(months.querySelectorAll(".wbd-day"), function(btn) {
        var p = parseISO(btn.dataset.date);
        var isStart = sameDay(p, state.start);
        var isEnd = sameDay(p, state.end);
        var inRange = !!range && compare(p, range[0]) > 0 && compare(p, range[1]) < 0;
        btn.classList.toggle("is-start", isStart);
        btn.classList.toggle("is-end", isEnd);
        btn.classList.toggle("is-between", inRange);
        btn.classList.toggle("is-today", sameDay(p, now));
        btn.setAttribute("aria-pressed", isStart || isEnd ? "true" : "false");
        btn.tabIndex = sameDay(p, state.focus) ? 0 : -1;
      });
    }
    function monthNav(act, side, glyph, label) {
      var btn = document.createElement("button");
      btn.type = "button";
      btn.className = "wbd-mnav";
      btn.dataset.mact = act;
      btn.dataset.side = side;
      btn.setAttribute("aria-label", label);
      btn.textContent = glyph;
      return btn;
    }
    function buildMonthBlock(ym, side) {
      var box = document.createElement("div");
      box.className = "wbd-month";
      box.setAttribute("role", "group");
      box.setAttribute("aria-label", monthLabel(ym));
      var head = document.createElement("div");
      head.className = "wbd-mhead";
      head.appendChild(monthNav("prevYear", side, "«", monthLabel(shiftMonth(ym, -12))));
      head.appendChild(monthNav("prev", side, "‹", monthLabel(shiftMonth(ym, -1))));
      var title = document.createElement("span");
      title.className = "wbd-mtitle";
      title.textContent = monthLabel(ym);
      head.appendChild(title);
      head.appendChild(monthNav("next", side, "›", monthLabel(shiftMonth(ym, 1))));
      head.appendChild(monthNav("nextYear", side, "»", monthLabel(shiftMonth(ym, 12))));
      box.appendChild(head);
      box.appendChild(buildMonth(ym));
      return box;
    }
    function render() {
      months.innerHTML = "";
      months.appendChild(buildMonthBlock(state.left, "left"));
      if (monthCount > 1) {
        months.appendChild(buildMonthBlock(state.right, "right"));
      }
      pop.classList.toggle("is-double", monthCount > 1);
      paint();
    }
    function rangeText() {
      var a = state.start ? toISO(state.start) : "";
      var b = state.end ? toISO(state.end) : "";
      if (!a && !b) {
        return placeholder;
      }
      if (a && !b) {
        return a;
      }
      if (!a && b) {
        return separator + " " + b;
      }
      return a + " " + separator + " " + b;
    }
    function writeInput(input, next) {
      if (input.value === next) {
        return;
      }
      input.value = next;
      input.dispatchEvent(new Event("input", { bubbles: true }));
      input.dispatchEvent(new Event("change", { bubbles: true }));
    }
    function paintPresets() {
      if (!presets) {
        return;
      }
      WBUI.each(presets.querySelectorAll("[data-preset]"), function(btn) {
        var r = rangeOf(btn.dataset.preset);
        var hit = !!r && !!state.start && !!state.end && r[0] === toISO(state.start) && r[1] === toISO(state.end);
        btn.classList.toggle("is-active", hit);
        btn.setAttribute("aria-pressed", hit ? "true" : "false");
      });
    }
    function sync() {
      syncing = true;
      try {
        writeInput(from, state.start ? toISO(state.start) : "");
        writeInput(to, state.end ? toISO(state.end) : "");
      } finally {
        syncing = false;
      }
      value.textContent = rangeText();
      trigger.classList.toggle("has-value", !!(state.start || state.end));
      if (clearBtn) {
        clearBtn.hidden = !(state.start || state.end);
      }
      if (presetInput) {
        presetInput.value = "custom";
      }
      paintPresets();
    }
    function layout() {
      var rect = trigger.getBoundingClientRect();
      var host = pop.offsetParent || root;
      var hostRect = host.getBoundingClientRect();
      var viewport = global.innerWidth || document.documentElement.clientWidth || 0;
      var size = popMetrics(viewport);
      var width = size.width;
      monthCount = size.months;
      pop.style.width = width + "px";
      pop.style.maxWidth = Math.max(viewport - EDGE * 2, 0) + "px";
      var left = Math.round(rect.left - hostRect.left);
      var maxLeft = Math.round(viewport - EDGE - width - hostRect.left);
      var minLeft = Math.round(EDGE - hostRect.left);
      if (left > maxLeft) {
        left = maxLeft;
      }
      if (left < minLeft) {
        left = minLeft;
      }
      pop.style.left = left + "px";
      pop.style.right = "auto";
    }
    function ensureFocusVisible() {
      if (sameMonth(state.focus, state.left) || sameMonth(state.focus, state.right)) {
        return;
      }
      var focus = state.focus;
      var left = { y: focus.y, m: focus.m, d: 1 };
      state.left = left;
      state.right = shiftMonth(left, 1);
    }
    function focusDay() {
      var btn = months.querySelector('.wbd-day[data-date="' + toISO(state.focus) + '"]');
      if (btn) {
        btn.focus();
      }
    }
    function open() {
      if (from.disabled || to.disabled) {
        return;
      }
      if (WBUI.select && WBUI.select.closeAll) {
        WBUI.select.closeAll();
      }
      closeAll(root);
      state.hover = null;
      var anchor = state.start || today();
      setView(anchor, state.end);
      state.focus = anchor;
      layout();
      render();
      paintPresets();
      pop.hidden = false;
      root.classList.add(OPEN_CLASS);
      trigger.setAttribute("aria-expanded", "true");
      opened = true;
      focusDay();
    }
    function close() {
      pop.hidden = true;
      root.classList.remove(OPEN_CLASS);
      trigger.setAttribute("aria-expanded", "false");
      opened = false;
      if (openRoot === root) {
        openRoot = null;
      }
    }
    var syncing = false;
    function reload() {
      if (syncing) {
        return;
      }
      state.start = parseISO(from.value);
      state.end = parseISO(to.value);
      if (state.start && state.end && compare(state.end, state.start) < 0) {
        var swap2 = state.start;
        state.start = state.end;
        state.end = swap2;
      }
      value.textContent = rangeText();
      trigger.classList.toggle("has-value", !!(state.start || state.end));
      if (clearBtn) {
        clearBtn.hidden = !(state.start || state.end);
      }
      paintPresets();
      if (!pop.hidden) {
        setView(state.start || today(), state.end);
        render();
      }
    }
    function choose(p) {
      if (!state.start || state.end) {
        state.start = p;
        state.end = null;
        state.hover = null;
      } else if (compare(p, state.start) < 0) {
        state.end = state.start;
        state.start = p;
      } else {
        state.end = p;
      }
      state.focus = p;
      state.hover = null;
      sync();
      if (state.start && state.end) {
        close();
        trigger.focus();
        return;
      }
      paint();
    }
    function moveFocus(target) {
      if (!target) {
        return;
      }
      state.focus = target;
      ensureFocusVisible();
      render();
      focusDay();
    }
    function stepMonth(delta, side) {
      var target = side === "left" || side === "right" ? side : sideOf(state.focus);
      var next = shiftMonth(state[target], delta);
      state[target] = next;
      state.focus = { y: next.y, m: next.m, d: Math.min(state.focus.d, daysInMonth(next.y, next.m)) };
      render();
      focusDay();
    }
    trigger.addEventListener("click", function() {
      if (opened) {
        close();
      } else {
        open();
      }
    });
    trigger.addEventListener("keydown", function(e) {
      if (e.key === "ArrowDown" || e.key === "Enter" || e.key === " " || e.key === "Spacebar") {
        e.preventDefault();
        open();
      } else if (e.key === "Escape" && opened) {
        e.preventDefault();
        close();
      }
    });
    function onTriggerFocus() {
      trigger.focus();
    }
    from.addEventListener("focus", onTriggerFocus);
    to.addEventListener("focus", onTriggerFocus);
    from.addEventListener("change", reload);
    to.addEventListener("change", reload);
    if (presets) {
      presets.addEventListener("click", function(e) {
        var target = e.target;
        var btn = target.closest ? target.closest("[data-preset]") : null;
        if (!btn) {
          return;
        }
        e.preventDefault();
        var r = rangeOf(btn.dataset.preset);
        if (!r) {
          return;
        }
        state.start = parseISO(r[0]);
        state.end = parseISO(r[1]);
        state.hover = null;
        state.focus = state.start;
        sync();
        close();
        trigger.focus();
      });
    }
    var NAV_STEP = { prevYear: -12, prev: -1, next: 1, nextYear: 12 };
    months.addEventListener("click", function(e) {
      var target = e.target;
      var nav = target.closest ? target.closest("[data-mact]") : null;
      if (nav) {
        e.preventDefault();
        stepMonth(NAV_STEP[nav.dataset.mact] || 0, nav.dataset.side);
        return;
      }
      var day = target.closest ? target.closest(".wbd-day") : null;
      if (!day) {
        return;
      }
      e.preventDefault();
      choose(parseISO(day.dataset.date));
    });
    months.addEventListener("mouseover", function(e) {
      var target = e.target;
      var day = target.closest ? target.closest(".wbd-day") : null;
      if (!day || !state.start || state.end) {
        return;
      }
      state.hover = parseISO(day.dataset.date);
      paint();
    });
    months.addEventListener("mouseleave", function() {
      if (!state.hover) {
        return;
      }
      state.hover = null;
      paint();
    });
    if (clearBtn) {
      clearBtn.addEventListener("click", function(e) {
        e.preventDefault();
        state.start = null;
        state.end = null;
        state.hover = null;
        sync();
        render();
        trigger.focus();
      });
    }
    pop.addEventListener("keydown", function(e) {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        close();
        trigger.focus();
        return;
      }
      var focus = state.focus;
      if (!focus) {
        return;
      }
      var handled = true;
      switch (e.key) {
        case "ArrowLeft":
          moveFocus(shiftDay(focus, -1));
          break;
        case "ArrowRight":
          moveFocus(shiftDay(focus, 1));
          break;
        case "ArrowUp":
          moveFocus(shiftDay(focus, -7));
          break;
        case "ArrowDown":
          moveFocus(shiftDay(focus, 7));
          break;
        case "Home":
          moveFocus(shiftDay(focus, -weekdayIndex(focus.y, focus.m, focus.d)));
          break;
        case "End":
          moveFocus(shiftDay(focus, 6 - weekdayIndex(focus.y, focus.m, focus.d)));
          break;
        case "PageUp":
          stepMonth(-1);
          break;
        case "PageDown":
          stepMonth(1);
          break;
        default:
          handled = false;
      }
      if (handled) {
        e.preventDefault();
      }
    });
    pop.addEventListener("wheel", function(e) {
      e.preventDefault();
      var now = Date.now();
      if (now - wheelAt < WHEEL_LOCK_MS) {
        return;
      }
      wheelAt = now;
      stepMonth(e.deltaY > 0 ? 1 : -1);
    }, { passive: false });
    var onResize = function() {
      if (pop.hidden) {
        return;
      }
      layout();
      render();
    };
    global.addEventListener("resize", onResize);
    sync();
    var api = {
      root,
      trigger,
      pop,
      open,
      close,
      reload,
      destroy: function() {
        close();
        WBUI.each([from, to], function(input) {
          input.classList.remove("wbd-native");
          input.removeAttribute("tabindex");
          input.removeAttribute("aria-hidden");
        });
        root.classList.remove("wbd");
        from.removeEventListener("focus", onTriggerFocus);
        to.removeEventListener("focus", onTriggerFocus);
        from.removeEventListener("change", reload);
        to.removeEventListener("change", reload);
        global.removeEventListener("resize", onResize);
        instances.delete(root);
      }
    };
    instances.set(root, api);
    return api;
  }
  WBUI.daterange = {
    create: enhance,
    rangeOf,
    popMetrics,
    closeAll: function() {
      closeAll(null);
    }
  };
  WBUI.register(function(scope) {
    var el = scope;
    if (scope && scope.nodeType === 1 && el.matches && el.matches("[data-wb-daterange]")) {
      enhance(el);
    }
    WBUI.each(WBUI.$$("[data-wb-daterange]", scope), enhance);
  });
  document.addEventListener("click", function(e) {
    if (openRoot && !openRoot.contains(e.target)) {
      closeAll(null);
    }
  });
  document.addEventListener("keydown", function(e) {
    if (e.key === "Escape" && openRoot) {
      closeAll(null);
    }
  });
  document.addEventListener("reset", function(e) {
    var raw = e.target;
    if (!raw || !raw.elements) {
      return;
    }
    var form = raw;
    setTimeout(function() {
      WBUI.each(form.elements, function(el) {
        var parent = el.parentNode;
        var host = parent && parent.closest ? parent.closest("[data-wb-daterange]") : null;
        var api = host ? instances.get(host) : null;
        if (api) {
          api.reload();
        }
      });
    }, 0);
  });
})(window);
