// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initLightboxes() {
  var links = document.querySelectorAll("[data-lightbox]");
  if (!links.length) return;
  var overlay = null;
  function onKey(e) {
    if (e.key === "Escape") close();
  }
  function close() {
    if (overlay && overlay.parentNode) overlay.parentNode.removeChild(overlay);
    overlay = null;
    document.removeEventListener("keydown", onKey);
  }
  links.forEach(function(a) {
    a.addEventListener("click", function(e) {
      var href = a.getAttribute("href");
      if (!href) return;
      e.preventDefault();
      if (overlay) close();
      overlay = document.createElement("div");
      overlay.style.cssText = "position:fixed;inset:0;z-index:9999;display:flex;align-items:center;justify-content:center;background:rgba(0,0,0,.86);cursor:zoom-out;padding:24px;";
      var big = document.createElement("img");
      big.src = href;
      var inner = a.querySelector("img");
      big.alt = inner ? inner.alt || "" : "";
      big.style.cssText = "max-width:100%;max-height:100%;object-fit:contain;";
      overlay.appendChild(big);
      overlay.addEventListener("click", close);
      document.body.appendChild(overlay);
      document.addEventListener("keydown", onKey);
    });
  });
}
