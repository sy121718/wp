// 后台常驻外壳、批量选择和通用表单行为。页面专属交互在 ui/admin-lazy.ts 登记。
(function () {
    'use strict';

    /* ===== 侧边栏：一级图标切换 / 三角展开 / 菜单点击收起 / 内容区点击收起 / Esc 收起 / 固定 ===== */
    (function initSidebar() {
        var rail = document.querySelector('.rail');
        // subnav 仅在当前页有二级内容时渲染；仪表盘这类直接链接页没有它，
        // 此时一级图标点击走「跳转到该组第一个页面」分支（见下方）。
        var subnav = document.querySelector('.subnav');
        if (!rail) return;
        // const 别名：闭包里保持非空类型（运行时与 rail 是同一节点）。
        const railEl = rail;

        // 窄屏（<1024px）导航是覆盖式抽屉（theme.css 的断点段 + 下方的 initNavDrawer）：
        // 抽屉开合只认 body.nav-open，桌面收起态只在当前页生效，不写 cookie、也不参与窄屏。
        var mobileNav = window.matchMedia('(max-width: 1023px)');

        var pinned = document.body.classList.contains('sidebar-pinned') ||
                     document.cookie.indexOf('sidebar_pinned=1') >= 0;

        function setCookie(name: string, value: string) {
            document.cookie = name + '=' + value + '; path=/; max-age=31536000; SameSite=Lax';
        }
        function setCollapsed(v: boolean) {
            // 窄屏：rail / subnav 是覆盖式抽屉（theme.css 断点段），开合只认 body.nav-open。
            // 桌面收起态只在当前页生效、不落 cookie：页面落到有二级栏的分组时必须默认展开，
            // 否则用户点一级菜单后看不到二级菜单，还得再点一次。跨页持久化只保留固定的 pin。
            if (mobileNav.matches) return;
            document.body.classList.toggle('sidebar-collapsed', v);
        }
        // 文案由服务端按请求语言渲染进 data-label-*/data-hint-*（sys_i18n shell.sidebar.*）；
        // 属性缺失时回退中文原文，保证不出现空白（多语言 P1 第二步）。
        function labelOf(btn: HTMLElement | null, key: string, fallback: string): string {
            return (btn && btn.dataset && btn.dataset[key]) || fallback;
        }
        function applyPin() {
            document.body.classList.toggle('sidebar-pinned', pinned);
            var btn = document.getElementById('pinBtn');
            if (btn) {
                btn.classList.toggle('is-on', pinned);
                var txt = document.getElementById('pinText');
                if (txt) txt.textContent = labelOf(btn, pinned ? 'labelPinned' : 'labelPin', pinned ? '已固定' : '固定侧栏');
                var hint = document.getElementById('pinHint');
                if (hint) hint.textContent = labelOf(btn, pinned ? 'hintPinned' : 'hintUnpinned', pinned ? '点击空白处不收起' : '点击空白处收起');
            }
            setCookie('sidebar_pinned', pinned ? '1' : '0');
        }

        // 一级图标：点某个分组 = 直接落到该分组第一个可点的二级菜单（没有可导航项才退回原地切换分组）。
        // 例外：点的是「当前所在分组」且桌面端 → 保持「点一下收起 / 再点展开」的侧栏手势，不跳转
        // （人已经在这一组里，再跳只在组内换页，反而丢上下文）。窄屏整栏在抽屉里，没有可收起的目标。
        var activeGroup = document.querySelector<HTMLElement>('.subnav-group.is-active');
        var currentKey = activeGroup ? activeGroup.dataset.group : null;
        railEl.addEventListener('click', function (e) {
            var btn = (e.target as Element).closest<HTMLElement>('.rail-btn[data-group]');
            if (!btn) return;
            var key = btn.getAttribute('data-group');
            var first = btn.getAttribute('data-first-url');
            if (key !== null && key === currentKey && document.querySelector('.subnav')) {
                if (mobileNav.matches) return;
                setCollapsed(!document.body.classList.contains('sidebar-collapsed'));
                return;
            }
            // 其他分组（以及当前页没有二级栏时的任意分组）：直接导航，
            // 目标页服务端会按当前路径渲染该组的二级栏（HasSubnav）。
            if (first && !first.startsWith('//')) {
                try {
                    var targetURL = new URL(first, location.href);
                    if (targetURL.origin === location.origin && (targetURL.protocol === 'http:' || targetURL.protocol === 'https:')) {
                        location.href = targetURL.href;
                        return;
                    }
                } catch (_e) {
                    // 非法导航地址直接回退为原地切换分组
                }
            }
            // 该分组下没有可导航路径（例如只有目录）→ 退化为原地切换分组。
            currentKey = key;
            Array.prototype.forEach.call(railEl.querySelectorAll<HTMLElement>('.rail-btn'), function (b: HTMLElement) {
                b.classList.toggle('is-active', b === btn);
            });
            Array.prototype.forEach.call(document.querySelectorAll<HTMLElement>('.subnav-group'), function (g: HTMLElement) {
                g.classList.toggle('is-active', g.getAttribute('data-group') === key);
            });
            setCollapsed(false);
        });

        // 展开/收起三级子菜单：
        // 1) 点击右侧箭头始终切换；
        // 2) 点击无链接父级分组（.is-group）整条直接切换；
        // 3) 点击带链接的父级项整条：若当前收起或已在当前页，先切换子菜单展开/收起，不必精准去点右侧小箭头。
        if (subnav) subnav.addEventListener('click', function (e) {
            var target = e.target as Element;
            var toggle = target.closest<HTMLElement>('.tree-toggle');
            if (toggle) {
                e.preventDefault();
                e.stopImmediatePropagation();
                toggle.closest<HTMLElement>('.tree-node')!.classList.toggle('is-open');
                return;
            }
            var rowLink = target.closest<HTMLElement>('.tree-node.has-children > .tree-link');
            if (rowLink) {
                var node = rowLink.closest<HTMLElement>('.tree-node');
                if (!node) return;
                var isGroup = rowLink.classList.contains('is-group');
                var isCurrent = rowLink.getAttribute('aria-current') === 'page';
                if (isGroup || isCurrent || !node.classList.contains('is-open')) {
                    e.preventDefault();
                    e.stopImmediatePropagation();
                    node.classList.toggle('is-open');
                    return;
                }
            }
        });

        // 点菜单项不再预先收起侧栏：收起态不跨页保存，新页面服务端渲染时又默认展开，
        // 先收再放会让内容区在换页瞬间来回变宽，观感很跳。新页面的内容入场由 theme.css 处理。

        // 点击内容区「空白处」收起侧栏——补全「只能点一级图标关闭」的缺口。
        // 已固定（pin）时不关；抽屉遮罩层点击由抽屉自身处理，不在此列。
        // 只认空白：控件、链接、卡片、表格上的点击不收起（固定按钮的提示语本来写的就是
        // 「点击空白处收起」）。此前任意点击都会收，点「新建」开抽屉时会先把侧栏抽走，
        // 内容区瞬间变宽（实测 CLS 0.03~1.33，动画里能看到 flex-basis）。
        var mainArea = document.querySelector('.admin-main');
        if (mainArea) {
            mainArea.addEventListener('click', function (e) {
                if (mobileNav.matches) return;
                if (pinned) return;
                if (document.body.classList.contains('sidebar-collapsed')) return;
                var t = e.target as Element | null;
                if (t && t.closest && t.closest('a, button, input, select, textarea, label, summary, form, dialog, table, .card, [role="button"], [role="tab"], [role="menuitem"], [contenteditable="true"]')) return;
                setCollapsed(true);
            });
        }

        // Esc 关闭侧栏（键盘习惯）。抽屉或浮层打开时优先关顶层，不连带收侧栏；固定时不关。
        document.addEventListener('keydown', function (e) {
            if (e.key !== 'Escape') return;
            if (mobileNav.matches) return;   // 窄屏由 initNavDrawer 接管（它先捕获并停止冒泡）
            if (pinned) return;
            if (window.WBUI && window.WBUI.layer && window.WBUI.layer.size() > 0) return;
            // 用 drawer-open class 判断（关闭时立即移除）；hidden 属性有 220ms 过渡延迟，
            // 用它会在这段窗口内误判「抽屉仍开着」而漏关侧栏。
            if (document.body.classList.contains('drawer-open')) return;
            if (document.body.classList.contains('sidebar-collapsed')) return;
            setCollapsed(true);
        });

        // 固定按钮
        var pinBtn = document.getElementById('pinBtn');
        if (pinBtn) {
            pinBtn.addEventListener('click', function (e) {
                e.stopPropagation();
                pinned = !pinned;
                applyPin();
                if (pinned) setCollapsed(false);
            });
        }
        applyPin();
    })();

    // 同源整页导航进度条：点击普通后台链接时立即点亮顶部进度条，避免慢查询期间页面僵住或生硬闪烁。
    (function initNavProgress() {
        var bar = document.querySelector<HTMLElement>('[data-request-progress]');
        if (!bar) return;
        document.addEventListener('click', function (e) {
            if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
            var a = (e.target as Element).closest<HTMLAnchorElement>('a[href]');
            if (!a) return;
            if (a.target && a.target !== '_self') return;
            if (a.hasAttribute('download') || a.hasAttribute('data-read-target')) return;
            var href = a.getAttribute('href') || '';
            if (!href || href.charAt(0) === '#' || href.indexOf('javascript:') === 0) return;
            try {
                var url = new URL(a.href, window.location.href);
                if (url.origin !== window.location.origin) return;
                if (url.pathname === window.location.pathname && url.search === window.location.search) return;
            } catch (_) {
                return;
            }
            bar!.hidden = false;
            bar!.classList.add('is-active');
        });
        window.addEventListener('pageshow', function () {
            bar!.classList.remove('is-active');
            bar!.hidden = true;
        });
    })();

    /* ===== 顶栏用户菜单：点击开关，外部点击 / Esc 关闭 =====
       静态标记在 admin/layout.html；这里只维护 hidden 与 aria-expanded。 */
    (function initUserMenu() {
        var root = document.querySelector<HTMLElement>('[data-user-menu]');
        if (!root) return;
        const rootEl = root;
        var rawToggle = root.querySelector<HTMLElement>('[data-user-menu-toggle]');
        var rawPop = root.querySelector<HTMLElement>('[data-user-menu-pop]');
        if (!rawToggle || !rawPop) return;
        const toggle = rawToggle;
        const pop = rawPop;

        function setOpen(open: boolean) {
            pop.hidden = !open;
            rootEl.setAttribute('data-state', open ? 'open' : 'closed');
            toggle.setAttribute('aria-expanded', open ? 'true' : 'false');
            if (window.WBUI && window.WBUI.layer) {
                if (open) {
                    window.WBUI.layer.push('admin-user-menu', {
                        element: pop,
                        trigger: toggle,
                        onDismiss: function () { setOpen(false); }
                    });
                } else {
                    window.WBUI.layer.pop('admin-user-menu');
                }
            }
        }

        toggle.addEventListener('click', function (e) {
            e.stopPropagation();
            setOpen(pop.hidden === true);
        });
        document.addEventListener('click', function (e) {
            if (window.WBUI && window.WBUI.layer) return;
            if (!rootEl.contains(e.target as Node)) setOpen(false);
        });
        document.addEventListener('keydown', function (e) {
            if (window.WBUI && window.WBUI.layer) return;
            if (e.key !== 'Escape' || pop.hidden) return;
            setOpen(false);
            toggle.focus();
        });
    })();

    /* ===== 窄屏导航抽屉（审计 UI-001）=====
       <1024px 时 rail 与 subnav 在 theme.css 的断点段里变成覆盖式抽屉，开合只认 body.nav-open。
       本段只维护状态（开 / 关 / 无障碍属性），不动布局：汉堡切换、遮罩点击关闭、Esc 关闭、
       回到桌面宽度时清理。无 JS 时按钮由 CSS 隐藏（.nav-toggle { display: none }），
       桌面布局与降级路径都不受影响。 */
    (function initNavDrawer() {
        var rawToggle = document.getElementById('navToggle');
        if (!rawToggle) return;
        // const 别名：闭包内保持非空类型（运行时与 rawToggle 是同一节点）。
        const toggle = rawToggle;
        var scrim = document.querySelector('[data-nav-scrim]');
        var mq = window.matchMedia('(max-width: 1023px)');

        // 文案由服务端按请求语言渲染进 data-label-*（sys_i18n shell.nav.*），属性缺失回退中文原文 ——
        // 与固定按钮（pinBtn）同一手法，避免 JS 里再存一份词表。
        function label(key: string, fallback: string): string {
            return (toggle.dataset && toggle.dataset[key]) || fallback;
        }
        function isOpen() {
            return document.body.classList.contains('nav-open');
        }
        function setOpen(open: boolean) {
            document.body.classList.toggle('nav-open', open);
            toggle.setAttribute('aria-expanded', open ? 'true' : 'false');
            var text = label(open ? 'labelClose' : 'labelOpen', open ? '关闭导航' : '打开导航');
            toggle.setAttribute('aria-label', text);
            toggle.title = text;
        }

        toggle.addEventListener('click', function () { setOpen(!isOpen()); });
        if (scrim) scrim.addEventListener('click', function () { setOpen(false); });
        // 捕获阶段并停止冒泡：否则一次 Esc 会同时触发侧栏那条「Esc 收侧栏」，
        // 表现为一次按键关掉两层（抽屉没了、桌面侧栏也被收起）。
        document.addEventListener('keydown', function (e) {
            if (e.key !== 'Escape' || !isOpen()) return;
            if (window.WBUI && window.WBUI.layer && window.WBUI.layer.size() > 0) return;
            e.stopPropagation();
            setOpen(false);
            toggle.focus();
        }, true);
        // 回到桌面宽度：桌面布局不认 body.nav-open，留着会让 aria-expanded 与实际状态不一致。
        function onBreakpoint() { if (!mq.matches) setOpen(false); }
        if (mq.addEventListener) mq.addEventListener('change', onBreakpoint);
        else if (mq.addListener) mq.addListener(onBreakpoint);
    })();
    // 列表图标与图标字段的渲染已随基座扫描执行（js/ui/iconfield.js），
    // 且不再局限在页面加载这一次 —— 局部替换后会重扫。
    // 全局进度与请求生命周期反馈已迁到公共控件 ui/request-progress.js：
    // 后台与工作台共用同一条 [data-request-progress]，写请求的 aria-busy 仍归 write-base。
})();

