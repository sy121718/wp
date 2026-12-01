// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initFabMenus() {
  var roots = document.querySelectorAll("[data-fab-menu]");
  if (!roots.length) return;
  roots.forEach(function(el) {
    if (el.dataset.fabBound === "1") return;
    el.dataset.fabBound = "1";
    function closeQR() {
      el.querySelectorAll("[data-fab-qr-panel]").forEach(function(p) {
        p.setAttribute("hidden", "");
      });
    }
    el.addEventListener("toggle", function() {
      if (!el.hasAttribute("open")) closeQR();
    });
    el.addEventListener("click", function(e) {
      var target = e.target;
      if (!(target instanceof Element)) return;
      var top = target.closest("[data-fab-top]");
      if (top) {
        e.preventDefault();
        el.removeAttribute("open");
        window.scrollTo({ top: 0, behavior: "smooth" });
        return;
      }
      var qr = target.closest("[data-fab-qr]");
      if (qr) {
        e.preventDefault();
        var idx = qr.getAttribute("data-fab-qr") || "";
        var panel = el.querySelector('[data-fab-qr-panel="' + idx + '"]');
        if (panel) {
          panel.toggleAttribute("hidden");
          if (!panel.hasAttribute("hidden")) {
            var closeBtn = panel.querySelector(".sky-fab-qr-close");
            if (closeBtn) closeBtn.focus();
          }
        }
        return;
      }
      if (target.closest(".sky-fab-qr-close")) {
        e.preventDefault();
        closeQR();
        return;
      }
      var backdrop = target.closest("[data-fab-qr-panel]");
      if (backdrop && target === backdrop) {
        e.preventDefault();
        closeQR();
      }
    });
    el.addEventListener("keydown", function(e) {
      if (e.key === "Escape") closeQR();
    });
  });
}
