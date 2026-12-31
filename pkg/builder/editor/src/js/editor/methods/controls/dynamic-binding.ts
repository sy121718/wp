// editor/methods/controls/dynamic-binding.ts — 检查器节点级「⚡ 动态字段」行内切换面板。
import { cardLocked, inPublicCatalog } from './card-template.js';
import { componentSchemas, getHost, meta } from '../../core.js';
import type { ControlSchema, PropBinding } from '../../contracts.generated.d.ts';
import type { ControlContext } from './base.ts';
import { wbText, wbFormat } from '../../i18n.js';

interface DynFieldChoice {
    value: string;
    label: string;
}

// 与访客目录填充逻辑一致。price 来自以分计价的价格范围，defaultImage 取公开图片首项。
const catalogFields = new Set([
    'product.name', 'product.subtitle', 'product.price', 'product.comparePrice', 'product.defaultImage', 'product.url'
]);

const CHOICES_BY_KIND: Record<string, DynFieldChoice[]> = {
    text: [
        { value: 'product.name', label: wbText('wbWid001', '商品 · 名称 (product.name)') },
        { value: 'product.subtitle', label: wbText('wbWid002', '商品 · 副标题 (product.subtitle)') },
        { value: 'product.price', label: wbText('wbWid003', '商品 · 售价 (product.price)') },
        { value: 'product.comparePrice', label: wbText('wbWid004', '商品 · 划线价 (product.comparePrice)') },
        { value: 'product.sku', label: wbText('wbWid005', '商品 · SKU (product.sku)') },
        { value: 'product.brandName', label: wbText('wbWid006', '商品 · 品牌 (product.brandName)') },
        { value: 'product.categoryName', label: wbText('wbWid007', '商品 · 分类 (product.categoryName)') },
        { value: 'product.rating', label: wbText('wbWid008', '商品 · 评分 (product.rating)') },
        { value: 'product.ratingCount', label: wbText('wbWid009', '商品 · 评价数 (product.ratingCount)') },
        { value: 'article.title', label: wbText('wbWid010', '文章 · 标题 (article.title)') },
        { value: 'article.excerpt', label: wbText('wbWid011', '文章 · 摘要 (article.excerpt)') },
        { value: 'article.author', label: wbText('wbWid012', '文章 · 作者 (article.author)') },
        { value: 'article.publishedAt', label: wbText('wbWid013', '文章 · 发布时间 (article.publishedAt)') },
        { value: 'article.category', label: wbText('wbWid014', '文章 · 分类 (article.category)') },
        { value: 'item.name', label: wbText('wbWid015', '列表项 · 名称 (item.name)') },
        { value: 'item.title', label: wbText('wbWid016', '列表项 · 标题 (item.title)') },
        { value: 'item.price', label: wbText('wbWid017', '列表项 · 价格 (item.price)') },
        { value: 'item.excerpt', label: wbText('wbWid018', '列表项 · 摘要 (item.excerpt)') },
    ],
    image: [
        { value: 'product.defaultImage', label: wbText('wbWid019', '商品 · 主图 (product.defaultImage)') },
        { value: 'article.featuredImage', label: wbText('wbWid020', '文章 · 封面图 (article.featuredImage)') },
        { value: 'item.defaultImage', label: wbText('wbWid021', '列表项 · 主图 (item.defaultImage)') },
        { value: 'item.image', label: wbText('wbWid022', '列表项 · 图片 (item.image)') },
        { value: 'item.cover', label: wbText('wbWid023', '列表项 · 封面 (item.cover)') },
    ],
    url: [
        { value: 'product.url', label: wbText('wbWid024', '商品 · 详情链接 (product.url)') },
        { value: 'item.url', label: wbText('wbWid026', '列表项 · 链接 (item.url)') },
    ],
    gallery: [
        { value: 'product.images', label: wbText('wbWid027', '商品 · 图集 (product.images)') },
    ],
    kv: [
        { value: 'product.attributes', label: wbText('wbWid029', '商品 · 参数键值对 (product.attributes)') },
        { value: 'product.specs', label: wbText('wbWid030', '商品 · 规格表 (product.specs)') },
    ],
};