/* 描述类字段的字数提示（评审规则 admin-ui-logic §9）。
   控件上标 data-counter="<建议上限>"，配套输出元素 data-counter-out="<控件 id>"。
   上限只是**建议值**：超出转警告色，不拦截输入 —— SEO 标题 / 描述超长影响的是
   搜索结果里的展示截断，不是能不能存。 */
(function () {
    // 注意：这里**不能**写「页面加载时找不到字段就直接 return」——描述字段几乎都在抽屉里，
    // 而抽屉内容打开时才进 DOM，初始化时一个都没有。提前返回会把下面的委托监听器
    // 一起跳过，表现是「计数永远是空的」，而且刷新页面不会好（每次加载都提前返回）。
    /** 字数提示作用的可输入控件（input / textarea / select）。 */
    type CountField = HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement;

    function refresh(el: CountField) {
        var out = document.querySelector('[data-counter-out="' + el.id + '"]');
        if (!out) return;
        var max = parseInt(el.getAttribute('data-counter') || '', 10) || 0;
        var n = (el.value || '').length;
        var tpl = out.getAttribute('data-counter-template') || '{n} / {max}';
        out.textContent = tpl.replace('{n}', String(n)).replace('{max}', String(max));
        out.classList.toggle('is-over', max > 0 && n > max);
    }

    // 事件委托 + 抽屉打开时补初始化：描述字段主要出现在抽屉里，而抽屉内容是
    // 打开时才从 <template> 克隆进 DOM 的 —— 只在页面加载时 querySelectorAll 一次，
    // 这些字段永远绑不上（表现为计数一直是空的）。
    document.addEventListener('input', function (e) {
        var t = e.target as CountField | null;
        if (t && t.hasAttribute && t.hasAttribute('data-counter')) refresh(t);
    });
    document.addEventListener('wbui:drawer-open', function () {
        Array.prototype.forEach.call(document.querySelectorAll<CountField>('[data-counter]'), function (el: CountField) { refresh(el); });
    });
    // 注意这里不要把初始化写成「遍历页面加载时找到的字段」——那需要提前查一次
    // querySelectorAll，而抽屉里的字段那时还不存在；真正生效的是上面两个委托监听器。
})();

