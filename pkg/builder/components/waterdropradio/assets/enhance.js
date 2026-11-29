// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initWaterdropRadios() {
  var groups = document.querySelectorAll("[data-waterdrop]");
  if (!groups.length) return;
  groups.forEach(function(el) {
    if (el.dataset.wdBound === "1") return;
    el.dataset.wdBound = "1";
    var opts = el.querySelectorAll(".sky-wd-opt");
    var inputs = el.querySelectorAll(".sky-wd-native");
    function select(idx, focus) {
      if (idx < 0 || idx >= opts.length) return;
      el.style.setProperty("--sky-wd-index", String(idx));
      el.classList.add("is-moving");
      window.setTimeout(function() {
        el.classList.remove("is-moving");
      }, 340);
      opts.forEach(function(b, i) {
        var on = i === idx;
        b.classList.toggle("is-active", on);
        b.setAttribute("aria-checked", on ? "true" : "false");
        b.tabIndex = on ? 0 : -1;
      });
      if (inputs[idx]) inputs[idx].checked = true;
      if (focus) opts[idx].focus();
      el.dispatchEvent(new CustomEvent("sky:waterdrop", { bubbles: true, detail: { index: idx } }));
    }
    el.addEventListener("click", function(e) {
      var target = e.target;
      var btn = target.closest(".sky-wd-opt");
      if (!btn) return;
      select(Array.prototype.indexOf.call(opts, btn), false);
    });
    el.addEventListener("keydown", function(e) {
      if (e.key !== "ArrowLeft" && e.key !== "ArrowRight" && e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
      var target = e.target;
      var btn = target.closest(".sky-wd-opt");
      if (!btn) return;
      e.preventDefault();
      var cur = Array.prototype.indexOf.call(opts, btn);
      var next = e.key === "ArrowLeft" || e.key === "ArrowUp" ? cur - 1 : cur + 1;
      if (next < 0) next = opts.length - 1;
      if (next >= opts.length) next = 0;
      select(next, true);
    });
    opts.forEach(function(b, i) {
      b.tabIndex = b.classList.contains("is-active") ? 0 : -1;
    });
  });
}