// loopContextOf 返回最近祖先集合循环的上下文实体前缀（product / article）。
// 循环体内的 item.* 与实体前缀都指向"当前项"，绑定面板据此把它们排到最前并标注，
// 作者就不会误以为 product.name 取的是页面级商品。
function loopContextOf(ctx: ControlContext): string {
    var findParent = ctx.self && typeof ctx.self.findParent === 'function'
        ? function (id: string) { return ctx.self.findParent(id); }
        : null;
    if (!findParent) return '';
    var node = findParent(ctx.node.id);
    var depth = 0;
    while (node && depth < 64) {
        if (node.type === 'core.productList') return 'product';
        if (node.type === 'core.articleList') return 'article';
        if (node.type === 'core.cardstack' && node.props?.collectionSource) return 'item:' + String(node.props.collectionSource).slice('content:'.length);
        if (node.type === 'core.collectionLoop') {
            var props: any = node.props || {};
            var source = String(props.source || '').trim();
            var colon = source.indexOf(':');
            if (colon > 0) return source.slice(colon + 1).trim();
            var field = String(props.field || '').trim();
            var dot = field.indexOf('.');
            if (dot > 0) return field.slice(0, dot).trim();
            return '';
        }
        node = findParent(node.id);
        depth++;
    }
    return '';
}

function findFieldWrap(panel: Element, key: string): HTMLElement | null {
    var slot = panel.querySelector<HTMLElement>('[data-wb-slot="' + key + '"]');
    if (slot) {
        return slot.querySelector<HTMLElement>('.wb-field') || slot;
    }
    var input = panel.querySelector<HTMLElement>('[data-wb-path="' + key + '"]');
    if (input) {
        return input.closest<HTMLElement>('.wb-field');
    }
    return null;
}

function writeNodeBinding(ctx: ControlContext, key: string, binding: PropBinding | null): void {
    var self = ctx.self;
    var node = self.findNode(ctx.node.id);
    if (!node || node !== ctx.node || cardLocked(self, node)) return;
    if (self.snapshot) self.snapshot();
    var map = { ...(node.bindings || {}) };
    if (binding && binding.field) {
        map[key] = binding;
    } else {
        delete map[key];
    }
    if (Object.keys(map).length > 0) {
        node.bindings = map;
    } else {
        delete node.bindings;
    }
    self.saveState = 'dirty';
    self.renderTree();
    self.refreshCanvas();
    self.renderUI();
    self.syncInspector();
}