/* 列表客户端筛选：输入即过滤行，不发请求。
   模板契约：输入框标 [data-filter-input]，可筛选的行标 [data-filter-text="参与匹配的文本"]，
   可选的结果为空提示标 [data-filter-empty]。
   作用域取最近的 .list-card / .card / form —— 一个页面可能有多张列表，互不干扰。
   匹配规则：关键词按空白分词，**全部命中**才算匹配（AND），不区分大小写。
   背景：模板里长期写着「admin.js 按 data-filter-text 匹配」但实现从未落地，
   于是「筛选框」是个死控件 —— 能输入、无反应，且不会报错。 */
(function () {
    function filterScope(el: Element): Element | Document {
        var explicit = el.getAttribute && el.getAttribute('data-filter-scope');
        if (explicit) {
            var target = document.querySelector(explicit);
            if (target) return target;
        }
        // 显式分组即使尚未填入候选，也不能向外查找并筛掉同表单的其他行。
        const group = el.closest?.('[data-filter-group]');
        if (group) return group;
        var cur: Element | null = (el.closest && el.closest('.list-card, .card, form')) || el.parentElement;
        while (cur) {
            if (cur.querySelector && cur.querySelector('[data-filter-text]')) return cur;
            cur = cur.parentElement;
        }
        return document;
    }

    function applyFilter(input: HTMLInputElement) {
        var scope = filterScope(input);
        var raw = (input.value || '').trim().toLowerCase();
        var terms = raw ? raw.split(/\s+/) : [];
        var rows = scope.querySelectorAll<HTMLElement>('[data-filter-text]');
        var shown = 0;
        Array.prototype.forEach.call(rows, function (row: HTMLElement) {
            var hay = (row.getAttribute('data-filter-text') || '').toLowerCase();
            var hit = true;
            for (var i = 0; i < terms.length; i++) {
                if (hay.indexOf(terms[i]) < 0) { hit = false; break; }
            }
            row.hidden = !hit;
            if (hit) shown++;
            // 被筛掉的行不参与批量提交：hidden 只影响显示，浏览器照样会提交隐藏表格行里的
            // checkbox（用 hidden 属性判断做不到）。所以筛掉时把该行的勾选一并撤销，
            // 并让 change 冒泡通知下面的批量选择模块刷新计数与全选态。
            if (!hit && row.querySelector) {
                var box = row.querySelector<HTMLInputElement>('[data-check-item]');
                if (box && box.checked) {
                    box.checked = false;
                    box.dispatchEvent(new Event('change', { bubbles: true }));
                }
            }
        });
        // 空结果提示：让「被筛掉了」与「本来就没数据」在界面上可区分。
        var note = scope.querySelector<HTMLElement>('[data-filter-empty]');
        if (note) note.hidden = !(terms.length > 0 && shown === 0);
    }

    document.addEventListener('input', function (e) {
        var t = e.target as HTMLInputElement | null;
        if (t && t.hasAttribute && t.hasAttribute('data-filter-input')) applyFilter(t);
    });
    // 抽屉注入的列表同样适用（与字数提示同一考虑：不能只在页面加载时绑一次）。
    document.addEventListener('wbui:drawer-open', function () {
        Array.prototype.forEach.call(document.querySelectorAll<HTMLInputElement>('[data-filter-input]'), function (el: HTMLInputElement) { applyFilter(el); });
    });
})();

