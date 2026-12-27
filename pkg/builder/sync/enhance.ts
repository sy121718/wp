// ---------- 多组件索引联动组：协调带 data-sync-group 的叠卡/页签/轮播/画廊 ----------
//
// 协议：
//   - 发起方在自身触发 CustomEvent('sky:sync-change', { bubbles: true, detail: { index } })；
//   - 协调器按 group 广播到同组其他非 source 节点：
//       · .sky-tabs 直接切换对应 radio（保持原生 :has(:checked) 零侵入）；
//       · 其他组件接收自身 CustomEvent('sky:sync-set', { detail: { index } }) 并以 fromSync=true 更新；
//   - 组级重入锁防止双向同步出现 A → B → A 死循环。

interface SkySyncEventDetail {
    index: number;
}

var skySyncGroupState: Record<string, number> = Object.create(null);
var skySyncingGroups = new Set<string>();

function skySyncClamp(index: number, count: number): number {
    if (count <= 0) return 0;
    if (index < 0) return 0;
    if (index >= count) return count - 1;
    return index;
}

function skySyncApplyTabs(el: HTMLElement, index: number): void {
    var radios = el.querySelectorAll<HTMLInputElement>(':scope > .sky-tabs-nav > input.sky-tabs-radio');
    if (!radios.length) return;
    var target = skySyncClamp(index, radios.length);
    var radio = radios[target];
    if (!radio || radio.checked) return;
    radio.checked = true;
    // 通知 segmented 指示器重绘，但不触发联动广播（组锁已持有）。
    radio.dispatchEvent(new Event('change', { bubbles: true }));
}

function skySyncBindTabs(el: HTMLElement): void {
    if (el.dataset.syncTabsBound === '1') return;
    el.dataset.syncTabsBound = '1';
    el.addEventListener('change', function (e: Event) {
        var target = e.target as HTMLInputElement | null;
        if (!target || !target.classList || !target.classList.contains('sky-tabs-radio')) return;
        var nav = target.parentElement;
        if (!nav || nav.parentElement !== el) return;
        if (el.getAttribute('data-sync-role') === 'target') return;
        var radios = Array.prototype.slice.call(nav.querySelectorAll('input.sky-tabs-radio')) as HTMLInputElement[];
        var idx = radios.indexOf(target);
        if (idx < 0) return;
        el.dispatchEvent(new CustomEvent<SkySyncEventDetail>('sky:sync-change', {
            bubbles: true,
            detail: { index: idx }
        }));
    });
}

function skySyncApplyAccordion(el: HTMLElement, index: number): void {
    var items = el.querySelectorAll<HTMLDetailsElement>(':scope > details.sky-accordion-item');
    if (!items.length) return;
    var target = skySyncClamp(index, items.length);
    for (var i = 0; i < items.length; i++) {
        items[i].open = i === target;
    }
}

function skySyncBindAccordion(el: HTMLElement): void {
    if (el.dataset.syncAccordionBound === '1') return;
    el.dataset.syncAccordionBound = '1';
    el.addEventListener('toggle', function (e: Event) {
        var group = (el.getAttribute('data-sync-group') || '').trim();
        if (group && skySyncingGroups.has(group)) return;
        if (el.getAttribute('data-sync-role') === 'target') return;
        var item = e.target as HTMLDetailsElement | null;
        if (!item || !item.open || !item.classList.contains('sky-accordion-item') || item.parentElement !== el) return;
        var items = Array.prototype.slice.call(el.querySelectorAll(':scope > details.sky-accordion-item')) as HTMLDetailsElement[];
        var idx = items.indexOf(item);
        if (idx < 0) return;
        el.dispatchEvent(new CustomEvent<SkySyncEventDetail>('sky:sync-change', {
            bubbles: true,
            detail: { index: idx }
        }));
    }, true);
}

function skySyncApplyStepper(el: HTMLElement, index: number): void {
    var steps = el.querySelectorAll<HTMLElement>(':scope > li.sky-step');
    if (!steps.length) return;
    var target = skySyncClamp(index, steps.length);
    el.dataset.progress = String(target + 1);
    for (var i = 0; i < steps.length; i++) {
        steps[i].classList.toggle('is-done', i < target);
        steps[i].classList.toggle('is-current', i === target);
        if (i === target) steps[i].setAttribute('aria-current', 'step');
        else steps[i].removeAttribute('aria-current');
    }
}

