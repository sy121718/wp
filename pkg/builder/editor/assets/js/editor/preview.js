// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function previewRequestURL(path, state) {
  var url = new URL(path, window.location.href);
  if (state && state !== "default") url.searchParams.set("previewState", state);
  else url.searchParams.delete("previewState");
  return url.pathname + url.search;
}
const previewMethods = {
  syncPreviewControls() {
    var frame = document.getElementById("wb-canvas");
    var wrapper = document.getElementById("wb-preview-states");
    var select = document.getElementById("wb-preview-state");
    if (!frame || !wrapper || !select) return;
    var site = frame.contentWindow;
    var helper = site && site.WPSitePreview;
    var data = site && site.WPSiteData;
    var states = helper && helper.active && data && data.supportedPreviewStates ? data.supportedPreviewStates() : [];
    this._previewStates = states;
    wrapper.hidden = states.length < 2;
    Array.from(select.options).forEach(function(option) {
      option.hidden = states.indexOf(option.value) === -1;
      option.disabled = option.hidden;
    });
    select.value = this.previewState || "default";
    var link = document.getElementById("wb-preview-link");
    if (link) link.setAttribute("href", previewRequestURL(link.getAttribute("href") || "", this.previewState));
  },
  setPreviewState(state) {
    if ((this._previewStates || []).indexOf(state) === -1 || state === this.previewState) return;
    this.previewState = state;
    this.flushCanvas();
  },
  initPreviewControls() {
    var self = this;
    var select = document.getElementById("wb-preview-state");
    if (select) {
      var target = select;
      target.addEventListener("change", function() {
        self.setPreviewState(target.value);
      });
    }
    self.syncPreviewControls();
  }
};
export {
  previewMethods,
  previewRequestURL
};
