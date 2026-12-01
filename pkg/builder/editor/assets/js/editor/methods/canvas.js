// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { cancelGeometry, installGeometry } from "../geometry-canvas.js";
import { meta, getHost, clone, componentSchemas, paletteItems, MAX_NEST_DEPTH, buildInsertNode } from "../core.js";
import { starterPresets } from "../starter-presets.js";
import { paletteUnavailableReason } from "../catalog.js";
import { libraryCategories, categoryOf, elementAppearance, initialInspectorTabOf } from "../experience.js";
import { applyCanvasField as applyFieldWrite } from "../canvas-field.js";
function canvasHost() {
  return getHost();
}
const canvasMethods = {
  // ---------------- 画布直改支持 ----------------
  // textFieldOf 组件类型 → 就地编辑的文本 prop 键（双击编辑回写目标）。
  textFieldOf(type) {
    var map = {
      "core.heading": "text",
      "core.text": "text",
      "core.button": "text",
      "core.card": "title",
      "core.quote": "text",
      "core.badge": "text",
      "core.infobox": "title",
      "core.counter": "suffix",
      "core.progress": "label"
    };
    return map[type] || null;
  },
  // applyCanvasField 画布就地编辑的字段回写（caption / header:i / cell:r:c）。
  // 返回是否真的改了文档：清空表头、越界下标都按「没有改动」处理 —— 表头空值
  // 会被组件校验拒绝，画布不能先放行再让整页编译失败。
  applyCanvasField(id, field, value) {
    var node = this.findNode(id);
    if (!node) return false;
    var candidate = clone(node);
    var result = applyFieldWrite(candidate, field, value);
    if (!result.ok || JSON.stringify(candidate.props) === JSON.stringify(node.props)) return false;
    this.snapshot();
    node.props = candidate.props;
    this.saveState = "dirty";
    this.backupDoc();
    this.invalidateInspector();
    this.showEditPanel();
    this.renderTree();
    this.refreshCanvas();
    this.renderUI();
    return true;
  },
  // handleCanvasCtx 画布右键/快捷条操作分发（复用既有方法）。
  handleCanvasCtx(id, op, value) {
    this.selectedId = id;
    switch (op) {
      case "copy":
        this.copyNode();
        break;
      case "duplicate":
        this.duplicate();
        break;
      case "cut":
        this.cutNode();
        break;
      case "paste-inside":
        this.pasteInto(id);
        break;
      case "style":
        this.select(id, { scroll: false });
        this.tab = "style";
        this.showEditPanel();
        break;
      case "sort-visual": {
        var sortLocation = this.findLocation(id);
        if (!sortLocation) break;
        if (sortLocation.parent && sortLocation.parent.type !== "core.container") {
          this.setNotice("结构型容器的顺序请用排序模式拖动调整。");
          break;
        }
        var sortFrame = document.getElementById("wb-canvas");
        var sortDoc = sortFrame && sortFrame.contentDocument;
        if (!sortDoc) break;
        var sortSiblings = sortLocation.siblings;
        var sortItems = sortSiblings.map(function(node, index) {
          var el = sortDoc.querySelector('[data-sky-id="' + node.id + '"]');
          var rect = el ? el.getBoundingClientRect() : null;
          return {
            node,
            index,
            top: rect ? rect.top : Number.POSITIVE_INFINITY,
            left: rect ? rect.left : Number.POSITIVE_INFINITY
          };
        });
        sortItems.sort(function(a, b) {
          return a.top - b.top || a.left - b.left;
        });
        var sortChanged = sortItems.some(function(item, index) {
          return item.node !== sortSiblings[index];
        });
        if (!sortChanged) {
          this.setNotice("当前已经是视觉顺序，无需整理。");
          break;
        }
        this.snapshot();
        sortSiblings.splice(0, sortSiblings.length, ...sortItems.map(function(item) {
          return item.node;
        }));
        this.saveState = "dirty";
        this.renderTree();
        this.refreshCanvas();
        this.renderUI();
        this.setNotice("已按当前端视觉顺序整理 " + sortItems.length + " 个组件，可撤销。");
        break;
      }
      case "wrap-container": {
        var wrapLocation = this.findLocation(id);
        if (!wrapLocation) break;
        if (wrapLocation.parent && wrapLocation.parent.type !== "core.container") {
          this.setNotice("结构型容器内不能再包裹；请用排序模式调整。");
          break;
        }
        var wrapSource = wrapLocation.node;
        if (wrapSource.locked) break;
        var wrapContainer = buildInsertNode({
          type: "core.container",
          label: "容器",
          hint: "",
          requiredEntityTypes: [],
          props: {}
        }, this.makeIdAllocator());
        if (!wrapContainer) break;
        this.snapshot();
        var sourceAdvanced = wrapSource.props && wrapSource.props.advanced;
        if (sourceAdvanced && typeof sourceAdvanced === "object") {
          wrapContainer.props = wrapContainer.props || {};
          wrapContainer.props.advanced = clone(sourceAdvanced);
          var sourceMaps = sourceAdvanced;
          var wrapDevice = this.device;
          ["position", "offsetXDir", "offsetX", "offsetYDir", "offsetY"].forEach(function(key) {
            var value2 = sourceMaps[key];
            if (typeof value2 === "string") {
              if (value2) sourceMaps[key] = "";
            } else if (value2 && typeof value2 === "object") {
              var map = value2;
              if (map[wrapDevice] !== void 0) map[wrapDevice] = "";
            }
          });
        }
        wrapContainer.children = [wrapSource];
        wrapLocation.siblings.splice(wrapLocation.index, 1, wrapContainer);
        this.selectedId = wrapContainer.id;
        this.saveState = "dirty";
        this.renderTree();
        this.syncInspector();
        this.refreshCanvas();
        this.renderUI();
        this.setNotice("已包裹为容器；可以把其他组件拖进容器内部。");
        break;
      }
      case "select-parent":
        var parent = this.findParent(id);
        if (parent) this.select(parent.id);
        break;
      case "select-inside":
        var inside = this.findNode(id);
        var child = inside && (inside.children || []).filter(function(c) {
          return !c.locked;
        })[0];
        if (child) this.select(child.id);
        break;
      case "reset-geometry":
      case "geometry-mode":
      case "geometry-unit":
      case "geometry-ratio":
        window.dispatchEvent(new CustomEvent("wb-geometry-command", {
          detail: { op, id, value }
        }));
        break;
      case "delete":
        this.deleteSelected();
        break;
      case "move-up":
        this.moveNodeOrder(id, -1);
        break;
      case "move-down":
        this.moveNodeOrder(id, 1);
        break;
      case "entrance":
        var n = this.findNode(id);
        if (n) {
          this.snapshot();
          n.props = n.props || {};
          var owner = n.type === "core.container" ? n.props : n.props.advanced = n.props.advanced || {};
          owner.interaction = owner.interaction || {};
          var interaction = owner.interaction;
          interaction.entrance = interaction.entrance === value ? "" : value;
          this.saveState = "dirty";
          this.renderTree();
          this.refreshCanvas();
          this.renderUI();
        }
        break;
      case "hover":
        var n2 = this.findNode(id);
        if (n2) {
          this.snapshot();
          n2.props = n2.props || {};
          var owner2 = n2.type === "core.container" ? n2.props : n2.props.advanced = n2.props.advanced || {};
          owner2.interaction = owner2.interaction || {};
          var interaction2 = owner2.interaction;
          interaction2.hoverEffect = interaction2.hoverEffect === value ? "" : value;
          this.saveState = "dirty";
          this.renderTree();
          this.refreshCanvas();
          this.renderUI();
        }
        break;
    }
  },
  // 起始模板直接插入 AST，业务预设由宿主按来源创建或引用。
  presetList() {
    return [...starterPresets, ...canvasHost().presets?.() || []];
  },
  presetIdentity(preset) {
    return "presetKey" in preset ? "business:" + preset.presetKey + "@" + preset.presetVersion : preset.id || "";
  },
  openBusinessPreset(preset) {
    canvasHost().openBusinessPreset(this, preset);
  },
  cloneBlock(block) {
    return Promise.resolve(canvasHost().cloneBlock(block));
  },
  renderPalette() {
    this.renderPaletteComponents();
    this.renderPaletteBlocks();
  },
  // 组件页签：按类型手风琴分组（布局/文本/媒体/元素/区块），点击标题展开收起。
  renderPaletteComponents() {
    var root = document.getElementById("wb-palette");
    if (!root) return;
    var paletteRoot = root;
    paletteRoot.innerHTML = "";
    var self = this;
    var categories = document.getElementById("wb-library-categories");
    if (categories) {
      categories.replaceChildren();
      libraryCategories.filter(function(category) {
        return category.key !== "plugins" || paletteItems.some(function(item) {
          return categoryOf(item.type) === "plugins";
        });
      }).forEach(function(category) {
        var button = document.createElement("button");
        button.type = "button";
        button.textContent = category.title;
        button.className = self.libraryCategory === category.key ? "is-active" : "";
        button.setAttribute("aria-pressed", String(self.libraryCategory === category.key));
        button.addEventListener("click", function() {
          self.libraryCategory = category.key;
          self.renderPaletteComponents();
        });
        categories.appendChild(button);
      });
    }
    var f = (this.libraryFilter || "").toLowerCase();
    function match(text) {
      return !f || text.toLowerCase().indexOf(f) >= 0;
    }
    function makeGroup(title, key, fill) {
      var hits = fill();
      if (!hits.length) return;
      var open = true;
      var head = document.createElement("button");
      head.type = "button";
      head.className = "wb-palette-group" + (open ? " is-open" : "");
      head.innerHTML = '<span class="wb-palette-caret"></span>';
      head.setAttribute("aria-expanded", "true");
      head.appendChild(document.createTextNode(title));
      var body = document.createElement("div");
      body.className = "wb-palette-group-body" + (key === "basic" ? " wb-palette-icons" : "");
      if (!open) body.style.display = "none";
      head.addEventListener("click", function() {
        self.paletteOpen[key] = body.style.display === "none";
        head.classList.toggle("is-open", self.paletteOpen[key]);
        head.setAttribute("aria-expanded", String(self.paletteOpen[key]));
        body.style.display = self.paletteOpen[key] ? "" : "none";
      });
      hits.forEach(function(el) {
        body.appendChild(el);
      });
      paletteRoot.appendChild(head);
      paletteRoot.appendChild(body);
    }
    function makeItem(item) {
      var button = document.createElement("button");
      button.type = "button";
      button.className = "wb-palette-item";
      button.draggable = true;
      button.dataset.type = item.type;
      var unavailable = paletteUnavailableReason(item, meta);
      if (unavailable) {
        button.draggable = false;
        button.setAttribute("aria-disabled", "true");
        button.title = unavailable;
      }
      var appearance = elementAppearance(item.type);
      var compact = categoryOf(item.type) === "basic";
      button.innerHTML = '<span class="wb-palette-icon" aria-hidden="true"></span>';
      var paletteIcon = button.querySelector(".wb-palette-icon");
      if (window.WPIcons) {
        paletteIcon.innerHTML = window.WPIcons.svg(appearance[0]);
      } else if (window.WBUI && window.WBUI.ensureIcons) {
        window.WBUI.ensureIcons().then(function() {
          if (!button.isConnected || !paletteIcon.isConnected) {
            return;
          }
          paletteIcon.innerHTML = window.WPIcons.svg(appearance[0]);
        }, function() {
        });
      }
      var host = button;
      var name = document.createElement("strong");
      name.textContent = item.label;
      if (compact) {
        host = document.createElement("span");
        host.setAttribute("data-wb-hover", "hint");
        button.classList.add("wb-palette-icon-button", "wb-hover-trigger");
        button.setAttribute("aria-label", item.label + "（" + appearance[1] + "）");
        var template = document.createElement("template");
        template.className = "wb-hover-panel";
        var tip = document.createElement("div");
        tip.className = "wb-palette-tip";
        var tag = document.createElement("code");
        tag.textContent = appearance[1];
        tip.append(name, tag);
        template.content.appendChild(tip);
        host.append(button, template);
      } else {
        button.appendChild(name);
        button.title = unavailable || item.hint;
      }
      button.addEventListener("click", function() {
        if (unavailable) {
          self.setNotice(unavailable);
          return;
        }
        var pending = self.pendingInsertTarget;
        if (pending && self.findNode(pending.id)) {
          self.insertComponent(item, pending.id, pending.placement);
          self.pendingInsertTarget = null;
        } else {
          self.insertComponent(item);
        }
        self.showEdit();
      });
      button.addEventListener("dragstart", function(event) {
        if (unavailable) {
          event.preventDefault();
          return;
        }
        event.dataTransfer.effectAllowed = "copy";
        event.dataTransfer.setData("application/x-wb-component", item.type);
      });
      return host;
    }
    function makePresetItem(p) {
      var button = document.createElement("button");
      button.type = "button";
      button.className = "wb-palette-item wb-preset-item";
      const business = "presetKey" in p;
      button.draggable = !business;
      var label = p.label || !business && p.id || "";
      if (!business && p.thumbnail) {
        var img = document.createElement("img");
        img.className = "wb-preset-thumb";
        img.src = p.thumbnail;
        img.alt = label;
        img.style.cssText = "width:100%;height:52px;object-fit:cover;border-radius:4px;margin-bottom:6px;display:block;background:#f1f5f9;";
        img.addEventListener("error", function() {
          img.remove();
        });
        button.appendChild(img);
      }
      var strong = document.createElement("strong");
      strong.textContent = label;
      button.appendChild(strong);
      var span = document.createElement("span");
      span.textContent = business ? "业务预设 · 创建后可复用" : p.category || "区块预设";
      button.appendChild(span);
      button.addEventListener("click", function() {
        self.insertPreset(p);
        self.showEdit();
      });
      if (!business) button.addEventListener("dragstart", function(event) {
        event.dataTransfer.effectAllowed = "copy";
        event.dataTransfer.setData("application/x-wb-preset", self.presetIdentity(p));
      });
      return button;
    }
    libraryCategories.filter(function(category) {
      return !["all", "presets"].includes(category.key);
    }).forEach(function(category) {
      if (!f && self.libraryCategory !== "all" && self.libraryCategory !== category.key) return;
      makeGroup(category.title, category.key, function() {
        return paletteItems.filter(function(item) {
          return categoryOf(item.type) === category.key && match(item.label + item.hint + item.type + elementAppearance(item.type)[1]);
        }).map(makeItem);
      });
    });
    var presets = this.presetList();
    if (presets.length && (f || this.libraryCategory === "presets" || this.libraryCategory === "all")) {
      makeGroup("区块预设", "presets", function() {
        return presets.filter(function(p) {
          return p && match((p.label || "") + " " + (p.category || ""));
        }).map(makePresetItem);
      });
    }
    if (paletteRoot.children.length === 0) {
      paletteRoot.innerHTML = '<p class="wb-empty">没有匹配的组件</p>';
    }
  },
  // 全局块页签：页眉/页脚/区块分组（拖拽或点击插入 globalref 引用）。
  renderPaletteBlocks() {
    var root = document.getElementById("wb-palette-blocks");
    if (!root) return;
    var blocksRoot = root;
    blocksRoot.innerHTML = "";
    var self = this;
    var f = (this.libraryFilter || "").toLowerCase();
    function match(text) {
      return !f || text.toLowerCase().indexOf(f) >= 0;
    }
    var kindLabels = {
      header: "页眉",
      footer: "页脚",
      block: "区块",
      announcement: "公告栏",
      sidebar: "侧边栏",
      breadcrumb: "面包屑",
      drawer: "抽屉导航",
      search: "搜索框",
      cta: "CTA 段",
      trust: "信任徽章",
      brands: "品牌墙",
      contact: "联系方式",
      about: "关于我们",
      banner: "横幅",
      grid: "多栏布局",
      snippet: "片段模板"
    };
    function isTemplate(b) {
      return b.reuseMode === "template";
    }
    function makeBlockButton(b) {
      var button = document.createElement("button");
      button.type = "button";
      button.className = "wb-palette-item";
      var tpl = isTemplate(b);
      button.draggable = !tpl;
      button.dataset.type = "core.globalref";
      var slotRole = self.slotRoleOf(b.id);
      if (slotRole) {
        button.disabled = true;
        button.draggable = false;
        button.classList.add("is-slot-locked");
        button.title = "该块已是本站" + (slotRole === "header" ? "页眉" : "页脚") + "：在画布上点页眉 / 页脚区域即可进入它的编辑。";
      }
      button.innerHTML = "<strong></strong><span></span>";
      button.querySelector("strong").textContent = b.name;
      button.querySelector("span").textContent = slotRole ? "已是本站" + (slotRole === "header" ? "页眉" : "页脚") + " · 点画布上的页眉 / 页脚进入编辑" : (kindLabels[b.kind] || "区块") + " · " + (tpl ? "复制（点击插入独立副本）" : "引用（点击/拖拽；Shift+点击改为复制）");
      button.addEventListener("click", function(ev) {
        if (tpl) {
          self.insertBlockClone(b);
          return;
        }
        if (ev.shiftKey) {
          self.insertBlockClone(b);
          return;
        }
        self.insertComponent(self.globalRefItem(b));
        self.showEdit();
      });
      if (!tpl) button.addEventListener("dragstart", function(event) {
        event.dataTransfer.effectAllowed = "copy";
        event.dataTransfer.setData("application/x-wb-component", "core.globalref");
        event.dataTransfer.setData("application/x-wb-block", b.id);
      });
      return button;
    }
    var any = false;
    var categoryLabels = { general: "通用区块", product: "商品区块", article: "文章区块", marketing: "营销区块" };
    function appendGroup(title, items) {
      if (!items.length) return;
      any = true;
      var h = document.createElement("div");
      h.className = "wb-palette-group";
      h.textContent = title;
      blocksRoot.appendChild(h);
      items.forEach(function(b) {
        blocksRoot.appendChild(makeBlockButton(b));
      });
    }
    [["header", "页眉"], ["footer", "页脚"]].forEach(function(g) {
      appendGroup(g[1], self.blocks().filter(function(b) {
        return b.kind === g[0] && match(b.name);
      }));
    });
    var blockHits = this.blocks().filter(function(b) {
      return b.kind !== "header" && b.kind !== "footer" && match(b.name);
    });
    var byCat = {};
    blockHits.forEach(function(b) {
      var cat = b.category || "general";
      (byCat[cat] = byCat[cat] || []).push(b);
    });
    Object.keys(byCat).sort().forEach(function(cat) {
      appendGroup(categoryLabels[cat] || cat + " 区块", byCat[cat]);
    });
    if (!any) blocksRoot.innerHTML = '<p class="wb-empty">还没有全局块。到后台「全局块」创建页眉/页脚/区块后，这里可一键引用。</p>';
  },
  // slotRoleOf 该块是否已被站点结构占用为页眉 / 页脚（'header' | 'footer' | ''）。
  //
  // 判据取**本页文档的 settings.structure**：编译期展开页眉页脚用的就是这一份绑定
  //（主题绑定在保存时合入本字段）。不按块的 kind 判 ——「kind=header 的块」完全可以
  // 没挂在站点结构上，那时把它插进页面是合法的。
  slotRoleOf(blockID) {
    if (!blockID) return "";
    var st = this.doc.settings.structure || {};
    var slots = st.slots || {};
    if (st.headerBlockId === blockID || slots.header === blockID) return "header";
    if (st.footerBlockId === blockID || slots.footer === blockID) return "footer";
    return "";
  },
  // globalRefItem 全局块的插入描述（引用节点只带 blockId）。
  globalRefItem(b) {
    return { type: "core.globalref", label: b.name, hint: "全局块", props: { blockId: b.id } };
  },
  // insertBlockClone 「插入-复制」动作：由宿主取独立 AST（全部节点已重生成 ID），
  // 复用 insertPreset 顶级平铺插入。
  // 之后与源块互不影响；源块修改不传播（template 语义）。
  insertBlockClone(b) {
    var self = this;
    this.cloneBlock(b).then(function(nodes) {
      if (!Array.isArray(nodes) || !nodes.length) return;
      self.insertPreset({ document: nodes });
      self.showEdit();
    }).catch(function(err) {
      console.warn("复制块失败", err);
    });
  },
  // resolveDropItem 拖入落点解析：全局块按 DataTransfer 里的块 ID 匹配。
  resolveDropItem(type, dataTransfer) {
    var self = this;
    if (type === "core.globalref") {
      var bid = dataTransfer.getData("application/x-wb-block");
      return this.blocks().filter(function(b) {
        return b.id === bid;
      }).map(function(b) {
        return self.globalRefItem(b);
      })[0];
    }
    return paletteItems.filter(function(entry) {
      return entry.type === type;
    })[0];
  },
  // makeIdAllocator 生成一批插入节点的 ID 分配器：本批内不重复，
  // 也不与当前文档已有 ID 冲突。newId 只查文档，批量生成（父节点 +
  // 默认子节点）时同 base 会撞车，故由分配器统一记账。
  makeIdAllocator() {
    var used = {};
    var self = this;
    return function(base) {
      var prefix = String(base || "node").split("-")[0] || "node";
      var n = 1;
      while (used[prefix + "-" + n] || self.findNode(prefix + "-" + n)) n++;
      used[prefix + "-" + n] = true;
      return prefix + "-" + n;
    };
  },
  // insertComponent 插入单个组件库条目。
  // 节点构造统一走 palette.js 的 buildInsertNode（插入时不留空壳）：
  //   A 类结构型（tabs/accordion/slider/marquee）自动带默认子节点；
  //   B 类数组型（faq/form/gallery）自动补一条默认项；
  //   C 类必需标量（标题文本 / 图片地址 / 容器语义标签…）缺失时兜底。
  // 于是「从组件库拖入或点击插入」的节点天然满足 Go 侧最小校验。
  insertComponent(item, targetID, placement) {
    if (!item) return;
    var unavailable = paletteUnavailableReason(item, meta);
    if (unavailable) {
      this.setNotice(unavailable);
      return;
    }
    var slotRole = this.slotRoleOf(item.props && item.props.blockId);
    if (slotRole) {
      this.setNotice("「" + item.label + "」已是本站" + (slotRole === "header" ? "页眉" : "页脚") + "：点画布上的页眉 / 页脚区域即可进入编辑，不要再往页面里插一份。");
      return;
    }
    var node = buildInsertNode(item, this.makeIdAllocator());
    if (!node) return;
    var inserted = node;
    if (placement === void 0) {
      var chosen = this.insertPlacement || "root";
      if (chosen === "root") {
        targetID = null;
        placement = "after";
      } else {
        targetID = this.selectedId;
        placement = chosen;
      }
    }
    var targetLocation = targetID ? this.findLocation(targetID) : null;
    var target = targetLocation && targetLocation.node;
    var insideTarget = placement === "inside" && this.isInsideTarget(target);
    var prevSibling = null;
    if (insideTarget && this.maxDepth(target) + this.maxDepth(node) > MAX_NEST_DEPTH) {
      console.warn("嵌套层级超出限制（" + MAX_NEST_DEPTH + " 层），已取消插入");
      return;
    }
    this.snapshot();
    if (insideTarget) {
      target.children = target.children || [];
      var insideAt = target.children.length;
      target.children.push(node);
      this.syncAlignFromChildren(target, { op: "insert", index: insideAt });
    } else if (targetLocation) {
      var sibAt = targetLocation.index + (placement === "before" ? 0 : 1);
      targetLocation.siblings.splice(sibAt, 0, node);
      if (targetLocation.parent) this.syncAlignFromChildren(targetLocation.parent, { op: "insert", index: sibAt });
    } else {
      prevSibling = this.doc.root.length ? this.doc.root[this.doc.root.length - 1] : null;
      this.doc.root.push(node);
    }
    this.selectedId = node.id;
    this.tab = initialInspectorTabOf(node.type);
    this.renderTree();
    this.syncInspector();
    this.refreshCanvas();
    this.renderUI();
    if (prevSibling) {
      var previous = prevSibling;
      var previousAdvanced = previous.props && previous.props.advanced || {};
      var rawPosition = previousAdvanced.position;
      var previousPosition = typeof rawPosition === "string" ? rawPosition : rawPosition?.[this.device] || rawPosition?.desktop || "";
      if (previousPosition === "absolute" || previousPosition === "fixed") {
        var self = this;
        var previousId = previous.id;
        var attempts = 0;
        var align = function() {
          attempts++;
          var frame = document.getElementById("wb-canvas");
          var canvasDoc = frame && frame.contentDocument;
          var el = canvasDoc && canvasDoc.querySelector('[data-sky-id="' + inserted.id + '"]');
          var previousEl = canvasDoc && canvasDoc.querySelector('[data-sky-id="' + previousId + '"]');
          if ((!el || !previousEl) && attempts < 10) {
            window.setTimeout(align, 100);
            return;
          }
          if (!frame || !el || !previousEl || !el.isConnected) return;
          if (el.getBoundingClientRect().top >= previousEl.getBoundingClientRect().bottom - 1) return;
          var top = previousEl.getBoundingClientRect().bottom + (frame.contentWindow && frame.contentWindow.scrollY || 0) + 16;
          inserted.props = inserted.props || {};
          var advanced = inserted.props.advanced || {};
          inserted.props.advanced = advanced;
          var position = typeof advanced.position === "object" && advanced.position ? advanced.position : {};
          position[self.device] = "absolute";
          advanced.position = position;
          var offsetYDir = typeof advanced.offsetYDir === "object" && advanced.offsetYDir ? advanced.offsetYDir : {};
          offsetYDir[self.device] = "top";
          advanced.offsetYDir = offsetYDir;
          var offsetY = typeof advanced.offsetY === "object" && advanced.offsetY ? advanced.offsetY : {};
          offsetY[self.device] = Math.round(top) + "px";
          advanced.offsetY = offsetY;
          self.saveState = "dirty";
          self.refreshCanvas();
          self.renderUI();
        };
        window.setTimeout(align, 100);
      }
    }
  },
  // insertPreset 一键插入区块预设（docs/06 §5.2）：
  // 预设是整段 AST 数组（非单组件 type+props），深拷贝后递归重写所有
  // 节点 ID（保留 props/结构，仅重写 ID 保证唯一），再顶级平铺进 root。
  // 与 insertComponent 互补：insertComponent 插入单个 paletteItem，本方法插入整段。
  insertPreset(preset) {
    if (!preset) return;
    if ("presetKey" in preset) {
      this.openBusinessPreset(preset);
      return;
    }
    var nodes = preset.document;
    if (!Array.isArray(nodes) || !nodes.length) return;
    this.snapshot();
    nodes = clone(nodes);
    var self = this;
    this.prepareInsertedNodes(nodes);
    for (var i = 0; i < nodes.length; i++) this.doc.root.push(nodes[i]);
    this.selectedId = nodes[0] && nodes[0].id || "";
    this.renderTree();
    this.syncInspector();
    this.refreshCanvas();
    this.renderUI();
  },
  // ---------------- 画布联动 ----------------
  // refreshCanvas 调度版：250ms 防抖合并。连续 AST 变更（拖拽/滑块/连续
  // 字段提交）只触发一次 iframe 提交，最后一次以最新 doc 为准；
  // 结构性/需要立即反馈的场景（保存成功、历史回放）用 flushCanvas 强制提交。
  refreshCanvas() {
    var self = this;
    if (!document.getElementById("wb-canvas")) return;
    this._patchSeq = (this._patchSeq || 0) + 1;
    if (this._canvasTimer) return;
    this._canvasTimer = setTimeout(function() {
      self._canvasTimer = null;
      self.submitCanvas();
    }, 250);
  },
  // flushCanvas 立即提交当前画布（清掉未决的防抖定时器）。
  flushCanvas() {
    if (this._canvasTimer) {
      clearTimeout(this._canvasTimer);
      this._canvasTimer = null;
    }
    this.submitCanvas();
  },
  // submitCanvas 实际提交：整文档 JSON → /editor/preview 重载 iframe。
  submitCanvas() {
    cancelGeometry(this);
    var frame = document.getElementById("wb-canvas");
    if (!frame) return;
    frame.dataset.canvasLoading = "true";
    delete frame.dataset.geometryDocument;
    this._geometryPendingPatch = void 0;
    this._patchSeq = (this._patchSeq || 0) + 1;
    canvasHost().submitPreview(this, frame);
  },
  // fetchCanvasHTML 拉取整页预览 HTML（不重载 iframe），供局部刷新提取节点片段。
  fetchCanvasHTML() {
    return canvasHost().fetchPreview(this);
  },
  // patchCanvas 局部刷新：把目标节点的新 DOM 与整页 CSS 送进 iframe 替换，
  // 不重载 iframe（滚动位置/输入焦点保持）；失败或无节点上下文回退整页刷新。
  patchCanvas(nodeId) {
    var self = this;
    var frameEl = document.getElementById("wb-canvas");
    if (!nodeId || !frameEl || !frameEl.contentWindow) {
      this.refreshCanvas();
      return;
    }
    var frame = frameEl;
    var frameWindow = frame.contentWindow;
    var seq = this._patchSeq = (this._patchSeq || 0) + 1;
    self._geometryPendingPatch = seq;
    this.fetchCanvasHTML().then(function(html) {
      if (self._geometryPendingPatch === seq) self._geometryPendingPatch = void 0;
      if (self._patchSeq !== seq) return;
      var doc = new DOMParser().parseFromString(html, "text/html");
      var fresh = doc.querySelector(".sky-c-" + nodeId);
      if (!fresh) {
        self.refreshCanvas();
        return;
      }
      var currentDoc = frame.contentDocument;
      if (!currentDoc || !currentDoc.querySelector(".sky-c-" + nodeId)) {
        self.refreshCanvas();
        return;
      }
      var styleEl = doc.querySelector("style");
      frameWindow.postMessage({
        type: "wb-patch",
        id: nodeId,
        html: fresh.outerHTML,
        css: styleEl ? styleEl.textContent : null
      }, location.origin);
    }).catch(function() {
      if (self._geometryPendingPatch === seq) self._geometryPendingPatch = void 0;
      if (self._patchSeq === seq) self.refreshCanvas();
    });
  },
  bindCanvasDrop() {
    var frame = document.getElementById("wb-canvas");
    var doc = frame && frame.contentDocument;
    if (!doc || doc.__wbDropBound) return;
    doc.__wbDropBound = true;
    installGeometry(this, frame);
    var frameDoc = doc;
    var self = this;
    function clearDropMarks(scope) {
      (scope || frameDoc).querySelectorAll(".wb-drop-before,.wb-drop-after,.wb-drop-inside").forEach(function(el) {
        el.classList.remove("wb-drop-before", "wb-drop-after", "wb-drop-inside");
      });
    }
    doc.addEventListener("dragover", function(event) {
      if (self.immersive) return;
      event.preventDefault();
      var overTarget = event.target;
      if (overTarget && overTarget.closest && overTarget.closest("[data-sky-slot]")) {
        clearDropMarks();
        return;
      }
      var target = overTarget && overTarget.closest && overTarget.closest("[data-sky-id]");
      clearDropMarks();
      if (!target) return;
      var bounds = target.getBoundingClientRect();
      var offset = event.clientY - bounds.top;
      var isContainer = target.getAttribute("data-sky-id") && (self.findNode(target.getAttribute("data-sky-id")) || {}).type === "core.container";
      var placement = isContainer && offset > bounds.height * 0.25 && offset < bounds.height * 0.75 ? "inside" : offset < bounds.height / 2 ? "before" : "after";
      target.classList.add("wb-drop-" + placement);
    });
    doc.addEventListener("dragleave", function(event) {
      if (!event.relatedTarget) clearDropMarks();
    });
    doc.addEventListener("drop", function(event) {
      if (self.immersive) return;
      event.preventDefault();
      clearDropMarks();
      var dropTarget = event.target;
      var inSlot = dropTarget && dropTarget.closest && dropTarget.closest("[data-sky-slot]");
      var target = inSlot ? null : dropTarget && dropTarget.closest && dropTarget.closest("[data-sky-id]");
      var targetID = target && target.getAttribute("data-sky-id");
      var presetID = event.dataTransfer.getData("application/x-wb-preset");
      if (presetID) {
        var preset = self.presetList().filter(function(x) {
          return self.presetIdentity(x) === presetID;
        })[0];
        if (preset) self.insertPreset(preset);
        return;
      }
      var type = event.dataTransfer.getData("application/x-wb-component");
      if (!type) return;
      var item = self.resolveDropItem(type, event.dataTransfer);
      if (!item) return;
      if (targetID) {
        var targetNode = self.findNode(targetID);
        var isContainer = targetNode && targetNode.type === "core.container";
        var bounds = target.getBoundingClientRect();
        var offset = event.clientY - bounds.top;
        var placement = isContainer && offset > bounds.height * 0.25 && offset < bounds.height * 0.75 ? "inside" : offset < bounds.height / 2 ? "before" : "after";
        self.insertComponent(item, targetID, placement);
      } else {
        self.insertComponent(item);
      }
    });
  },
  highlightInCanvas(id) {
    var frame = document.getElementById("wb-canvas");
    var win = frame && frame.contentWindow;
    if (!win || !win.document) return;
    win.postMessage({ type: "wb-mark-selected", id }, window.location.origin);
  },
  // scrollCanvasToNode 把不在当前画布视口内的目标节点滚入可见区域。
  //
  // 画布真实纵向/横向滚动容器是 iframe#wb-canvas 的 contentWindow（外层 .wb-canvas-frame
  // 高度恒为 100%）。直接在 iframe 内元素上调 scrollIntoView 会按 CSSOM 规范递归滚动
  // 宿主窗口与外层舞台；这里只在 iframe 视口内计算并调用 win.scrollTo：
  //   1. 已完整处于视口内（或超高容器已占据当前视口）→ 不滚动，保持画面稳定；
  //   2. 普通高度节点越出视口 → 滚至视口居中，留足选中框与底部「+ 插入组件」浮标空间；
  //   3. 超高容器完全/几乎在屏外 → 对齐容器顶部并留呼吸边距。
  scrollCanvasToNode(id) {
    if (!id) return;
    var frame = document.getElementById("wb-canvas");
    if (!frame || frame.dataset && frame.dataset.canvasLoading === "true") return;
    try {
      var win = frame.contentWindow;
      var doc = frame.contentDocument || win && win.document;
      if (!win || !doc) return;
      var el = doc.querySelector('[data-sky-id="' + id + '"]') || doc.querySelector(".sky-c-" + id);
      if (!el || typeof el.getBoundingClientRect !== "function") return;
      if (typeof win.getComputedStyle === "function" && win.getComputedStyle(el).position === "fixed") return;
      var rect = el.getBoundingClientRect();
      if (rect.width <= 0 && rect.height <= 0) return;
      var docEl = doc.documentElement;
      var viewportH = docEl && docEl.clientHeight || win.innerHeight || 0;
      var viewportW = docEl && docEl.clientWidth || win.innerWidth || 0;
      if (viewportH <= 0) return;
      var scrollY = Number.isFinite(win.scrollY) ? win.scrollY : docEl && docEl.scrollTop || 0;
      var scrollX = Number.isFinite(win.scrollX) ? win.scrollX : docEl && docEl.scrollLeft || 0;
      var marginY = Math.min(24, Math.floor(viewportH * 0.1));
      var nextTop = scrollY;
      if (rect.height >= viewportH - marginY * 2) {
        if (rect.bottom <= marginY || rect.top >= viewportH - marginY) {
          nextTop = Math.max(0, Math.round(scrollY + rect.top - marginY));
        }
      } else if (rect.top < 0 || rect.bottom > viewportH) {
        nextTop = Math.max(0, Math.round(scrollY + rect.top - (viewportH - rect.height) / 2));
      }
      var nextLeft = scrollX;
      if (viewportW > 0) {
        var marginX = Math.min(24, Math.floor(viewportW * 0.1));
        if (rect.width >= viewportW - marginX * 2) {
          if (rect.right <= marginX || rect.left >= viewportW - marginX) {
            nextLeft = Math.max(0, Math.round(scrollX + rect.left - marginX));
          }
        } else if (rect.left < 0 || rect.right > viewportW) {
          nextLeft = Math.max(0, Math.round(scrollX + rect.left - (viewportW - rect.width) / 2));
        }
      }
      if (nextTop === scrollY && nextLeft === scrollX) return;
      var reduced = typeof win.matchMedia === "function" && win.matchMedia("(prefers-reduced-motion: reduce)").matches || typeof window !== "undefined" && typeof window.matchMedia === "function" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
      var behavior = reduced ? "auto" : "smooth";
      if (typeof win.scrollTo === "function") {
        win.scrollTo({ top: nextTop, left: nextLeft, behavior });
      } else if (docEl) {
        docEl.scrollTop = nextTop;
        docEl.scrollLeft = nextLeft;
      }
    } catch {
    }
  },
  // 让画布把选中元素的动效重播一遍。
  // 入场动画绑了 animation-timeline: view() 之后进度只由滚动位置决定：元素在画布里
  // 一进视口就落在末帧，作者切换「动效」页签时看到的永远是播完的静态结果。
  replayCanvasMotion() {
    var frame = document.getElementById("wb-canvas");
    var win = frame && frame.contentWindow;
    if (!win) return;
    win.postMessage({ type: "wb-replay-anim" }, window.location.origin);
  },
  // ---------------- 剪贴板 ----------------
  newId(base) {
    var prefix = base.split("-")[0] || "node";
    var n = 1;
    while (this.findNode(prefix + "-" + n)) n++;
    return prefix + "-" + n;
  },
  prepareInsertedNodes(nodes) {
    var allocate = this.makeIdAllocator();
    var anchors = {};
    var used = /* @__PURE__ */ new Set();
    const reserve = (list) => list.forEach((node) => {
      used.add(node.id);
      if (node.type === "core.heading" && node.props?.anchorId) used.add(String(node.props.anchorId));
      reserve(node.children || []);
    });
    reserve(this.doc.root);
    var instanceIds = {};
    (function assign(list) {
      list.forEach(function(node) {
        var previousId = node.id;
        do {
          node.id = allocate(previousId || "node");
        } while (used.has(node.id));
        if (previousId) instanceIds[previousId] = node.id;
        used.add(node.id);
        assign(node.children || []);
      });
    })(nodes);
    (function reanchor(list) {
      list.forEach(function(node) {
        if (node.type === "core.heading" && node.props?.anchorId) {
          var previous = String(node.props.anchorId);
          var base = ("heading-" + node.id).slice(0, 64), anchor = base, suffix = 2;
          while (used.has(anchor)) {
            const end = "-" + suffix++;
            anchor = base.slice(0, 64 - end.length) + end;
          }
          node.props.anchorId = anchor;
          used.add(anchor);
          anchors[previous] = anchor;
        }
        reanchor(node.children || []);
      });
    })(nodes);
    (function link(list) {
      list.forEach(function(node) {
        if (node.type === "core.button" && node.props && node.props.action === "anchor" && anchors[node.props.value]) node.props.value = anchors[node.props.value];
        Object.keys(node.actions || {}).forEach(function(key) {
          var target = node.actions[key];
          if (target.kind === "instance" && target.nodeId && instanceIds[target.nodeId]) target.nodeId = instanceIds[target.nodeId];
        });
        link(node.children || []);
      });
    })(nodes);
  },
  deepCopyStripMeta(node) {
    var copy = clone(node);
    copy.locked = false;
    copy.hidden = false;
    (function strip(list) {
      (list || []).forEach(function(c) {
        c.locked = false;
        c.hidden = false;
        strip(c.children);
      });
    })(copy.children);
    return copy;
  },
  copyNode() {
    var node = this.findNode(this.selectedId);
    if (!node) return;
    this.clipboard = { mode: "copy", node: clone(node) };
    this.copyStyle();
  },
  cutNode() {
    var node = this.findNode(this.selectedId);
    if (!node) return;
    this.copyNode();
    this.clipboard.mode = "cut";
  },
  pasteInto(parentId) {
    if (!this.clipboard) return;
    this.snapshot();
    var node = this.deepCopyStripMeta(this.clipboard.node);
    this.prepareInsertedNodes([node]);
    if (parentId) {
      var parent = this.findNode(parentId);
      if (!parent) {
        this.doc.root.push(node);
      } else {
        parent.children = parent.children || [];
        var pasteAt = parent.children.length;
        parent.children.push(node);
        this.syncAlignFromChildren(parent, { op: "insert", index: pasteAt });
      }
    } else {
      this.doc.root.push(node);
    }
    if (this.clipboard.mode === "cut") {
      this.removeById(this.clipboard.node.id);
      this.clipboard = null;
    }
    this.renderTree();
    this.refreshCanvas();
  },
  // pasteAfter 把剪贴板内容粘贴为目标节点之后的兄弟（对标 Elementor 粘贴语义）。
  pasteAfter(nodeId) {
    if (!this.clipboard) return;
    this.snapshot();
    var node = this.deepCopyStripMeta(this.clipboard.node);
    this.prepareInsertedNodes([node]);
    var loc = this.findLocation(nodeId);
    if (!loc) return;
    var afterAt = loc.index + 1;
    loc.siblings.splice(afterAt, 0, node);
    if (loc.parent) this.syncAlignFromChildren(loc.parent, { op: "insert", index: afterAt });
    if (this.clipboard.mode === "cut") {
      this.removeById(this.clipboard.node.id);
      this.clipboard = null;
    }
    this.selectedId = node.id;
    this.renderTree();
    this.syncInspector();
    this.refreshCanvas();
    this.renderUI();
  },
  copyStyle() {
    var node = this.findNode(this.selectedId);
    if (!node) return;
    this.styleClipboard = { type: node.type, props: clone(node.props || {}) };
    this.setNotice("样式已复制");
  },
  pasteStyle() {
    var node = this.findNode(this.selectedId);
    var styleClipboard = this.styleClipboard;
    if (!node || !styleClipboard) {
      this.setNotice("请先复制一个元素的样式");
      return;
    }
    if (node.locked) {
      this.setNotice("元素已锁定，先解锁再套用样式");
      return;
    }
    var paths = node.type === "core.container" ? ["layout", "box", "visual", "position", "styleEx", "interaction"] : ["advanced", "typography"];
    if (styleClipboard.type === node.type) {
      (componentSchemas[node.type] || []).forEach(function(control) {
        if (control.section && control.section !== "content" && control.key !== "anchorId") paths.push(control.key);
      });
    } else {
      paths = paths.filter(function(path) {
        return path === "advanced" || path === "typography";
      });
    }
    this.snapshot();
    var props = node.props || (node.props = {});
    paths.forEach(function(path) {
      var parts = path.split(".");
      var value = parts.reduce(function(object, key) {
        return object == null ? void 0 : object[key];
      }, styleClipboard.props);
      if (value === void 0) return;
      value = clone(value);
      var target = props;
      parts.slice(0, -1).forEach(function(key) {
        target = target[key] = target[key] || {};
      });
      target[parts[parts.length - 1]] = clone(value);
    });
    this.renderTree();
    this.refreshCanvas();
    this.syncInspector();
    this.renderUI();
  },
  duplicate() {
    var node = this.findNode(this.selectedId);
    if (!node) return;
    var backupClip = this.clipboard;
    this.clipboard = { mode: "copy", node: clone(node) };
    this.pasteAfter(node.id);
    this.clipboard = backupClip;
    this.showEdit();
  },
  deleteSelected() {
    if (!this.selectedId) return;
    var target = this.findNode(this.selectedId);
    if (target && target.locked) {
      this.setNotice("元素已锁定，先解锁再删除");
      return;
    }
    this.snapshot();
    this.removeById(this.selectedId);
    this.selectedId = "";
    this.invalidateInspector();
    this.renderTree();
    this.refreshCanvas();
    this.syncInspector();
    this.renderUI();
    this.showLibrary();
  }
};
export {
  canvasMethods
};
