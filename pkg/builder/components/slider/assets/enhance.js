// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initSliders() {
  var roots = document.querySelectorAll("[data-slider]");
  if (!roots.length) return;
  roots.forEach(function(root) {
    var track = root.querySelector("[data-track]");
    if (!track) return;
    var slides = root.querySelectorAll(".sky-slide");
    if (!slides.length) return;
    var viewport = root.querySelector("[data-viewport]") || root;
    var idx = 0;
    var total = slides.length;
    function slideWidth() {
      return slides[0] ? slides[0].offsetWidth : 0;
    }
    function go(i) {
      idx = Math.max(0, Math.min(i, total - 1));
      viewport.scrollTo({ left: slideWidth() * idx, behavior: "smooth" });
      updateDots();
    }
    function next() {
      go(idx + 1);
    }
    function prev() {
      go(idx - 1);
    }
    var dots = [].slice.call(root.querySelectorAll(".sky-slider-dot"));
    function updateDots() {
      dots.forEach(function(d, i) {
        d.classList.toggle("is-active", i === idx);
      });
    }
    var prevBtn = root.querySelector("[data-prev]");
    var nextBtn = root.querySelector("[data-next]");
    if (prevBtn) prevBtn.addEventListener("click", prev);
    if (nextBtn) nextBtn.addEventListener("click", next);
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
        go(0);
        e.preventDefault();
      } else if (e.key === "End") {
        go(total - 1);
        e.preventDefault();
      }
    });
    var scrollTimer;
    viewport.addEventListener("scroll", function() {
      clearTimeout(scrollTimer);
      scrollTimer = setTimeout(function() {
        var w = slideWidth();
        if (w > 0) {
          idx = Math.round(viewport.scrollLeft / w);
          updateDots();
        }
      }, 80);
    });
    if (root.dataset.loop) {
      viewport.addEventListener("scroll", function() {
        if (viewport.scrollLeft >= viewport.scrollWidth - viewport.clientWidth - 2) {
          viewport.scrollTo({ left: 0, behavior: "smooth" });
        }
      });
    }
    var autoplay = parseFloat(root.dataset.autoplay || "0");
    var timer = null;
    if (autoplay > 0) {
      let play2 = function() {
        timer = setInterval(function() {
          go(idx + 1 >= total ? 0 : idx + 1);
        }, autoplay * 1e3);
      }, stop2 = function() {
        if (timer) {
          clearInterval(timer);
          timer = null;
        }
      };
      var play = play2, stop = stop2;
      play2();
      root.addEventListener("mouseenter", stop2);
      root.addEventListener("mouseleave", function() {
        if (!timer) play2();
      });
    }
    updateDots();
  });
}
