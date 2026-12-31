// 商品和文章共用有序选择器。仅保存 ID，回显和关键词查询互不覆盖。
import { get, commit } from './base.js';
import type { ControlContext } from './base.ts';
import { getHost } from '../../core.js';
import type { ArticleSearchQuery } from '../../core.ts';
import { wbText, wbFormat } from '../../i18n.js';

/** 输入防抖：边打字边发请求会把检查器打成一串迟到响应。 */
const SEARCH_DEBOUNCE_MS = 300;
/** 一次候选的条数：够翻一屏就够挑了，再多也只会淹掉已选区。 */
const SEARCH_LIMIT = 20;

/** splitIDs 把存储值拆成 uuid 列表（空值、多余逗号与空白都不算条目）。 */
function splitIDs(value: string): string[] {
    var out: string[] = [];
    value.split(',').forEach(function (part) {
        var id = part.trim();
        if (id && out.indexOf(id) < 0) out.push(id);
    });
    return out;
}

/** formatUpdatedAt 把 unix 毫秒画成「YYYY-MM-DD HH:mm」（时间显示格式归控件）。 */
function formatUpdatedAt(ms: number): string {
    if (!ms) return '';
    var d = new Date(ms);
    if (isNaN(d.getTime())) return '';
    var pad = function (n: number): string { return n < 10 ? '0' + n : String(n); };
    return d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate()) +
        ' ' + pad(d.getHours()) + ':' + pad(d.getMinutes());
}

/** shortID 是标题还没回填时的占位：认得出是哪一条，又不至于撑破一行。 */
function shortID(id: string): string {
    return id.slice(0, 8) + '…';
}

type ListChoice = { id:string; title:string; detail:string; updatedAt?:number };