function skySyncBindStepper(el: HTMLElement): void {
    if (el.dataset.syncStepperBound === '1') return;
    el.dataset.syncStepperBound = '1';
    el.addEventListener('click', function (e: Event) {
        if (el.getAttribute('data-sync-role') === 'target') return;
        var raw = e.target as Element | null;
        var step = raw && raw.closest ? (raw.closest('li.sky-step') as HTMLElement | null) : null;
        if (!step || step.parentElement !== el) return;
        var steps = Array.prototype.slice.call(el.querySelectorAll(':scope > li.sky-step')) as HTMLElement[];
        var idx = steps.indexOf(step);
        if (idx < 0) return;
        skySyncApplyStepper(el, idx);
        el.dispatchEvent(new CustomEvent<SkySyncEventDetail>('sky:sync-change', {
            bubbles: true,
            detail: { index: idx }
        }));
    });
}

function skySyncBroadcast(sender: HTMLElement, group: string, index: number): void {
    if (!group || skySyncingGroups.has(group)) return;
    if (!Number.isFinite(index)) return;
    var normalized = Math.max(0, Math.round(index));
    skySyncingGroups.add(group);
    skySyncGroupState[group] = normalized;
    try {
        var all = document.querySelectorAll<HTMLElement>('[data-sync-group]');
        for (var i = 0; i < all.length; i++) {
            var peer = all[i];
            if (peer === sender) continue;
            if (peer.getAttribute('data-sync-group') !== group) continue;
            if (peer.getAttribute('data-sync-role') === 'source') continue;
            peer.dataset.syncIndex = String(normalized);
            if (peer.classList.contains('sky-tabs')) {
                skySyncApplyTabs(peer, normalized);
            } else if (peer.classList.contains('sky-accordion')) {
                skySyncApplyAccordion(peer, normalized);
            } else if (peer.classList.contains('sky-stepper')) {
                skySyncApplyStepper(peer, normalized);
            } else {
                peer.dispatchEvent(new CustomEvent<SkySyncEventDetail>('sky:sync-set', {
                    detail: { index: normalized }
                }));
            }
        }
    } finally {
        skySyncingGroups.delete(group);
    }
}

function initSyncGroups(): void {
    if (document.documentElement.dataset.skySyncBound !== '1') {
        document.documentElement.dataset.skySyncBound = '1';
        document.addEventListener('sky:sync-change', function (e: Event) {
            var raw = e.target as Element | null;
            var sender = raw && raw.closest ? (raw.closest('[data-sync-group]') as HTMLElement | null) : null;
            if (!sender) return;
            if (sender.getAttribute('data-sync-role') === 'target') return;
            var group = (sender.getAttribute('data-sync-group') || '').trim();
            if (!group) return;
            var detail = (e as CustomEvent<SkySyncEventDetail>).detail;
            if (!detail || typeof detail.index !== 'number') return;
            skySyncBroadcast(sender, group, detail.index);
        });
    }

    var nodes = document.querySelectorAll<HTMLElement>('[data-sync-group]');
    for (var i = 0; i < nodes.length; i++) {
        var node = nodes[i];
        if (node.classList.contains('sky-tabs')) {
            skySyncBindTabs(node);
        } else if (node.classList.contains('sky-accordion')) {
            skySyncBindAccordion(node);
        } else if (node.classList.contains('sky-stepper')) {
            skySyncBindStepper(node);
        }
    }

    // 若组内已存在显式初始索引（data-sync-index），同步一次使同行组件保持齐步。
    var seenGroups = new Set<string>();
    for (var j = 0; j < nodes.length; j++) {
        var el = nodes[j];
        var g = (el.getAttribute('data-sync-group') || '').trim();
        if (!g || seenGroups.has(g)) continue;
        var initRaw = el.dataset.syncIndex;
        if (initRaw !== undefined && initRaw !== '') {
            var initIdx = parseInt(initRaw, 10);
            if (!isNaN(initIdx) && initIdx >= 0) {
                seenGroups.add(g);
                skySyncBroadcast(el, g, initIdx);
            }
        } else if (skySyncGroupState[g] !== undefined) {
            seenGroups.add(g);
            if (el.getAttribute('data-sync-role') !== 'source') {
                el.dataset.syncIndex = String(skySyncGroupState[g]);
                if (el.classList.contains('sky-tabs')) skySyncApplyTabs(el, skySyncGroupState[g]);
                else if (el.classList.contains('sky-accordion')) skySyncApplyAccordion(el, skySyncGroupState[g]);
                else if (el.classList.contains('sky-stepper')) skySyncApplyStepper(el, skySyncGroupState[g]);
                else el.dispatchEvent(new CustomEvent<SkySyncEventDetail>('sky:sync-set', { detail: { index: skySyncGroupState[g] } }));
            }
        }
    }
}
