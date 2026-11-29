// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initArcGalleries() {
  var roots = document.querySelectorAll("[data-arcgallery]");
  if (!roots.length) return;
  roots.forEach(function(root) {
    initArcGallery(root);
  });
}
function initArcGallery(root) {
  var trackEl = root.querySelector(".sky-ag-track");
  var items = [].slice.call(root.querySelectorAll(".sky-ag-item"));
  var total = items.length;
  if (!trackEl || total === 0) return;
  const track = trackEl;
  var reduce = !!(window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches);
  var current = 0;
  var offset = 0;
  var pointerId = null;
  var startX = 0;
  var startOffset = 0;
  var dragged = false;
  function pitch() {
    var p = parseFloat(getComputedStyle(root).getPropertyValue("--sky-ag-pitch")) || 0;
    if (p > 0) return p;
    var w = items[0] ? items[0].offsetWidth : 0;
    return Math.max(w, 1);
  }
  var savedTabIndexes = /* @__PURE__ */ new WeakMap();
  function setItemTabOrder(el, hidden) {
    var controls = [el].concat([].slice.call(el.querySelectorAll("a,button,input,textarea,select,[contenteditable],[tabindex]")));
    controls.forEach(function(node) {
      if (hidden) {
        if (!savedTabIndexes.has(node)) savedTabIndexes.set(node, node.getAttribute("tabindex"));
        node.setAttribute("tabindex", "-1");
      } else if (savedTabIndexes.has(node)) {
        var prior = savedTabIndexes.get(node);
        if (prior === null || prior === void 0) node.removeAttribute("tabindex");
        else node.setAttribute("tabindex", prior);
        savedTabIndexes.delete(node);
      }
    });
  }
  function render() {
    var ready = root.dataset.agReady === "1";
    items.forEach(function(el, i) {
      var rel = i - current - offset;
      el.style.setProperty("--ag-off", String(Math.round(rel * 1e3) / 1e3));
      el.classList.toggle("is-center", Math.abs(rel) < 0.5);
      if (!ready) return;
      var far = Math.abs(rel) > 1.5;
      el.setAttribute("aria-hidden", far ? "true" : "false");
      setItemTabOrder(el, far);
    });
    root.dataset.agCurrent = String(current);
  }
  function goTo(index) {
    current = Math.max(0, Math.min(Math.round(index), total - 1));
    offset = 0;
    render();
  }
  function onPointerDown(e) {
    if (e.pointerType === "mouse" && e.button !== 0) return;
    pointerId = e.pointerId;
    startX = e.clientX;
    startOffset = offset;
    dragged = false;
    root.dataset.agDrag = "1";
    if (track.setPointerCapture) track.setPointerCapture(e.pointerId);
  }
  function onPointerMove(e) {
    if (pointerId === null || e.pointerId !== pointerId) return;
    var dx = e.clientX - startX;
    if (Math.abs(dx) > 8) dragged = true;
    var next = startOffset - dx / pitch();
    var min = -(current + 0.5);
    var max = total - 1 + 0.5 - current;
    offset = Math.max(min, Math.min(max, next));
    render();
    if (e.cancelable) e.preventDefault();
  }
  function endDrag(e) {
    if (pointerId === null || e.pointerId !== pointerId) return;
    if (track.hasPointerCapture && track.hasPointerCapture(e.pointerId)) track.releasePointerCapture(e.pointerId);
    pointerId = null;
    delete root.dataset.agDrag;
    goTo(current + Math.round(offset));
  }
  track.addEventListener("click", function(e) {
    if (dragged) {
      dragged = false;
      e.preventDefault();
      return;
    }
    var target = e.target;
    var item = target && target.closest ? target.closest(".sky-ag-item") : null;
    if (!item) return;
    if (target && target.closest("a,button")) return;
    var index = items.indexOf(item);
    if (index < 0 || Math.abs(index - current) < 0.5) return;
    e.preventDefault();
    goTo(index);
  });
  root.addEventListener("keydown", function(e) {
    var t = e.target;
    if (t && t.closest && t.closest("a,button,input,textarea,select,[contenteditable]")) return;
    if (e.key === "ArrowLeft") {
      goTo(current - 1);
      e.preventDefault();
    } else if (e.key === "ArrowRight") {
      goTo(current + 1);
      e.preventDefault();
    } else if (e.key === "Home") {
      goTo(0);
      e.preventDefault();
    } else if (e.key === "End") {
      goTo(total - 1);
      e.preventDefault();
    }
  });
  track.addEventListener("pointerdown", onPointerDown);
  track.addEventListener("pointermove", onPointerMove);
  track.addEventListener("pointerup", endDrag);
  track.addEventListener("pointercancel", endDrag);
  document.addEventListener("pointerup", endDrag);
  var resizeTimer;
  window.addEventListener("resize", function() {
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(function() {
      render();
    }, 150);
  });
  var autoplay = parseFloat(root.dataset.agAutoplay || "0");
  var timer = null;
  var hovered = false;
  var focused = false;
  function play() {
    if (!(autoplay > 0) || timer || hovered || focused || reduce) return;
    timer = setInterval(function() {
      goTo(current >= total - 1 ? 0 : current + 1);
    }, autoplay * 1e3);
  }
  function stop() {
    if (timer) {
      clearInterval(timer);
      timer = null;
    }
  }
  if (autoplay > 0) {
    play();
    root.addEventListener("mouseenter", function() {
      hovered = true;
      stop();
    });
    root.addEventListener("mouseleave", function() {
      hovered = false;
      play();
    });
    root.addEventListener("focusin", function() {
      focused = true;
      stop();
    });
    root.addEventListener("focusout", function(e) {
      var nextTarget = e.relatedTarget;
      if (nextTarget && root.contains(nextTarget)) return;
      focused = false;
      play();
    });
  }
  render();
  requestAnimationFrame(function() {
    root.dataset.agReady = "1";
    render();
  });
}
