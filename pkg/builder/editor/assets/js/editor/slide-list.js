// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
function slideContentOf(slide) {
  if (!slide) return null;
  var children = slide.children || [];
  if (children.length) {
    return children[0];
  }
  return slide.type === "core.container" ? null : slide;
}
function slideRowsOf(slides, labelOf) {
  return (slides || []).map(function(slide, i) {
    var content = slideContentOf(slide);
    var name = content && typeof content.name === "string" ? content.name.trim() : "";
    var typeLabel = content ? labelOf(content.type) || "" : "";
    return {
      index: i + 1,
      label: name || typeLabel || (content ? content.type : "空屏"),
      targetId: (content ? content.id : slide && slide.id) || "",
      empty: !content,
      count: slideCountOf(slide)
    };
  });
}
function slideCountOf(slide) {
  if (!slide) return 0;
  var children = slide.children || [];
  if (children.length) return children.length;
  return slide.type === "core.container" ? 0 : 1;
}
function slideContains(slide, id) {
  if (!slide || !id) return false;
  if (slide.id === id) return true;
  return (slide.children || []).some(function(child) {
    return slideContains(child, id);
  });
}
function slideRowIndexOf(slides, id) {
  if (!id) return 0;
  var list = slides || [];
  for (var i = 0; i < list.length; i++) {
    if (slideContains(list[i], id)) return i + 1;
  }
  return 0;
}
function duplicateInsertIndex(index) {
  return index + 1;
}
export {
  duplicateInsertIndex,
  slideContains,
  slideContentOf,
  slideCountOf,
  slideRowIndexOf,
  slideRowsOf
};
