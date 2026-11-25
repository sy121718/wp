// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initBgLayers() {
  var roots = document.querySelectorAll("[data-bg-layers]");
  if (!roots.length) return;
  var reduced = false;
  try {
    reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  } catch (e) {
    reduced = false;
  }
  function isVisible(el) {
    return getComputedStyle(el).display !== "none" && el.offsetParent !== null;
  }
  function inViewport(el) {
    var r = el.getBoundingClientRect();
    var vh = window.innerHeight || document.documentElement.clientHeight || 0;
    return r.bottom > -200 && r.top < vh + 200;
  }
  function initSlides(layer) {
    if (layer.dataset.bgStarted === "1") return;
    var slides = layer.querySelectorAll(".sky-bg-slide");
    if (slides.length <= 1) return;
    layer.dataset.bgStarted = "1";
    var interval = Math.max(1, parseInt(layer.getAttribute("data-bg-interval") || "6", 10)) * 1e3;
    var next = 1;
    var timer2 = null;
    function loadNext() {
      var el = slides[next];
      if (!el) {
        if (timer2) {
          clearInterval(timer2);
          timer2 = null;
        }
        return;
      }
      next++;
      var url = el.getAttribute("data-bg");
      if (!url) return;
      el.style.backgroundImage = 'url("' + url + '")';
      el.removeAttribute("data-bg");
    }
    loadNext();
    timer2 = setInterval(loadNext, interval);
  }
  function initVideo(layer) {
    if (layer.dataset.bgStarted === "1") return;
    var found = layer.querySelector("video[data-bg-video-src]");
    if (!found) return;
    var video = found;
    var src = video.getAttribute("data-bg-video-src") || "";
    if (!src) return;
    layer.dataset.bgStarted = "1";
    if (reduced) return;
    function start() {
      if (!isVisible(layer)) return;
      if (!video.getAttribute("src")) {
        video.setAttribute("src", src);
        video.load();
      }
      var p = video.play();
      if (p && typeof p.catch === "function") p.catch(function() {
      });
    }
    function stop() {
      if (!video.paused) video.pause();
    }
    if (!("IntersectionObserver" in window)) {
      start();
      return;
    }
    var io = new IntersectionObserver(function(entries) {
      entries.forEach(function(en) {
        if (en.isIntersecting) start();
        else stop();
      });
    }, { rootMargin: "200px" });
    io.observe(layer);
    if (inViewport(layer)) start();
  }
  function initRoot(root) {
    root.querySelectorAll(".sky-bg-slides").forEach(function(layer) {
      if (isVisible(layer)) initSlides(layer);
    });
    root.querySelectorAll(".sky-bg-video").forEach(function(layer) {
      if (isVisible(layer)) initVideo(layer);
    });
  }
  roots.forEach(initRoot);
  var timer = null;
  function rescan() {
    if (timer) clearTimeout(timer);
    timer = setTimeout(function() {
      timer = null;
      roots.forEach(initRoot);
    }, 150);
  }
  try {
    ["(max-width: 1024px)", "(max-width: 767px)"].forEach(function(q) {
      var mq = window.matchMedia(q);
      if (mq.addEventListener) mq.addEventListener("change", rescan);
      else if (mq.addListener) {
        mq.addListener(rescan);
      }
    });
  } catch (e) {
  }
}