export function listPickerControl(ctx: ControlContext, kind: 'articlepicker' | 'productpicker', path: string): void {
    const product = kind === 'productpicker';
    const limit = product ? 50 : 60;
    const label = product ? wbText('wbFeedPickGoods','指定商品') : wbText('wbFeedPickPosts','指定文章');
    async function search(query: ArticleSearchQuery): Promise<ListChoice[]> {
        const host = getHost();
        if (product) {
            if (!host.searchProducts) throw new Error(wbText('wbProductFind', '商品搜索失败，请稍后重试。'));
            const results = await host.searchProducts(query);
            return results.map(({id, name, sku}) => ({id, title:name, detail:sku.trim()}));
        }
        if (!host.searchArticles) throw new Error(wbText('wbWid278', '当前宿主未提供文章搜索'));
        const results = await host.searchArticles(query);
        return results.map(({id, title, slug, updatedAt}) => ({id, title, detail:slug, updatedAt}));
    }
    var readonly = !!ctx.node.locked;
    var ids: string[] = splitIDs(get(ctx, path) == null ? '' : String(get(ctx, path)));
    var titles: Record<string, ListChoice> = Object.create(null);
    var hits: ListChoice[] = [];
    var seq = 0;             // 候选搜索只认最后一次输入，标题回填独立完成
    var mountedDocument = ctx.self.doc;
    function active(): boolean {
        return wrap.isConnected && ctx.self.doc === mountedDocument && ctx.self.findNode(ctx.node.id) === ctx.node &&
            ctx.self.selectedId === ctx.node.id && ctx.node.props?.dataMode !== 'static';
    }
    var timer: number | null = null;
    var status = '';         // 候选区状态文案（搜索中 / 命中数 / 空）

    var wrap = document.createElement('div'); wrap.className = 'wb-field';
    var cap = document.createElement('label'); cap.textContent = label; wrap.appendChild(cap);

    var box = document.createElement('div'); box.className = 'wb-ap';
    wrap.appendChild(box);

    // ---- 搜索框 + 候选区 ----
    var input = document.createElement('input');
    input.type = 'search'; input.className = 'form-input form-input--sm'; input.placeholder = product ? wbText('wbFeedSearch', '搜索商品名称或 SKU') : wbText('wbWid279', '搜索文章标题…');
    input.disabled = readonly;
    box.appendChild(input);

    var hint = document.createElement('p'); hint.className = 'wb-ap-status';
    hint.setAttribute('role', 'status');
    box.appendChild(hint);

    var hitList = document.createElement('div'); hitList.className = 'wb-ap-hits';
    box.appendChild(hitList);

    // ---- 已选区 ----
    var picked = document.createElement('div'); picked.className = 'wb-ap-picked';
    box.appendChild(picked);

    function paintStatus(pending: boolean): void {
        hint.textContent = pending ? wbText('wbWid280', '搜索中…') : status;
    }

    function paintHits(): void {
        hitList.textContent = '';
        hits.forEach(function (hit) {
            var row = document.createElement('button');
            row.type = 'button'; row.className = 'wb-ap-hit';
            var chosen = ids.includes(hit.id);
            row.disabled = readonly || !chosen && ids.length >= limit;
            row.setAttribute('aria-disabled',String(row.disabled || chosen));
            if (chosen) row.classList.add('is-picked');
            var title = document.createElement('span'); title.className = 'wb-ap-hit-title';
            title.textContent = hit.title || wbText('wbWid281', '（无标题）');
            row.appendChild(title);
            if (hit.detail) {
                var slug = document.createElement('span'); slug.className = 'wb-ap-hit-slug';
                slug.textContent = hit.detail;
                row.appendChild(slug);
            }
            if (hit.updatedAt) {
                const stamp = document.createElement('span'); stamp.className = 'wb-ap-hit-time';
                stamp.textContent = formatUpdatedAt(hit.updatedAt);
                row.appendChild(stamp);
            }
            if (chosen) {
                var badge = document.createElement('span'); badge.className = 'wb-ap-hit-flag';
                badge.textContent = wbText('wbWid282', '已选');
                row.appendChild(badge);
            }
            row.addEventListener('click', function () {
                if (!active() || chosen || ids.length >= limit || !hitList.contains(row)) return;
                input.focus({preventScroll:true});
                write(ids.concat([hit.id]));
            });
            hitList.appendChild(row);
        });
    }

    function paintPicked(): void {
        picked.textContent = '';
        if (!ids.length) {
            var empty = document.createElement('p'); empty.className = 'wb-ap-empty';
            empty.textContent = product ? wbText('wbFeedByRule', '不指定时按下方条件展示。') : wbText('wbWid285', '不指定时按下方条件展示文章。');
            picked.appendChild(empty);
            return;
        }
        const head = document.createElement('div'); head.className = 'wb-ap-pick-head';
        head.textContent = product
            ? wbFormat(wbText('wbFeedCount', '已选 {count}/50 件 · 仅按所选顺序展示'), {count:ids.length})
            : wbFormat(wbText('wbWid283', '已选 {count} 篇 · 顺序即展示顺序'), { count: ids.length });
        picked.appendChild(head);
        if (product) {
            const note = document.createElement('p'); note.className = 'wb-ap-empty';
            note.textContent = wbText('wbFeedRestore','全部移除后恢复原筛选条件。');
            picked.appendChild(note);
        }
        var list = document.createElement('ol'); list.className = 'wb-ap-list';
        ids.forEach(function (id, idx) {
            var row = document.createElement('li'); row.className = 'wb-ap-row';
            var no = document.createElement('span'); no.className = 'wb-ap-idx'; no.textContent = String(idx + 1);
            row.appendChild(no);
            var main = document.createElement('div'); main.className = 'wb-ap-main';
            var title = document.createElement('span'); title.className = 'wb-ap-title';
            var known = titles[id];
            title.textContent = known && known.title ? known.title : shortID(id);
            if (!known) title.classList.add('is-pending');
            main.appendChild(title);
            if (known && known.detail) {
                var slug = document.createElement('span'); slug.className = 'wb-ap-slug';
                slug.textContent = known.detail;
                main.appendChild(slug);
            }
            row.appendChild(main);
            var acts = document.createElement('span'); acts.className = 'wb-ap-act';
            acts.appendChild(actButton('↑', wbText('wbWid215', '上移'), idx === 0, function () {
                write(move(ids, idx, idx - 1));
            }));
            acts.appendChild(actButton('↓', wbText('wbWid216', '下移'), idx === ids.length - 1, function () {
                write(move(ids, idx, idx + 1));
            }));
            acts.appendChild(actButton('×', wbText('wbWid286', '移除'), false, function () {
                var next = ids.slice(); next.splice(idx, 1); write(next);
            }));
            row.appendChild(acts);
            list.appendChild(row);
        });
        picked.appendChild(list);
    }

    function actButton(text: string, title: string, disabled: boolean, run: () => void): HTMLButtonElement {
        var b = document.createElement('button');
        b.type = 'button'; b.className = 'btn btn-ghost btn-icon wb-ap-btn'; b.textContent = text; b.title = title;
        b.disabled = disabled || readonly;
        b.setAttribute('aria-label', title);
        b.addEventListener('click', () => { if (picked.contains(b)) run(); });
        return b;
    }

    function move(list: string[], from: number, to: number): string[] {
        if (to < 0 || to >= list.length || from === to) return list;
        var next = list.slice();
        var moved = next.splice(from, 1)[0];
        next.splice(to, 0, moved);
        return next;
    }

    function write(next: string[]): void {
        if (!active() || readonly || ctx.node.locked || next.length > limit) return;
        ids = next;
        commit(ctx, path, ids.join(','));
        paintHits();
        paintPicked();
    }

    // 已选项按 ID 独立回填。只有开始搜索才取默认候选。
    function bootstrap(): void {
        var wanted = ids.filter(function (id) { return !titles[id]; });
        if (wanted.length) {
            search({ q: '', limit: wanted.length, ids: wanted }).then(function (rows) {
                if (!active()) return;
                rows.forEach(function (row) { titles[row.id] = row; });
                paintPicked();
            }, function () { /* 回填失败只影响标题，不影响已选值 */ });
        }
    }

    function runSearch(keyword: string): void {
        if (!active()) return;
        var mine = ++seq;
        status = '';
        paintStatus(true);
        search({ q: keyword, limit: SEARCH_LIMIT }).then(function (rows) {
            if (mine !== seq || !active()) return;
            rows.forEach(function (row) { titles[row.id] = row; });
            hits = rows;
            status = product
                ? rows.length ? wbFormat(wbText('wbFeedHits', '找到 {count} 件商品'), {count:rows.length}) : wbText('wbNoProducts', '没有找到已发布商品，请换个关键词。')
                : rows.length ? wbFormat(wbText('wbWid287', '命中 {count} 篇'), {count:rows.length}) : wbText('wbWid288', '没有匹配的文章');
            paintStatus(false);
            paintHits();
            paintPicked();
        }, function (err: unknown) {
            if (mine !== seq || !active()) return;
            hits = [];
            status = err instanceof Error ? err.message : wbText('wbWid289', '搜索失败，请重试');
            paintStatus(false);
            paintHits();
        });
    }

    function open(): void {
        hint.hidden = hitList.hidden = false;
        if (!seq && timer === null) runSearch(input.value.trim());
    }
    function close(): void {
        hint.hidden = hitList.hidden = true;
    }
    close();
    input.addEventListener('focus', open);
    input.addEventListener('click', open);
    box.addEventListener('focusout', event => {
        if (!(event.relatedTarget instanceof Node) || !box.contains(event.relatedTarget)) close();
    });
    box.addEventListener('keydown', event => {
        if (event.key === 'Escape' && !hitList.hidden) {
            event.preventDefault(); event.stopPropagation(); input.focus(); close();
        }
    });
    input.addEventListener('input', function () {
        hint.hidden = hitList.hidden = false;
        hits = [];
        paintHits();
        paintStatus(true);
        ++seq; // 输入立即作废旧响应，不等防抖计时结束
        if (timer !== null) window.clearTimeout(timer);
        var keyword = input.value.trim();
        timer = window.setTimeout(function () { timer = null; runSearch(keyword); }, SEARCH_DEBOUNCE_MS);
    });

    ctx.panel.appendChild(wrap);
    paintPicked();
    bootstrap();
}
