import { synchronizeNavPanels } from "../nav-panels.js";
import { moveSelection } from '../selection-edit.js';
import { cancelGeometry, refreshGeometry, installGeometry } from '../geometry-canvas.js';
// editor/methods/nodes.js — 节点查找 / 右键菜单 / 选择联动（docs/09 §3 拆分）。
// 方法以 `this` 互调，由 index.js 用 Object.assign 合并为同一个 workbench 实例。
import {
    alignKeyOf, alignIsPlain, alignFromChildren,
} from '../core.js';
import { wbText } from '../i18n.js';
import { reclaimColumns } from '../layout-edit.js';
import { locate } from '../geometry-transaction.js';
import { gridOf, gridChoice, gridPicker, layoutLabels } from '../grid-layout.js';
import { MAX_NEST_DEPTH } from '../geometry.js';
import type { EditorInstance, DropPlacement, NodeLocation, SelectOptions } from '../instance.ts';
import type { ComponentNode } from '../contracts.ts';

/** 树遍历回调：叶子需要兄弟数组与下标来定位。 */
type WalkCallback = (node: ComponentNode, parent: ComponentNode | null, siblings: ComponentNode[], index: number) => void | boolean;

/** 对齐动作（结构型组件的 children ↔ props 数组同步）。 */
interface AlignAction {
    op: 'insert' | 'remove' | 'move';
    index: number;
    to?: number;
}

/** 遍历时的筹集位置：NodeLocation 的 TS 镜像只声明了「父 + 下标」，
 *  但运行时 findLocation 还带 node / siblings（删除与移动都要用），
 *  因此本模块用更宽的形状实现，调用方按 NodeLocation 消费。 */
interface Located extends NodeLocation {
    node: ComponentNode;
    siblings: ComponentNode[];
}

/**
 * 本模块实现的成员相对实例接口更宽（walk 的回调多两个参数、
 * findLocation 带 node/siblings、syncAlignFromChildren 收结构化动作），
 * 用覆盖签名把实现与消费两侧都表达清楚：消费侧仍按 EditorInstance 的窄签名，
 * 实现侧按下列宽签名。
 */
/**
 * 本模块对实例方法的**宽实现**：实例接口里的签名更窄（例如 walk 返回 void），
 * 这里按实际返回值声明，构造成员后再与实例接口对上。
 *
 * 必须列全本模块的每个方法：漏列的方法不会从 EditorInstance 的 Omit 里剔除，
 * 于是 instance.ts 会认为「没人实现它」而报缺成员。
 */
type NodesOverrides = Pick<EditorInstance,
    'findNode' | 'findParent' | 'isInsideTarget' | 'containsNode'
    | 'maxDepth' | 'moveNode' | 'showNodeMenu' | 'moveNodeOrder'
    | 'normalizeSelection' | 'select' | 'selectMany' | 'exitMultiSelection'
    | 'selectSlotFrame'
> & {
    walk(list: ComponentNode[], fn: WalkCallback, parent?: ComponentNode | null): boolean;
    findLocation(id: string): Located | null;
    syncAlignFromChildren(parent: ComponentNode, action: AlignAction): boolean;
    removeById(id: string): Located | null;
};

/** 方法体里的 this：实例 + 本模块的宽签名。 */
type NodesThis = Omit<EditorInstance, keyof NodesOverrides> & NodesOverrides;

/** 右键菜单项：enabled 为 false 时显示为禁用态。 */
interface MenuItem {
    label: string;
    action?: () => void;
    enabled?: boolean;
    danger?: boolean;
}

/** 槽位选择帧：桥接层上报的槽位事实。 */
interface SlotFrame {
    slot?: unknown;
    ref?: unknown;
    refKind?: unknown;
    id?: unknown;
    degrade?: unknown;
}

/** 槽位运行态：页面里没有它的节点，只记录引用与可编辑目标。 */
interface SlotState {
    slot: string;
    ref: string;
    refKind: string;
    nodeId: string;
    degradable: boolean;
}

/** 恢复的实例运行态：selectedSlot 在运行时是槽位对象（接口里声明为 string | null），
 *  pendingInsertTarget 在运行时是 { id, placement }（接口里声明为 string | null）。 */
type SlotThis = Omit<NodesThis, 'selectedSlot' | 'pendingInsertTarget'> & {
    selectedSlot: SlotState | null;
    pendingInsertTarget: { id: string; placement: DropPlacement } | null;
};

