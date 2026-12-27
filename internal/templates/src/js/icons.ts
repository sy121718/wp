/**
 * icons-local.ts — 内置图标库的**行为**部分（数据由 Go 生成，见 generated-*.ts）。
 *
 * 全局命名空间 window.WPIcons：
 *   names / categories / svg(name) / label(name) / categoryOf(name) / filter(...) / picker(opts)
 *
 * 数据来源分工（唯一真源在 Go）：
 *   SVG 内容  ← pkg/view/ui/icons/svg/*.svg           → generated-icons.ts
 *   分类/标签 ← pkg/view/ui/icons/catalog.go           → generated-meta.ts
 *
 * 两边由 go run ./cmd/icon-catalog 生成、-check 校验；本文件只留查询逻辑与
 * 选择器 UI。为什么不再手工维护列表：三份数据靠人肉同步时已经漂过一次
 * （Go 的 filter 搜 keywords、前端的只搜名字与标签），而那类漂移不会报错，
 * 只表现为「搜不到某个图标」。
 */
import { ICONS } from './icons/generated-icons.js';
import {
    CATEGORY_LABELS,
    CATEGORY_OF,
    CATEGORY_ORDER,
    KEYWORDS,
    LABELS,
} from './icons/generated-meta.js';

/** picker 的选项。onPick 在用户选择时回调（清空时给空串）。 */
interface IconPickerOptions {
    value?: string;
    placeholder?: string;
    allowEmpty?: boolean;
    onPick?: (name: string) => void;
}

/** picker 返回的挂载节点与取值器。 */
interface IconPickerHandle {
    el: HTMLElement;
    readonly value: string;
    set(name: string): void;
}

/** window.WPIcons 的完整形状：数据表 + 查询 + 选择器。 */
interface WPIconsApi {
    names: string[];
    categories: string[];
    categoryLabel(category: string): string;
    categoryOf(name: string): string;
    svg(name: string): string;
    label(name: string): string;
    styleOf(name: string): 'filled' | 'outlined';
    filter(category: string, style: string, keyword: string): string[];
    picker(opts?: IconPickerOptions): IconPickerHandle;
}

