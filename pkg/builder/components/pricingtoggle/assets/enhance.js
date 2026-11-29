// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initPricingToggles() {
  var els = document.querySelectorAll("[data-pricing-toggle]");
  if (!els.length) return;
  els.forEach(function(el) {
    if (el.dataset.ptBound === "1") return;
    el.dataset.ptBound = "1";
    var amount = el.querySelector(".sky-pt-amount");
    var prefix = el.dataset.prefix || "";
    var suffix = el.dataset.suffix || "";
    var btns = el.querySelectorAll(".sky-pt-btn");
    btns.forEach(function(btn) {
      btn.addEventListener("click", function() {
        var period = btn.dataset.period || "monthly";
        var target = period === "yearly" ? el.dataset.yearly || "0" : el.dataset.monthly || "0";
        el.classList.toggle("is-yearly", period === "yearly");
        btns.forEach(function(b) {
          var on = b === btn;
          b.classList.toggle("is-active", on);
          b.setAttribute("aria-pressed", on ? "true" : "false");
        });
        if (amount) {
          amount.textContent = prefix + target + suffix;
          amount.classList.remove("is-bump");
          void amount.offsetWidth;
          amount.classList.add("is-bump");
        }
        el.dispatchEvent(new CustomEvent("sky:periodchange", { bubbles: true, detail: { period } }));
      });
    });
  });
}
