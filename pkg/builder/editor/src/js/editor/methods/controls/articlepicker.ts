// editor/methods/controls/articlepicker.js — 文章选择器（core.articleList 的「指定文章」）。
//
// 值是逗号分隔的文章 uuid，**顺序即展示顺序**。界面三段：
//   搜索框（300ms 防抖）→ 候选列表（标题 + slug + 更新时间，点一下加入）→ 已选区（序号 / 上移 / 下移 / 删除）。
//
// 为什么不是一个下拉：候选集是整库文章，几千篇时铺全量列表既拉不动也挑不出来，
// 所以只给「按标题现搜」这一条路；关键词为空时给最近更新的一屏当默认候选。
//
// 端点不在工具里：搜索经宿主端口 getHost().searchArticles，工具只认事实字段。
// 标题也不从值里推 —— 值只有 uuid，标题靠 searchArticles({ ids }) 回填。
import { get, commit } from './base.js';
import type { ControlContext } from './base.ts';
import { getHost } from '../../core.js';
import type { ArticleOption, ArticleSearchQuery } from '../../core.ts';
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

function searchArticles(query: ArticleSearchQuery): Promise<ArticleOption[]> {
    var fn = getHost().searchArticles;
    if (typeof fn !== 'function') return Promise.reject(new Error(wbText('wbWid278', '当前宿主未提供文章搜索')));
    return fn(query);
}

/** articlePickerControl 渲染「指定文章」面板：搜标题 → 多选 → 调顺序。 */
export function articlePickerControl(ctx: ControlContext, label: string, path: string): void {
    var readonly = !!ctx.node.locked;
    var ids: string[] = splitIDs(get(ctx, path) == null ? '' : String(get(ctx, path)));
    var titles: Record<string, ArticleOption> = {};
    var hits: ArticleOption[] = [];
    var seq = 0;             // 候选搜索只认最后一次输入，标题回填独立完成
    var mountedDocument = ctx.self.doc;
    function active(): boolean {
        return wrap.isConnected && ctx.self.doc === mountedDocument && ctx.self.findNode(ctx.node.id) === ctx.node;
    }
    var timer: number | null = null;
    var status = '';         // 候选区状态文案（搜索中 / 命中数 / 空）

    var wrap = document.createElement('div'); wrap.className = 'wb-field';
    var cap = document.createElement('label'); cap.textContent = label; wrap.appendChild(cap);

    var box = document.createElement('div'); box.className = 'wb-ap';
    wrap.appendChild(box);

    // ---- 搜索框 + 候选区 ----
    var input = document.createElement('input');
    input.type = 'search'; input.className = 'wb-ap-q'; input.placeholder = wbText('wbWid279', '搜索文章标题…');
    input.disabled = readonly;
    box.appendChild(input);

    var hint = document.createElement('p'); hint.className = 'wb-ap-status';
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
            row.disabled = readonly;
            var chosen = ids.indexOf(hit.id) >= 0;
            if (chosen) row.classList.add('is-picked');
            var title = document.createElement('span'); title.className = 'wb-ap-hit-title';
            title.textContent = hit.title || wbText('wbWid281', '（无标题）');
            row.appendChild(title);
            if (hit.slug) {
                var slug = document.createElement('span'); slug.className = 'wb-ap-hit-slug';
                slug.textContent = hit.slug;
                row.appendChild(slug);
            }
            var stamp = document.createElement('span'); stamp.className = 'wb-ap-hit-time';
            stamp.textContent = formatUpdatedAt(hit.updatedAt);
            row.appendChild(stamp);
            if (chosen) {
                var badge = document.createElement('span'); badge.className = 'wb-ap-hit-flag';
                badge.textContent = wbText('wbWid282', '已选');
                row.appendChild(badge);
            }
            row.addEventListener('click', function () {
                if (chosen) return;
                write(ids.concat([hit.id]));
                if (!titles[hit.id]) titles[hit.id] = hit;
                paintHits();
                paintPicked();
            });
            hitList.appendChild(row);
        });
    }

    function paintPicked(): void {
        picked.textContent = '';
        var head = document.createElement('div'); head.className = 'wb-ap-pick-head';
        head.textContent = ids.length
            ? wbFormat(wbText('wbWid283', '已选 {count} 篇 · 顺序即展示顺序'), { count: ids.length })
            : wbText('wbWid284', '还没有指定文章');
        picked.appendChild(head);
        if (!ids.length) {
            var empty = document.createElement('p'); empty.className = 'wb-ap-empty';
            empty.textContent = wbText('wbWid285', '在上方搜索标题，点一下结果就加进来；不选则按组件的默认取文逻辑。');
            picked.appendChild(empty);
            return;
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
            if (known && known.slug) {
                var slug = document.createElement('span'); slug.className = 'wb-ap-slug';
                slug.textContent = known.slug;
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
                paintHits();
            }));
            row.appendChild(acts);
            list.appendChild(row);
        });
        picked.appendChild(list);
    }

    function actButton(text: string, title: string, disabled: boolean, run: () => void): HTMLButtonElement {
        var b = document.createElement('button');
        b.type = 'button'; b.className = 'wb-ap-btn'; b.textContent = text; b.title = title;
        b.disabled = disabled || readonly;
        b.addEventListener('click', run);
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
        if (!active()) return;
        ids = next;
        commit(ctx, path, ids.join(','));
        paintPicked();
    }

    // 初次打开：先回填已选项的标题，再给一屏最近更新当默认候选。
    function bootstrap(): void {
        var wanted = ids.filter(function (id) { return !titles[id]; });
        if (wanted.length) {
            searchArticles({ q: '', limit: wanted.length, ids: wanted }).then(function (rows) {
                if (!active()) return;
                rows.forEach(function (row) { titles[row.id] = row; });
                paintPicked();
            }, function () { /* 回填失败只影响标题，不影响已选值 */ });
        }
        runSearch('');
    }

    function runSearch(keyword: string): void {
        var mine = ++seq;
        status = '';
        paintStatus(true);
        searchArticles({ q: keyword, limit: SEARCH_LIMIT }).then(function (rows) {
            if (mine !== seq || !active()) return;
            rows.forEach(function (row) { titles[row.id] = row; });
            hits = rows;
            status = rows.length ? wbFormat(wbText('wbWid287', '命中 {count} 篇'), { count: rows.length }) : wbText('wbWid288', '没有匹配的文章');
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

    input.addEventListener('input', function () {
        ++seq; // 输入立即作废旧响应，不等防抖计时结束
        if (timer !== null) window.clearTimeout(timer);
        var keyword = input.value.trim();
        timer = window.setTimeout(function () { timer = null; runSearch(keyword); }, SEARCH_DEBOUNCE_MS);
    });

    ctx.panel.appendChild(wrap);
    paintPicked();
    bootstrap();
}
