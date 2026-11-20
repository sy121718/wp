// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initCardStacks() {
  var roots = document.querySelectorAll("[data-cardstack-drag]");
  if (!roots.length) return;
  roots.forEach(function(root) {
    const track = root.querySelector("[data-cardstack-track]");
    if (!track) return;
    var rot = 0;
    var drag = null;
    var moved = false;
    var KEY_STEP = 15;
    var PER_PX = 0.5;
    const apply = () => {
      track.style.setProperty("--sky-cardstack-rot", rot.toFixed(2) + "deg");
    };
    function down(x) {
      drag = { x, rot };
      moved = false;
      root.classList.add("is-dragging");
    }
    function move(x) {
      if (!drag) return;
      var dx = x - drag.x;
      if (Math.abs(dx) > 5) moved = true;
      rot = drag.rot + dx * PER_PX;
      apply();
    }
    function up() {
      drag = null;
      root.classList.remove("is-dragging");
    }
    root.addEventListener("pointerdown", function(e) {
      if (e.button && e.button !== 0) return;
      down(e.clientX);
      if (root.setPointerCapture) root.setPointerCapture(e.pointerId);
    });
    root.addEventListener("pointermove", function(e) {
      move(e.clientX);
    });
    root.addEventListener("pointerup", up);
    root.addEventListener("pointercancel", up);
    root.addEventListener("lostpointercapture", up);
    root.addEventListener("click", function(e) {
      if (!moved) return;
      moved = false;
      e.preventDefault();
      e.stopPropagation();
    }, true);
    root.addEventListener("keydown", function(e) {
      if (e.key === "ArrowLeft") {
        rot -= KEY_STEP;
        apply();
        e.preventDefault();
      } else if (e.key === "ArrowRight") {
        rot += KEY_STEP;
        apply();
        e.preventDefault();
      }
    });
  });
}
