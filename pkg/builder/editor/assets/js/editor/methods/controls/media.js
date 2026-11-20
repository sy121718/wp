// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { commit, get, set } from "./base.js";
import { normalizeAssetURL } from "../../core.js";
import { createMediaField } from "./media-field.js";
function mediaControl(ctx, label, path, ctl) {
  createMediaField(ctx, label, path, get(ctx, path), function(url) {
    commit(ctx, path, url);
  });
}
function mediaListControl(ctx, label, path, ctl) {
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  var caption = document.createElement("label");
  caption.textContent = label;
  wrap.appendChild(caption);
  var stored = get(ctx, path);
  var list = Array.isArray(stored) ? stored : [];
  var box = document.createElement("div");
  box.className = "wb-medialist";
  list.forEach(function(url, idx) {
    var row = document.createElement("div");
    row.className = "wb-medialist-row";
    var img = document.createElement("img");
    img.className = "wb-medialist-thumb";
    img.alt = "";
    img.src = normalizeAssetURL(url) || url;
    var del = document.createElement("button");
    del.type = "button";
    del.className = "wb-btn wb-btn-ghost wb-btn-sm";
    del.textContent = "移除";
    del.addEventListener("click", function() {
      var current = get(ctx, path);
      var next = (Array.isArray(current) ? current : []).slice();
      next.splice(idx, 1);
      commit(ctx, path, next);
      ctx.self.syncInspector();
    });
    row.appendChild(img);
    row.appendChild(del);
    box.appendChild(row);
  });
  var add = document.createElement("button");
  add.type = "button";
  add.className = "wb-btn wb-btn-secondary wb-btn-sm";
  add.textContent = "+ 添加图片";
  add.addEventListener("click", function() {
    ctx.self.openMediaPicker(function(u) {
      var current = get(ctx, path);
      var next = (Array.isArray(current) ? current : []).slice();
      next.push(u);
      commit(ctx, path, next);
      ctx.self.syncInspector();
    });
  });
  box.appendChild(add);
  wrap.appendChild(box);
  ctx.panel.appendChild(wrap);
}
function galleryItemsPanel(ctx, itemsPath) {
  if (!Array.isArray(get(ctx, itemsPath))) set(ctx, itemsPath, []);
  var items = get(ctx, itemsPath);
  function save() {
    commit(ctx, itemsPath, items);
  }
  items.forEach(function(item, idx) {
    var row = document.createElement("div");
    row.className = "wb-repeater-row";
    var thumb = document.createElement("img");
    thumb.className = "wb-repeater-thumb";
    var res = normalizeAssetURL(item.url);
    if (res) thumb.src = res;
    row.appendChild(thumb);
    var mid = document.createElement("div");
    mid.className = "wb-repeater-mid";
    var pick = document.createElement("button");
    pick.type = "button";
    pick.className = "wb-btn wb-btn-secondary wb-btn-sm";
    pick.textContent = "选图";
    pick.addEventListener("click", function() {
      ctx.self.openMediaPicker(function(url) {
        item.url = url;
        save();
      });
    });
    mid.appendChild(pick);
    var alt = document.createElement("input");
    alt.type = "text";
    alt.placeholder = "替代文字";
    alt.value = item.alt || "";
    alt.addEventListener("change", function() {
      item.alt = alt.value;
      save();
    });
    mid.appendChild(alt);
    var loadSel = document.createElement("select");
    loadSel.className = "wb-unit-select";
    loadSel.title = "单图加载策略";
    loadSel.setAttribute("data-wb-native", "");
    [["", "继承组件"], ["on", "懒加载"], ["off", "立即加载"]].forEach(function(o) {
      var opt = document.createElement("option");
      opt.value = o[0];
      opt.textContent = o[1];
      if ((item.loading || "") === o[0]) opt.selected = true;
      loadSel.appendChild(opt);
    });
    loadSel.addEventListener("change", function() {
      item.loading = loadSel.value;
      save();
    });
    mid.appendChild(loadSel);
    var fpSel = document.createElement("select");
    fpSel.className = "wb-unit-select";
    fpSel.title = "单图加载优先级";
    fpSel.setAttribute("data-wb-native", "");
    [["", "优先级自动"], ["high", "高优先"], ["low", "低优先"]].forEach(function(o) {
      var opt2 = document.createElement("option");
      opt2.value = o[0];
      opt2.textContent = o[1];
      if ((item.fetchPriority || "") === o[0]) opt2.selected = true;
      fpSel.appendChild(opt2);
    });
    fpSel.addEventListener("change", function() {
      item.fetchPriority = fpSel.value;
      save();
    });
    mid.appendChild(fpSel);
    row.appendChild(mid);
    var del = document.createElement("button");
    del.type = "button";
    del.className = "wb-icon-btn";
    del.textContent = "✕";
    del.title = "删除此项";
    del.addEventListener("click", function() {
      items.splice(idx, 1);
      save();
      ctx.self.syncInspector();
    });
    row.appendChild(del);
    ctx.panel.appendChild(row);
  });
  var add = document.createElement("button");
  add.type = "button";
  add.className = "wb-btn wb-btn-secondary wb-btn-sm wb-repeater-add";
  add.textContent = "+ 添加图片";
  add.addEventListener("click", function() {
    items.push({ url: "", alt: "", caption: "", link: "" });
    save();
    ctx.self.syncInspector();
  });
  ctx.panel.appendChild(add);
}
function carouselFirstEagerControl(ctx) {
  var label = document.createElement("label");
  label.className = "wb-field wb-field-check";
  var box = document.createElement("input");
  box.type = "checkbox";
  box.checked = !get(ctx, "props.carousel.firstEagerOff");
  box.addEventListener("change", function() {
    var existing = get(ctx, "props.carousel");
    var c = existing && typeof existing === "object" ? existing : {};
    c.firstEagerOff = !box.checked;
    commit(ctx, "props.carousel", c);
  });
  var txt = document.createElement("span");
  txt.textContent = "首图优先加载（LCP）";
  label.appendChild(box);
  label.appendChild(txt);
  ctx.panel.appendChild(label);
}
export {
  carouselFirstEagerControl,
  galleryItemsPanel,
  mediaControl,
  mediaListControl
};
