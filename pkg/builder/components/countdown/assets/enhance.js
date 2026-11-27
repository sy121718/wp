// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function initCountdowns() {
  var els = document.querySelectorAll("[data-countdown]");
  if (!els.length) return;
  els.forEach(function(el) {
    var targetAttr = el.getAttribute("data-target");
    var target = new Date(targetAttr === null ? 0 : targetAttr).getTime();
    if (isNaN(target)) return;
    var showDaysAttr = el.getAttribute("data-show-days");
    var showDays = showDaysAttr === "1" || showDaysAttr === "true";
    var nums = el.querySelectorAll(".cd-num");
    if (!nums.length) return;
    function pad(n) {
      return n < 10 ? "0" + n : "" + n;
    }
    function units(ms) {
      var s = Math.max(0, Math.floor(ms / 1e3));
      var d = Math.floor(s / 86400);
      var h = Math.floor(s % 86400 / 3600);
      var m = Math.floor(s % 3600 / 60);
      var sec = s % 60;
      return showDays ? [d, h, m, sec] : [d * 24 + h, m, sec];
    }
    function tick() {
      var diff = target - Date.now();
      var u = units(diff);
      for (var i = 0; i < nums.length && i < u.length; i++) {
        nums[i].textContent = pad(u[i]);
      }
    }
    tick();
    el.setAttribute("data-cd-ready", "1");
    setInterval(tick, 1e3);
  });
}