function buildPopover(
    ctx: ControlContext,
    ctl: ControlSchema,
    current: PropBinding | undefined,
    onDone: () => void,
): HTMLElement {
    var pop = document.createElement('div');
    pop.className = 'wb-dyn-pop';

    var modeRow = document.createElement('div');
    modeRow.className = 'wb-dyn-row';
    var modeLabel = document.createElement('span');
    modeLabel.className = 'wb-dyn-lbl';
    modeLabel.textContent = wbText('wbWid031', '数据来源');
    var modeSelect = document.createElement('select');
    modeSelect.className = 'wb-dyn-select form-select form-select--compact';
    [
        ['context', wbText('wbWid032', '当前页面 / 列表项')],
        ['product', wbText('wbWid033', '指定商品')],
        ['article', wbText('wbWid034', '指定文章')],
    ].forEach(function (opt) {
        var o = document.createElement('option');
        o.value = opt[0];
        o.textContent = opt[1];
        modeSelect.appendChild(o);
    });
    var initMode = 'context';
    if (current && current.entityId) {
        initMode = current.entityType === 'article' ? 'article' : 'product';
    }
    modeSelect.value = initMode;
    modeRow.append(modeLabel, modeSelect);
    pop.appendChild(modeRow);

    var entityRow = document.createElement('div');
    entityRow.className = 'wb-dyn-row';
    var searchInput = document.createElement('input');
    searchInput.type = 'search';
    searchInput.className = 'wb-dyn-input form-input form-input--sm';
    searchInput.placeholder = wbText('wbWid035', '输入关键词搜索…');
    var entityStatus = document.createElement('div');
    entityStatus.className = 'wb-dyn-selected';
    var hitList = document.createElement('div');
    hitList.className = 'wb-dyn-hits';
    var pickedEntityId = current?.entityId || '';
    var pickedEntityType = current?.entityType || '';
    var pickedLabel = pickedEntityId ? pickedEntityType + ' · ' + pickedEntityId.slice(0, 8) : '';

    var syncEntityStatus = function () {
        entityStatus.textContent = pickedEntityId
            ? wbFormat(wbText('wbWid036', '已选：{name}'), { name: pickedLabel || pickedEntityId })
            : wbText('wbWid037', '未选择具体条目');
    };
    syncEntityStatus();

    var request = 0;
    var runSearch = function (kw: string, ids?: string[]) {
        if (!pop.isConnected && request > 0) return;
        const seq = ++request;
        const failed = () => {
            if (seq === request && pop.isConnected) hitList.textContent = wbText('wbCardFailed', '搜索失败，请重试');
        };
        var kind = modeSelect.value;
        if (kind === 'context') return;
        hitList.innerHTML = '';
        var host = getHost();
        if (kind === 'product' && host.searchProducts) {
            host.searchProducts({ projectId: String(meta.projectId || ''), q: kw, limit: 12, ids: ids || [] })
                .then(function (rows) {
                    if (seq !== request || !pop.isConnected) return;
                    if (ids && ids.length && rows.length) {
                        pickedLabel = rows[0].name || rows[0].slug || pickedEntityId;
                        syncEntityStatus();
                        return;
                    }
                    hitList.innerHTML = '';
                    rows.forEach(function (r) {
                        var btn = document.createElement('button');
                        btn.type = 'button';
                        btn.className = 'wb-dyn-hit' + (r.id === pickedEntityId ? ' is-active' : '');
                        btn.textContent = r.name || r.slug || r.id;
                        btn.addEventListener('click', function () {
                            pickedEntityId = r.id;
                            pickedEntityType = 'product';
                            pickedLabel = r.name || r.slug;
                            syncEntityStatus();
                            if (!fieldSelect.value.startsWith('product.')) {
                                var firstProd = fieldChoices.find(function (c) { return c.value.startsWith('product.'); });
                                if (firstProd) fieldSelect.value = firstProd.value;
                            }
                            hitList.innerHTML = '';
                        });
                        hitList.appendChild(btn);
                    });
                }).catch(failed);
        } else if (kind === 'article' && host.searchArticles) {
            host.searchArticles({ q: kw, limit: 12, ids: ids || [] })
                .then(function (rows) {
                    if (seq !== request || !pop.isConnected) return;
                    if (ids && ids.length && rows.length) {
                        pickedLabel = rows[0].title || rows[0].slug || pickedEntityId;
                        syncEntityStatus();
                        return;
                    }
                    hitList.innerHTML = '';
                    rows.forEach(function (r) {
                        var btn = document.createElement('button');
                        btn.type = 'button';
                        btn.className = 'wb-dyn-hit' + (r.id === pickedEntityId ? ' is-active' : '');
                        btn.textContent = r.title || r.slug || r.id;
                        btn.addEventListener('click', function () {
                            pickedEntityId = r.id;
                            pickedEntityType = 'article';
                            pickedLabel = r.title || r.slug;
                            syncEntityStatus();
                            if (!fieldSelect.value.startsWith('article.')) {
                                var firstArt = fieldChoices.find(function (c) { return c.value.startsWith('article.'); });
                                if (firstArt) fieldSelect.value = firstArt.value;
                            }
                            hitList.innerHTML = '';
                        });
                        hitList.appendChild(btn);
                    });
                }).catch(failed);
        }
    };

    var timer = 0;
    searchInput.addEventListener('input', function () {
        request++;
        if (timer) window.clearTimeout(timer);
        timer = window.setTimeout(function () { runSearch(searchInput.value.trim()); }, 240);
    });
    entityRow.append(searchInput, entityStatus, hitList);
    pop.appendChild(entityRow);

    var fieldRow = document.createElement('div');
    fieldRow.className = 'wb-dyn-row';
    var fieldLbl = document.createElement('span');
    fieldLbl.className = 'wb-dyn-lbl';
    fieldLbl.textContent = wbText('wbWid038', '目标字段');
    var fieldSelect = document.createElement('select');
    fieldSelect.className = 'wb-dyn-select form-select form-select--compact';
    var dynKind = ctl.dynamicKind || 'text';
    const loopPrefix = loopContextOf(ctx);
    const catalog = loopPrefix === 'product' && inPublicCatalog(ctx.self, ctx.node);
    const hint = document.createElement('small');
    hint.className = 'wb-dyn-lbl';
    hint.textContent = wbText('wbCardPublic', '筛选和翻页时，只能使用公开的商品字段。');
    let fieldChoices: DynFieldChoice[] = [];
    function refreshFields(initial: boolean): void {
        const cardItem = modeSelect.value === 'context' && loopPrefix.startsWith('item:');
        const source = modeSelect.value === 'context' ? loopPrefix.replace(/^item:/, '') : modeSelect.value;
        const choices = CHOICES_BY_KIND[dynKind] || CHOICES_BY_KIND.text;
        const scoped = source === 'product' || source === 'article';
        fieldChoices = scoped ? choices.filter(c => c.value.startsWith(source + '.')) : choices.slice();
        const limit = catalog && modeSelect.value === 'context';
        hint.hidden = !limit;
        if (limit) fieldChoices = fieldChoices.filter(choice => catalogFields.has(choice.value));
        if (source === 'article' && dynKind === 'url' && modeSelect.value === 'context') {
            fieldChoices = [{value: 'item.url', label: wbText('wbCardLink', '详情链接')}];
        }
        if (cardItem && scoped) {
            fieldChoices = fieldChoices.map(c => ({...c, value: c.value.replace(/^[^.]+\./, 'item.')}));
        }
        const requested = initial ? current?.field || '' : '';
        if (requested && !fieldChoices.some(c => c.value === requested)) {
            fieldChoices.push({value: requested, label: requested});
        }
        fieldSelect.replaceChildren(new Option(wbText('wbWid041', '请选择字段…'), ''));
        for (const c of fieldChoices) {
            const label = scoped ? c.label.replace(/^.*?·\s*/, '').replace(/\s*\([^()]+\)$/, '') : c.label;
            fieldSelect.add(new Option(label, c.value));
        }
        fieldSelect.value = requested;
    }
    refreshFields(true);
    fieldRow.append(fieldLbl, fieldSelect, hint);
    pop.appendChild(fieldRow);

    var extraGrid = document.createElement('div');
    extraGrid.className = 'wb-dyn-grid';
    var beforeInput = document.createElement('input');
    beforeInput.className = 'form-input form-input--sm';
    beforeInput.type = 'text';
    beforeInput.placeholder = wbText('wbWid042', '前缀 (如 ¥)');
    beforeInput.value = current?.before || '';
    var afterInput = document.createElement('input');
    afterInput.className = 'form-input form-input--sm';
    afterInput.type = 'text';
    afterInput.placeholder = wbText('wbWid043', '后缀');
    afterInput.value = current?.after || '';
    var fallbackInput = document.createElement('input');
    fallbackInput.className = 'form-input form-input--sm';
    fallbackInput.type = 'text';
    fallbackInput.placeholder = wbText('wbWid044', '空值兜底文案');
    fallbackInput.value = current?.fallback || '';
    extraGrid.append(beforeInput, afterInput, fallbackInput);
    pop.appendChild(extraGrid);

    var hideCheckLabel = document.createElement('label');
    hideCheckLabel.className = 'wb-dyn-check checkbox';
    var hideCheck = document.createElement('input');
    hideCheck.type = 'checkbox';
    hideCheck.checked = !!current?.hideWhenEmpty;
    hideCheckLabel.append(hideCheck, document.createTextNode(wbText('wbWid045', ' 字段为空时自动隐藏该组件')));
    pop.appendChild(hideCheckLabel);

    var updateModeVis = function () {
        var m = modeSelect.value;
        entityRow.hidden = m === 'context';
        if (m !== 'context' && pickedEntityId && pickedEntityType === m) {
            runSearch('', [pickedEntityId]);
        } else if (m !== 'context') {
            runSearch('');
        }
    };
    modeSelect.addEventListener('change', function () {
        request++;
        clearTimeout(timer);
        hitList.replaceChildren();
        searchInput.value = '';
        pickedEntityId = '';
        pickedEntityType = modeSelect.value === 'context' ? '' : modeSelect.value;
        pickedLabel = '';
        refreshFields(false);
        syncEntityStatus();
        updateModeVis();
    });
    updateModeVis();

    var actions = document.createElement('div');
    actions.className = 'wb-dyn-actions';
    var applyBtn = document.createElement('button');
    applyBtn.type = 'button';
    applyBtn.className = 'btn btn-sm btn-primary';
    applyBtn.textContent = wbText('wbWid046', '应用绑定');
    applyBtn.addEventListener('click', function () {
        if (modeSelect.value !== 'context' && !pickedEntityId) {
            entityStatus.textContent = wbText('wbWid037', '未选择具体条目');
            searchInput.focus();
            return;
        }
        var f = fieldSelect.value.trim();
        if (!f) {
            writeNodeBinding(ctx, ctl.key, null);
            onDone();
            return;
        }
        var b: PropBinding = { field: f };
        if (modeSelect.value !== 'context' && pickedEntityId) {
            b.entityType = modeSelect.value;
            b.entityId = pickedEntityId;
        }
        if (beforeInput.value) b.before = beforeInput.value;
        if (afterInput.value) b.after = afterInput.value;
        if (fallbackInput.value) b.fallback = fallbackInput.value;
        if (hideCheck.checked) b.hideWhenEmpty = true;
        writeNodeBinding(ctx, ctl.key, b);
        onDone();
    });
    var clearBtn = document.createElement('button');
    clearBtn.type = 'button';
    clearBtn.className = 'btn btn-sm btn-secondary';
    clearBtn.textContent = wbText('wbWid047', '还原自由输入');
    clearBtn.addEventListener('click', function () {
        writeNodeBinding(ctx, ctl.key, null);
        onDone();
    });
    actions.append(applyBtn, clearBtn);
    pop.appendChild(actions);

    return pop;
}

