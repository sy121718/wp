// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initCarousels() {
  var roots = document.querySelectorAll("[data-carousel]");
  if (!roots.length) return;
  roots.forEach(function(root) {
    const track = root.querySelector(".gallery-track");
    if (!track) return;
    var slides = root.querySelectorAll(".gallery-slide");
    if (!slides.length) return;
    var cfg = {};
    try {
      cfg = JSON.parse(root.getAttribute("data-carousel") || "{}") || {};
    } catch (e) {
      cfg = {};
    }
    var perView = Math.max(1, parseInt(String(cfg.slidesPerView?.desktop || 1), 10));
    var idx = 0;
    function maxIdx() {
      return Math.max(0, slides.length - perView);
    }
    function width() {
      return slides[0] ? slides[0].offsetWidth * perView : 0;
    }
    const go = (i) => {
      idx = Math.max(0, Math.min(i, maxIdx()));
      track.scrollTo({ left: width() * idx, behavior: "smooth" });
    };
    var prevBtn = root.querySelector(".gallery-prev");
    var nextBtn = root.querySelector(".gallery-next");
    if (prevBtn) prevBtn.addEventListener("click", function() {
      go(idx - 1);
    });
    if (nextBtn) nextBtn.addEventListener("click", function() {
      go(idx + 1);
    });
    var st;
    track.addEventListener("scroll", function() {
      clearTimeout(st);
      st = setTimeout(function() {
        var w = width();
        if (w > 0) idx = Math.round(track.scrollLeft / w);
      }, 80);
    });
    if (cfg.infinite) {
      track.addEventListener("scroll", function() {
        if (track.scrollLeft >= track.scrollWidth - track.clientWidth - 2) {
          idx = 0;
          track.scrollTo({ left: 0, behavior: "smooth" });
        }
      });
    }
    if (cfg.autoplay) {
      let play2 = function() {
        timer = setInterval(function() {
          if (idx >= maxIdx()) {
            go(0);
          } else {
            go(idx + 1);
          }
        }, interval);
      }, stop2 = function() {
        if (timer) {
          clearInterval(timer);
          timer = null;
        }
      };
      var play = play2, stop = stop2;
      var interval = parseInt(String(cfg.interval || 4e3), 10);
      var timer = null;
      play2();
      if (cfg.pauseOnHover) {
        root.addEventListener("mouseenter", stop2);
        root.addEventListener("mouseleave", function() {
          if (!timer) play2();
        });
      }
    }
  });
}
