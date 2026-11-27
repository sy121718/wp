// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initArticleListPager() {
  var roots = document.querySelectorAll("[data-sky-al-pager]");
  if (!roots.length) return;
  roots.forEach(function(root) {
    const nav = root.querySelector("[data-sky-al-pager-nav]");
    if (!nav) return;
    var buttons = [].slice.call(nav.querySelectorAll("[data-sky-al-page]"));
    var cards = [].slice.call(root.querySelectorAll(".sky-article-list-card"));
    if (!buttons.length || !cards.length) return;
    var size = parseInt(root.dataset.skyAlPageSize || "0", 10);
    if (!(size > 0)) return;
    var pageCount = Math.ceil(cards.length / size);
    if (pageCount < 2) return;
    function show(page) {
      var current = Math.max(1, Math.min(page, pageCount));
      cards.forEach(function(card, idx) {
        card.hidden = Math.floor(idx / size) + 1 !== current;
      });
      buttons.forEach(function(btn) {
        var on = parseInt(btn.dataset.skyAlPage || "0", 10) === current;
        btn.classList.toggle("is-active", on);
        if (on) btn.setAttribute("aria-current", "page");
        else btn.removeAttribute("aria-current");
      });
    }
    function pageOf(btn) {
      var n = parseInt(btn.dataset.skyAlPage || "0", 10);
      return n > 0 ? n : 1;
    }
    buttons.forEach(function(btn) {
      btn.addEventListener("click", function() {
        show(pageOf(btn));
        if (root.scrollIntoView) root.scrollIntoView({ behavior: "smooth", block: "nearest" });
      });
    });
    nav.addEventListener("keydown", function(e) {
      var t = e.target;
      if (!t || !t.closest || !t.closest("[data-sky-al-page]")) return;
      var active = nav.querySelector("[data-sky-al-page].is-active");
      var cur = active ? pageOf(active) : 1;
      if (e.key === "ArrowLeft" || e.key === "Home") {
        show(e.key === "Home" ? 1 : cur - 1);
        e.preventDefault();
      } else if (e.key === "ArrowRight" || e.key === "End") {
        show(e.key === "End" ? pageCount : cur + 1);
        e.preventDefault();
      }
    });
    root.classList.add("is-paged");
    nav.hidden = false;
    show(1);
  });
}