(function () {
    'use strict';
    const uiWords = globalThis.document?.getElementById?.('words-ui')?.dataset;

    const api: WPIconsApi = {
        names: Object.keys(ICONS),
        categories: CATEGORY_ORDER.slice(),
        categoryLabel: function (c: string) { return CATEGORY_LABELS[c] || c; },
        categoryOf: function (name: string) { return CATEGORY_OF[name] || ''; },
        svg: function (name: string) { return ICONS[name] || ''; },
        label: function (name: string) { return LABELS[name] || name; },
        // styleOf(name) 返回风格：-fill 结尾 → filled，否则 outlined。
        styleOf: function (name: string) { return /-fill$/.test(name) ? 'filled' : 'outlined'; },

        // filter 与 Go 的 icons.FilterIcons 行为一致：名字 / 中文标签 / 关键词
        // 三者任一命中即可。keywords 里是英文别名（例如 zoom-in 的
        // "magnifying glass"），跨语言检索靠它。
        filter: function (category: string, style: string, keyword: string) {
            var kw = (keyword || '').toLowerCase().trim();
            var self = api;
            return Object.keys(ICONS).filter(function (name: string) {
                if (category && CATEGORY_OF[name] !== category) return false;
                if (style && self.styleOf(name) !== style) return false;
                if (kw) {
                    if (name.toLowerCase().indexOf(kw) >= 0) return true;
                    if ((LABELS[name] || '').toLowerCase().indexOf(kw) >= 0) return true;
                    var aliases = KEYWORDS[name] || [];
                    for (var i = 0; i < aliases.length; i++) {
                        if (String(aliases[i]).toLowerCase().indexOf(kw) >= 0) return true;
                    }
                    return false;
                }
                return true;
            });
        },

        /**
         * picker(opts) 通用图标选择器：按钮 + 弹层（搜索 / 分类 / 网格 / 清除）。
         * opts: { value, placeholder, allowEmpty, onPick(name) }
         * 返回 { el, value, set(name) }：el 为挂载节点，onPick 在用户选择时回调。
         *
         * 供后台表单（菜单/目录/按钮图标）与工作台复用；样式见 theme.css 的 .sky-ip-*。
         */
        picker: function (opts?: IconPickerOptions): IconPickerHandle {
            var o: IconPickerOptions = opts || {};
            var self = api;
            var current = o.value || '';

            var root = document.createElement('div');
            root.className = 'sky-ip';

            var btn = document.createElement('button');
            btn.type = 'button';
            btn.className = 'sky-ip-btn';

            var pop = document.createElement('div');
            pop.className = 'sky-ip-pop';
            pop.hidden = true;

            var search = document.createElement('input');
            search.type = 'text';
            search.className = 'form-input form-input--sm sky-ip-search';
            search.placeholder = (uiWords?.uiFindIcon || '搜索图标（名称或中文）');

            search.setAttribute('aria-label', search.placeholder);

            var cats = document.createElement('div');
            cats.className = 'sky-ip-cats';

            var grid = document.createElement('div');
            grid.className = 'sky-ip-grid';

            var foot = document.createElement('div');
            foot.className = 'sky-ip-foot';
            var clearBtn = document.createElement('button');
            clearBtn.type = 'button';
            clearBtn.className = 'sky-ip-clear';
            clearBtn.textContent = (uiWords?.uiClearIcon || '清除图标');
            foot.appendChild(clearBtn);

            var state = { category: '', keyword: '' };

            function renderBtn() {
                btn.innerHTML = '';
                if (current) {
                    var nm = document.createElement('span');
                    nm.className = 'sky-ip-name';
                    if (self.svg(current)) {
                        var ic = document.createElement('span');
                        ic.className = 'sky-ip-preview';
                        ic.innerHTML = self.svg(current);   // SVG 来自常量，白名单内
                        btn.appendChild(ic);
                        nm.textContent = self.label(current);
                    } else {
                        // 库外图标名（如历史数据 i-ep:set-up）：保留原值，仅无法预览。
                        nm.textContent = (uiWords?.uiReplaceIcon || '{name}（当前图标库无此项，可重新选择）').replace('{name}', () => String(current));
                    }
                    btn.appendChild(nm);
                } else {
                    var ph = document.createElement('span');
                    ph.className = 'sky-ip-name is-empty';
                    ph.textContent = o.placeholder || (uiWords?.uiPickIcon || '选择图标（可不选）');
                    btn.appendChild(ph);
                }
            }

            function renderGrid() {
                grid.innerHTML = '';
                var names = self.filter(state.category, '', state.keyword);
                var limit = 160;
                names.slice(0, limit).forEach(function (name) {
                    var cell = document.createElement('button');
                    cell.type = 'button';
                    cell.className = 'sky-ip-cell';
                    cell.title = self.label(name);
                    cell.innerHTML = self.svg(name);
                    if (name === current) cell.classList.add('is-active');
                    cell.addEventListener('click', function () {
                        current = name;
                        renderBtn();
                        renderGrid();
                        close();
                        if (o.onPick) o.onPick(name);
                    });
                    grid.appendChild(cell);
                });
                if (names.length > limit) {
                    var more = document.createElement('div');
                    more.className = 'sky-ip-more';
                    more.textContent = (uiWords?.uiIconLimit || '仅显示前 {limit} 个，请用搜索缩小范围（共 {total} 个）').replace('{limit}', () => String(limit)).replace('{total}', () => String(names.length));
                    grid.appendChild(more);
                }
                if (!names.length) {
                    var empty = document.createElement('div');
                    empty.className = 'sky-ip-more';
                    empty.textContent = (uiWords?.wbCtl110 || '没有匹配的图标');
                    grid.appendChild(empty);
                }
            }

            function renderCats() {
                cats.innerHTML = '';
                var all = document.createElement('button');
                all.type = 'button';
                all.className = 'sky-ip-cat' + (state.category === '' ? ' is-active' : '');
                all.textContent = (uiWords?.medTreeAll || '全部');
                all.addEventListener('click', function () { state.category = ''; renderCats(); renderGrid(); });
                cats.appendChild(all);
                (self.categories || []).forEach(function (c: string) {
                    var b = document.createElement('button');
                    b.type = 'button';
                    b.className = 'sky-ip-cat' + (state.category === c ? ' is-active' : '');
                    b.textContent = self.categoryLabel(c);
                    b.addEventListener('click', function () { state.category = c; renderCats(); renderGrid(); });
                    cats.appendChild(b);
                });
            }

            function open() {
                pop.hidden = false;
                root.classList.add('is-open');
                renderCats();
                renderGrid();
                search.focus();
            }
            function close() {
                pop.hidden = true;
                root.classList.remove('is-open');
            }

            btn.addEventListener('click', function (e) {
                e.stopPropagation();
                if (pop.hidden) open(); else close();
            });
            search.addEventListener('input', function () {
                state.keyword = search.value;
                renderGrid();
            });
            clearBtn.addEventListener('click', function () {
                current = '';
                renderBtn();
                renderGrid();
                close();
                if (o.onPick) o.onPick('');
            });
            pop.addEventListener('click', function (e) { e.stopPropagation(); });
            // 自清理监听（同 core.js 的 colorPicker）：控件被移除后自行注销，
            // 否则每次打开一次图标选择器就向 document 挂一个永不释放的监听器。
            document.addEventListener('click', function onDocClick() {
                if (!document.documentElement.contains(root)) {
                    document.removeEventListener('click', onDocClick);
                    return;
                }
                close();
            });

            pop.appendChild(search);
            pop.appendChild(cats);
            pop.appendChild(grid);
            pop.appendChild(foot);
            root.appendChild(btn);
            root.appendChild(pop);
            renderBtn();

            return {
                el: root,
                get value() { return current; },
                set: function (v: string) { current = v || ''; renderBtn(); }
            };
        }

    };
    window.WPIcons = api;
})();
