// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initCookieBanners() {
  var banners = document.querySelectorAll("[data-cookie-banner]");
  banners.forEach(function(el) {
    if (el.dataset.cookieBannerBound === "1") return;
    el.dataset.cookieBannerBound = "1";
    var key = el.dataset.storageKey || "sky-cookie-consent";
    var persist = el.dataset.persist === "1";
    var stored = "";
    try {
      stored = window.localStorage.getItem(key) || "";
    } catch (e) {
      stored = "";
    }
    if (stored === "accept" || stored === "reject") {
      el.remove();
      return;
    }
    el.querySelectorAll("[data-cookie-choice]").forEach(function(btn) {
      btn.addEventListener("click", function() {
        var choice = btn.dataset.cookieChoice === "reject" ? "reject" : "accept";
        if (persist) {
          try {
            window.localStorage.setItem(key, choice);
          } catch (e) {
          }
        }
        el.remove();
      });
    });
  });
}
