// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { BLOCK_SPEC } from "./state.js";
var ATTR_LABEL = {
  "background-color": "背景色",
  "padding": "内边距",
  "width": "宽度",
  "color": "文字颜色",
  "font-size": "字号",
  "line-height": "行高",
  "text-align": "对齐",
  "src": "图片地址",
  "alt": "替代文字",
  "href": "链接",
  "height": "高度"
};
var ATTR_PLACEHOLDER = {
  "background-color": "#ffffff",
  "padding": "16px",
  "width": "100%",
  "color": "#22303f",
  "font-size": "15px",
  "line-height": "1.7",
  "text-align": "left / center / right",
  "src": "https://…（必填）",
  "alt": "图片加载不出来时显示这句",
  "href": "https://…",
  "height": "24"
};
function attrFields(node) {
  var spec = BLOCK_SPEC[node.type] || { attrs: [], hasText: false };
  return {
    attrs: spec.attrs || [],
    hasText: !!spec.hasText
  };
}
function renderAttrs(node, opts) {
  var o = opts || {};
  var doc = o.document || document;
  var frag = doc.createDocumentFragment();
  if (!node) {
    return frag;
  }
  var spec = BLOCK_SPEC[node.type] || { label: node.type, attrs: [], hasText: false };
  var head = doc.createElement("p");
  head.className = "tpl-attr-head";
  head.textContent = spec.label + "（" + node.key + "）";
  frag.appendChild(head);
  if (spec.hasText) {
    frag.appendChild(fieldOf(doc, {
      label: "内容",
      value: node.text || "",
      placeholder: node.type === "raw" ? "原样输出的 HTML 片段" : "支持 {{.变量}}",
      multiline: true,
      onChange: function(v) {
        if (o.onText) {
          o.onText(node.key, v);
        }
      }
    }));
  }
  (spec.attrs || []).forEach(function(attr) {
    frag.appendChild(fieldOf(doc, {
      label: ATTR_LABEL[attr] || attr,
      value: node.attrs[attr] || "",
      placeholder: ATTR_PLACEHOLDER[attr] || "",
      multiline: false,
      onChange: function(v) {
        if (o.onAttr) {
          o.onAttr(node.key, attr, v);
        }
      }
    }));
  });
  if (!spec.hasText && !(spec.attrs || []).length) {
    var note = doc.createElement("p");
    note.className = "tpl-attr-hint";
    note.textContent = "这个块没有可填的属性。";
    frag.appendChild(note);
  }
  return frag;
}
function fieldOf(doc, cfg) {
  var wrap = doc.createElement("p");
  wrap.className = "tpl-attr-field";
  var label = doc.createElement("label");
  label.textContent = cfg.label;
  var input;
  if (cfg.multiline) {
    input = doc.createElement("textarea");
    input.rows = 4;
  } else {
    input = doc.createElement("input");
    input.type = "text";
  }
  input.className = cfg.multiline ? "form-textarea" : "form-input";
  input.value = cfg.value;
  input.placeholder = cfg.placeholder;
  input.addEventListener("input", function() {
    cfg.onChange(input.value);
  });
  label.appendChild(input);
  wrap.appendChild(label);
  return wrap;
}
export {
  attrFields,
  renderAttrs
};
