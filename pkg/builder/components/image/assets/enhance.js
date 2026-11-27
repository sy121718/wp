// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initImageLightboxes() {
  var links = document.querySelectorAll("[data-sky-lightbox-open]");
  if (!links.length) return;
  var active = null;
  var opener = null;
  var previousOverflow = "";
  var previousURL = location.href;
  if (Array.from(links).some(function(a) {
    return a.getAttribute("href") === location.hash;
  })) {
    previousURL = location.href.slice(0, location.href.indexOf("#"));
  }
  var previousState = history.state;
  function release() {
    if (!active) return;
    active = null;
    document.removeEventListener("keydown", onKey);
    document.body.style.overflow = previousOverflow;
    if (opener) opener.focus();
    opener = null;
  }
  function close() {
    if (!active) return;
    var ownHash = "#" + active.id;
    release();
    if (location.hash === ownHash) {
      location.replace(previousURL.indexOf("#") === -1 ? previousURL + "#" : previousURL);
      history.replaceState(previousState, "", previousURL);
    }
  }
  function onKey(e) {
    if (!active) return;
    if (e.key === "Escape" || e.key === "Esc") {
      e.preventDefault();
      close();
      return;
    }
    if (e.key !== "Tab") return;
    var focusable = active.querySelectorAll("[data-sky-lightbox-close], [data-sky-lightbox-image]");
    if (!focusable.length) return;
    var first = focusable[0], last = focusable[focusable.length - 1];
    if (e.shiftKey && document.activeElement === first) {
      e.preventDefault();
      last.focus();
    } else if (!e.shiftKey && document.activeElement === last) {
      e.preventDefault();
      first.focus();
    }
  }
  function activate(a, target) {
    if (active !== target) {
      release();
      opener = a;
      previousOverflow = document.body.style.overflow;
      active = target;
      document.body.style.overflow = "hidden";
      document.addEventListener("keydown", onKey);
    }
    var closeButton = target.querySelector("[data-sky-lightbox-close]");
    if (closeButton) closeButton.focus();
    else target.focus();
  }
  function syncHash() {
    var matching = null;
    links.forEach(function(a) {
      if (a.getAttribute("href") === location.hash) matching = a;
    });
    if (!matching) {
      release();
      return;
    }
    var target = document.getElementById(location.hash.slice(1));
    if (target) activate(matching, target);
  }
  links.forEach(function(a) {
    var href = a.getAttribute("href");
    var target = href && href.charAt(0) === "#" ? document.getElementById(href.slice(1)) : null;
    if (!target || a.dataset.skyImageBound) return;
    a.dataset.skyImageBound = "1";
    target.setAttribute("role", "dialog");
    target.setAttribute("aria-modal", "true");
    target.setAttribute("aria-label", a.querySelector("img")?.alt || "图片预览");
    target.tabIndex = -1;
    var image = target.querySelector("img");
    if (image) {
      image.setAttribute("data-sky-lightbox-image", "");
      image.tabIndex = 0;
    }
    target.querySelector("[data-sky-lightbox-close]")?.addEventListener("click", function(e) {
      e.preventDefault();
      close();
    });
    a.addEventListener("click", function(e) {
      if (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey || e.button !== 0) return;
      e.preventDefault();
      if (active) close();
      previousURL = location.href;
      previousState = history.state;
      location.hash = href;
      history.replaceState(previousState, "", location.href);
      activate(a, target);
    });
  });
  window.addEventListener("popstate", syncHash);
  window.addEventListener("hashchange", syncHash);
  syncHash();
}