export const nodesMethods = {
            // ---------------- 节点查找 ----------------
            walk(list: ComponentNode[], fn: WalkCallback, parent?: ComponentNode | null): boolean {
                for (var i = 0; i < list.length; i++) {
                    if (fn(list[i], parent ?? null, list, i) === false) return false;
                    var children = list[i].children;
                    if (children && !this.walk(children, fn, list[i])) return false;
                }
                return true;
            },
            findNode(id: string): ComponentNode | null {
                var found: ComponentNode | null = null;
                this.walk(this.doc.root, function (n) { if (n.id === id) { found = n; return false; } });
                return found;
            },
            findParent(id: string): ComponentNode | null {
                var found: ComponentNode | null = null;
                this.walk(this.doc.root, function (n, p) {
                    if ((n.children || []).some(function (c) { return c.id === id; })) { found = n; return false; }
                });
                return found;
            },
            findLocation(id: string): Located | null {
                var location: Located | null = null;
                this.walk(this.doc.root, function (n, p, siblings, idx) {
                    if (n.id === id) { location = { node: n, parent: p, parentId: p ? p.id : '', siblings: siblings, index: idx }; return false; }
                });
                return location;
            },
            // isInsideTarget 落点「插入到内部」的合法目标：布局容器，以及结构型组件
            // （tabs/accordion —— 拖入其内部即新增一个面板 / 折叠项，props 数组同步补一条）。
            // 条目只是 props 数组的原子组件（开关组、筛选标签……）不能作为容器：
            // 选中它时再点组件库应落在它之后，插进去会得到「原子组件带子节点」的编译错误。
            isInsideTarget(node: ComponentNode): boolean {
                if (!node) return false;
                if ([
                    'core.container', 'core.dialog', 'core.bottomsheet', 'core.slider',
                    'core.marquee', 'core.cardstack', 'core.slot', 'core.collectionLoop',
                    'core.tabs', 'core.accordion',
                ].includes(node.type)) return true;
                return !!alignKeyOf(node.type) && !alignIsPlain(node.type);
            },
            // syncAlignFromChildren 画布方向对齐的落地入口：children 已变更 → props 数组跟随。
            // 走 palette.js 的纯函数 alignFromChildren（浏览器与契约测试同一份实现）：
            // 只有能安全定位（变更前数量一致）时才写 props，脏数据返回 false 保持原样。
            syncAlignFromChildren(parent: ComponentNode, action: AlignAction): boolean {
                if (!parent) return false;
                if (parent.type === "core.nav") return synchronizeNavPanels(parent, action);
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
            removeById(id: string): Located | null {
                var location = this.findLocation(id);
                if (!location) return null;
                var parent = location.parent, index = location.index;
                location.siblings.splice(location.index, 1);
                if (parent) this.syncAlignFromChildren(parent, { op: 'remove', index: index });
                reclaimColumns(this.doc,parent,this.device);
                return location;
            },
            containsNode(node: ComponentNode, id: string): boolean {
                if (!node) return false;
                if (node.id === id) return true;
                var self = this;
                return (node.children || []).some(function (child) { return self.containsNode(child, id); });
            },
            // maxDepth 统计某节点子树最大深度（叶子=1，含自身），用于限制容器嵌套层级。
            maxDepth(node: ComponentNode): number {
                if (!node || !(node.children && node.children.length)) return 1;
                var self = this, max = 0;
                node.children.forEach(function (c) {
                    var d = self.maxDepth(c);
                    if (d > max) max = d;
                });
                return 1 + max;
            },
            moveNode(sourceID: string, targetID: string, placement: DropPlacement): void {
                if (!sourceID || !targetID || sourceID === targetID) return;
                var source = this.findLocation(sourceID);
                var targetLocation = this.findLocation(targetID);
                if (!source || !targetLocation || this.containsNode(source.node, targetID)) return;
                // 锁定的节点不能作为拖放源，也不能被写入子节点（拖进锁定容器或其后代）；
                // 但在未锁定父容器内把未锁定兄弟排到锁定节点之前/之后不改动锁定节点本身，应放行。
                var insideTarget = placement === 'inside' && this.isInsideTarget(targetLocation.node);
                var destParent = insideTarget ? targetLocation.node : targetLocation.parent;
                const destination = destParent ? locate(this.doc.root, destParent.id) : null;
                if (locate(this.doc.root, sourceID)?.locked || destination?.locked) { this.feedback?.reject('locked'); return; }
                // 目标父节点到根的层数加上移入子树高度。插到兄弟前后也可能越限。
                if ((destination?.depth || 0) + this.maxDepth(source.node) > MAX_NEST_DEPTH) {
                    this.feedback?.fail('layout', wbText('wbNestLimit', '嵌套层级过多，请将组件移到外层容器。'));
                    return;
                }
                this.feedback?.clear('layout');
                this.snapshot();
                // 源父节点与下标必须在摘除前记录：结构型源父要按这个下标删内容数组条目。
                var sourceParent = source.parent, sourceIndex = source.index;
                source.siblings.splice(source.index, 1);
                if (insideTarget) {
                    var dest = targetLocation.node;
                    dest.children = dest.children || [];
                    var at = dest.children.length; // 追加到末尾：新位置就是 children.length
                    dest.children.push(source.node);
                    if (sourceParent === dest) {
                        // 拖到自己内部 = 移到末尾：children 数量不变，按重排同步。
                        this.syncAlignFromChildren(dest, { op: 'move', index: sourceIndex, to: at });
                    } else {
                        // 跨父：目标父（结构型）多一条，源父（结构型）少一条。
                        this.syncAlignFromChildren(dest, { op: 'insert', index: at });
                        if (sourceParent) this.syncAlignFromChildren(sourceParent, { op: 'remove', index: sourceIndex });
                    }
                } else {
                    // 删除源节点后目标索引可能向前移动，重新定位保证顺序稳定。
                    // 重新定位的结果在本分支内必然存在（targetID 此前已解析成功），
                    // 非空断言收窄而不是再包一层分支，保持原调用顺序不变。
                    targetLocation = this.findLocation(targetID)!;
                    var index = targetLocation.index + (placement === 'before' ? 0 : 1);
                    targetLocation.siblings.splice(index, 0, source.node);
                    if (sourceParent && targetLocation.parent === sourceParent) {
                        // 同父重排：children 已换位，内容数组同步换位（标签顺序即面板顺序）。
                        this.syncAlignFromChildren(sourceParent, { op: 'move', index: sourceIndex, to: index });
                    } else {
                        if (sourceParent) this.syncAlignFromChildren(sourceParent, { op: 'remove', index: sourceIndex });
                        if (targetLocation.parent) this.syncAlignFromChildren(targetLocation.parent, { op: 'insert', index: index });
                    }
                }
                reclaimColumns(this.doc,sourceParent,this.device);
                // 手动排序后清掉当前端的绝对定位/偏移，让节点按新结构回到文档流；
                // 否则 AST 顺序变了，画布位置还停在旧偏移上。
                var movedAdvanced = (source.node.props && source.node.props.advanced) as Record<string, unknown> | undefined;
                if (movedAdvanced) {
                    var movedDevice = this.device;
                    var advancedMap = movedAdvanced;
                    ['position', 'offsetXDir', 'offsetX', 'offsetYDir', 'offsetY'].forEach(function (key) {
                        var value = advancedMap[key];
                        if (typeof value === 'string') {
                            if (value) advancedMap[key] = '';
                        } else if (value && typeof value === 'object') {
                            var map = value as Record<string, string>;
                            if (map[movedDevice] !== undefined) map[movedDevice] = '';
                        }
                    });
                }
                this.selectedId = sourceID;
                this.selectedIds = [sourceID];
                this.renderTree();
                this.syncInspector();
                this.refreshCanvas();
                this.renderUI();
            },

            // ---------------- 结构树右键菜单（对标 Elementor） ----------------
            // 复制/粘贴/剪切复用既有剪贴板（copyNode/pasteInto 支持子树深拷贝与 ID 重写）。

            // showNodeMenu 渲染右键菜单（单例浮层，点击别处关闭）。
            showNodeMenu(x: number, y: number, node: ComponentNode): void {
                var self = this;
                var old = document.getElementById('wb-context-menu');
                if (old) old.remove();
                var isContainer = self.isInsideTarget(node);
                var items: MenuItem[] = [
                    { label: wbText('wbSys205', '编辑'), action: function () { self.select(node.id); } },
                    { label: wbText('wbSys206', '复制'), action: function () { self.handleCanvasCtx(node.id,'copy',''); } },
                    { label: wbText('wbSys207', '剪切'), action: function () { self.handleCanvasCtx(node.id,'cut',''); } },
                    { label: wbText('wbSys208', '粘贴到内部'), enabled: !!self.clipboard && isContainer, action: function () { self.pasteInto(node.id); } },
                    { label: wbText('wbSys209', '粘贴到下方'), enabled: !!self.clipboard, action: function () { self.pasteAfter(node.id); } },
                    { label: isContainer ? wbText('wbSys210', '在内部插入组件') : wbText('wbSys211', '在下方插入组件'), action: function () {
                        self.pendingInsertTarget = { id: node.id, placement: isContainer ? 'inside' : 'after' };
                        self.showPanel('library');
                    } },
                    { label: wbText('wbSys212', '删除'), danger: true, action: function () { self.handleCanvasCtx(node.id,'delete',''); } }
                ];
                var menu = document.createElement('div');
                menu.id = 'wb-context-menu';
                menu.className = 'wb-context-menu';
                const labels=layoutLabels();
                const locked=locate(this.doc.root,node.id)?.locked;
                if (!locked && node.type==='core.container') {
                    const grid=gridOf(node);
                    menu.append(gridPicker(labels,grid?gridChoice(grid,self.device):'',value=>{
                        menu.remove();
                        self.handleCanvasCtx(node.id,'split',value);
                    }));
                }
                if (!locked) {
                    const quick=(label:string,op:string):MenuItem=>({label,action:()=>self.handleCanvasCtx(node.id,op,'')});
                    if (node.type==='core.articleList' || node.type==='core.productList') items.unshift(quick(labels.card,'edit-card'));
                    items.splice(3,0,quick(labels.copy,'duplicate'));
                    items.splice(items.length-1,0,quick(labels.copyStyle,'copy-style'),quick(labels.copyMotion,'copy-motion'));
                    if (self.styleClipboard) items.splice(items.length-1,0,quick(labels.pasteStyle,'paste-style'));
                } else items=items.slice(0,1);
                items.filter(item=>item.enabled!==false).forEach(function (item) {
                    var b = document.createElement('button');
                    b.type = 'button';
                    b.textContent = item.label;
                    if (item.danger) b.classList.add('is-danger');
                    if (item.enabled === false) { b.disabled = true; }
                    else b.addEventListener('click', function () { menu.remove(); item.action!(); });
                    menu.appendChild(b);
                });
                document.body.appendChild(menu);
                // 边界收拢：避免超出视口。
                var rect = menu.getBoundingClientRect();
                menu.style.left = Math.min(x, window.innerWidth - rect.width - 8) + 'px';
                menu.style.top = Math.min(y, window.innerHeight - rect.height - 8) + 'px';
                setTimeout(function () {
                    document.addEventListener('click', function closer() {
                        menu.remove();
                        document.removeEventListener('click', closer);
                    });
                    document.addEventListener('contextmenu', function closer2(ev) {
                        if (!menu.contains(ev.target as Node)) { menu.remove(); document.removeEventListener('contextmenu', closer2); }
                    });
                }, 0);
            },

            // 同层上移/下移（dir: -1 上移, 1 下移）。
            moveNodeOrder(id: string, dir: number): void {
                moveSelection(this as unknown as EditorInstance,id,dir);
            },

            // ---------------- 选择与联动 ----------------
            // 锁定的节点仍可选中：否则「锁定元素」按钮把节点锁死后再也进不了面板，
            // 连解锁都点不到，成了单向死路。只读由各写入入口拦截：
            // 画布点选/拖动由编辑器桥接按 data-wb-locked 拦，节点操作条按 locked 置灰。
            normalizeSelection(): string[] {
                var valid: string[] = [];
                var seen = new Set<string>();
                var source = Array.isArray(this.selectedIds) ? this.selectedIds : [];
                source.forEach((id: string) => {
                    if (!id || seen.has(id) || !this.findNode(id)) return;
                    seen.add(id);
                    valid.push(id);
                });
                if (this.selectedId && this.findNode(this.selectedId)) {
                    if (!seen.has(this.selectedId)) {
                        // 旧调用方只写 selectedId：单选优先，丢弃陈旧的 selectedIds。
                        valid = [this.selectedId];
                        seen = new Set([this.selectedId]);
                    }
                } else if (this.selectedId && !this.findNode(this.selectedId)) {
                    this.selectedId = valid[0] || '';
                }
                if (!this.selectedId && valid.length) this.selectedId = valid[valid.length - 1];
                this.selectedIds = valid;
                return valid;
            },
            select(id: string, options?: SelectOptions): void {
                cancelGeometry(this);
                var node = this.findNode(id);
                if (!node) return;
                this.selectedSlot = null; // 选中普通节点即退出槽位态（两者互斥）
                this.pendingInsertTarget = null;
                if (options && options.additive) {
                    var current = this.normalizeSelection();
                    if (current.indexOf(id) >= 0) {
                        if (current.length > 1) {
                            var reduced = current.filter(function (item) { return item !== id; });
                            this.selectedIds = reduced;
                            if (this.selectedId === id) this.selectedId = reduced[reduced.length - 1] || '';
                        } else {
                            this.selectedIds = current;
                        }
                    } else {
                        this.selectedIds = current.concat([id]);
                        this.selectedId = id;
                    }
                    refreshGeometry(this);
                    this.highlightInCanvas(this.selectedId || id);
                    this.syncInspector();
                    this.markTreeSelection();
                    this.renderUI();
                    return;
                }
                this.selectedId = id;
                this.selectedIds = [id];
                refreshGeometry(this);
                this.highlightInCanvas(id, options?.scroll !== false);
                // 结构树/面板定位节点时把屏外目标滚入画布可视区；画布内直接点击传 scroll: false 不乱跳。
                if ((!options || options.scroll !== false) && typeof this.scrollCanvasToNode === 'function') {
                    this.scrollCanvasToNode(id);
                }
                this.markTreeSelection();
                this.renderUI();
                // WP 范式：点选组件即进入该组件的编辑面板。
                this.showEdit();
            },
            selectMany(ids: string[], primaryId?: string): void {
                cancelGeometry(this);
                var valid: string[] = [];
                var seen = new Set<string>();
                (ids || []).forEach((id: string) => {
                    if (!id || seen.has(id) || !this.findNode(id)) return;
                    seen.add(id);
                    valid.push(id);
                });
                this.selectedSlot = null;
                this.pendingInsertTarget = null;
                this.selectedIds = valid;
                if (primaryId && seen.has(primaryId)) this.selectedId = primaryId;
                else if (!this.selectedId || !seen.has(this.selectedId)) this.selectedId = valid[0] || '';
                refreshGeometry(this);
                this.highlightInCanvas(this.selectedId);
                if (!this.selectedId) this.syncInspector();
                this.markTreeSelection();
                this.renderUI();
                if (this.selectedId) {
                    if (typeof this.scrollCanvasToNode === 'function') this.scrollCanvasToNode(this.selectedId);
                    this.showEdit();
                }
            },
            exitMultiSelection(): boolean {
                var current = this.normalizeSelection();
                if (current.length <= 1) return false;
                var primary = this.selectedId && current.indexOf(this.selectedId) >= 0 ? this.selectedId : current[0];
                this.selectedId = primary;
                this.selectedIds = [primary];
                refreshGeometry(this);
                this.highlightInCanvas(primary);
                this.syncInspector();
                this.markTreeSelection();
                this.renderUI();
                return true;
            },

            // selectSlotFrame 选中结构槽位（页眉 / 页脚）。
            //
            // 槽位是编译期注入的只读边界，页面文档里没有它的节点：所以这里不设 selectedId，
            // 只记录 selectedSlot —— 面板据此渲染「这是站点结构的一部分 + 去编辑那个全局块」，
            // 而不是把页眉当成一个可删除、可拖动的本页元素（那正是「文档里也留一份页眉、
            // 于是出现两个页眉」的入口）。
            selectSlotFrame(frame: SlotFrame): void {
                if (!frame || !frame.slot) return;
                this.invalidateInspector();
                this.selectedIds = [];
                this.pendingInsertTarget = null;
                this.selectedId = '';
                this.selectedSlot = {
                    slot: String(frame.slot),
                    ref: frame.ref ? String(frame.ref) : '',
                    refKind: frame.refKind ? String(frame.refKind) : 'block',
                    nodeId: frame.id ? String(frame.id) : '',
                    // 降级占位（块拿不到 / 空块）没有可编辑的目标，面板只做说明。
                    degradable: !!frame.degrade,
                };
                this.highlightInCanvas(this.selectedSlot.nodeId);
                this.markTreeSelection(); // 结构树里没有槽位节点，此举只为清掉旧高亮
                this.showEdit();
            },
} as NodesOverrides & ThisType<SlotThis>;