/** attachDynamicBindings 为带 dynamicKind 的内容控件注入行内动态字段切换交互。 */
const DYN_LINK_SVG = '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/></svg>';

export function attachDynamicBindings(ctx: ControlContext): void {
    var schemas = componentSchemas[ctx.node.type] || [];
    if (!schemas.length) return;

    schemas.forEach(function (ctl) {
        if (!ctl.dynamicKind) return;
        var wrap = findFieldWrap(ctx.panel, ctl.key);
        if (!wrap || wrap.querySelector('[data-wb-dyn-toggle="' + ctl.key + '"]')) return;

        var label = wrap.querySelector('label');
        if (!label) return;

        var head = document.createElement('div');
        head.className = 'wb-dyn-head';
        label.parentNode!.insertBefore(head, label);
        head.appendChild(label);

        var btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'btn btn-ghost btn-icon wb-dyn-btn';
        btn.setAttribute('data-wb-dyn-toggle', ctl.key);
        btn.setAttribute('data-wb-dyn-kind', ctl.dynamicKind);
        btn.title = wbText('wbWid048', '切换动态字段绑定');
        btn.setAttribute('aria-label', wbText('wbWid048', '切换动态字段绑定'));
        btn.innerHTML = DYN_LINK_SVG;
        head.appendChild(btn);

        const current = ctx.node.bindings ? ctx.node.bindings[ctl.key] : undefined;
        if (current && current.field) {
            btn.classList.add('is-active');
            wrap.classList.add('is-dyn-bound');
            var chip = document.createElement('div');
            chip.className = 'wb-dyn-chip';
            var tagText = document.createElement('span');
            tagText.innerHTML = DYN_LINK_SVG;
            const choice = CHOICES_BY_KIND[ctl.dynamicKind]?.find(c => c.value === current.field);
            const name = choice?.label.replace(/^.*?·\s*/, '').replace(/\s*\([^()]+\)$/, '') || current.field;
            tagText.title = current.field;
            tagText.appendChild(document.createTextNode(name + (current.entityId ? wbText('wbWid049', ' (指定)') : '')));
            var rm = document.createElement('button');
            rm.type = 'button';
            rm.className = 'btn btn-ghost btn-icon wb-dyn-clear';
            rm.title = wbText('wbWid050', '取消动态绑定');
            rm.textContent = '×';
            rm.addEventListener('click', function () {
                if (ctx.node.locked) return;
                writeNodeBinding(ctx, ctl.key, null);
            });
            chip.append(tagText, rm);
            head.after(chip);
        }

        var openPop: HTMLElement | null = null;
        var onDocDown: ((ev: Event) => void) | null = null;
        var onDocKey: ((ev: KeyboardEvent) => void) | null = null;
        var closePop = function () {
            if (openPop) { openPop.remove(); openPop = null; }
            if (onDocDown) { document.removeEventListener("pointerdown", onDocDown, true); onDocDown = null; }
            if (onDocKey) { document.removeEventListener("keydown", onDocKey, true); onDocKey = null; }
        };
        btn.addEventListener('click', function () {
            if (ctx.node.locked) return;
            if (openPop) { closePop(); return; }
            openPop = buildPopover(ctx, ctl, current, closePop);
            head.after(openPop);
            onDocDown = function (ev: Event) {
                var target = ev.target as Node | null;
                if (openPop && target && (openPop.contains(target) || btn.contains(target))) return;
                closePop();
            };
            onDocKey = function (ev: KeyboardEvent) {
                if (ev.key === "Escape") { ev.preventDefault(); closePop(); btn.focus(); }
            };
            document.addEventListener("pointerdown", onDocDown, true);
            document.addEventListener("keydown", onDocKey, true);
        });
    });
}