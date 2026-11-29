// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initSwipeDeletes() {
  var els = document.querySelectorAll("[data-swipe-delete]");
  if (!els.length) return;
  els.forEach(function(el) {
    if (el.dataset.sdBound === "1") return;
    el.dataset.sdBound = "1";
    var rows = el.querySelectorAll(".sky-sd-item");
    var removeRow = function(row) {
      row.classList.add("is-removing");
      window.setTimeout(function() {
        if (row.parentNode) row.parentNode.removeChild(row);
        el.dispatchEvent(new CustomEvent("sky:rowremoved", { bubbles: true, detail: { value: row.dataset.value } }));
      }, 220);
    };
    rows.forEach(function(row) {
      var startX = 0;
      var dx = 0;
      var dragging = false;
      row.addEventListener("pointerdown", function(e) {
        if (e.target.closest(".sky-sd-del")) return;
        startX = e.clientX;
        dx = 0;
        dragging = true;
        row.classList.add("is-swiping");
      });
      row.addEventListener("pointermove", function(e) {
        if (!dragging) return;
        dx = e.clientX - startX;
        var off = Math.max(-96, Math.min(0, dx));
        row.style.setProperty("--sky-sd-off", off + "px");
      });
      var end = function() {
        if (!dragging) return;
        dragging = false;
        row.classList.remove("is-swiping");
        if (dx < -72) {
          removeRow(row);
          return;
        }
        row.style.setProperty("--sky-sd-off", "0px");
        row.classList.toggle("is-open", dx < -32);
      };
      row.addEventListener("pointerup", end);
      row.addEventListener("pointercancel", end);
      var del = row.querySelector(".sky-sd-del");
      if (del) del.addEventListener("click", function() {
        removeRow(row);
      });
      row.addEventListener("keydown", function(e) {
        if (e.key === "Delete" || e.key === "Backspace") {
          removeRow(row);
          e.preventDefault();
        }
      });
    });
  });
}
