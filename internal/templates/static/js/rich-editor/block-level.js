// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
(function() {
  "use strict";
  var SRE = window.SkyRichEditor = window.SkyRichEditor || {};
  var Trix = window.Trix;
  if (!Trix || !Trix.config || !Trix.config.blockAttributes) {
    return;
  }
  if (SRE.blockLevelInstalled) {
    return;
  }
  SRE.blockLevelInstalled = true;
  var BLOCK_ATTRS = ["heading1", "heading2", "heading3", "heading4", "heading5", "paragraph"];
  var LEVELS = [
    { name: "heading1", tag: "h1", label: "标题 1" },
    { name: "heading2", tag: "h2", label: "标题 2" },
    { name: "heading3", tag: "h3", label: "标题 3" },
    { name: "heading4", tag: "h4", label: "标题 4" },
    { name: "heading5", tag: "h5", label: "标题 5" }
  ];
  for (var i = 0; i < LEVELS.length; i++) {
    Trix.config.blockAttributes[LEVELS[i].name] = {
      tagName: LEVELS[i].tag,
      terminal: true,
      breakOnReturn: true
    };
  }
  Trix.config.blockAttributes.paragraph = {
    tagName: "p",
    terminal: true,
    breakOnReturn: true
  };
  Trix.config.blockAttributes["default"].tagName = "p";
  function switchBlock(editorController, name) {
    if (!editorController) {
      return;
    }
    for (var i2 = 0; i2 < BLOCK_ATTRS.length; i2++) {
      editorController.deactivateAttribute(BLOCK_ATTRS[i2]);
    }
    if (name && name !== "paragraph") {
      editorController.activateAttribute(name);
    }
  }
  function currentBlock(editorController) {
    if (!editorController) {
      return "paragraph";
    }
    for (var i2 = 0; i2 < LEVELS.length; i2++) {
      if (editorController.attributeIsActive(LEVELS[i2].name)) {
        return LEVELS[i2].name;
      }
    }
    return "paragraph";
  }
  SRE.blocks = {
    LEVELS,
    ATTRS: BLOCK_ATTRS,
    switchBlock,
    currentBlock
  };
})();
