// editor/methods/panels.js — 左侧面板切换与结构槽位面板（通用编辑器区域）。
// 方法以 `this` 互调，由 index.js 用 Object.assign 合并为同一个编辑器实例。
import { showPanelMessage, controlLabel, getHost, normalizeAssetURL } from '../core.js';
import { wbText, wbFormat } from '../i18n.js';
import type { EditorInstance } from '../instance.ts';

/** 槽位运行态：与 nodes.ts 的 SlotState 同形（选中槽位时面板据此渲染）。 */
interface SlotState {
    slot: string;
    ref: string;
    refKind: string;
    nodeId: string;
    degradable: boolean;
}

/** 宿主给出的槽位事实：字段随宿主不同，缺省即不渲染对应分支。 */
interface SlotFacts {
    label: string;
    ref?: string;
    refName?: string;
    degradable?: boolean;
    editURL?: string;
    editLabel?: string;
}

/** 带槽位能力的宿主扩展。 */
type SlotHost = {
    slotFacts?: (wb: unknown, slot: SlotState | null) => SlotFacts | null;
};

/**
 * 本模块的宽实现：接口里 showPanel 收 string（接口 view 只剩 library/edit），
 * 面板实际还会切到 settings / global / history / diagnostics。
 */
interface PanelsOverrides {
    showPanel(view: string): void;
    showLibraryPanel(): void;
    showEditPanel(): void;
    renderSlotPanel(): void;
    showLibrary(): void;
    showEdit(): void;
}

/** 方法体里的 this：view 按任意页签名收窄，selectedSlot / pendingInsertTarget
 *  按运行时对象形状收窄，setPreviewMode 实际接收布尔值。 */
type PanelsThis = Omit<
    EditorInstance,
    keyof PanelsOverrides | 'view' | 'selectedSlot' | 'pendingInsertTarget' | 'setPreviewMode'
> & PanelsOverrides & {
    view: string;
    selectedSlot: SlotState | null;
    pendingInsertTarget: { id: string; placement: string } | null;
    setPreviewMode(mode: string | boolean): void;
};

