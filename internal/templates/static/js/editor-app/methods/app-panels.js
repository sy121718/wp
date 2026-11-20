// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { meta, clone, wbColorPicker } from "../../editor/core.js";
function panelTrigger(id) {
  (document.body || document).dispatchEvent(new CustomEvent(id, { bubbles: true }));
}
const appPanelMethods = {
  // ---- 页面设置面板 HTMX 路径（docs/09 §3）----
  // 表单与评分均由服务端渲染；客户端只做「值变更 → 回写 doc.settings → 刷新画布/评分」。
  renderSettingsPanelHtmx() {
    var host = document.getElementById("wb-settings-body");
    if (!host) return;
    var self = this;
    if (!host.__wbPanelBound) {
      host.__wbPanelBound = true;
      host.addEventListener("write:success", function(e) {
        var owner = e.target;
        var formID = owner && owner.getAttribute ? owner.getAttribute("id") || "" : "";
        if (formID === "wb-settings-form") {
          self.bindSettingsHtmx(host);
          self.refreshSeoScoreHtmx();
          return;
        }
        if (formID === "wb-settings-password-form") {
          self.bindSettingsHtmx(host);
          return;
        }
        if (formID === "wb-seo-form") self.bindSettingsHtmx(host);
      });
    }
    panelTrigger("wb:settings-panel");
  },
  // 访问密码重设（PIPE-6 AccessGuard）：明文只在这一跳里出现，服务端 bcrypt
  // 后借 data-wb-apply 的隐藏字段回填哈希 —— 明文绝不写进文档
  // （文档会进 page_revisions 与历史版本，密码不该出现在那里）。
  applyAccessPassword() {
    var body = document.getElementById("wb-settings-body");
    if (!body) return;
    var input = body.querySelector("[name=wb-access-password]");
    if (!input) return;
    var pwd = input.value || "";
    if (!pwd) return;
    var form = document.getElementById("wb-settings-password-form");
    if (!form) return;
    var hidden = form.querySelector("[name=wb-access-password]");
    if (!hidden) {
      hidden = document.createElement("input");
      hidden.type = "hidden";
      hidden.name = "wb-access-password";
      form.appendChild(hidden);
    }
    hidden.value = pwd;
    panelTrigger("wb:settings-password");
  },
  refreshSeoScoreHtmx() {
    panelTrigger("wb:seo-panel");
  },
  bindSettingsHtmx(body) {
    var self = this;
    function setByPath(path, value) {
      var parts = path.split(".");
      var target = self.doc;
      for (var i = 0; i < parts.length - 1; i++) {
        if (!target[parts[i]]) target[parts[i]] = {};
        target = target[parts[i]];
      }
      target[parts[parts.length - 1]] = value;
      self.saveState = "dirty";
      self.refreshCanvas();
    }
    body.onchange = function(e) {
      var el = e.target && e.target.closest ? e.target.closest("[data-wb-setting]") : null;
      if (!el || el.tagName === "BUTTON") return;
      var path = el.getAttribute("data-wb-setting");
      var value = el.getAttribute("data-wb-kind") === "list" ? el.value.split(/\s+/).filter(Boolean) : el.value;
      self.snapshot();
      setByPath(path, value);
      if (path.indexOf("settings.seo.") === 0) self.refreshSeoScoreHtmx();
    };
    body.onclick = function(e) {
      var setPwd = e.target && e.target.closest ? e.target.closest("[data-wb-access-set]") : null;
      if (setPwd) {
        self.applyAccessPassword();
        return;
      }
      var btn = e.target && e.target.closest ? e.target.closest("button[data-wb-setting]") : null;
      if (!btn) return;
      var path = btn.getAttribute("data-wb-setting");
      self.snapshot();
      setByPath(path, btn.getAttribute("data-wb-value"));
      var seg = btn.parentNode;
      Array.prototype.forEach.call(seg.querySelectorAll(".wb-seg-btn"), function(x) {
        x.classList.toggle("is-active", x === btn);
      });
      if (path.indexOf("settings.seo.") === 0) self.refreshSeoScoreHtmx();
    };
    Array.prototype.forEach.call(body.querySelectorAll("[data-wb-setting][data-wb-apply]"), function(el) {
      var path = el.getAttribute("data-wb-setting");
      var value = el.getAttribute("data-wb-kind") === "list" ? el.value.split(/\s+/).filter(Boolean) : el.value;
      var cur = self.doc;
      var parts = path.split(".");
      for (var i = 0; i < parts.length - 1 && cur; i++) {
        cur = cur[parts[i]];
      }
      if (!cur || cur[parts[parts.length - 1]] === value) return;
      self.snapshot();
      setByPath(path, value);
    });
    var box = document.getElementById("wb-seo-score");
    if (!box) return;
    box.onclick = function(e) {
      var li = e.target && e.target.closest ? e.target.closest("[data-wb-jump]") : null;
      if (!li) return;
      var target = li.getAttribute("data-wb-jump");
      if (target.indexOf("settings.seo.") === 0) {
        var map = {
          title: "SEO 标题",
          description: "SEO 描述",
          focusKeyword: "焦点关键词",
          secondaryKeywords: "次级关键词",
          canonical: "Canonical 链接",
          schemaType: "结构化数据"
        };
        var label = map[target.replace("settings.seo.", "")];
        var wrap = Array.prototype.slice.call(body.querySelectorAll(".wb-field")).filter(function(w) {
          var l = w.querySelector("label");
          return l && l.textContent === label;
        })[0];
        if (wrap) {
          var inp = wrap.querySelector("input, textarea");
          if (inp) {
            inp.focus();
            inp.scrollIntoView({ block: "center", behavior: "smooth" });
          }
        }
        return;
      }
      if (target.indexOf("node:") === 0) {
        var found = self.findNodeByTypeHtmx(self.doc.root, target.slice(5));
        if (found) self.select(found.id);
      }
    };
  },
  // findNodeByTypeHtmx 深度优先查找首个指定组件类型（评分建议跳转用）。
  findNodeByTypeHtmx(nodes, type) {
    var want = "core." + type;
    var found = null;
    var walk = function(list) {
      (list || []).forEach(function(n) {
        if (found) return;
        if (n.type === want) {
          found = n;
          return;
        }
        walk(n.children);
      });
    };
    walk(nodes);
    return found;
  },
  // 页面设置：表单与评分均由服务端渲染（renderSettingsPanelHtmx）。
  renderSettingsPanel() {
    this.renderSettingsPanelHtmx();
  },
  // ---- 全局设置面板 HTMX 路径（docs/09 §3）----
  // 字段表与渲染在服务端（fragments/global_panel）；客户端只做取色器增强与保存。
  renderGlobalPanelHtmx() {
    var body = document.getElementById("wb-global-body");
    var content = document.getElementById("wb-global-content");
    if (!body || !content) return;
    var self = this;
    if (!meta.themeId) {
      content.innerHTML = '<p class="wb-empty">当前页面未挂接主题。<br>到后台「主题管理」创建并激活主题后，这里可就地调整。</p>';
      return;
    }
    if (!body.__wbSaveBound) {
      body.__wbSaveBound = true;
      body.addEventListener("write:success", function(e) {
        var owner = e.target;
        var formID = owner && owner.getAttribute ? owner.getAttribute("id") || "" : "";
        if (formID === "wb-global-load") self.bindGlobalHtmx(body);
        else if (formID === "wb-global-save") self.commitGlobalSave(owner, e.detail?.requestBody);
      });
    }
    if (!content.firstChild) content.innerHTML = '<p class="wb-empty">加载中…</p>';
    panelTrigger("wb:global-panel");
  },
  bindGlobalHtmx(body) {
    var self = this;
    var t = meta.themeSettings || {};
    function getByPath(obj, path) {
      return path.split(".").reduce(function(o, k) {
        return o == null ? void 0 : o[k];
      }, obj);
    }
    Array.prototype.forEach.call(body.querySelectorAll("[data-wb-theme-color]"), function(slot) {
      var name = slot.getAttribute("data-wb-theme-color");
      var path = slot.getAttribute("data-wb-theme-path") || name;
      var hidden = slot.querySelector('input[type=hidden][name="' + name + '"]');
      if (!hidden) {
        hidden = document.createElement("input");
        hidden.type = "hidden";
        hidden.name = name;
        hidden.value = getByPath(t, path) || "";
        slot.appendChild(hidden);
        slot.appendChild(wbColorPicker({
          value: hidden.value,
          onInput: function(v) {
            hidden.value = v;
          }
        }));
      }
    });
  },
  // 保存成功：把刚提交的字段合回本地主题状态并刷新画布。
  // 服务端的成功回执只说明「这一跳成功」，本地状态仍要按本次提交值更新。
  commitGlobalSave(form, requestBody) {
    if (!form || typeof requestBody !== "string") return;
    var submitted = new URLSearchParams(requestBody);
    var current = new FormData(form);
    var t = clone(meta.themeSettings || {});
    var self = this;
    var pending = false;
    Array.prototype.forEach.call(form.querySelectorAll("[data-wb-theme-path]"), function(el) {
      var name = el.getAttribute("data-wb-theme-color") || el.getAttribute("name");
      var path = el.getAttribute("data-wb-theme-path");
      if (!name || !path || !submitted.has(name)) return;
      self.setThemePath(t, path, submitted.get(name));
      var colorText = el.querySelector(".wb-color-text");
      if ((colorText ? colorText.value : current.get(name)) !== submitted.get(name)) pending = true;
    });
    meta.themeSettings = t;
    this.doc.settings = this.doc.settings || {};
    this.doc.settings.theme = clone(t);
    this.setNotice(pending ? "本次提交已保存；面板仍有未保存修改" : "主题已保存，重新构建后应用到已发布页面");
    this.refreshCanvas();
  },
  setThemePath(obj, path, value) {
    var parts = path.split(".");
    var o = obj;
    for (var i = 0; i < parts.length - 1; i++) {
      if (!o[parts[i]]) o[parts[i]] = {};
      o = o[parts[i]];
    }
    o[parts[parts.length - 1]] = value;
  },
  // 全局设置：字段表与渲染在服务端（renderGlobalPanelHtmx）。
  renderGlobalPanel() {
    this.renderGlobalPanelHtmx();
  },
  // ---- 检查面板（只读诊断清单）----
  // 清单由服务端诊断片段渲染（fragments/diagnostics_list），请求走共享写基座
  // （workbench-diagnostics 提供器提交当前文档）；客户端只做触发与点击跳转。
  renderDiagnosticsPanel() {
    var body = document.getElementById("wb-diagnostics-body");
    if (!body) return;
    var self = this;
    if (!body.__wbDiagBound) {
      body.__wbDiagBound = true;
      body.addEventListener("click", function(e) {
        var item = e.target && e.target.closest ? e.target.closest("[data-wb-node]") : null;
        if (!item) return;
        self.select(item.getAttribute("data-wb-node"));
      });
    }
    var run = document.getElementById("wb-diagnostics-run");
    if (run && !run.__wbDiagBound) {
      run.__wbDiagBound = true;
      run.addEventListener("click", function() {
        panelTrigger("wb:diagnostics-panel");
      });
    }
    if (!body.firstChild) body.innerHTML = '<p class="wb-empty">加载中…</p>';
    panelTrigger("wb:diagnostics-panel");
  }
};
export {
  appPanelMethods
};
