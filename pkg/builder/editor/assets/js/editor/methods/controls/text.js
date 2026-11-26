// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { commit, get, iconInto, set } from "./base.js";
import { unitInput } from "./spacing.js";
import { getHost, normalizeAssetURL } from "../../core.js";
var richTextFieldSeq = 0;
function syncRichValue(ctx, path, input) {
  if (ctx.self.findNode && ctx.self.findNode(ctx.node.id) !== ctx.node) return;
  var html = input.value || "";
  var prev = get(ctx, path) == null ? "" : String(get(ctx, path));
  if (html === prev) return;
  ctx.self.snapshot();
  set(ctx, path, html);
  ctx.self.renderTree();
  ctx.self.refreshCanvas();
  ctx.self.renderUI();
}
function bindRichAttachmentUpload(editor, wrap, ctx, path, input) {
  var hintTimer = null;
  function hint(text, isError) {
    var box = wrap.querySelector(".wb-richtext-upload-hint");
    if (!box) {
      box = document.createElement("div");
      box.className = "wb-richtext-upload-hint";
      box.style.marginTop = "6px";
      box.style.fontSize = "12px";
      box.style.lineHeight = "1.5";
      wrap.appendChild(box);
    }
    box.style.color = isError ? "#cf1322" : "#8c8c8c";
    box.textContent = text;
    if (hintTimer) {
      clearTimeout(hintTimer);
      hintTimer = null;
    }
    if (text) {
      const target = box;
      hintTimer = setTimeout(function() {
        target.textContent = "";
      }, 8e3);
    }
  }
  editor.addEventListener("trix-attachment-add", function(event) {
    var trixEvent = event;
    var attachment = trixEvent.attachment || trixEvent.detail && trixEvent.detail.attachment;
    if (!attachment || !attachment.file) return;
    const item = attachment;
    const file = attachment.file;
    var form = new FormData();
    form.append("file", file);
    var xhr = new XMLHttpRequest();
    xhr.open("POST", getHost().uploadURL, true);
    var headers = getHost().csrfHeaders({});
    Object.keys(headers).forEach(function(key) {
      xhr.setRequestHeader(key, headers[key]);
    });
    item.setUploadProgress(0);
    xhr.upload.onprogress = function(e) {
      if (!e.lengthComputable || !e.total) return;
      item.setUploadProgress(Math.round(e.loaded / e.total * 100));
    };
    function fail(message) {
      try {
        item.remove();
      } catch (e) {
      }
      hint((message || "上传失败") + "（已移除该附件）", true);
    }
    xhr.onload = function() {
      var payload = null;
      try {
        payload = JSON.parse(xhr.responseText);
      } catch (e) {
        payload = null;
      }
      var url = normalizeAssetURL(payload && payload.data && payload.data.url);
      var failed = xhr.status < 200 || xhr.status >= 300 || payload && typeof payload.code === "number" && payload.code >= 400 || !url;
      if (failed) {
        fail(payload && payload.message || "上传失败（HTTP " + xhr.status + "）");
        return;
      }
      item.setUploadProgress(100);
      item.setAttributes({ url, href: url });
      hint("已上传：" + (file.name || "附件"), false);
      setTimeout(function() {
        syncRichValue(ctx, path, input);
      }, 0);
    };
    xhr.onerror = function() {
      fail("网络错误，上传失败");
    };
    xhr.onabort = function() {
      fail("上传已取消");
    };
    hint("上传中：" + (file.name || "附件"), false);
    xhr.send(form);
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
  var editor = document.createElement("trix-editor");
  editor.setAttribute("input", inputId);
  editor.setAttribute("placeholder", "输入正文…");
  editor.className = "wb-richtext-editor";
  wrap.appendChild(editor);
  editor.addEventListener("trix-change", function() {
    syncRichValue(ctx, path, input);
  });
  bindRichAttachmentUpload(editor, wrap, ctx, path, input);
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
  btn.addEventListener("click", function() {
    if (pop.style.display === "block") {
      closePop();
      return;
    }
    pop.style.display = "block";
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
function classesControl(ctx, label, path, ctl) {
  var wrap = document.createElement("div");
  wrap.className = "wb-field";
  var caption = document.createElement("label");
  caption.textContent = label;
  wrap.appendChild(caption);
  var input = document.createElement("input");
  input.type = "text";
  input.placeholder = "多个类名用空格或逗号分隔，如 hero-box accent";
  var cur = get(ctx, path);
  input.value = Array.isArray(cur) ? cur.join(" ") : cur == null ? "" : String(cur);
  input.addEventListener("change", function() {
    var list = input.value.split(/[,\s]+/).filter(function(x) {
      return x !== "";
    });
    commit(ctx, path, list);
  });
  wrap.appendChild(input);
  ctx.panel.appendChild(wrap);
}
export {
  classesControl,
  iconFilterBar,
  iconPicker,
  iconPopupPicker,
  renderIcon,
  richTextField,
  typographyPanel
};