/* 列表批量选择（评审规则 admin-ui-logic §7 + 通用 table_shell 开关）：
   全文档事件委托：无论初始渲染、局部交换还是无限滚动追加行均开箱即用；
   支持 <form> 包 <table>、外部 form="id" 归属以及纯 .list-card / table[data-selectable]。
   筛选隐藏行（tr.hidden）与 disabled 勾选框不参与全选与计数。 */
(function () {
    function formOf(el: Element): HTMLElement | null {
        var f = (el as HTMLInputElement).form;
        if (f) return f;
        return el.closest ? el.closest<HTMLElement>('form') : null;
    }

    function scopeOf(el: Element): Element | Document {
        // 提交归属由 form 决定，跨表单的勾选框、全选和计数可显式共用同一个界面范围。
        return el.closest?.('[data-bulk-scope]') || formOf(el)
            || (el.closest && (el.closest('.list-card') || el.closest('table[data-selectable]') || el.closest('table')))
            || document;
    }

    function isFormScope(scope: Element | Document): scope is HTMLFormElement {
        return !!scope && (scope as Element).tagName === 'FORM';
    }

    // 原生 elements 依提交归属和文档顺序汇集控件（包括外置控件，排除显式归属其他表单的后代）。
    function itemsOf(scope: Element | Document): HTMLInputElement[] {
        if (!isFormScope(scope)) return Array.from(scope.querySelectorAll<HTMLInputElement>('[data-check-item]'));
        return Array.from(scope.elements).filter((el): el is HTMLInputElement => el.hasAttribute('data-check-item'));
    }

    function checkAllOf(scope: Element | Document): HTMLInputElement | null {
        if (!isFormScope(scope)) return scope.querySelector<HTMLInputElement>('[data-check-all]');
        return Array.from(scope.elements).find((el): el is HTMLInputElement => el.hasAttribute('data-check-all')) || null;
    }

    /* 行是否被客户端筛选藏起来了（applyFilter 把 hidden 设在 <tr> 上）。
       批量选择的作用域是**用户此刻看得见的那批行** —— 隐藏行必须排除在「全选」与
       「全选态判定」之外。 */
    function isFilteredOut(el: Element | null): boolean {
        var tr = el && el.closest ? el.closest<HTMLElement>('tr') : null;
        return !!(tr && tr.hidden);
    }

    function ensureBulkClearBtn(bar: HTMLElement) {
        if (!bar.querySelector) return;
        if (typeof document.createElement !== 'function') return;
        // 勾选态下头部工具栏被原位覆盖：若当前列表支持导出，则在批量条内同步补一个「导出」入口。
        var card = typeof bar.closest === 'function' ? bar.closest<HTMLElement>('.list-card') : null;
        const exportLabel = card?.querySelector?.('template[data-export-url]')?.getAttribute('data-export-label');
        if (exportLabel && !bar.querySelector('[data-list-export]')) {
            var expBtn = document.createElement('button');
            expBtn.type = 'button';
            expBtn.className = 'btn btn-sm bulk-export-btn';
            expBtn.setAttribute('data-list-export', '');
            expBtn.textContent = exportLabel;
            var beforeClear = bar.querySelector('[data-bulk-clear]');
            if (beforeClear) {
                bar.insertBefore(expBtn, beforeClear);
            } else {
                bar.appendChild(expBtn);
            }
        }
        if (bar.querySelector('[data-bulk-clear]')) return;
        var btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'bulk-clear-btn';
        btn.setAttribute('data-bulk-clear', '');
        var label = (document.body && document.body.getAttribute('data-bulk-clear-label')) || '取消选择';
        btn.setAttribute('aria-label', label);
        btn.setAttribute('title', label);
        btn.textContent = '×';
        bar.appendChild(btn);
    }

    function clearBulkOverlay(card: HTMLElement | null) {
        if (!card || !card.classList) return;
        card.classList.remove('is-bulk-active');
        if (card.style && typeof card.style.removeProperty === 'function') {
            card.style.removeProperty('--bulk-head-top');
            card.style.removeProperty('--bulk-head-h');
            card.style.removeProperty('--bulk-head-extra');
        }
    }

    function syncBulkOverlay(bar: HTMLElement | null, checked: number) {
        if (!bar || !bar.classList || typeof bar.closest !== 'function') return;
        var card = bar.closest<HTMLElement>('.list-card');
        if (!card || !card.classList || typeof card.querySelector !== 'function') return;
        var head: HTMLElement | null = null;
        try {
            head = card.querySelector<HTMLElement>(':scope > .list-card-head');
        } catch (e) {
            head = card.querySelector<HTMLElement>('.list-card-head');
        }
        if (!head) {
            clearBulkOverlay(card);
            return;
        }
        if (checked <= 0) {
            clearBulkOverlay(card);
            return;
        }
        ensureBulkClearBtn(bar);
        var headTop = typeof head.offsetTop === 'number' ? head.offsetTop : 0;
        var headH = typeof head.offsetHeight === 'number' ? head.offsetHeight : 0;
        if (card.style && typeof card.style.setProperty === 'function') {
            card.style.setProperty('--bulk-head-top', headTop + 'px');
            card.style.setProperty('--bulk-head-h', headH + 'px');
            card.style.setProperty('--bulk-head-extra', '0px');
        }
        card.classList.add('is-bulk-active');
        // 若中间表单等祖先建立了新的定位包含块，则回退为原有内联展开条，避免错位覆盖。
        if (bar.offsetParent && bar.offsetParent !== card) {
            clearBulkOverlay(card);
            return;
        }
        var barH = typeof bar.offsetHeight === 'number' ? bar.offsetHeight : headH;
        var extra = Math.max(0, Math.ceil(barH - headH));
        if (card.style && typeof card.style.setProperty === 'function') {
            card.style.setProperty('--bulk-head-extra', extra + 'px');
        }
    }

    function refresh(scope: Element | Document) {
        var items = itemsOf(scope);
        var visible = 0;   // 可见且可选的行数 —— 全选态的分母
        const selected: HTMLInputElement[] = [];
        items.forEach(function (it: HTMLInputElement) {
            var active = !it.disabled && !isFilteredOut(it);
            var tr = it.closest ? it.closest<HTMLElement>('tr') : null;
            if (tr) tr.classList.toggle('is-selected', !!(it.checked && !it.disabled));
            if (!active) return;
            visible++;
            if (it.checked) selected.push(it);
        });
        const checked = selected.length;
        var box = checkAllOf(scope);
        if (box) {
            // 分母只算可见可选行：避免过滤状态下显示误导性全选态。
            box.checked = visible > 0 && checked === visible;
            box.indeterminate = checked > 0 && checked < visible;
        }
        var bar = scope.querySelector<HTMLElement>('[data-bulk-bar]');
        if (bar) bar.hidden = checked === 0;
        var count = scope.querySelector<HTMLElement>('[data-bulk-count]');
        if (count) {
            var tpl = count.getAttribute('data-bulk-template') || '已选 {n} 项';
            count.textContent = tpl.replace('{n}', String(checked));
        }
        // 抽屉 URL 和计数共用同一次选择结果，包括全选、清空及外置表单。
        scope.querySelectorAll<HTMLButtonElement>('[data-bulk-drawer][data-drawer-src]').forEach(btn => {
            if (scopeOf(btn) !== scope) return;
            const key = btn.dataset.bulkDrawer;
            const src = btn.dataset.drawerSrc;
            if (!key || !src) return;
            const url = new URL(src, document.baseURI);
            url.searchParams.delete(key);
            for (const item of selected) url.searchParams.append(key, item.value);
            btn.dataset.drawerSrc = url.pathname + url.search + url.hash;
            btn.disabled = !checked;
        });
        syncBulkOverlay(bar, checked);
    }

    function refreshAll(root?: Element | Document) {
        var ctx = root || document;
        Array.prototype.forEach.call(ctx.querySelectorAll<HTMLInputElement>('[data-check-all]'), function (b: HTMLInputElement) {
            refresh(scopeOf(b));
        });
    }

    document.addEventListener('click', function (e) {
        var t = e.target as Element | null;
        var clearBtn = t && typeof t.closest === 'function' ? t.closest<HTMLElement>('[data-bulk-clear]') : null;
        if (!clearBtn) return;
        var scope = scopeOf(clearBtn);
        itemsOf(scope).forEach(function (it: HTMLInputElement) {
            if (it.disabled) return;
            it.checked = false;
        });
        refresh(scope);
    });

    if (typeof window !== 'undefined' && typeof window.addEventListener === 'function') {
        var bulkResizeRaf = 0;
        window.addEventListener('resize', function () {
            if (typeof window.requestAnimationFrame !== 'function') {
                refreshAll(document);
                return;
            }
            if (bulkResizeRaf) return;
            bulkResizeRaf = window.requestAnimationFrame(function () {
                bulkResizeRaf = 0;
                Array.prototype.forEach.call(document.querySelectorAll<HTMLElement>('.list-card.is-bulk-active [data-bulk-bar]'), function (bar: HTMLElement) {
                    syncBulkOverlay(bar, 1);
                });
            });
        }, { passive: true });
    }

    document.addEventListener('change', function (e) {
        var t = e.target as HTMLInputElement | null;
        if (!t || !t.hasAttribute) return;
        if (t.hasAttribute('data-check-all')) {
            var checkedAll = !!t.checked;
            var scope = scopeOf(t);
            itemsOf(scope).forEach(function (it: HTMLInputElement) {
                if (it.disabled || isFilteredOut(it)) return;
                it.checked = checkedAll;
            });
            refresh(scope);
            return;
        }
        if (t.hasAttribute('data-check-item')) {
            refresh(scopeOf(t));
        }
    });

    document.addEventListener('input', function (e) {
        var t = e.target as Element | null;
        if (!t || !t.hasAttribute || !t.hasAttribute('data-filter-input')) return;
        refreshAll(document);
    });

    document.addEventListener('wb:rescan', function (e) {
        var detail = (e as CustomEvent).detail;
        var el = detail && detail.el ? detail.el as Element | Document : document;
        if (el && 'closest' in el && typeof el.closest === 'function') {
            var scope = scopeOf(el);
            if (scope !== document) {
                // 同一列表可包含多个独立操作区，重扫父节点时也按各自的全选框刷新。
                if (scope.querySelector('[data-bulk-scope]')) refreshAll(scope);
                else refresh(scope);
                return;
            }
        }
        refreshAll(el);
    });

})();

