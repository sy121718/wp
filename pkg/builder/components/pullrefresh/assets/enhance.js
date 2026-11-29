// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initPullRefresh() {
  var els = document.querySelectorAll("[data-pull-refresh]");
  if (!els.length) return;
  els.forEach(function(el) {
    if (el.dataset.prBound === "1") return;
    el.dataset.prBound = "1";
    var startY = 0;
    var pulling = false;
    var threshold = 64;
    el.addEventListener("pointerdown", function(e) {
      if (el.scrollTop > 0) return;
      startY = e.clientY;
      pulling = true;
    });
    el.addEventListener("pointermove", function(e) {
      if (!pulling) return;
      var dy = e.clientY - startY;
      if (dy <= 0) {
        el.style.setProperty("--sky-pr-pull", "0px");
        return;
      }
      var dist = Math.min(96, dy * 0.5);
      el.style.setProperty("--sky-pr-pull", dist + "px");
      el.classList.toggle("is-pulling", dist >= threshold);
    });
    var end = function() {
      if (!pulling) return;
      pulling = false;
      var wasReady = el.classList.contains("is-pulling");
      el.style.setProperty("--sky-pr-pull", "0px");
      if (wasReady) {
        el.classList.add("is-refreshing");
        el.dispatchEvent(new CustomEvent("sky:refresh", { bubbles: true }));
        window.setTimeout(function() {
          el.classList.remove("is-refreshing", "is-pulling");
        }, 900);
      } else {
        el.classList.remove("is-pulling");
      }
    };
    el.addEventListener("pointerup", end);
    el.addEventListener("pointerleave", end);
  });
}