export const panelsMethods = {
    showPanel(view: string) {
        this.view = view;
        if (this.immersive) this.setPreviewMode(false);
        this.setMobilePanel(true);
        var titles: Record<string, string> = { library: wbText('wbPanLib', '组件库'), edit: wbText('wbPanEdit', '元素属性'), settings: wbText('wbPanSettings', '页面设置'), global: wbText('wbPanGlobal', '全局设置'), history: wbText('wbPanHistory', '修订历史'), diagnostics: wbText('wbPanDiag', '检查') };
        var heading = document.querySelector('.wb-sidebar-top > span');
        if (heading) heading.textContent = titles[view] || wbText('wbPanLib', '组件库');
        var backLib = document.getElementById('wb-back-library');
        if (backLib) backLib.hidden = (view === 'library');
        document.querySelectorAll<HTMLDetailsElement>('.wb-document-menu[open]').forEach(function (menu) { menu.open = false; });
        var views = ['library', 'edit', 'settings', 'global', 'history', 'diagnostics'];
        views.forEach(function (v) {
            var el = document.getElementById('wb-panel-' + v);
            if (el) {
                el.hidden = (v !== view);
                if (v === view) {
                    // 切换面板时强制复位滚动与重绘，避免左栏从高面板切回低面板偶发白屏。
                    el.scrollTop = 0;
                    var body = el.querySelector<HTMLElement>('.wb-inspector-body');
                    if (body) body.scrollTop = 0;
                }
            }
        });
        if (view === 'library') this.showLibraryPanel();
        if (view === 'edit') this.showEditPanel();
        // 业务设置 / 主题 / 修订历史属于应用宿主面板；未装配时由宿主自行提供区域。
        if (view === 'settings' && this.renderSettingsPanel) this.renderSettingsPanel();
        if (view === 'global' && this.renderGlobalPanel) this.renderGlobalPanel();
        if (view === 'history' && this.loadHistory) this.loadHistory();
        // 检查面板同属应用宿主能力：工具只负责切面板，取数与跳转由宿主提供。
        if (view === 'diagnostics' && this.renderDiagnosticsPanel) this.renderDiagnosticsPanel();
    },
    showLibraryPanel() {
        var hint = document.getElementById('wb-library-hint');
        if (hint) {
            var pending = this.pendingInsertTarget;
            if (pending) {
                var node = this.findNode(pending.id);
                var hintName = node ? (node.name || node.id) : pending.id;
                hint.textContent = pending.placement === 'inside'
                    ? wbFormat(wbText('wbSys213', '点击组件，插入到「{name}」内部'), { name: hintName })
                    : wbFormat(wbText('wbSys214', '点击组件，插入到「{name}」之后'), { name: hintName });
                hint.hidden = false;
            } else {
                hint.hidden = true;
            }
        }
        var search = document.getElementById('wb-library-search') as HTMLElement | null;
        // 触屏只有主动点搜索才应接管焦点或唤起软键盘。
        if (search && !window.matchMedia('(pointer: coarse)').matches) search.focus();
    },
    showEditPanel() {
        if (this.selectedSlot) { this.renderSlotPanel(); return; }
        var node = this.findNode(this.selectedId);
        var title = document.getElementById('wb-edit-title');
        if (title) title.title = title.textContent = node ? (node.name || controlLabel(String(node.type).replace('core.', ''))) : wbText('wbSys215', '组件');
        var subtitle = document.getElementById('wb-edit-subtitle');
        if (subtitle) subtitle.title = subtitle.textContent = node ? node.type.replace('core.', '') + ' · ' + node.id : '';
        var selection = document.getElementById('wb-selection-label');
        if (selection) selection.textContent = node ? ' / ' + (node.name || controlLabel(String(node.type).replace('core.', ''))) : '';
        this.syncInspector();
    },

    // renderSlotPanel 结构槽位面板（页眉 / 页脚）。站点结构属于应用事实：
    // 槽位数据、可编辑目标与跳转动作由宿主提供，工具只渲染通用面板结构。
    renderSlotPanel() {
        var slot = this.selectedSlot;
        var panel = document.getElementById('inspector-panel');
        if (!panel) return;
        // slotFacts 是宿主扩展点，不在 EditorHost 的窄签名里。
        var host = getHost() as SlotHost;
        var facts = host.slotFacts ? host.slotFacts(this, slot) : null;
        if (!facts) {
            showPanelMessage(panel, wbText('wbSlotCannot', '当前槽位不可编辑。'));
            return;
        }
        var title = document.getElementById('wb-edit-title');
        if (title) title.title = title.textContent = wbFormat(wbText('wbSys216', '{label} · 站点结构'), { label: facts.label });
        var subtitle = document.getElementById('wb-edit-subtitle');
        if (subtitle) subtitle.title = subtitle.textContent = '';
        var html = '<div class="wb-slot-card">' +
            '<p class="wb-slot-note">' + wbFormat(wbText('wbSys217', '{label}来自'), { label: facts.label }) + '<strong>' + wbText('wbSys218', '站点结构') + '</strong>' + wbText('wbSys219', '，本页只是引用它：') +
            wbText('wbSys220', '这一份不在页面文档里，删除 / 拖动 / 改文字都改不到它。') + '</p>';
        if (facts.ref) {
            html += '<p class="wb-slot-ref">' + wbText('wbSys221', '当前内容：') + '<strong></strong></p>';
            html += facts.degradable
                ? '<p class="wb-slot-warn">' + wbFormat(wbText('wbSys222', '这份内容当前没能展开（引用可能已失效），页面上这个{label}是空的。'), { label: facts.label }) + '</p>'
                : '<a class="wb-btn wb-btn-primary" href="' + facts.editURL + '">' + wbText('wbSys205', '编辑') + facts.editLabel + '</a> ';
        } else {
            html += '<p class="wb-slot-warn">' + wbFormat(wbText('wbSys223', '本页还没有绑定{label}，可在「页面设置 → 站点外壳与页眉」单页选择或到「主题设置」配置。'), { label: facts.label }) + '</p>';
        }
        html += '<button type="button" class="wb-btn wb-btn-secondary" data-wb-slot-configure="' + (slot ? slot.slot : '') + '">' + wbText('wbSys224', '切换 / 本页隐藏') + '</button>';
        html += '</div>';
        panel.innerHTML = html;
        var cfgBtn = panel.querySelector('[data-wb-slot-configure]');
        if (cfgBtn) {
            var self = this;
            cfgBtn.addEventListener('click', function () {
                (window as unknown as { __wbPendingSlotFocus?: string }).__wbPendingSlotFocus = slot ? slot.slot : '';
                self.showPanel('settings');
            });
        }
        var refEl = panel.querySelector('.wb-slot-ref strong');
        // 走到这里 facts.ref 必为真（上面的分支已判过），refName 缺省时回退到它。
        if (refEl) refEl.textContent = facts.refName || facts.ref!;
        panel.scrollTop = 0;
    },
    showLibrary() { this.showPanel('library'); },
    showEdit() { this.showPanel('edit'); },
} as Pick<EditorInstance, never> & PanelsOverrides & ThisType<PanelsThis>;