// 所有后台页都需要判断悬浮球是否要预留滚动空间。
(function () {
    const content = document.getElementById('adminMainContent');
    if (!content || !document.querySelector('.admin-layout > .ai-fab')) return;
    function sync() {
        document.documentElement.classList.toggle('admin-content-scrolls', content!.scrollHeight > content!.clientHeight + 1);
    }
    const observer = typeof ResizeObserver === 'function' ? new ResizeObserver(sync) : null;
    function observe() {
        observer?.disconnect();
        observer?.observe(content!);
        for (const child of Array.from(content!.children)) observer?.observe(child);
        sync();
    }
    observe();
    window.addEventListener('resize', sync, { passive: true });
    document.addEventListener('wb:rescan', observe);
})();

// 声明式自动提交：data-auto-submit 的控件在 change 时提交所属表单（替代内联 onchange）。
document.addEventListener('change', function (event: Event) {
  const target = event.target as HTMLElement | null;
  if (!target || !target.matches || !target.matches('[data-auto-submit]')) return;
  const form = target.closest('form') as HTMLFormElement | null;
  if (form) form.requestSubmit ? form.requestSubmit() : form.submit();
});

// 声明式字段门控：data-gate-field="字段名" 的 checkbox 控制同表单该字段的 disabled 与清空。
// 勾选时解除 disabled；取消勾选时禁用并清空值（带 data-gate-clear 的字段）。
document.addEventListener('change', function (event: Event) {
  const target = event.target as HTMLElement | null;
  if (!target || !target.matches || !target.matches('[data-gate-field]')) return;
  const form = target.closest('form') as HTMLFormElement | null;
  if (!form) return;
  const name = target.getAttribute('data-gate-field') || '';
  if (!name) return;
  const field = form.elements.namedItem(name) as HTMLInputElement | null;
  if (!field) return;
  const checked = (target as HTMLInputElement).checked;
  field.disabled = !checked;
  if (!checked && target.hasAttribute('data-gate-clear')) field.value = '';
});
