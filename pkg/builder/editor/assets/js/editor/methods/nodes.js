// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
import { cancelGeometry, refreshGeometry } from "../geometry-canvas.js";
import {
  alignKeyOf,
  alignIsPlain,
  alignFromChildren,
  MAX_NEST_DEPTH
} from "../core.js";
const nodesMethods = {
  // ---------------- 节点查找 ----------------
  walk(list, fn, parent) {
    for (var i = 0; i < list.length; i++) {
      if (fn(list[i], parent ?? null, list, i) === false) return false;
      var children = list[i].children;
      if (children && !this.walk(children, fn, list[i])) return false;
    }
    return true;
  },
  findNode(id) {
    var found = null;
    this.walk(this.doc.root, function(n) {
      if (n.id === id) {
        found = n;
        return false;
      }
    });
    return found;
  },
  findParent(id) {
    var found = null;
    this.walk(this.doc.root, function(n, p) {
      if ((n.children || []).some(function(c) {
        return c.id === id;
      })) {
        found = n;
        return false;
      }
    });
    return found;
  },
  findLocation(id) {
    var location = null;
    this.walk(this.doc.root, function(n, p, siblings, idx) {
      if (n.id === id) {
        location = { node: n, parent: p, parentId: p ? p.id : "", siblings, index: idx };
        return false;
      }
    });
    return location;
  },
  // isInsideTarget 落点「插入到内部」的合法目标：布局容器，以及结构型组件
  // （tabs/accordion —— 拖入其内部即新增一个面板 / 折叠项，props 数组同步补一条）。
  // 条目只是 props 数组的原子组件（开关组、筛选标签……）不能作为容器：
  // 选中它时再点组件库应落在它之后，插进去会得到「原子组件带子节点」的编译错误。
  isInsideTarget(node) {
    if (!node) return false;
    return node.type === "core.container" || !!alignKeyOf(node.type) && !alignIsPlain(node.type);
  },
  // syncAlignFromChildren 画布方向对齐的落地入口：children 已变更 → props 数组跟随。
  // 走 palette.js 的纯函数 alignFromChildren（浏览器与契约测试同一份实现）：
  // 只有能安全定位（变更前数量一致）时才写 props，脏数据返回 false 保持原样。
  syncAlignFromChildren(parent, action) {
    if (!parent) return false;
    var key = alignKeyOf(parent.type);
    if (!key) return false;
    var props = parent.props || (parent.props = {});
    var next = alignFromChildren(parent.type, props[key], parent.children, action);
    if (!next) return false;
    props[next.key] = next.list;
    return true;
  },
  // removeById 画布删除的唯一入口：先把父级（结构型组件）的内容数组同步删掉
  // 对应条目，再摘除节点 —— 删除页签面板 / 折叠项不再留下「标签数 ≠ 面板数」。
  // 顺序：先删 children 再对齐，alignFromChildren 才能看到「变更后」的子节点数。
  removeById(id) {
    var location = this.findLocation(id);
    if (!location) return null;
    var parent = location.parent, index = location.index;
    location.siblings.splice(location.index, 1);
    if (parent) this.syncAlignFromChildren(parent, { op: "remove", index });
    return location;
  },
  containsNode(node, id) {
    if (!node) return false;
    if (node.id === id) return true;
    var self = this;
    return (node.children || []).some(function(child) {
      return self.containsNode(child, id);
    });
  },
  // maxDepth 统计某节点子树最大深度（叶子=1，含自身），用于限制容器嵌套层级。
  maxDepth(node) {
    if (!node || !(node.children && node.children.length)) return 1;
    var self = this, max = 0;
    node.children.forEach(function(c) {
      var d = self.maxDepth(c);
      if (d > max) max = d;
    });
    return 1 + max;
  },
  moveNode(sourceID, targetID, placement) {
    if (!sourceID || !targetID || sourceID === targetID) return;
    var source = this.findLocation(sourceID);
    var targetLocation = this.findLocation(targetID);
    if (!source || !targetLocation || this.containsNode(source.node, targetID)) return;
    if (source.node.locked) return;
    var insideTarget = placement === "inside" && this.isInsideTarget(targetLocation.node);
    if (insideTarget && this.maxDepth(targetLocation.node) + this.maxDepth(source.node) > MAX_NEST_DEPTH) {
      console.warn("嵌套层级超出限制（" + MAX_NEST_DEPTH + " 层），已取消拖放");
      return;
    }
    this.snapshot();
    var sourceParent = source.parent, sourceIndex = source.index;
    source.siblings.splice(source.index, 1);
    if (insideTarget) {
      var dest = targetLocation.node;
      dest.children = dest.children || [];
      var at = dest.children.length;
      dest.children.push(source.node);
      if (sourceParent === dest) {
        this.syncAlignFromChildren(dest, { op: "move", index: sourceIndex, to: at });
      } else {
        this.syncAlignFromChildren(dest, { op: "insert", index: at });
        if (sourceParent) this.syncAlignFromChildren(sourceParent, { op: "remove", index: sourceIndex });
      }
    } else {
      targetLocation = this.findLocation(targetID);
      var index = targetLocation.index + (placement === "before" ? 0 : 1);
      targetLocation.siblings.splice(index, 0, source.node);
      if (sourceParent && targetLocation.parent === sourceParent) {
        this.syncAlignFromChildren(sourceParent, { op: "move", index: sourceIndex, to: index });
      } else {
        if (sourceParent) this.syncAlignFromChildren(sourceParent, { op: "remove", index: sourceIndex });
        if (targetLocation.parent) this.syncAlignFromChildren(targetLocation.parent, { op: "insert", index });
      }
    }
    var movedAdvanced = source.node.props && source.node.props.advanced;
    if (movedAdvanced) {
      var movedDevice = this.device;
      var advancedMap = movedAdvanced;
      ["position", "offsetXDir", "offsetX", "offsetYDir", "offsetY"].forEach(function(key) {
        var value = advancedMap[key];
        if (typeof value === "string") {
          if (value) advancedMap[key] = "";
        } else if (value && typeof value === "object") {
          var map = value;
          if (map[movedDevice] !== void 0) map[movedDevice] = "";
        }
      });
    }
    this.selectedId = sourceID;
    this.renderTree();
    this.syncInspector();
    this.refreshCanvas();
    this.renderUI();
  },
  // ---------------- 结构树右键菜单（对标 Elementor） ----------------
  // 复制/粘贴/剪切复用既有剪贴板（copyNode/pasteInto 支持子树深拷贝与 ID 重写）。
  // showNodeMenu 渲染右键菜单（单例浮层，点击别处关闭）。
  showNodeMenu(x, y, node) {
    var self = this;
    var old = document.getElementById("wb-context-menu");
    if (old) old.remove();
    var isContainer = node.type === "core.container";
    var items = [
      { label: "编辑", action: function() {
        self.select(node.id);
        self.showPanel("edit");
      } },
      { label: "复制", action: function() {
        self.selectedId = node.id;
        self.copyNode();
      } },
      { label: "剪切", action: function() {
        self.selectedId = node.id;
        self.cutNode();
      } },
      { label: "粘贴到内部", enabled: !!self.clipboard && isContainer, action: function() {
        self.pasteInto(node.id);
      } },
      { label: "粘贴到下方", enabled: !!self.clipboard, action: function() {
        self.pasteAfter(node.id);
      } },
      { label: isContainer ? "在内部插入组件" : "在下方插入组件", action: function() {
        self.pendingInsertTarget = { id: node.id, placement: isContainer ? "inside" : "after" };
        self.showPanel("library");
      } },
      { label: "删除", danger: true, action: function() {
        self.selectedId = node.id;
        self.deleteSelected();
      } }
    ];
    var menu = document.createElement("div");
    menu.id = "wb-context-menu";
    menu.className = "wb-context-menu";
    items.forEach(function(item) {
      var b = document.createElement("button");
      b.type = "button";
      b.textContent = item.label;
      if (item.danger) b.classList.add("is-danger");
      if (item.enabled === false) {
        b.disabled = true;
      } else b.addEventListener("click", function() {
        menu.remove();
        item.action();
      });
      menu.appendChild(b);
    });
    document.body.appendChild(menu);
    var rect = menu.getBoundingClientRect();
    menu.style.left = Math.min(x, window.innerWidth - rect.width - 8) + "px";
    menu.style.top = Math.min(y, window.innerHeight - rect.height - 8) + "px";
    setTimeout(function() {
      document.addEventListener("click", function closer() {
        menu.remove();
        document.removeEventListener("click", closer);
      });
      document.addEventListener("contextmenu", function closer2(ev) {
        if (!menu.contains(ev.target)) {
          menu.remove();
          document.removeEventListener("contextmenu", closer2);
        }
      });
    }, 0);
  },
  // 同层上移/下移（dir: -1 上移, 1 下移）。
  moveNodeOrder(id, dir) {
    var loc = this.findLocation(id);
    if (!loc || loc.node.locked) return;
    var target = loc.index + dir;
    if (target < 0 || target >= loc.siblings.length) return;
    this.snapshot();
    loc.siblings.splice(loc.index, 1);
    loc.siblings.splice(target, 0, loc.node);
    if (loc.parent) this.syncAlignFromChildren(loc.parent, { op: "move", index: loc.index, to: target });
    this.renderTree();
    this.refreshCanvas();
    this.renderUI();
  },
  // ---------------- 选择与联动 ----------------
  // 锁定的节点仍可选中：否则「锁定元素」按钮把节点锁死后再也进不了面板，
  // 连解锁都点不到，成了单向死路。只读由各写入入口拦截：
  // 画布点选/拖动由编辑器桥接按 data-wb-locked 拦，节点操作条按 locked 置灰。
  select(id, options) {
    cancelGeometry(this);
    var node = this.findNode(id);
    if (!node) return;
    this.selectedSlot = null;
    this.selectedId = id;
    refreshGeometry(this);
    this.highlightInCanvas(id);
    if ((!options || options.scroll !== false) && typeof this.scrollCanvasToNode === "function") {
      this.scrollCanvasToNode(id);
    }
    this.syncInspector();
    this.markTreeSelection();
    this.showEdit();
  },
  // selectSlotFrame 选中结构槽位（页眉 / 页脚）。
  //
  // 槽位是编译期注入的只读边界，页面文档里没有它的节点：所以这里不设 selectedId，
  // 只记录 selectedSlot —— 面板据此渲染「这是站点结构的一部分 + 去编辑那个全局块」，
  // 而不是把页眉当成一个可删除、可拖动的本页元素（那正是「文档里也留一份页眉、
  // 于是出现两个页眉」的入口）。
  selectSlotFrame(frame) {
    if (!frame || !frame.slot) return;
    this.selectedId = "";
    this.selectedSlot = {
      slot: String(frame.slot),
      ref: frame.ref ? String(frame.ref) : "",
      refKind: frame.refKind ? String(frame.refKind) : "block",
      nodeId: frame.id ? String(frame.id) : "",
      // 降级占位（块拿不到 / 空块）没有可编辑的目标，面板只做说明。
      degradable: !!frame.degrade
    };
    this.highlightInCanvas(this.selectedSlot.nodeId);
    this.markTreeSelection();
    this.showEdit();
  }
};
export {
  nodesMethods
};
