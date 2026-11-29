// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initCompareImages() {
  var els = document.querySelectorAll("[data-compare-image]");
  if (!els.length) return;
  els.forEach(function(el) {
    if (el.dataset.ciBound === "1") return;
    el.dataset.ciBound = "1";
    const range = el.querySelector(".sky-ci-range");
    if (!range) return;
    var paint = function() {
      el.style.setProperty("--sky-ci-pos", range.value + "%");
    };
    range.addEventListener("input", paint);
    paint();
  });
}
