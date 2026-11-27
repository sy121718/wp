// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initImageCarousels() {
  var roots = document.querySelectorAll("[data-imgcarousel]");
  if (!roots.length) return;
  roots.forEach(function(root) {
    initImageCarousel(root);
  });
}
function initImageCarousel(root) {
  var track = root.querySelector("[data-imgcarousel-track]");
  var viewport = root.querySelector(".sky-ifc-viewport") || root;
  var slides = [].slice.call(root.querySelectorAll(".sky-ifc-slide"));
  var total = slides.length;
  if (!track || total === 0) return;
  var effect = root.dataset.effect || "slide";
  var step = Math.max(1, parseInt(root.dataset.step || "1", 10) || 1);
  var dots = [].slice.call(root.querySelectorAll(".sky-ifc-dot"));
  var dotsBox = root.querySelector(".sky-ifc-dots");
  var prevBtn = root.querySelector("[data-prev]");
  var nextBtn = root.querySelector("[data-next]");
  var reduce = !!(window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches);
  var animated = effect === "iris" || effect === "blinds";
  var idx = 0;
  var savedTabIndex = /* @__PURE__ */ new WeakMap();
  function perView() {
    var n = parseInt(getComputedStyle(root).getPropertyValue("--sky-ifc-pv"), 10);
    if (!n || n < 1) n = 1;
    return Math.min(n, total);
  }
  function maxIdx() {
    return Math.max(0, total - perView());
  }
  function pageCount() {
    var m = maxIdx();
    return m <= 0 ? 1 : Math.ceil(m / step) + 1;
  }
  function pageStart(page) {
    return Math.min(Math.max(0, page) * step, maxIdx());
  }
  function pageIndex() {
    var pages = pageCount();
    return Math.min(pages - 1, idx >= maxIdx() ? pages - 1 : Math.floor(idx / step));
  }
  function ensureDots(pages) {
    if (!dotsBox) return;
    while (dots.length > pages) {
      var extra = dots.pop();
      if (extra && extra.parentNode) extra.parentNode.removeChild(extra);
    }
    while (dots.length < pages) {
      var base = dots[dots.length - 1];
      var label = base ? base.getAttribute("aria-label") || "" : "";
      var idxPage = dots.length;
      var a = document.createElement("a");
      a.className = "sky-ifc-dot";
      a.setAttribute("href", "#" + slides[Math.min(pageStart(idxPage), total - 1)].id);
      a.setAttribute("data-goto", String(idxPage));
      a.setAttribute("aria-label", label.replace(/[0-9]+/, String(idxPage + 1)));
      bindDot(a, idxPage);
      dotsBox.appendChild(a);
      dots.push(a);
    }
  }
  function bindDot(d, i) {
    d.addEventListener("click", function(e) {
      e.preventDefault();
      go(i, true);
    });
  }
  function setSlideTabOrder(slide, hidden) {
    var controls = [slide].concat([].slice.call(slide.querySelectorAll("a,button,input,textarea,select,[contenteditable],[tabindex]")));
    controls.forEach(function(el) {
      if (hidden) {
        if (!savedTabIndex.has(el)) savedTabIndex.set(el, el.getAttribute("tabindex"));
        el.setAttribute("tabindex", "-1");
      } else if (savedTabIndex.has(el)) {
        var prior = savedTabIndex.get(el);
        if (prior === null || prior === void 0) el.removeAttribute("tabindex");
        else el.setAttribute("tabindex", prior);
        savedTabIndex.delete(el);
      }
    });
  }
  function render() {
    var pv = perView();
    var visibleUntil = Math.min(total, idx + pv);
    slides.forEach(function(s, i) {
      var inView = i >= idx && i < visibleUntil;
      s.style.setProperty("--rel", String(i - idx));
      s.classList.toggle("is-prev", i === idx - 1);
      s.classList.toggle("is-next", i === visibleUntil);
      if (animated && inView && !s.classList.contains("is-active")) {
        s.style.animation = "none";
        void s.offsetWidth;
        s.style.animation = "";
      }
      s.classList.toggle("is-active", inView);
      s.setAttribute("aria-hidden", inView ? "false" : "true");
      setSlideTabOrder(s, !inView);
    });
    var pages = pageCount();
    var current = pageIndex();
    ensureDots(pages);
    dots.forEach(function(d, i) {
      d.hidden = i >= pages;
      d.classList.toggle("is-active", i === current);
    });
    root.dataset.page = String(current);
  }
  function place(smooth) {
    if (effect !== "slide") return;
    var w = slides[0].offsetWidth;
    if (w <= 0) return;
    var behavior = smooth && !reduce && document.hasFocus() ? "smooth" : "instant";
    viewport.scrollTo({ left: idx * w, behavior });
  }
  function go(page, smooth) {
    idx = pageStart(page);
    render();
    place(smooth);
  }
  function next() {
    var pages = pageCount();
    var p = pageIndex() + 1;
    if (p >= pages) p = root.dataset.loop ? 0 : pages - 1;
    root.dataset.dir = "next";
    go(p, true);
  }
  function prev() {
    var p = pageIndex() - 1;
    if (p < 0) p = root.dataset.loop ? pageCount() - 1 : 0;
    root.dataset.dir = "prev";
    go(p, true);
  }
  if (prevBtn) prevBtn.addEventListener("click", function(e) {
    e.preventDefault();
    prev();
  });
  if (nextBtn) nextBtn.addEventListener("click", function(e) {
    e.preventDefault();
    next();
  });
  dots.forEach(function(d, i) {
    bindDot(d, i);
  });
  root.addEventListener("keydown", function(e) {
    var t = e.target;
    if (t && t.closest && t.closest("a,button,input,textarea,select,[contenteditable]")) return;
    if (e.key === "ArrowLeft") {
      prev();
      e.preventDefault();
    } else if (e.key === "ArrowRight") {
      next();
      e.preventDefault();
    } else if (e.key === "Home") {
      go(0, true);
      e.preventDefault();
    } else if (e.key === "End") {
      go(pageCount() - 1, true);
      e.preventDefault();
    }
  });
  var scrollTimer;
  viewport.addEventListener("scroll", function() {
    if (effect !== "slide") return;
    clearTimeout(scrollTimer);
    scrollTimer = setTimeout(function() {
      var w = slides[0].offsetWidth;
      if (w <= 0) return;
      var position = Math.min(Math.max(0, Math.round(viewport.scrollLeft / w)), maxIdx());
      if (position !== idx) {
        idx = position;
        render();
      }
    }, 80);
  });
  var resizeTimer;
  window.addEventListener("resize", function() {
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(function() {
      idx = Math.min(idx, maxIdx());
      render();
      place(false);
    }, 150);
  });
  var autoplay = parseFloat(root.dataset.autoplay || "0");
  var timer = null;
  var hovered = false;
  var focused = root.contains(document.activeElement);
  function play() {
    if (!(autoplay > 0) || timer || hovered || focused || reduce) return;
    timer = setInterval(next, autoplay * 1e3);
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
  place(false);
  requestAnimationFrame(function() {
    root.dataset.ready = "1";
  });
}
