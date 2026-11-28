// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { commit, get, iconInto, set } from "./base.js";
import { unitInput } from "./spacing.js";
var richTextFieldSeq = 0;
function syncRichValue(ctx, path, input) {
  if (ctx.self.findNode && ctx.self.findNode(ctx.node.id) !== ctx.node) return;
  var html = window.SkyRichEditor?.documentHTML ? window.SkyRichEditor.documentHTML(input.value || "") : input.value || "";
  var prev = get(ctx, path) == null ? "" : String(get(ctx, path));
  if (html === prev) return;
  ctx.self.snapshot();
  set(ctx, path, html);
  ctx.self.renderTree();
  ctx.self.refreshCanvas();
  ctx.self.renderUI();
}
function escapeAttr(value) {
  return String(value == null ? "" : value).replace(/&/g, "&amp;").replace(/"/g, "&quot;").replace(/</g, "&lt;");
}
function escapeText(value) {
  return String(value == null ? "" : value).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}
function hasMediaPicker(ctx) {
  return typeof ctx.self.openMediaPicker === "function";
}
function attachmentLabel(url, item) {
  if (item && typeof item === "object") {
    var raw = item.file_name;
    if (typeof raw === "string" && raw !== "") return raw;
  }
  return url;
}
function insertAttachmentLink(editor, input, ctx, path, url, label) {
  var html = '<a href="' + escapeAttr(url) + '">' + escapeText(label) + "</a>&nbsp;";
  var host = editor;
  if (host.editor && typeof host.editor.insertHTML === "function") {
    host.editor.insertHTML(html);
    return;
  }
  input.value = (input.value || "") + html;
  syncRichValue(ctx, path, input);
}
function openAttachmentPicker(ctx, editor, input, path) {
  if (!hasMediaPicker(ctx)) return false;
  ctx.self.openMediaPicker(function(url, _id, item) {
    if (!url) return;
    insertAttachmentLink(editor, input, ctx, path, url, attachmentLabel(url, item));
  });
  return true;
}
function bindRichAttachmentPicker(editor, wrap, ctx, path, input) {
  editor.addEventListener("trix-attachment-add", function(event) {
    var trixEvent = event;
    var attachment = trixEvent.attachment || trixEvent.detail && trixEvent.detail.attachment;
    if (!attachment || !attachment.file) return;
    try {
      attachment.remove();
    } catch (e) {
    }
    openAttachmentPicker(ctx, editor, input, path);
  });
  function wireToolbar() {
    var toolbar = wrap.querySelector("trix-toolbar");
    if (!toolbar) return false;
    var attach = toolbar.querySelector('[data-trix-action="attachFiles"]');
    if (!attach) return true;
    if (!hasMediaPicker(ctx)) {
      attach.remove();
      return true;
    }
    attach.addEventListener("click", function(event) {
      event.preventDefault();
      event.stopPropagation();
      openAttachmentPicker(ctx, editor, input, path);
    }, true);
    return true;
  }
  if (!wireToolbar()) setTimeout(wireToolbar, 0);
}
var trixAlignReady = false;
function ensureTrixAlign() {
  if (trixAlignReady || !window.Trix) return;
  trixAlignReady = true;
  var trix = window.Trix;
  if (!trix.config || !trix.config.blockAttributes) return;
  var original = trix.config.toolbar.getDefaultHTML;
  trix.config.toolbar.getDefaultHTML = function() {
    var html = original();
    var group = '<span class="trix-button-group trix-button-group--align-tools" data-trix-button-group="align-tools"><button type="button" class="trix-button" data-wb-align="left" title="左对齐">左</button><button type="button" class="trix-button" data-wb-align="center" title="居中">中</button><button type="button" class="trix-button" data-wb-align="right" title="右对齐">右</button></span>';
    var marker = '</span>\n\n      <span class="trix-button-group trix-button-group--file-tools"';
    if (html.indexOf(marker) >= 0) {
      return html.replace(marker, "</span>\n\n      " + group + '\n\n      <span class="trix-button-group trix-button-group--file-tools"');
    }
    return html.replace("</div>", group + "</div>");
  };
  document.querySelectorAll("trix-toolbar").forEach(function(bar) {
    if (!bar.querySelector('[data-trix-button-group="align-tools"]')) {
      bar.innerHTML = trix.config.toolbar.getDefaultHTML();
    }
  });
}
function richTextField(ctx, label, path) {
  var wrap = document.createElement("div");
  wrap.className = "wb-field wb-field-richtext";
  var caption = document.createElement("label");
  caption.textContent = label + "（富文本）";
  wrap.appendChild(caption);
  var inputId = "wb-richtext-" + ++richTextFieldSeq;
  var input = document.createElement("input");
  input.type = "hidden";
  input.id = inputId;
  input.name = path.split(".").join("-");
  input.value = get(ctx, path) == null ? "" : String(get(ctx, path));
  wrap.appendChild(input);
  ctx.panel.appendChild(wrap);
  if (!window.Trix) {
    var ta = document.createElement("textarea");
    ta.rows = 8;
    ta.value = input.value;
    ta.addEventListener("change", function() {
      commit(ctx, path, ta.value);
    });
    wrap.appendChild(ta);
    return;
  }
  var originalHTML = input.value;
  var originalDoc = ctx.self.doc;
  var originalDevice = ctx.self.device;
  function mountEditor() {
    if (!wrap.isConnected || ctx.self.doc !== originalDoc || ctx.self.device !== originalDevice || ctx.self.findNode(ctx.node.id) !== ctx.node) return;
    input.value = window.SkyRichEditor.hydrateValue(originalHTML);
    ensureTrixAlign();
    var editor = document.createElement("trix-editor");
    editor.setAttribute("input", inputId);
    editor.setAttribute("placeholder", "输入正文…");
    editor.className = "wb-richtext-editor";
    editor.__sreHydrated = true;
    var initialized = false;
    var editorValue = "";
    editor.addEventListener("trix-initialize", function() {
      editorValue = input.value;
      initialized = true;
    });
    editor.addEventListener("trix-change", function() {
      if (!initialized || input.value === editorValue) return;
      editorValue = input.value;
      syncRichValue(ctx, path, input);
    });
    wrap.appendChild(editor);
    bindRichAttachmentPicker(editor, wrap, ctx, path, input);
    editor.addEventListener("trix-initialize", function() {
      wrap.dispatchEvent(new Event("wb-richtext-ready", { bubbles: true }));
    }, { once: true });
    var toolbar = wrap.querySelector("trix-toolbar");
    if (toolbar) {
      toolbar.addEventListener("mousedown", function(ev) {
        var target = ev.target;
        var btn = target && target.closest ? target.closest("[data-wb-align]") : null;
        if (!btn) return;
        ev.preventDefault();
        var side = btn.getAttribute("data-wb-align") || "";
        var changed = applyBlockAlign(editor, side);
        markAlignButtons(toolbar, side);
        if (changed) {
          input.value = serializeEditorHTML(editor);
          syncRichValue(ctx, path, input);
        }
      }, true);
    }
  }
  if (window.SkyRichEditor?.ready) void window.SkyRichEditor.ready.then(mountEditor);
}
function serializeEditorHTML(editor) {
  var clone = editor.cloneNode(true);
  var live = editor.children;
  var copies = clone.children;
  for (var i = 0; i < live.length && i < copies.length; i++) {
    var from = live[i];
    var to = copies[i];
    var align = from.style ? from.style.textAlign : "";
    if (align === "left" || align === "center" || align === "right") {
      to.setAttribute("style", "text-align: " + align);
    }
  }
  return clone.innerHTML.replace(/<!--[\s\S]*?-->/g, "");
}
function applyBlockAlign(editor, side) {
  var sel = window.getSelection();
  var node = sel && sel.anchorNode ? sel.anchorNode : null;
  if (!node) {
    node = editor.lastElementChild;
  }
  if (!node) return false;
  var block = null;
  var cur = node;
  while (cur && cur !== editor) {
    if (cur.parentNode === editor && cur.nodeType === 1) {
      block = cur;
      break;
    }
    cur = cur.parentNode;
  }
  if (!block) return false;
  if (side === "left" || side === "center" || side === "right") {
    block.style.textAlign = side;
  } else {
    block.style.removeProperty("text-align");
    if (block.getAttribute("style") === "") block.removeAttribute("style");
  }
  return true;
}
function markAlignButtons(toolbar, side) {
  toolbar.querySelectorAll("[data-wb-align]").forEach(function(b) {
    b.classList.toggle("trix-active", b.getAttribute("data-wb-align") === side);
  });
}
function typographyPanel(ctx, typoPath) {
  var device = "desktop";
  var devices = [["desktop", "monitor", "桌"], ["tablet", "tablet", "平"], ["mobile", "smartphone", "手"]];
  var devRow = document.createElement("div");
  devRow.className = "wb-device-row";
  var devBtns = [];
  devices.forEach(function(d) {
    var b = document.createElement("button");
    b.type = "button";
    b.className = "wb-dev-btn";
    b.title = d[0];
    b.dataset.dev = d[0];
    var ico = document.createElement("span");
    iconInto(ico, d[1], d[2]);
    b.appendChild(ico);
    b.addEventListener("click", function() {
      device = d[0];
      devBtns.forEach(function(x) {
        x.classList.toggle("is-active", x.dataset.dev === device);
      });
      rebuild();
    });
    devBtns.push(b);
    devRow.appendChild(b);
  });
  var host = document.createElement("div");
  var wrapAll = document.createElement("div");
  wrapAll.className = "wb-field wb-typo-group";
  var head = document.createElement("div");
  head.className = "wb-typo-head";
  var cap = document.createElement("label");
  cap.textContent = "排版";
  head.appendChild(cap);
  head.appendChild(devRow);
  wrapAll.appendChild(head);
  wrapAll.appendChild(host);
  ctx.panel.appendChild(wrapAll);
  function base() {
    return typoPath + "." + device;
  }
  function rebuild() {
    host.innerHTML = "";
    devBtns.forEach(function(x) {
      x.classList.toggle("is-active", x.dataset.dev === device);
    });
    var save = ctx.panel;
    ctx.panel = host;
    unitInput(ctx, "字号", base() + ".fontSize", ["px", "rem", "em", "vw"]);
    unitInput(ctx, "行高", base() + ".lineHeight", ["", "px", "rem"]);
    var alignSeg = document.createElement("div");
    alignSeg.className = "wb-seg";
    var aligns = [["left", "左"], ["center", "中"], ["right", "右"], ["justify", "两端"]];
    var cur = get(ctx, base() + ".textAlign") || "";
    var btns = [];
    aligns.forEach(function(a) {
      var b = document.createElement("button");
      b.type = "button";
      b.className = "wb-seg-btn";
      b.textContent = a[1];
      if (cur === a[0]) b.classList.add("is-active");
      b.addEventListener("click", function() {
        commit(ctx, base() + ".textAlign", a[0]);
        btns.forEach(function(x) {
          x.classList.toggle("is-active", x === b);
        });
      });
      btns.push(b);
      alignSeg.appendChild(b);
    });
    var aw = document.createElement("div");
    aw.className = "wb-field wb-field-seg";
    var ac = document.createElement("label");
    ac.textContent = "对齐";
    aw.appendChild(ac);
    aw.appendChild(alignSeg);
    host.appendChild(aw);
    ctx.panel = save;
  }
  rebuild();
}
function renderIcon(el, name, fallback) {
  if (!el) {
    return;
  }
  const target = el;
  var wasConnected = target.isConnected;
  function draw() {
    if (wasConnected && !target.isConnected) {
      return;
    }
    if (name && window.WPIcons && window.WPIcons.names && window.WPIcons.names.indexOf(name) >= 0) {
      target.innerHTML = window.WPIcons.svg(name);
    } else {
      target.textContent = name || fallback || "";
    }
  }
  var ensure = window.WBUI && window.WBUI.ensureIcons;
  if (window.WPIcons || !ensure) {
    draw();
    return;
  }
  ensure().then(draw, draw);
}
function iconFilterBar(names, onchange) {
  var state = { category: "", style: "", keyword: "" };
  var bar = document.createElement("div");
  bar.className = "wb-icon-toolbar";
  var search = document.createElement("input");
  search.type = "text";
  search.className = "wb-icon-search";
  search.placeholder = "搜索图标…";
  search.addEventListener("input", function() {
    state.keyword = search.value;
    onchange();
  });
  bar.appendChild(search);
  var styles = document.createElement("div");
  styles.className = "wb-icon-styles";
  function styleBtn(v, label) {
    var b = document.createElement("button");
    b.type = "button";
    b.className = "wb-icon-cat";
    b.textContent = label;
    b.addEventListener("click", function() {
      state.style = v;
      Array.prototype.forEach.call(styles.children, function(x) {
        x.classList.toggle("is-active", x === b);
      });
      onchange();
    });
    styles.appendChild(b);
    return b;
  }
  styleBtn("", "全部").classList.add("is-active");
  styleBtn("outlined", "描边");
  styleBtn("filled", "实心");
  bar.appendChild(styles);
  var cats = document.createElement("div");
  cats.className = "wb-icon-cats";
  function catBtn(c, label) {
    var b = document.createElement("button");
    b.type = "button";
    b.className = "wb-icon-cat";
    b.textContent = label;
    b.addEventListener("click", function() {
      state.category = c;
      Array.prototype.forEach.call(cats.children, function(x) {
        x.classList.toggle("is-active", x === b);
      });
      onchange();
    });
    cats.appendChild(b);
    return b;
  }
  catBtn("", "全部").classList.add("is-active");
  function fillCategories() {
    if (!window.WPIcons || !window.WPIcons.categories || cats.dataset.loaded === "1") {
      return;
    }
    cats.dataset.loaded = "1";
    window.WPIcons.categories.forEach(function(c) {
      catBtn(c, window.WPIcons.categoryLabel(c));
    });
  }
  if (window.WPIcons) {
    fillCategories();
  } else {
    var ensure = window.WBUI && window.WBUI.ensureIcons;
    if (ensure) {
      ensure().then(fillCategories, function() {
      });
    }
  }
  bar.appendChild(cats);
  return {
    el: bar,
    filtered: function() {
      if (!window.WPIcons || !window.WPIcons.filter) return names;
      var out = window.WPIcons.filter(state.category, state.style, state.keyword);
      if (names !== window.WPIcons.names) {
        var set2 = {};
        names.forEach(function(n) {
          set2[n] = true;
        });
        out = out.filter(function(n) {
          return set2[n];
        });
      }
      return out;
    }
  };
}
function iconPopupPicker(ctx, triggerLabel, current, onPick, opts) {
  const options = opts || {};
  var names = options.names || (window.WPIcons ? window.WPIcons.names : []);
  var ensure = window.WBUI && window.WBUI.ensureIcons;
  if (!options.names && !window.WPIcons && ensure) {
    ensure().then(function() {
      names = window.WPIcons ? window.WPIcons.names : names;
    }, function() {
    });
  }
  var btn = document.createElement("button");
  btn.type = "button";
  btn.className = "wb-icon-pop";
  renderIcon(btn, current, "＋");
  btn.title = "选择图标";
  btn.setAttribute("aria-label", triggerLabel || "选择图标");
  btn.setAttribute("aria-expanded", "false");
  var pop = document.createElement("div");
  pop.className = "wb-icon-pop-menu";
  pop.style.display = "none";
  var grid = document.createElement("div");
  grid.className = "wb-icon-grid";
  var pager = document.createElement("div");
  pager.className = "wb-icon-pager";
  var toolbar = iconFilterBar(names, function() {
    page = 1;
    buildGrid();
  });
  function onDocClick(ev) {
    var target = ev.target;
    if (!pop.contains(target) && !btn.contains(target)) closePop();
  }
  function closePop() {
    pop.style.display = "none";
    btn.setAttribute("aria-expanded", "false");
    document.removeEventListener("click", onDocClick);
    window.removeEventListener("scroll", onViewportChange, true);
    window.removeEventListener("resize", onViewportChange);
  }
  var PAGE_SIZE = 60;
  var page = 1;
  function buildGrid() {
    grid.innerHTML = "";
    pager.innerHTML = "";
    var cur = current;
    var all = toolbar.filtered();
    var totalPages = Math.max(1, Math.ceil(all.length / PAGE_SIZE));
    if (page > totalPages) page = totalPages;
    if (page < 1) page = 1;
    var start = (page - 1) * PAGE_SIZE;
    var slice = all.slice(start, start + PAGE_SIZE);
    if (options.allowEmpty && page === 1) {
      var n0 = document.createElement("button");
      n0.type = "button";
      n0.className = "wb-icon-cell" + (cur === "" ? " is-active" : "");
      n0.textContent = "无";
      n0.addEventListener("click", function() {
        closePop();
        onPick("");
      });
      grid.appendChild(n0);
    }
    slice.forEach(function(nm) {
      var b = document.createElement("button");
      b.type = "button";
      b.className = "wb-icon-cell" + (cur === nm ? " is-active" : "");
      b.title = window.WPIcons ? window.WPIcons.label(nm) : nm;
      b.setAttribute("aria-label", b.title);
      renderIcon(b, nm, "");
      b.addEventListener("click", function() {
        closePop();
        onPick(nm);
      });
      grid.appendChild(b);
    });
    var info = document.createElement("span");
    info.className = "wb-icon-page-info";
    info.textContent = all.length ? all.length + " 个 · 第 " + page + "/" + totalPages + " 页" : "没有匹配的图标";
    pager.appendChild(info);
    if (totalPages > 1) {
      let pageBtn = function(label, target, disabled) {
        var b = document.createElement("button");
        b.type = "button";
        b.className = "wb-icon-page-btn";
        b.textContent = label;
        if (disabled) {
          b.disabled = true;
          b.classList.add("is-disabled");
        }
        b.addEventListener("click", function() {
          if (disabled) return;
          page = target;
          buildGrid();
          grid.scrollTop = 0;
        });
        nav.appendChild(b);
      };
      var nav = document.createElement("span");
      nav.className = "wb-icon-page-nav";
      pageBtn("‹", page - 1, page <= 1);
      var win = [];
      for (var i = 1; i <= totalPages; i++) {
        if (i === 1 || i === totalPages || Math.abs(i - page) <= 2) win.push(i);
      }
      var last = 0;
      win.forEach(function(i2) {
        if (last && i2 - last > 1) {
          var dot = document.createElement("span");
          dot.className = "wb-icon-page-dot";
          dot.textContent = "…";
          nav.appendChild(dot);
        }
        var b = document.createElement("button");
        b.type = "button";
        b.className = "wb-icon-page-btn" + (i2 === page ? " is-active" : "");
        b.textContent = String(i2);
        b.addEventListener("click", function() {
          page = i2;
          buildGrid();
          grid.scrollTop = 0;
        });
        nav.appendChild(b);
        last = i2;
      });
      pageBtn("›", page + 1, page >= totalPages);
      pager.appendChild(nav);
    }
  }
  pop.appendChild(toolbar.el);
  pop.appendChild(grid);
  pop.appendChild(pager);
  function placePop() {
    var r = btn.getBoundingClientRect();
    var margin = 8;
    var w = pop.offsetWidth || 260;
    var h = pop.offsetHeight || 420;
    var top = r.bottom + 6;
    if (top + h > window.innerHeight - margin && r.top - h - 6 > margin) {
      top = r.top - h - 6;
    }
    var left = r.left;
    if (left + w > window.innerWidth - margin) {
      left = Math.max(margin, window.innerWidth - w - margin);
    }
    pop.style.top = Math.max(margin, top) + "px";
    pop.style.left = Math.max(margin, left) + "px";
  }
  function onViewportChange() {
    if (pop.style.display !== "block") {
      return;
    }
    var r = btn.getBoundingClientRect();
    if (r.bottom < 0 || r.top > window.innerHeight) {
      closePop();
      return;
    }
    placePop();
  }
  btn.addEventListener("click", function() {
    if (pop.style.display === "block") {
      closePop();
      return;
    }
    pop.style.display = "block";
    placePop();
    window.addEventListener("scroll", onViewportChange, true);
    window.addEventListener("resize", onViewportChange);
    btn.setAttribute("aria-expanded", "true");
    document.addEventListener("click", onDocClick);
    if (!names.length && ensure) {
      grid.textContent = "图标加载中…";
      ensure().then(function() {
        if (pop.style.display !== "block") {
          return;
        }
        names = options.names || (window.WPIcons ? window.WPIcons.names : []);
        grid.textContent = "";
        buildGrid();
      }, function() {
        if (pop.style.display === "block") {
          grid.textContent = "图标库加载失败，关闭后重试";
        }
      });
      return;
    }
    buildGrid();
  });
  return { btn, pop, refresh: function(v) {
    current = v;
    renderIcon(btn, v, "＋");
  } };
}
function iconPicker(ctx, label, path, opts) {
  const options = opts || {};
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  var caption = document.createElement("label");
  caption.textContent = label;
  wrap.appendChild(caption);
  var grid = document.createElement("div");
  grid.className = "wb-icon-grid";
  var names = options.names || (window.WPIcons ? window.WPIcons.names : []);
  var current = get(ctx, path) == null ? "" : String(get(ctx, path));
  var toolbar = iconFilterBar(names, paint);
  function paint() {
    grid.innerHTML = "";
    if (options.allowEmpty) {
      var none = document.createElement("button");
      none.type = "button";
      none.className = "wb-icon-cell" + (current === "" ? " is-active" : "");
      none.textContent = "无";
      none.addEventListener("click", function() {
        current = "";
        commit(ctx, path, "");
        paint();
      });
      grid.appendChild(none);
    }
    toolbar.filtered().forEach(function(name) {
      var b = document.createElement("button");
      b.type = "button";
      b.className = "wb-icon-cell" + (current === name ? " is-active" : "");
      b.title = window.WPIcons ? window.WPIcons.label(name) : name;
      renderIcon(b, name, "");
      b.addEventListener("click", function() {
        current = name;
        commit(ctx, path, name);
        paint();
      });
      grid.appendChild(b);
    });
  }
  paint();
  if (!names.length) {
    grid.textContent = "图标加载中…";
    var ensure = window.WBUI && window.WBUI.ensureIcons;
    if (ensure) {
      ensure().then(function() {
        if (!wrap.isConnected) {
          return;
        }
        names = options.names || (window.WPIcons ? window.WPIcons.names : []);
        grid.textContent = "";
        paint();
      }, function() {
        if (!wrap.isConnected) {
          return;
        }
        grid.textContent = "图标库加载失败，点击重试";
        grid.addEventListener("click", function() {
          var retry = window.WBUI && window.WBUI.ensureIcons;
          if (retry) {
            retry().then(function() {
              paint();
            }, function() {
            });
          }
        }, { once: true });
      });
    }
  }
  wrap.appendChild(toolbar.el);
  wrap.appendChild(grid);
  ctx.panel.appendChild(wrap);
}
export {
  iconFilterBar,
  iconPicker,
  iconPopupPicker,
  renderIcon,
  richTextField,
  typographyPanel
};
