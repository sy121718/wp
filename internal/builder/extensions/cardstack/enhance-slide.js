// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initSlideStacks() {
  var roots = document.querySelectorAll("[data-cardstack-slide]");
  if (!roots.length) return;
  roots.forEach(function(root) {
    var track = root.querySelector("[data-cardstack-track]");
    if (!track) return;
    var cards = [].slice.call(track.querySelectorAll(".sky-cardstack-card"));
    if (!cards.length) return;
    watchTrack(track, cards);
  });
}
function watchTrack(track, cards) {
  var lastRatio = /* @__PURE__ */ new WeakMap();
  function measure() {
    var tr = track.getBoundingClientRect();
    var out = [];
    cards.forEach(function(c) {
      var r = c.getBoundingClientRect();
      var overlap = Math.min(r.bottom, tr.bottom) - Math.max(r.top, tr.top);
      out.push({ card: c, ratio: Math.max(0, Math.min(1, r.height > 0 ? overlap / r.height : 0)) });
    });
    return out;
  }
  function apply(allowEnter) {
    measure().forEach(function(m) {
      var c = m.card;
      var r = m.ratio;
      var prev = lastRatio.get(c);
      lastRatio.set(c, r);
      if (r >= 0.6) {
        c.classList.add("is-current");
        if (allowEnter && prev !== void 0) {
          c.classList.add("is-enter");
        }
      } else if (r > 0) {
        c.classList.remove("is-current");
      } else {
        c.classList.remove("is-current", "is-enter");
      }
    });
  }
  apply(false);
  var ticking = false;
  track.addEventListener("scroll", function() {
    if (ticking) return;
    ticking = true;
    setTimeout(function() {
      ticking = false;
      apply(true);
    }, 80);
  }, { passive: true });
}
