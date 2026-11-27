// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
let libraryCategories = [
  { key: "basic", title: "基础元素" },
  { key: "interactive", title: "交互展示" },
  { key: "site", title: "内容与站点" },
  { key: "commerce", title: "电商与账号" },
  { key: "plugins", title: "插件组件" },
  { key: "presets", title: "组合区块" },
  { key: "all", title: "全部" }
];
let siteTypes = /* @__PURE__ */ new Set();
let commerceTypes = /* @__PURE__ */ new Set();
function configureExperience(conf) {
  conf = conf || {};
  if (Array.isArray(conf.siteTypes)) siteTypes = new Set(conf.siteTypes);
  if (Array.isArray(conf.commerceTypes)) commerceTypes = new Set(conf.commerceTypes);
  if (Array.isArray(conf.libraryCategories)) libraryCategories = conf.libraryCategories;
}
const basicElements = {
  "core.container": ["square-dashed", "div / section"],
  "core.heading": ["heading", "h1 – h6"],
  "core.text": ["pilcrow", "p / span"],
  "core.button": ["mouse-pointer-2", "a / button"],
  "core.image": ["image", "img"],
  "core.video": ["video", "video"],
  "core.list": ["list", "ul / ol"],
  "core.quote": ["quote", "blockquote"],
  "core.divider": ["minus", "hr"],
  "core.spacer": ["space", "间距"],
  "core.icon": ["shapes", "图标"],
  "core.table": ["table-2", "table"]
};
function categoryOf(type) {
  if (basicElements[type]) return "basic";
  if (!type.startsWith("core.")) return "plugins";
  if (siteTypes.has(type.slice(5))) return "site";
  if (commerceTypes.has(type.slice(5))) return "commerce";
  return "interactive";
}
function initialInspectorTabOf(type) {
  if (type === "core.container" || type === "core.spacer") return "layout";
  return type === "core.divider" ? "style" : "content";
}
function elementAppearance(type) {
  return basicElements[type] || [categoryOf(type) === "commerce" ? "blocks" : "component", ""];
}
function inspectorTabOf(section, path) {
  path = path || "";
  if (section === "collection") return "content";
  if (section === "logic" || /(^|\.)workflow(\.|$)/.test(path)) return "motion";
  if (/^(motion|hover|transform)$/.test(section) || /(^|\.)(interaction|hover|animation|textAnim|textAnimDelay)(\.|$)/.test(path)) return "motion";
  if (/^(background|border)$/.test(section) || /(^|\.)(border|radius)(\.|$)/.test(path)) return "style";
  if (/^(layout|responsive)$/.test(section) || /(^|\.)(layout|columns|box|spacing|margin|padding|width|height|minWidth|maxWidth|minHeight|maxHeight|position|display|alignSelf|flexGrow|flexShrink|flexBasis|gridColumn|gridRow|order)(\.|$)/.test(path)) return "layout";
  return section === "content" ? "content" : "style";
}
export {
  categoryOf,
  configureExperience,
  elementAppearance,
  initialInspectorTabOf,
  inspectorTabOf,
  libraryCategories
};
