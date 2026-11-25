// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { commit } from "../../../editor/methods/controls/base.js";
const retiredCartFields = ["productSource", "productId", "variantId", "source", "optionsField", "variantsField", "currency", "variantMode", "action", "target", "cartTarget"];
function hasRetiredCartWiring(node) {
  return retiredCartFields.some(function(key) {
    return Object.prototype.hasOwnProperty.call(node.props || {}, key);
  }) || Object.keys(node.actions || {}).length > 0;
}
function clearRetiredCartWiring(node) {
  var props = node.props || {};
  retiredCartFields.forEach(function(key) {
    delete props[key];
  });
  delete node.actions;
}
function labelOf(node) {
  const label = node.props?.["label"];
  if (label) return label;
  const buttonText = node.props?.["buttonText"];
  if (buttonText) return buttonText;
  return "加入购物车";
}
function addToCartPanel(ctx) {
  var root = document.createElement("div");
  root.className = "wb-field";
  var hint = document.createElement("p");
  hint.className = "wb-field-hint";
  hint.style.color = "var(--sky-c-text-muted, #6b7280)";
  hint.textContent = "自动加入当前商品";
  root.appendChild(hint);
  if (hasRetiredCartWiring(ctx.node)) {
    var note = document.createElement("p");
    note.className = "wb-field-hint";
    note.textContent = "这个旧按钮含有已停用的选品接线。转换后保留文案、数量框与样式，并使用当前商品。";
    var button = document.createElement("button");
    button.type = "button";
    button.className = "wb-btn wb-btn-secondary wb-btn-sm";
    button.textContent = "改为当前商品加购";
    button.addEventListener("click", function() {
      commit(ctx, "props.label", labelOf(ctx.node), function() {
        clearRetiredCartWiring(ctx.node);
      });
      ctx.self.syncInspector();
    });
    root.append(note, button);
  }
  ctx.panel.prepend(root);
}
export {
  addToCartPanel,
  clearRetiredCartWiring,
  hasRetiredCartWiring,
  retiredCartFields
};
