// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initNumberSteppers() {
  var els = document.querySelectorAll("[data-number-stepper]");
  if (!els.length) return;
  els.forEach(function(el) {
    if (el.dataset.numBound === "1") return;
    el.dataset.numBound = "1";
    const out = el.querySelector(".sky-numstep-value");
    var input = el.querySelector('input[type="hidden"]');
    if (!out) return;
    var min = parseInt(el.dataset.min || "0", 10);
    var max = parseInt(el.dataset.max || "99", 10);
    var step = parseInt(el.dataset.step || "1", 10);
    var value = parseInt(el.dataset.value || "0", 10);
    var render = function(bump) {
      out.textContent = String(value);
      if (input) input.value = String(value);
      el.dataset.value = String(value);
      if (!bump) return;
      out.classList.remove("is-bump");
      void out.offsetWidth;
      out.classList.add("is-bump");
    };
    var change = function(delta) {
      var next = value + delta;
      if (next < min || next > max) return;
      value = next;
      render(true);
      el.dispatchEvent(new CustomEvent("sky:numberchange", { bubbles: true, detail: { value } }));
    };
    var inc = el.querySelector(".sky-numstep-inc");
    var dec = el.querySelector(".sky-numstep-dec");
    if (inc) inc.addEventListener("click", function() {
      change(step);
    });
    if (dec) dec.addEventListener("click", function() {
      change(-step);
    });
  });
}
