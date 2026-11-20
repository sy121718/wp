// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initCounters() {
  var els = document.querySelectorAll("[data-counter]");
  if (!els.length) return;
  els.forEach(function(el) {
    var start = parseFloat(el.dataset.start || "0");
    var end = parseFloat(el.dataset.end || "0");
    var decimals = parseInt(el.dataset.decimals || "0", 10);
    var duration = parseFloat(el.dataset.duration || "2") * 1e3;
    const value = el.querySelector(".sky-counter-value");
    if (!value) return;
    var done = false;
    const animate = () => {
      var t0 = null;
      const step = (ts) => {
        if (!t0) t0 = ts;
        var p = Math.min((ts - t0) / duration, 1);
        var eased = 1 - Math.pow(1 - p, 3);
        value.textContent = (start + (end - start) * eased).toFixed(decimals);
        if (p < 1) requestAnimationFrame(step);
      };
      requestAnimationFrame(step);
    };
    if ("IntersectionObserver" in window) {
      var io = new IntersectionObserver(function(entries) {
        entries.forEach(function(e) {
          if (e.isIntersecting && !done) {
            done = true;
            animate();
            io.disconnect();
          }
        });
      }, { threshold: 0.3 });
      io.observe(el);
    } else {
      animate();
    }
  });
}
