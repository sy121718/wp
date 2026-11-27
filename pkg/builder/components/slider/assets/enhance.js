// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initSliders() {
  var roots = document.querySelectorAll("[data-slider]");
  roots.forEach(function(root) {
    function own(selector) {
      return Array.from(root.querySelectorAll(selector)).filter(function(el) {
        return el.closest("[data-slider]") === root;
      });
    }
    var track = own("[data-track]")[0];
    var slides = own(".sky-slide");
    if (!track || !slides.length) return;
    var viewport = own("[data-viewport]")[0] || root;
    var idx = 0;
    var total = slides.length;
    var loop = !!root.dataset.loop;
    var reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)");
    function slideWidth() {
      return slides[0] ? slides[0].getBoundingClientRect().width : 0;
    }
    function lastIndex() {
      var w = slideWidth();
      var perView = w > 0 ? Math.max(1, Math.round(viewport.clientWidth / w)) : 1;
      return Math.max(0, total - perView);
    }
    function clamp(i) {
      return Math.max(0, Math.min(i, lastIndex()));
    }
    function go(i) {
      idx = clamp(i);
      viewport.scrollTo({ left: slideWidth() * idx, behavior: reducedMotion.matches ? "instant" : "smooth" });
      updateDots();
    }
    function next() {
      go(loop && idx >= lastIndex() ? 0 : idx + 1);
    }
    function prev() {
      go(loop && idx <= 0 ? lastIndex() : idx - 1);
    }
    var dots = own(".sky-slider-dot");
    dots.forEach(function(dot, i) {
      dot.addEventListener("click", function(e) {
        e.preventDefault();
        go(i);
      });
    });
    function updateDots() {
      dots.forEach(function(d, i) {
        d.hidden = i > lastIndex();
        d.style.display = d.hidden ? "none" : "";
        d.classList.toggle("is-active", i === idx);
      });
    }
    var prevBtn = own("[data-prev]")[0];
    var nextBtn = own("[data-next]")[0];
    if (prevBtn) prevBtn.addEventListener("click", prev);
    if (nextBtn) nextBtn.addEventListener("click", next);
    root.addEventListener("keydown", function(e) {
      var t = e.target;
      if (t && (t.closest("[data-slider]") !== root || t.closest("a,button,input,textarea,select,[contenteditable]"))) return;
      if (e.key === "ArrowLeft") {
        prev();
        e.preventDefault();
      } else if (e.key === "ArrowRight") {
        next();
        e.preventDefault();
      } else if (e.key === "Home") {
        go(0);
        e.preventDefault();
      } else if (e.key === "End") {
        go(lastIndex());
        e.preventDefault();
      }
    });
    var scrollTimer;
    viewport.addEventListener("scroll", function() {
      clearTimeout(scrollTimer);
      scrollTimer = setTimeout(function() {
        var w = slideWidth();
        if (w > 0) {
          idx = clamp(Math.round(viewport.scrollLeft / w));
          updateDots();
        }
      }, 80);
    });
    var autoplay = parseFloat(root.dataset.autoplay || "0");
    var timer = null;
    var hovered = false;
    var focused = root.contains(document.activeElement);
    function stop() {
      if (timer !== null) {
        clearInterval(timer);
        timer = null;
      }
    }
    function play() {
      if (autoplay > 0 && timer === null && !hovered && !focused && !reducedMotion.matches) {
        timer = setInterval(next, autoplay * 1e3);
      }
    }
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
      focused = e.relatedTarget instanceof Node && root.contains(e.relatedTarget);
      if (!focused) play();
    });
    reducedMotion.addEventListener("change", function() {
      stop();
      play();
    });
    var previousLast = lastIndex();
    var resizeObserver = new ResizeObserver(function() {
      var end = idx >= previousLast;
      previousLast = lastIndex();
      idx = clamp(end ? previousLast : idx);
      viewport.scrollTo({ left: slideWidth() * idx, behavior: "instant" });
      updateDots();
    });
    resizeObserver.observe(viewport);
    resizeObserver.observe(slides[0]);
    play();
    updateDots();
  });
}
