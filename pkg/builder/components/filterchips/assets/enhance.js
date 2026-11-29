// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initFilterChips() {
  var els = document.querySelectorAll("[data-filter-chips]");
  if (!els.length) return;
  els.forEach(function(el) {
    if (el.dataset.chipsBound === "1") return;
    el.dataset.chipsBound = "1";
    var multiple = el.dataset.multiple === "1";
    el.addEventListener("click", function(e) {
      var target = e.target;
      const chip = target.closest(".sky-chip");
      if (!chip) return;
      var on = chip.getAttribute("aria-pressed") !== "true";
      if (!multiple && on) {
        el.querySelectorAll(".sky-chip").forEach(function(c) {
          c.classList.remove("is-active");
          c.setAttribute("aria-pressed", "false");
        });
      }
      chip.classList.toggle("is-active", on);
      chip.setAttribute("aria-pressed", on ? "true" : "false");
      el.dispatchEvent(new CustomEvent("sky:filters", { bubbles: true, detail: { value: chip.dataset.value, active: on } }));
    });
  });
}
