// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  function onReady(fn) {
    if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", fn);
    else fn();
  }
  onReady(function() {
    [
      initCounters,
      initSliders,
      initCarousels,
      initCountdowns,
      initLightboxes,
      initCardStacks,
      initCardDecks,
      initSlideStacks
    ].forEach(function(fn) {
      try {
        fn();
      } catch (e) {
      }
    });
  });
})();
