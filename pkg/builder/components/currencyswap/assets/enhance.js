// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initCurrencySwaps() {
  var els = document.querySelectorAll("[data-currency-swap]");
  if (!els.length) return;
  els.forEach(function(el) {
    if (el.dataset.csBound === "1") return;
    el.dataset.csBound = "1";
    const from = el.querySelector(".sky-cs-from");
    const to = el.querySelector(".sky-cs-to");
    const btn = el.querySelector(".sky-cs-swap");
    if (!from || !to || !btn) return;
    var pick = function(block) {
      var amt = block.querySelector(".sky-cs-amt");
      var cur = block.querySelector(".sky-cs-cur");
      var lab = block.querySelector(".sky-cs-label");
      return {
        amount: amt ? amt.textContent || "" : "",
        currency: cur ? cur.textContent || "" : "",
        label: lab ? lab.textContent || "" : ""
      };
    };
    var put = function(block, data) {
      var amt = block.querySelector(".sky-cs-amt");
      var cur = block.querySelector(".sky-cs-cur");
      var lab = block.querySelector(".sky-cs-label");
      if (amt) amt.textContent = data.amount;
      if (cur) cur.textContent = data.currency;
      if (lab) lab.textContent = data.label;
    };
    btn.addEventListener("click", function() {
      var a = pick(from);
      var b = pick(to);
      put(from, b);
      put(to, a);
      el.classList.add("is-swapping");
      window.setTimeout(function() {
        el.classList.remove("is-swapping");
      }, 420);
      el.dispatchEvent(new CustomEvent("sky:currencyswap", {
        bubbles: true,
        detail: { from: b.currency, to: a.currency, amount: b.amount }
      }));
    });
  });
}
