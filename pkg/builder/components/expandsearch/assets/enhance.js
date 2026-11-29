// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initExpandSearches() {
  var els = document.querySelectorAll("[data-expandsearch]");
  if (!els.length) return;
  els.forEach(function(root) {
    if (root.dataset.esReady === "1") return;
    root.dataset.esReady = "1";
    const trigger = root.querySelector(".sky-es-trigger");
    const form = root.querySelector(".sky-es-form");
    const input = root.querySelector(".sky-es-input");
    if (!trigger || !form || !input) return;
    const setOpen = (open, moveFocus) => {
      root.classList.toggle("is-collapsed", !open);
      trigger.setAttribute("aria-expanded", open ? "true" : "false");
      if (moveFocus) {
        (open ? input : trigger).focus();
      }
    };
    setOpen(false, false);
    trigger.addEventListener("click", function() {
      const open = root.classList.contains("is-collapsed");
      setOpen(open, true);
    });
    root.addEventListener("keydown", function(e) {
      if (e.key === "Escape" && !root.classList.contains("is-collapsed")) {
        e.preventDefault();
        setOpen(false, true);
      }
    });
    form.addEventListener("submit", function(e) {
      if (!form.getAttribute("action")) {
        e.preventDefault();
      }
      if (!input.value.trim()) {
        e.preventDefault();
      }
      setOpen(false, true);
    });
    root.addEventListener("focusout", function(e) {
      const next = e.relatedTarget;
      if (next && root.contains(next)) return;
      if (!input.value.trim() && !root.classList.contains("is-collapsed")) {
        setOpen(false, false);
      }
    });
  });
}
