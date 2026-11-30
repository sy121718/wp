// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { inputToStore } from "./controls/datetime.js";
import { geometryField, commitGeometryEdit } from "../geometry-inspector.js";
import { meta, getHost, morphHTML, wbLinkedPatch, controlLabel } from "../core.js";
import { fillInspectorSlots, renderInspectorExtras, sectionFor, pruneInspectorSections, flattenSoleSection } from "./controls/misc.js";
import { inspectorTabOf } from "../experience.js";
import { renderActionTargets, renderHeadingLink } from "../actions.js";
import { clearFieldError, fieldContract, fieldContractError, showFieldError } from "./controls/base.js";
import { get, set } from "./controls/base.js";
import { upgradeNativeSelects, renderFieldHints, refreshFieldHints } from "./controls/selects.js";
const textFocusRequests = /* @__PURE__ */ new WeakMap();
function requestTextPanelFocus(self, node) {
  textFocusRequests.set(self, { doc: self.doc, node, device: self.device });
}
const inspectorMethods = {
  // 撤销替换了节点对象：先废止请求与旧控件，再读取新快照。
  invalidateInspector() {
    this._inspectorReq = (this._inspectorReq || 0) + 1;
    var panel = document.getElementById("inspector-panel");
    if (!panel) return;
    panel.onchange = null;
    panel.oninput = null;
    panel.onfocusout = null;
    panel.oncompositionstart = null;
    panel.oncompositionend = null;
    panel.onclick = null;
    panel.onerror = null;
    panel.replaceChildren();
    this._inspectorNode = null;
  },
  // 说明：面板/结构树/设置的 HTML 全部由服务端渲染（fragments/*），客户端只做
  // 「值回写 + 事件委托」。旧的前端渲染路径已删除，故不再有 htmx 开关。
  // fetchInspectorPanel 拉取服务端渲染的面板片段并填入面板（done 回调在片段就绪后执行）。
  fetchInspectorPanel(node, panel, done) {
    var self = this;
    var seq = this._inspectorReq = (this._inspectorReq || 0) + 1;
    var host = getHost();
    Promise.resolve(host.fetchInspector(self, node)).then(function(html) {
      if (seq !== self._inspectorReq) return;
      morphHTML(panel, html);
      if (done) {
        try {
          done();
        } catch (e) {
          console.error("[workbench] 检查器增强渲染失败", e);
          var notice = document.createElement("p");
          notice.className = "wb-empty";
          notice.setAttribute("role", "alert");
          notice.textContent = "部分编辑控件加载失败，请刷新页面后重试。";
          panel.prepend(notice);
        }
      }
    }).catch(function() {
      if (seq !== self._inspectorReq) return;
      morphHTML(panel, '<p class="wb-empty">面板加载失败</p>');
    });
  },
  arrangeInspector(ctx) {
    var panel = ctx.panel;
    var tab = this.tab;
    Array.from(panel.querySelectorAll("[data-wb-section]")).forEach(function(group) {
      var section = group.dataset.wbSection;
      if (section === "collection") {
        var summary = group.querySelector("summary");
        var count = summary && summary.querySelector(".wb-group-count");
        if (summary) {
          summary.textContent = "数据源";
          if (count) summary.appendChild(count);
        }
      }
      Array.from(group.children).forEach(function(field) {
        if (field.tagName === "SUMMARY") return;
        var input = field.matches("[data-wb-path]") ? field : field.querySelector("[data-wb-path]");
        var path = field.dataset.wbSlot || input && input.dataset.wbPath || "";
        var destination = inspectorTabOf(section || "", path);
        if (destination === inspectorTabOf(section || "")) return;
        var labels = { layout: "尺寸与布局", motion: "动效与交互", style: "基础样式", content: "内容" };
        var target = sectionFor(ctx, destination, labels[destination]);
        target.open = true;
        target.appendChild(field);
      });
    });
    panel.querySelectorAll("[data-wb-section]").forEach(function(group) {
      if (inspectorTabOf(group.dataset.wbSection || "") !== tab || group.children.length < 2) group.remove();
    });
  },
  bindInspectorHtmx() {
    var panel = document.getElementById("inspector-panel");
    if (!panel) return;
    var self = this;
    var boundNode = self.findNode(self.selectedId);
    var composing = /* @__PURE__ */ new WeakSet();
    function setPath(path, value) {
      var node = self.findNode(self.selectedId);
      if (!node) return;
      var parts = ("props." + path).split(".");
      var target = node;
      for (var i = 0; i < parts.length - 1; i++) {
        if (!target[parts[i]]) target[parts[i]] = {};
        target = target[parts[i]];
      }
      target[parts[parts.length - 1]] = value;
    }
    function numberBounds(el) {
      var min = parseFloat(el.getAttribute("min") || "");
      var max = parseFloat(el.getAttribute("max") || "");
      return {
        min: Number.isFinite(min) ? min : -Infinity,
        max: Number.isFinite(max) ? max : Infinity
      };
    }
    function clampNumber(el, value) {
      var b = numberBounds(el);
      return value < b.min ? b.min : value > b.max ? b.max : value;
    }
    function commit(el, numericInput) {
      if (!boundNode || self.selectedId !== boundNode.id || !self.findNode(boundNode.id) || !panel.contains(el)) return;
      if (composing.has(el)) return;
      if (el.disabled) return;
      var path = el.getAttribute("data-wb-path");
      if (!path) return;
      var kind = el.getAttribute("data-wb-kind") || "text";
      var value;
      if (el.type === "checkbox") {
        value = el.checked;
      } else if (kind === "number") {
        if (el.validity && el.validity.badInput) return;
        if (numericInput && el.value === "") return;
        value = el.value === "" ? "" : Number(el.value);
        if (value !== "" && !Number.isFinite(value)) return;
        if (typeof value === "number") {
          var clamped = clampNumber(el, value);
          if (clamped !== value) {
            if (numericInput) return;
            value = clamped;
            el.value = String(clamped);
          }
        }
        if (get({ node: self.findNode(boundNode.id) }, "props." + path) === value) return;
      } else if (kind === "datetime") {
        if (el.validity && el.validity.badInput) return;
        value = inputToStore(el.value);
      } else if (kind === "mediaList") {
        value = el.value.split("\n").map(function(s) {
          return s.trim();
        }).filter(Boolean);
      } else if (kind === "multientityref") {
        var picked = [];
        Array.prototype.slice.call(el.querySelectorAll("input[data-wb-ref]")).forEach(function(box) {
          if (box.checked) picked.push(box.getAttribute("data-wb-ref"));
        });
        value = picked.join(",");
      } else if (kind === "rangelist") {
        var ranges = [];
        var rangeRows = Array.prototype.slice.call(el.querySelectorAll(".wb-range-row"));
        rangeRows.forEach(function(row) {
          var lo = row.querySelector('[data-wb-range="min"]');
          var hi = row.querySelector('[data-wb-range="max"]');
          var min = lo ? lo.value.trim() : "";
          var max = hi ? hi.value.trim() : "";
          if (!min) return;
          ranges.push(max ? min + "-" + max : min + "+");
        });
        value = ranges.join(",");
      } else {
        value = el.value;
      }
      var contract = fieldContract(boundNode, "props." + path, value);
      var errorCtx = { panel, node: boundNode, self };
      if (contract.error) {
        showFieldError(errorCtx, "props." + path, contract.error);
        return;
      }
      clearFieldError(errorCtx, "props." + path);
      if (contract.normalized !== void 0) {
        value = contract.normalized;
        el.value = String(value);
      }
      if (geometryField("props." + path)) {
        void commitGeometryEdit(self, boundNode, { ["props." + path]: value }, (_target, proxy) => {
          proxy.applyLinkedFields("props." + path);
        });
        return;
      }
      var liveNode = self.findNode(boundNode.id);
      if (liveNode) {
        var prevValue = get({ node: liveNode }, "props." + path);
        if (JSON.stringify(prevValue) === JSON.stringify(value)) return;
      }
      self.snapshot();
      setPath(path, value);
      var linked = self.applyLinkedFields("props." + path);
      self.renderTree();
      self.refreshCanvas();
      self.renderUI();
      if (linked || path === "styleEx.shapeDivider" || boundNode.type === "core.button" && (path === "value" || path === "action")) self.syncInspector();
      else self.refreshFieldHints();
    }
    function ratioPart(e) {
      var el = e.target;
      return el instanceof HTMLInputElement && el.hasAttribute("data-wb-ratio-part") ? el : null;
    }
    function commitRatio(el) {
      var group = el.closest(".wb-field-ratio");
      var carrier = group ? group.querySelector('input[data-wb-path][data-wb-kind="ratio"]') : null;
      if (!group || !carrier || carrier.disabled) return;
      var w = group.querySelector('[data-wb-ratio-part="w"]');
      var h = group.querySelector('[data-wb-ratio-part="h"]');
      var wv = w ? w.value.trim() : "";
      var hv = h ? h.value.trim() : "";
      var next = wv !== "" && hv !== "" ? wv + " / " + hv : "";
      if (next === carrier.value) return;
      carrier.value = next;
      commit(carrier);
    }
    panel.onchange = function(e) {
      var part = ratioPart(e);
      if (part) {
        commitRatio(part);
        return;
      }
      var el = e.target && e.target.closest ? e.target.closest("[data-wb-path]") : null;
      if (el && panel.contains(el)) commit(el);
    };
    function numberField(e) {
      var el = e.target;
      return el && el.getAttribute && el.getAttribute("data-wb-kind") === "number" && el.hasAttribute("data-wb-path") ? el : null;
    }
    panel.oninput = function(e) {
      var part = ratioPart(e);
      if (part) {
        commitRatio(part);
        return;
      }
      var el = numberField(e);
      if (el && !e.isComposing) commit(el, true);
    };
    panel.onfocusout = function(e) {
      var part = ratioPart(e);
      if (part) {
        commitRatio(part);
        return;
      }
      var el = numberField(e);
      if (el) commit(el);
    };
    panel.oncompositionstart = function(e) {
      var el = numberField(e);
      if (el) composing.add(el);
    };
    panel.oncompositionend = function(e) {
      var el = numberField(e);
      if (el) {
        composing.delete(el);
        commit(el, true);
      }
    };
    function createNav(btn) {
      var box = btn.closest("[data-wb-nav-new]");
      if (!box) return;
      var fieldKey = box.getAttribute("data-wb-nav-new");
      var titleEl = box.querySelector('[data-wb-nav-field="title"]');
      var pathEl = box.querySelector('[data-wb-nav-field="path"]');
      var kindEl = box.querySelector('[data-wb-nav-field="kind"]');
      var msg = box.querySelector("[data-wb-nav-msg]");
      var title = titleEl ? titleEl.value.trim() : "";
      var path = pathEl ? pathEl.value.trim() : "";
      var kind = kindEl ? kindEl.value : "header";
      function say(text) {
        if (msg) msg.textContent = text || "";
      }
      if (!self.contextProjectId || !self.contextProjectId()) {
        say("当前文档没有站点工程上下文，无法新建菜单项。");
        return;
      }
      if (!title || !path) {
        say("标题与链接都要填。");
        return;
      }
      btn.disabled = true;
      say("");
      var host = getHost();
      Promise.resolve(host.createNavigation(self, { title, path, kind })).then(function(item) {
        btn.disabled = false;
        if (!item || !item.id) {
          say("新建失败，请稍后重试。");
          return;
        }
        var sel = panel.querySelector('select[data-wb-path="' + fieldKey + '"]');
        if (!sel) return;
        var opt = document.createElement("option");
        opt.value = item.id;
        opt.textContent = item.label || item.title || item.id;
        sel.appendChild(opt);
        sel.value = item.id;
        if (titleEl) titleEl.value = "";
        if (pathEl) pathEl.value = "";
        commit(sel);
      }).catch(function(error) {
        btn.disabled = false;
        say(error && error.message || "新建失败，请稍后重试。");
      });
    }
    panel.addEventListener("error", function(e) {
      var img = e.target;
      if (img instanceof HTMLImageElement && img.isConnected) {
        img.classList.add("is-empty");
        img.title = "图片加载失败，请检查地址或稍后重试";
      }
    }, true);
    panel.onclick = function(e) {
      var target = e.target;
      var segBtn = target && target.closest ? target.closest("[data-wb-seg-value]") : null;
      if (segBtn) {
        var segGroup = segBtn.closest(".wb-field-seg");
        var carrier = segGroup ? segGroup.querySelector("select[data-wb-path]") : null;
        if (carrier && !carrier.disabled) {
          carrier.value = segBtn.getAttribute("data-wb-seg-value") || "";
          segGroup.querySelectorAll("[data-wb-seg-value]").forEach(function(b) {
            var on = b === segBtn;
            b.classList.toggle("is-active", on);
            b.setAttribute("aria-checked", on ? "true" : "false");
          });
          commit(carrier);
          if (carrier.getAttribute("data-wb-path") === "mode") {
            self.invalidateInspector();
            self.syncInspector();
          }
        }
        return;
      }
      var gridCell = target && target.closest ? target.closest("[data-wb-grid-value]") : null;
      if (gridCell) {
        var gridField = gridCell.closest(".wb-field-gridpos");
        var gridInput = gridField ? gridField.querySelector("input[data-wb-path]") : null;
        if (gridInput && !gridInput.disabled) {
          gridInput.value = gridCell.getAttribute("data-wb-grid-value") || "";
          gridField.querySelectorAll("[data-wb-grid-value]").forEach(function(c) {
            var on = c === gridCell;
            c.classList.toggle("is-active", on);
            c.setAttribute("aria-checked", on ? "true" : "false");
          });
          commit(gridInput);
        }
        return;
      }
      var hideBtn = target && target.closest ? target.closest("[data-wb-hideon-path]") : null;
      if (hideBtn) {
        var hidePath = hideBtn.getAttribute("data-wb-hideon-path");
        var hideNode = self.findNode(self.selectedId);
        if (!hideNode) {
          return;
        }
        var current = false;
        var cursor = hideNode;
        var segs = ("props." + hidePath).split(".");
        for (var i = 0; i < segs.length && cursor != null; i++) {
          cursor = cursor[segs[i]];
        }
        if (typeof cursor === "boolean") {
          current = cursor;
        }
        if (!boundNode || self.findNode(self.selectedId) !== boundNode || !panel.contains(hideBtn)) {
          return;
        }
        if (boundNode.locked) {
          return;
        }
        self.snapshot();
        setPath(hidePath, !current);
        self.renderTree();
        self.refreshCanvas();
        self.renderUI();
        hideBtn.classList.toggle("is-on", !current);
        hideBtn.setAttribute("aria-checked", !current ? "true" : "false");
        return;
      }
      var pick = target && target.closest ? target.closest("[data-wb-media-pick]") : null;
      if (pick) {
        var key = pick.getAttribute("data-wb-media-pick");
        var input = panel.querySelector('[data-wb-path="' + key + '"]');
        self.openMediaPicker(function(url) {
          if (self.findNode(self.selectedId) !== boundNode || !input || !panel.contains(input)) return;
          if (input) input.value = url;
          self.snapshot();
          setPath(key, url);
          self.renderTree();
          self.refreshCanvas();
          self.renderUI();
        });
        return;
      }
      var paste = target && target.closest ? target.closest("[data-wb-media-batch]") : null;
      if (paste) {
        var batchPath = paste.getAttribute("data-wb-media-batch");
        var area = panel.querySelector('[data-wb-media-batch-input="' + batchPath + '"]');
        var urls = (area ? area.value : "").split("\n").map(function(s) {
          return s.trim();
        }).filter(Boolean);
        if (!urls.length) {
          paste.setAttribute("aria-label", "请先粘贴每行一个图片地址");
          return;
        }
        var batchCurrent = get({ node: boundNode }, "props." + batchPath);
        var first = Array.isArray(batchCurrent) && batchCurrent.length ? batchCurrent[0] : null;
        var additions = first && typeof first === "object" ? urls.map(function(url) {
          return { url };
        }) : urls.slice();
        var next = (Array.isArray(batchCurrent) ? batchCurrent : []).concat(additions);
        self.snapshot();
        setPath(batchPath, next);
        self.renderTree();
        self.refreshCanvas();
        self.renderUI();
        self.syncInspector();
        return;
      }
      var create = target && target.closest ? target.closest("[data-wb-nav-create]") : null;
      if (create) {
        e.preventDefault();
        createNav(create);
      }
    };
  },
  // refreshFieldHints 提交后按模型刷新联动提示（值补全 → 提示立刻消失）。
  refreshFieldHints() {
    var panel = document.getElementById("inspector-panel");
    var node = this.findNode(this.selectedId);
    if (!panel || !node) return;
    refreshFieldHints({ panel, node, self: this });
  },
  // applyLinkedFields 字段联动落地：声明在 core.js 的 WB_FIELD_LINKS（唯一实现），
  // 两条提交路径（本文件 bindInspectorHtmx.commit 与 controls/base.js commit）
  // 都在写入源字段后调用它，避免各写一份联动逻辑。返回 true 表示有改写。
  applyLinkedFields(changedPath) {
    var node = this.findNode(this.selectedId);
    if (!node) return false;
    var patch = wbLinkedPatch(node, changedPath);
    if (!patch) return false;
    var touched = false;
    patch.forEach(function(l) {
      if (!l.changed) return;
      set({ node }, l.path, l.value);
      touched = true;
    });
    return touched;
  },
  // ---------------- 可视化属性检查器（docs/02-C3 schema 驱动） ----------------
  syncInspector() {
    var activeTab = this.tab;
    document.querySelectorAll(".wb-tabs [data-tab]").forEach(function(button) {
      var selected = button.dataset.tab === activeTab;
      button.classList.toggle("is-active", selected);
      button.setAttribute("aria-selected", selected ? "true" : "false");
    });
    var panel = document.getElementById("inspector-panel");
    if (!panel) return;
    var node = this.findNode(this.selectedId);
    var self = this;
    if (this._inspectorNode !== node) this.invalidateInspector();
    this._inspectorNode = node;
    if (!node) {
      panel.innerHTML = "";
      var empty = document.createElement("p");
      empty.className = "wb-empty";
      empty.textContent = "在画布或大纲树中选择组件";
      panel.appendChild(empty);
      return;
    }
    node.props = node.props || {};
    var ctx = { panel, node, self };
    var openSelectKeys = window.WBUI && window.WBUI.select ? window.WBUI.select.openKeys(panel) : [];
    var focusRequest = textFocusRequests.get(self);
    self.fetchInspectorPanel(node, panel, function() {
      self.arrangeInspector(ctx);
      fillInspectorSlots(ctx);
      upgradeNativeSelects(ctx);
      renderInspectorExtras(ctx);
      renderHeadingLink(ctx);
      renderActionTargets(ctx, meta);
      pruneInspectorSections(panel);
      flattenSoleSection(panel);
      ctx.panel.querySelectorAll(".wb-field").forEach(function(field, index) {
        var label = field.querySelector("label");
        var input = field.querySelector(
          "input:not([type=hidden]):not(.wb-unit-select):not(.wb-range), textarea, select:not(.wb-unit-select):not([hidden])"
        );
        if (!label || !input || input.type === "checkbox") return;
        var path = input.dataset.wbPath || field.dataset.wbSlot || "";
        if ((label.textContent || "").trim() === path) label.textContent = controlLabel(path);
        input.id = "wb-field-" + node.id + "-" + index;
        label.htmlFor = input.id;
        input.setAttribute("aria-label", (label.textContent || "").trim());
      });
      ctx.panel.querySelectorAll('[data-wb-path][data-wb-kind="media"]').forEach(function(input) {
        var key = input.getAttribute("data-wb-path") || "";
        input.setAttribute("data-wb-media-url", key);
        input.addEventListener("input", function() {
          var err = fieldContractError(node, "props." + key, input.value);
          if (err) {
            input.setAttribute("aria-invalid", "true");
            showFieldError(ctx, "props." + key, err);
          } else {
            input.removeAttribute("aria-invalid");
            clearFieldError(ctx, "props." + key);
          }
        });
      });
      if (node.type === "core.gallery" || node.type === "core.arcgallery" || node.type === "core.imagecarousel" || node.type === "core.infoboxcarousel") {
        var host = ctx.panel.querySelector(".wb-gallery-panel");
        if (host && !ctx.panel.querySelector('[data-wb-media-batch-input="items"]')) {
          var batch = document.createElement("div");
          batch.className = "wb-field wb-media-batch";
          var batchLabel = document.createElement("label");
          batchLabel.textContent = "批量粘贴图片地址（每行一个）";
          var batchArea = document.createElement("textarea");
          batchArea.rows = 3;
          batchArea.placeholder = "https://… 或 /storage/…（每行一个）";
          batchArea.setAttribute("data-wb-media-batch-input", "items");
          batchArea.setAttribute("aria-label", "批量粘贴图片地址或采集包本地路径，每行一个");
          var batchBtn = document.createElement("button");
          batchBtn.type = "button";
          batchBtn.className = "wb-btn wb-btn-secondary wb-btn-sm";
          batchBtn.textContent = "导入图片地址";
          batchBtn.setAttribute("data-wb-media-batch", "items");
          batch.appendChild(batchLabel);
          batch.appendChild(batchArea);
          batch.appendChild(batchBtn);
          host.parentNode && host.parentNode.insertBefore(batch, host);
        }
      }
      renderFieldHints(ctx);
      window.WBUI.select.restoreOpen(ctx.panel, openSelectKeys);
      self.bindInspectorHtmx();
      if (focusRequest && textFocusRequests.get(self) === focusRequest) {
        textFocusRequests.delete(self);
        if (self.doc === focusRequest.doc && self.findNode(node.id) === focusRequest.node && self.selectedId === node.id && self.device === focusRequest.device && self.tab === "content" && !self.immersive && !node.locked) {
          var textControl = panel.querySelector('[data-wb-slot="text"] trix-editor, [data-wb-slot="text"] textarea');
          const request = focusRequest;
          var focusSeq = self._inspectorReq;
          var focusControl = function() {
            textControl = panel.querySelector('[data-wb-slot="text"] trix-editor, [data-wb-slot="text"] textarea');
            if (self._inspectorReq !== focusSeq || self.doc !== request.doc || self.selectedId !== node.id || self.findNode(node.id) !== request.node || self.device !== request.device || self.tab !== "content" || self.immersive || node.locked || !textControl?.isConnected) return;
            textControl.focus();
          };
          if (!textControl) panel.addEventListener("wb-richtext-ready", focusControl, { once: true });
          else if (textControl.tagName === "TRIX-EDITOR" && !textControl.editor) {
            textControl.addEventListener("trix-initialize", focusControl, { once: true });
          } else focusControl();
        }
      }
      if (node.locked) {
        ctx.panel.querySelectorAll("input, select, textarea").forEach(function(el) {
          if (el.matches(".wb-inspector-actions input, .wb-inspector-actions select")) return;
          el.disabled = true;
        });
        ctx.panel.querySelectorAll(".wb-field-seg .wb-seg-btn, .wb-field-hideon .wb-hideon-btn").forEach(function(btn) {
          btn.disabled = true;
        });
        ctx.panel.querySelectorAll(".wb-inspector-actions button").forEach(function(btn) {
          if ((btn.textContent || "").trim() !== "解锁元素") btn.disabled = true;
        });
      }
    });
  }
};
export {
  inspectorMethods,
  requestTextPanelFocus
};
