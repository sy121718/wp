// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initPagerLinkage() {
  var roots = document.querySelectorAll("[data-pager-linkage]");
  if (!roots.length) return;
  roots.forEach(function(root) {
    if (root.dataset.pagerBound === "1") return;
    root.dataset.pagerBound = "1";
    var targetSelector = root.getAttribute("data-pager-target") || "";
    root.addEventListener("click", function(event) {
      var trigger = event.target?.closest("[data-pager-go]");
      if (!trigger || !root.contains(trigger)) return;
      var page = parseInt(trigger.getAttribute("data-pager-go") || "0", 10);
      var total = parseInt(root.getAttribute("data-pager-total") || "0", 10);
      if (!(page > 0) || page > total) return;
      event.preventDefault();
      var detail = { page, target: targetSelector };
      root.dispatchEvent(new CustomEvent("sky:pager", { bubbles: true, detail }));
      root.querySelectorAll("[data-pager-go].is-current").forEach(function(node) {
        node.classList.remove("is-current");
        node.removeAttribute("aria-current");
      });
      trigger.classList.add("is-current");
      trigger.setAttribute("aria-current", "page");
    });
    document.addEventListener("sky:slide", function(event) {
      var slide = event.detail;
      if (!slide || slide.target && slide.target !== targetSelector) return;
      var page = slide.page != null ? slide.page : slide.index != null ? slide.index + 1 : 0;
      var total = parseInt(root.getAttribute("data-pager-total") || "0", 10);
      if (!(page > 0) || page > total) return;
      root.querySelectorAll("[data-pager-go]").forEach(function(node) {
        var on = parseInt(node.getAttribute("data-pager-go") || "0", 10) === page;
        node.classList.toggle("is-current", on);
        if (on) node.setAttribute("aria-current", "page");
        else node.removeAttribute("aria-current");
      });
    });
  });
}
