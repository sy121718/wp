// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function runSiteEnhancements(initializers) {
  function run() {
    for (const initialize of initializers) {
      try {
        initialize();
      } catch (_) {
      }
    }
  }
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", run, { once: true });
  else run();
  if (typeof window !== "undefined") {
    window.__WB_REINIT_ENHANCE__ = run;
  }
}
