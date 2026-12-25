// admin.js — 后台**业务逻辑**：侧边栏状态 + 上级菜单候选过滤。
// 通用控件（抽屉、下拉、图标字段）已迁到控件基座 js/ui/，本文件不再实现控件。
// 零框架：原生 template/dataset。页面模板只需：
//   <button data-drawer-open="#tpl-id" data-drawer-title="新建XX">…</button>
//   <template id="tpl-id"> <form>…</form> </template>
// 列表筛选已改为服务端（GET 表单提交，条件进 SQL 与分页同源），前端不再逐行过滤。
// 抽屉本体（开/关/遮罩/Esc/新内容扫描）已迁到控件基座 js/ui/drawer.js；
// 本文件只保留**业务逻辑**：上级菜单候选过滤与图标字段挂载。
// 两者都挂在基座广播的 wbui:drawer-open 上 —— 业务规则不塞进控件里。
(function () {
    'use strict';

    /** 抽屉打开广播的 detail（drawer.js 派发，本文件只读 body）。 */
    interface DrawerOpenDetail {
        body?: Element;
    }

    // 抽屉打开：接管基座广播，挂载本页面的业务增强。
    // 图标字段不在这里挂 —— 它已随基座扫描（WBUI.scan(body)）一起生效。
    document.addEventListener('wbui:drawer-open', function (e) {
        var body = (e as CustomEvent<DrawerOpenDetail>).detail;
        if (!body || !body.body) return;
        applyParentFilter(body.body);
    });

    /* 上级菜单候选过滤：按当前「类型」只列出合法父级（事前预防，与后端 validateMenuPlacement 双保险）。
       目录只能挂目录下；菜单/iframe/外链可挂目录或菜单下（父级菜单可有子菜单）；按钮挂菜单下。
       data-self="1"（编辑抽屉标出的「它自己与它的子孙」）永远不合法 —— 那类选择必然成环，
       服务端 MenuParentOptions 已经标好，这里只需认这个标记，别用类型规则去猜。 */
    function applyParentFilter(scope: Element) {
        var rawTypeSel = scope.querySelector<HTMLSelectElement>('select[name="type"]');
        var rawParentSel = scope.querySelector<HTMLSelectElement>('select[name="parent_id"]');
        if (!rawTypeSel || !rawParentSel) return;
        // 收窄后的 const 别名：闭包里都能保持非空类型（运行时与直接使用同一节点）。
        var typeSel = rawTypeSel;
        var parentSel = rawParentSel;
        var filter = function (): void {
            var t = parseInt(typeSel.value, 10);
            var allow = (t === 1) ? ['1'] : (t === 3 ? ['2'] : ['1', '2']);
            Array.prototype.forEach.call(parentSel.querySelectorAll<HTMLOptionElement>('option'), function (o: HTMLOptionElement) {
                if (o.value === '0') return;
                var ok = o.getAttribute('data-self') !== '1' && allow.indexOf(o.getAttribute('data-type') || '') >= 0;
                o.hidden = !ok;
                o.disabled = !ok;
                if (!ok && o.selected) parentSel.value = '0';
            });
        };
        typeSel.addEventListener('change', filter);
        filter();
    }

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
        // 先收再放会让内容区在换页瞬间来回变宽，观感很跳（2026-12 实测）。换页过渡
        // 交给 theme.css 的跨文档 View Transition。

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

    function itemsOf(scope: Element | Document): HTMLInputElement[] {
        var out: HTMLInputElement[] = Array.prototype.slice.call(scope.querySelectorAll<HTMLInputElement>('[data-check-item]'));
        if (isFormScope(scope) && scope.id) {
            Array.prototype.forEach.call(document.querySelectorAll<HTMLInputElement>('[data-check-item][form]'), function (it: HTMLInputElement) {
                if (formOf(it) === scope && out.indexOf(it) < 0) out.push(it);
            });
        }
        return out;
    }

    function checkAllOf(scope: Element | Document): HTMLInputElement | null {
        var box = scope.querySelector<HTMLInputElement>('[data-check-all]');
        if (box) return box;
        if (isFormScope(scope) && scope.id) {
            var found: HTMLInputElement | null = null;
            Array.prototype.forEach.call(document.querySelectorAll<HTMLInputElement>('[data-check-all][form]'), function (b: HTMLInputElement) {
                if (!found && formOf(b) === scope) found = b;
            });
            return found;
        }
        return null;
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
        var hasExport = !!(card && ((typeof card.hasAttribute === 'function' && card.hasAttribute('data-export-url')) || (typeof card.querySelector === 'function' && card.querySelector('[data-export-url]'))));
        if (hasExport && !bar.querySelector('[data-list-export]')) {
            var expBtn = document.createElement('button');
            expBtn.type = 'button';
            expBtn.className = 'btn btn-sm bulk-export-btn';
            expBtn.setAttribute('data-list-export', '');
            expBtn.textContent = (document.body && document.body.getAttribute('data-list-export-label')) || '导出';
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
        var checked = 0;
        items.forEach(function (it: HTMLInputElement) {
            var active = !it.disabled && !isFilteredOut(it);
            var tr = it.closest ? it.closest<HTMLElement>('tr') : null;
            if (tr) tr.classList.toggle('is-selected', !!(it.checked && !it.disabled));
            if (!active) return;
            visible++;
            if (it.checked) checked++;
        });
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

/* 菜单项悬浮面板预览（超级菜单）：服务端渲染触发器与 iframe（见 admin/navigations.html），
   这里只绑行为。事件全部委托到 document —— 抽屉内容来自 <template> 克隆，
   每次打开都是新节点，逐个绑监听会随开合次数累积成泄漏。

   两个状态维度（F1 的修复依据）：
     · is-open   —— 浮层当前可见；
     · is-pinned —— 用户**主动点过**按钮把它固定住。
   有 hover 能力的设备上鼠标移入就会 is-open（mouseover）。若把 click 写成「纯开关」，
   用户「移上去看到浮层 → 点一下」必然得到「关掉」—— mouseover 已经先打开了，是错位。
   所以 click 的语义是**固定 / 取消固定**：未固定 → 固定并确保可见（视觉上常常「无变化」，
   这正是期望）；已固定 → 取消并关闭。无 hover 的设备（触屏）没有 mouseover，
   click 就是唯一的开合路径 —— 同一套语义下「点一下打开、再点关闭」依然成立，
   不需要为触屏另写一条分支（那正是 AddHover 等价形态要避免的「只有一边能用」）。 */
(function () {
    // 是否具备悬停能力：只有真 hover 设备才绑 mouseover/mouseout。
    // 触屏上这两条路径不存在，click 的 pin 语义承担全部开合。
    var canHover = !!(window.matchMedia && window.matchMedia('(hover: hover)').matches);

    function closest(el: Element | null, sel: string): Element | null {
        return (el && el.closest) ? el.closest(sel) : null;
    }
    function rootOf(el: Element | null): Element | null {
        return closest(el, '[data-panel-preview]');
    }

    // setOpen 是唯一的可见性实现：iframe 的 src 只在**首次打开**时写入 ——
    // 一个菜单项一个 iframe，整页渲染就等于同时发起几十次预览编译。
    function setOpen(root: Element, on: boolean) {
        var btn = root.querySelector<HTMLElement>('[data-panel-preview-toggle]');
        var pop = root.querySelector<HTMLElement>('.nav-panel-preview-pop');
        var frame = root.querySelector<HTMLIFrameElement>('[data-panel-preview-frame]');
        if (!btn || !pop || !frame) return;
        if (on && !frame.getAttribute('src')) {
            frame.setAttribute('src', btn.getAttribute('data-preview-src') || '');
        }
        pop.hidden = !on;
        btn.setAttribute('aria-expanded', on ? 'true' : 'false');
        root.classList.toggle('is-open', on);
    }

    function setPinned(root: Element, on: boolean) {
        root.classList.toggle('is-pinned', on);
    }

    // close 是唯一的关闭路径：取消固定 + 收起。两者必须一起做，否则会留下
    // 「已固定但不可见」的状态，下一次 mouseout 会因为它而拒绝收起。
    function close(root: Element) {
        setPinned(root, false);
        setOpen(root, false);
    }

    function focusTrigger(root: Element) {
        var btn = root.querySelector<HTMLElement>('[data-panel-preview-toggle]');
        if (btn) btn.focus();
    }

    function closeAll(except: Element | null) {
        var open = document.querySelectorAll<HTMLElement>('[data-panel-preview].is-open, [data-panel-preview].is-pinned');
        Array.prototype.forEach.call(open, function (root: HTMLElement) {
            if (root !== except) close(root);
        });
    }

    // 点击：按钮固定/取消固定（触屏的唯一开合路径）、关闭按钮收起、点外部收起。
    document.addEventListener('click', function (e) {
        var target = e.target as Element | null;
        var root = rootOf(target);
        if (root) {
            if (closest(target, '[data-panel-preview-close]')) {
                e.preventDefault();
                close(root);
                focusTrigger(root);
                return;
            }
            if (closest(target, '[data-panel-preview-toggle]')) {
                e.preventDefault();
                if (root.classList.contains('is-pinned')) {
                    // 已固定：这是用户主动收起（有 hover 与无 hover 都走这一条）。
                    close(root);
                } else {
                    // 未固定：固定住并确保可见。有 hover 的设备上浮层往往已经因 mouseover
                    // 打开 —— 此时「click 后仍然打开」正是 F1 要的结果；无 hover 的设备上
                    // 这一步就是打开。两条路径共用同一段实现。
                    closeAll(root);
                    setPinned(root, true);
                    setOpen(root, true);
                }
                return;
            }
        }
        closeAll(root);
    });

    // Esc 的作用域是「最上层的可关闭层」。
    //
    // ui/drawer.js 的 Esc 处理挂在 document 的**冒泡**阶段、而且不看浮层：浮层开着时它会
    // 先把整个抽屉关掉，而 closeDrawer 里 body.innerHTML='' —— 浮层节点一起被清掉，
    // 于是「只关浮层并把焦点还给触发按钮」永远不可达（F 线实测：Esc 后抽屉关闭、
    // 浮层 DOM 消失、焦点掉到 body）。
    // 这里用**捕获阶段**先跑并阻止继续传播，把 Esc 优先交给浮层；浮层没开时直接 return，
    // 不拦事件，抽屉的 Esc 行为原样保留。
    document.addEventListener('keydown', function (e) {
        if (e.key !== 'Escape') return;
        var open = document.querySelector<HTMLElement>('[data-panel-preview].is-open');
        if (!open) return;
        e.preventDefault();
        e.stopPropagation();
        close(open);
        focusTrigger(open);
    }, true);

    // 悬停触发：只在真正具备悬停能力的设备上绑（触屏没有 hover，走上面 click 的 pin 语义）。
    if (canHover) {
        document.addEventListener('mouseover', function (e) {
            var root = rootOf(e.target as Element | null);
            if (!root) return;
            closeAll(root);
            setOpen(root, true);
        });
        document.addEventListener('mouseout', function (e) {
            var root = rootOf(e.target as Element | null);
            if (!root || !root.classList.contains('is-open')) return;
            // 被固定住的浮层不随鼠标移开而关闭（用户点它就是为了让它留在屏幕上）。
            if (root.classList.contains('is-pinned')) return;
            if (e.relatedTarget && root.contains(e.relatedTarget as Node | null)) return;
            // 焦点还在浮层里（键盘用户正在操作 iframe）时不收。
            if (root.contains(document.activeElement)) return;
            setOpen(root, false);
        });
    }
})();

/* 列表视图：后台所有列表页共用的一条显示层行为。
 *
 * 三个入口都在列表卡的标题行（partials/list_shell.html 或脚本就地补齐）：
 *   · 视图切换：同一张表在「列表 / 卡片」间换形态，不改 DOM、不请求第二份数据；
 *     桌面默认列表，手机默认卡片；用户显式切换过的偏好优先并持久化。
 *   · 字段显示：隐藏次要列。只记在本地，表头与单元格按列序一起隐藏。
 *   · 刷新：重载当前列表（保留筛选与页码）。
 *
 * 手机卡片态启用无限加载：滚到 80% 时取分页条的「下一页」，追加行与行内表单，
 * 再把新节点交给控件/传输层重扫；翻完就停。切回列表或桌面时恢复原样。
 *
 * 不另做卡片模板/接口：列表页已经有服务端分页与行操作，视图切换与无限加载只属于
 * 显示层，换形态不该产生第二份业务数据。
 */
(function initListView() {
    'use strict';

    interface ListViewState {
        card: HTMLElement;
        table: HTMLTableElement;
        initialNext: string | null;
        next: string | null;
        loading: boolean;
        active: boolean;
        finished: boolean;
        appendedRows: HTMLTableRowElement[];
        formHost: HTMLElement | null;
        loader: HTMLElement;
    }

    var root = document.documentElement;
    var cardsClass = 'admin-list-view-cards';
    var listClass = 'admin-list-view-list';
    var storageKey = 'admin_list_view';
    var columnsKey = 'admin_list_columns_v2';
    var widthsKey = 'admin_list_widths_v1';
    var densityKey = 'admin_list_density_v1';
    var pinsKey = 'admin_list_pins';
    var COL_MIN_WIDTH = 72;
    var COL_MAX_WIDTH = 640;
    var COL_STEP_PX = 12;
    var COL_STEP_FAST_PX = 32;
    // 存储不可用（隐私模式、配额满或被浏览器禁用）时退回本页内存偏好，保证当前页操作不中断。
    var memPrefs: Record<string, string> = Object.create(null);
    // 未提供稳定 data-col-key 的旧表仅在当前页面会话内记录隐藏态，不落盘且不把旧位置索引误套给新列。
    var ephemeralHidden = new WeakMap<HTMLTableElement, string[]>();
    var mobileQuery = window.matchMedia('(max-width: 720px)');
    var supportsScrollState = typeof window !== 'undefined' &&
        typeof (window as unknown as { CSS?: { supports?: (p: string, v: string) => boolean } }).CSS !== 'undefined' &&
        typeof (window as unknown as { CSS: { supports?: (p: string, v: string) => boolean } }).CSS.supports === 'function' &&
        (window as unknown as { CSS: { supports: (p: string, v: string) => boolean } }).CSS.supports('container-type', 'scroll-state');
    var labels = {
        list: document.body.getAttribute('data-list-view-list') || '列表',
        cards: document.body.getAttribute('data-list-view-cards') || '卡片',
        toggle: document.body.getAttribute('data-list-view-toggle-label') || '切换视图',
        loading: document.body.getAttribute('data-list-view-loading') || '加载中',
        pinGroup: document.body.getAttribute('data-list-pin-group') || '固定列',
        pinCheck: document.body.getAttribute('data-list-pin-check') || '悬浮左侧多选',
        pinActions: document.body.getAttribute('data-list-pin-actions') || '悬浮右侧操作',
        colGroup: document.body.getAttribute('data-list-col-group') || '显示列',
        densityGroup: document.body.getAttribute('data-list-density-group') || '表格密度',
        densityComfort: document.body.getAttribute('data-list-density-comfort') || '舒适',
        densityCompact: document.body.getAttribute('data-list-density-compact') || '紧凑',
        colReset: document.body.getAttribute('data-list-col-reset') || '重置列设置',
        colResize: document.body.getAttribute('data-list-col-resize') || '调整列宽',
        filterSummary: document.body.getAttribute('data-list-filter-summary') || '已选条件',
        filterClearAll: document.body.getAttribute('data-list-filter-clear-all') || '清空筛选',
        filterRemove: document.body.getAttribute('data-list-filter-remove') || '移除',
        filter: document.body.getAttribute('data-list-filter-label') || '筛选',
        close: document.body.getAttribute('data-list-close-label') || '关闭',
        columns: document.body.getAttribute('data-list-columns-label') || '字段显示',
        refresh: document.body.getAttribute('data-list-refresh-label') || '刷新'
    };
    var states: ListViewState[] = [];
    // 后台外壳固定为视口高度，卡片续载必须监听并测量实际滚动的内容区。
    var scrollRoot = document.getElementById('adminMainContent');
    var scrollBound = false;

    function isCardMode(): boolean {
        return root.classList.contains(cardsClass);
    }

    function storedMode(): string | null {
        try {
            var saved = localStorage.getItem(storageKey);
            return saved === 'cards' || saved === 'list' ? saved : null;
        } catch (e) {
            return null;
        }
    }

    function syncToggles() {
        var text = isCardMode() ? labels.list : labels.cards;
        Array.prototype.forEach.call(document.querySelectorAll<HTMLElement>('[data-list-view-toggle]'), function (btn: HTMLElement) {
            var label = btn.querySelector('.list-tool-label');
            if (label) {
                label.textContent = text;
            } else {
                btn.textContent = text;
            }
            btn.setAttribute('aria-label', labels.toggle);
            btn.setAttribute('title', labels.toggle);
        });
    }

    function setMode(next: 'cards' | 'list', persist: boolean) {
        root.classList.toggle(cardsClass, next === 'cards');
        root.classList.toggle(listClass, next === 'list');
        if (persist) {
            try { localStorage.setItem(storageKey, next); } catch (e) { /* 无痕模式：本次仍生效 */ }
        }
        syncToggles();
        states.forEach(updateInfiniteState);
        if (next === 'cards') { scheduleScrollCheck(); }
        else { fitAllActionColumns(); syncAllWraps(); }
        scheduleViewportFit();
    }

    function tableRows(table: HTMLTableElement): HTMLTableRowElement[] {
        var body = table.tBodies && table.tBodies[0];
        if (!body) { return []; }
        return Array.prototype.slice.call(body.rows) as HTMLTableRowElement[];
    }

    function dataRows(table: HTMLTableElement): HTMLTableRowElement[] {
        return tableRows(table).filter(function (row) {
            return !row.querySelector('td[colspan]');
        });
    }

    function headerCells(table: HTMLTableElement): HTMLTableCellElement[] {
        var head = table.tHead && table.tHead.rows[0];
        if (!head) { return []; }
        return Array.prototype.slice.call(head.cells) as HTMLTableCellElement[];
    }

    function markTitle(cells: HTMLTableCellElement[]) {
        for (var i = 0; i < cells.length; i++) {
            if (cells[i].hasAttribute('data-list-view-title')) { return; }
        }
        var candidates = cells.filter(function (cell) {
            return !cell.classList.contains('col-check') && !cell.classList.contains('col-actions');
        });
        var title = candidates.filter(function (cell) {
            return !!cell.querySelector('a.row-title-link, a, strong');
        })[0];
        if (!title) {
            title = candidates.filter(function (cell) {
                return (cell.textContent || '').trim() !== '';
            })[0];
        }
        if (title) { title.setAttribute('data-list-view-title', ''); }
    }

    // 只更新自己补过的标签，保留模板或后续交互显式写入的值（包括空串）。
    const inferredLabels = new WeakMap<HTMLTableCellElement, string>();
    function syncLabel(cell: HTMLTableCellElement, label: string) {
        const current = cell.getAttribute('data-label');
        if (current !== null && current !== inferredLabels.get(cell)) {
            inferredLabels.delete(cell);
            return;
        }
        if (label) {
            if (current !== label) cell.setAttribute('data-label', label);
            inferredLabels.set(cell, label);
        } else if (current !== null) {
            cell.removeAttribute('data-label');
            inferredLabels.delete(cell);
        }
    }

    function decorateRows(table: HTMLTableElement, only?: HTMLTableRowElement) {
        const headers: string[] = [];
        // 合并表头只占列位，后续独立列仍可准确对应。多行表头需显式标注。
        if (table.tHead?.rows.length === 1) {
            for (const head of headerCells(table)) {
                const simple = head.colSpan === 1 && head.rowSpan === 1 && !head.classList.contains('col-check');
                headers.push(simple ? (head.textContent || '').trim() : '');
                for (let i = 1; i < head.colSpan; i++) headers.push('');
            }
        }
        for (const body of Array.from(table.tBodies)) {
            if (only && only.parentElement !== body) continue;
            const grouped = !!body.querySelector(':scope > tr > [rowspan]:not([rowspan="1"])');
            for (const row of only && !grouped ? [only] : Array.from(body.rows)) {
                const cells = Array.from(row.cells);
                const regular = !grouped && !cells.some(cell => cell.hasAttribute('colspan'));
                const aligned = regular && cells.length === headers.length;
                cells.forEach((cell, index) => {
                    syncLabel(cell, aligned && !cell.classList.contains('col-check') ? headers[index] : '');
                });
                if (regular) markTitle(cells);
            }
        }
    }

    function decorateTables(scope: Element | Document) {
        // 插入单行时只处理该行，表头变化则重算本表。内表按自己的表头独立扫描。
        if ('closest' in scope) {
            const table = scope.closest('table');
            if (table?.hasAttribute('data-list-view-table')) {
                const row = scope.closest('tr');
                decorateRows(table, row?.parentElement?.tagName === 'TBODY' && row.closest('table') === table ? row : undefined);
            }
        }
        scope.querySelectorAll<HTMLTableElement>('table[data-list-view-table]').forEach(t => decorateRows(t));
    }

    /* ── 字段显示 / 列宽 / 密度：统一使用稳定的非文案列标识 data-col-key ── */
    function readPref(key: string): string | null {
        try {
            var v = localStorage.getItem(key);
            if (v !== null) { return v; }
        } catch (e) { /* 存储不可用时回退本页内存 */ }
        return Object.prototype.hasOwnProperty.call(memPrefs, key) ? memPrefs[key] : null;
    }

    function writePref(key: string, value: string) {
        memPrefs[key] = value;
        try { localStorage.setItem(key, value); } catch (e) { /* 存储不可用时仍保留内存态 */ }
    }

    function removePref(key: string) {
        delete memPrefs[key];
        try {
            if (typeof localStorage.removeItem === 'function') { localStorage.removeItem(key); }
        } catch (e) { /* 忽略 */ }
    }

    function tableKey(table: HTMLTableElement): string {
        return location.pathname + '|' + (table.getAttribute('data-list-key') || 'default');
    }

    function isComplexTable(table: HTMLTableElement): boolean {
        if (typeof table.hasAttribute === 'function' && table.hasAttribute('data-matrix-table')) { return true; }
        var rows = table.tHead && table.tHead.rows;
        if (!rows || rows.length !== 1) { return true; }
        var cells = headerCells(table);
        for (var i = 0; i < cells.length; i++) {
            var cs = Number(cells[i].colSpan) || 1;
            var rs = Number(cells[i].rowSpan) || 1;
            if (cs > 1 || rs > 1) { return true; }
        }
        return false;
    }

    function isControlCol(cell: Element): boolean {
        return !!(cell.classList && (cell.classList.contains('col-check') || cell.classList.contains('col-actions')));
    }

    function colKeyOf(cell: Element): string {
        if (typeof cell.getAttribute !== 'function') { return ''; }
        return (cell.getAttribute('data-col-key') || '').trim();
    }

    function hasStableColKeys(table: HTMLTableElement): boolean {
        var heads = headerCells(table);
        for (var i = 0; i < heads.length; i++) {
            if (!isControlCol(heads[i]) && colKeyOf(heads[i])) { return true; }
        }
        return false;
    }

    function storedColumns(table: HTMLTableElement): string[] {
        if (!hasStableColKeys(table)) {
            return ephemeralHidden.get(table) || [];
        }
        try {
            var saved = readPref(columnsKey + ':' + tableKey(table));
            if (!saved) { return []; }
            var parsed = JSON.parse(saved);
            if (!Array.isArray(parsed)) { return []; }
            // 严格只接受非空字符串列标识，绝不把旧版位置索引套到新列上。
            return parsed.filter(function (v): v is string {
                return typeof v === 'string' && v.trim() !== '';
            });
        } catch (e) {
            return [];
        }
    }

    function saveColumns(table: HTMLTableElement, hidden: string[]) {
        if (!hasStableColKeys(table)) {
            ephemeralHidden.set(table, hidden.slice());
            return;
        }
        writePref(columnsKey + ':' + tableKey(table), JSON.stringify(hidden));
    }

    function applyHidden(table: HTMLTableElement, hidden: string[]) {
        if (isComplexTable(table)) { return; }
        var heads = headerCells(table);
        var stable = hasStableColKeys(table);
        var hiddenIdx: number[] = [];
        heads.forEach(function (cell, index) {
            if (isControlCol(cell)) {
                cell.hidden = false;
                if (cell.classList) { cell.classList.remove('is-col-hidden'); }
                return;
            }
            var id = stable ? colKeyOf(cell) : String(index);
            var off = !!(id && hidden.indexOf(id) >= 0);
            if (off) { hiddenIdx.push(index); }
            cell.hidden = off;
            if (cell.classList) { cell.classList.toggle('is-col-hidden', off); }
        });
        tableRows(table).forEach(function (row) {
            // 跨列空态行不逐格隐藏。
            if (row.cells.length !== heads.length) { return; }
            Array.prototype.forEach.call(row.cells, function (cell: HTMLTableCellElement, index: number) {
                if (isControlCol(cell)) { return; }
                var off = hiddenIdx.indexOf(index) >= 0;
                cell.hidden = off;
                if (cell.classList) { cell.classList.toggle('is-col-hidden', off); }
            });
        });
    }

    interface HideableCol {
        key: string;
        index: number;
        label: string;
    }

    function hideableColumns(table: HTMLTableElement): HideableCol[] {
        if (isComplexTable(table)) { return []; }
        var stable = hasStableColKeys(table);
        var out: HideableCol[] = [];
        headerCells(table).forEach(function (cell, index) {
            if (isControlCol(cell)) { return; }
            var label = (cell.textContent || '').trim();
            if (!label) { return; }
            var key = stable ? colKeyOf(cell) : String(index);
            if (!key) { return; }
            out.push({ key: key, index: index, label: label });
        });
        return out;
    }

    function clampWidth(px: number): number {
        if (!isFinite(px)) { return COL_MIN_WIDTH; }
        return Math.max(COL_MIN_WIDTH, Math.min(COL_MAX_WIDTH, Math.round(px)));
    }

    function storedWidths(table: HTMLTableElement): Record<string, number> {
        var out: Record<string, number> = Object.create(null);
        if (!hasStableColKeys(table)) { return out; }
        try {
            var saved = readPref(widthsKey + ':' + tableKey(table));
            if (!saved) { return out; }
            var parsed = JSON.parse(saved) as Record<string, unknown> | null;
            if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) { return out; }
            const map = parsed;
            Object.keys(map).forEach(function (k) {
                var val = map[k];
                if (typeof val === 'number' && isFinite(val) && val > 0) {
                    out[k] = clampWidth(val);
                }
            });
        } catch (e) { /* 忽略 */ }
        return out;
    }

    function saveWidths(table: HTMLTableElement, widths: Record<string, number>) {
        if (!hasStableColKeys(table)) { return; }
        if (Object.keys(widths).length === 0) {
            removePref(widthsKey + ':' + tableKey(table));
            return;
        }
        writePref(widthsKey + ':' + tableKey(table), JSON.stringify(widths));
    }

    function applyColumnWidthToHead(cell: HTMLTableCellElement, px: number | undefined) {
        if (!cell.style) { return; }
        if (px && px > 0) {
            var clamped = clampWidth(px);
            cell.style.width = clamped + 'px';
            cell.style.minWidth = clamped + 'px';
            var h = typeof cell.querySelector === 'function' ? cell.querySelector<HTMLElement>('.col-resize-handle') : null;
            if (h) { h.setAttribute('aria-valuenow', String(clamped)); }
        } else {
            if (typeof cell.style.removeProperty === 'function') {
                cell.style.removeProperty('width');
                cell.style.removeProperty('min-width');
            } else {
                cell.style.width = '';
                cell.style.minWidth = '';
            }
            var hr = typeof cell.querySelector === 'function' ? cell.querySelector<HTMLElement>('.col-resize-handle') : null;
            if (hr) { hr.removeAttribute('aria-valuenow'); }
        }
    }

    function applyWidths(table: HTMLTableElement) {
        if (isComplexTable(table)) { return; }
        var widths = storedWidths(table);
        headerCells(table).forEach(function (cell) {
            if (isControlCol(cell)) { return; }
            var key = colKeyOf(cell);
            if (!key) { return; }
            applyColumnWidthToHead(cell, widths[key]);
        });
    }

    function setColumnWidth(table: HTMLTableElement, cell: HTMLTableCellElement, key: string, px: number | undefined) {
        var widths = storedWidths(table);
        if (px && px > 0) {
            widths[key] = clampWidth(px);
            applyColumnWidthToHead(cell, widths[key]);
        } else {
            delete widths[key];
            applyColumnWidthToHead(cell, undefined);
        }
        saveWidths(table, widths);
        syncWrapScroll(table);
    }

    function bindColumnResizers(table: HTMLTableElement) {
        if (isComplexTable(table) || !hasStableColKeys(table)) { return; }
        if (typeof document.createElement !== 'function') { return; }
        headerCells(table).forEach(function (cell) {
            if (isControlCol(cell)) { return; }
            var key = colKeyOf(cell);
            if (!key) { return; }
            if (typeof cell.hasAttribute === 'function' && cell.hasAttribute('data-col-resize-ready')) { return; }
            if (typeof cell.setAttribute === 'function') { cell.setAttribute('data-col-resize-ready', '1'); }
            if (cell.classList) { cell.classList.add('is-resizable-col'); }
            var labelText = (cell.textContent || '').trim();
            var handle = document.createElement('button');
            handle.type = 'button';
            handle.className = 'col-resize-handle';
            handle.setAttribute('data-col-resize', key);
            handle.setAttribute('role', 'separator');
            handle.setAttribute('aria-orientation', 'vertical');
            handle.setAttribute('aria-valuemin', String(COL_MIN_WIDTH));
            handle.setAttribute('aria-valuemax', String(COL_MAX_WIDTH));
            handle.setAttribute('aria-label', labels.colResize + (labelText ? '：' + labelText : ''));
            handle.setAttribute('title', labels.colResize);

            var currentWidth = function (): number {
                var w = storedWidths(table)[key];
                if (w) { return w; }
                if (typeof cell.getBoundingClientRect === 'function') {
                    return clampWidth(cell.getBoundingClientRect().width);
                }
                return 160;
            };

            if (storedWidths(table)[key]) {
                handle.setAttribute('aria-valuenow', String(storedWidths(table)[key]));
            }

            if (typeof handle.addEventListener !== 'function') { return; }

            handle.addEventListener('dblclick', function (ev) {
                ev.preventDefault();
                ev.stopPropagation();
                setColumnWidth(table, cell, key, undefined);
            });

            handle.addEventListener('keydown', function (ev: KeyboardEvent) {
                var step = ev.shiftKey ? COL_STEP_FAST_PX : COL_STEP_PX;
                if (ev.key === 'ArrowRight') {
                    ev.preventDefault();
                    ev.stopPropagation();
                    setColumnWidth(table, cell, key, currentWidth() + step);
                } else if (ev.key === 'ArrowLeft') {
                    ev.preventDefault();
                    ev.stopPropagation();
                    setColumnWidth(table, cell, key, currentWidth() - step);
                } else if (ev.key === 'Home' || ev.key === 'Enter') {
                    ev.preventDefault();
                    ev.stopPropagation();
                    setColumnWidth(table, cell, key, undefined);
                }
            });

            var dragState: { pointerId: number; startX: number; startW: number; hadSaved: boolean; prevW: number | undefined } | null = null;

            var finishDrag = function (commit: boolean) {
                if (!dragState) { return; }
                var st = dragState;
                dragState = null;
                handle.classList.remove('is-dragging');
                document.removeEventListener('keydown', onDragEsc, true);
                if (!commit) {
                    applyColumnWidthToHead(cell, st.hadSaved ? st.prevW : undefined);
                    syncWrapScroll(table);
                    return;
                }
                var finalW = storedWidths(table)[key];
                var styleW = parseFloat(cell.style.width || '');
                if (isFinite(styleW) && styleW > 0) {
                    setColumnWidth(table, cell, key, styleW);
                } else if (finalW) {
                    setColumnWidth(table, cell, key, finalW);
                }
            };

            var onDragEsc = function (ev: KeyboardEvent) {
                if (ev.key !== 'Escape') { return; }
                ev.preventDefault();
                ev.stopPropagation();
                finishDrag(false);
            };

            handle.addEventListener('pointerdown', function (ev: PointerEvent) {
                if (ev.button !== 0) { return; }
                ev.preventDefault();
                ev.stopPropagation();
                var saved = storedWidths(table);
                dragState = {
                    pointerId: ev.pointerId,
                    startX: ev.clientX,
                    startW: currentWidth(),
                    hadSaved: Object.prototype.hasOwnProperty.call(saved, key),
                    prevW: saved[key]
                };
                handle.classList.add('is-dragging');
                if (typeof handle.setPointerCapture === 'function') {
                    try { handle.setPointerCapture(ev.pointerId); } catch (_) { /* 忽略不支持的指针 */ }
                }
                document.addEventListener('keydown', onDragEsc, true);
            });

            handle.addEventListener('pointermove', function (ev: PointerEvent) {
                if (!dragState || ev.pointerId !== dragState.pointerId) { return; }
                var nextW = clampWidth(dragState.startW + (ev.clientX - dragState.startX));
                applyColumnWidthToHead(cell, nextW);
            });

            handle.addEventListener('pointerup', function (ev: PointerEvent) {
                if (!dragState || ev.pointerId !== dragState.pointerId) { return; }
                finishDrag(true);
            });

            handle.addEventListener('pointercancel', function (ev: PointerEvent) {
                if (!dragState || ev.pointerId !== dragState.pointerId) { return; }
                finishDrag(false);
            });

            handle.addEventListener('lostpointercapture', function (ev: PointerEvent) {
                if (!dragState || ev.pointerId !== dragState.pointerId) { return; }
                finishDrag(false);
            });

            cell.appendChild(handle);
        });
    }

    type TableDensity = 'comfortable' | 'compact';

    function storedDensity(table: HTMLTableElement): TableDensity {
        var raw = readPref(densityKey + ':' + tableKey(table));
        return raw === 'compact' ? 'compact' : 'comfortable';
    }

    function saveDensity(table: HTMLTableElement, density: TableDensity) {
        if (density === 'comfortable') {
            removePref(densityKey + ':' + tableKey(table));
        } else {
            writePref(densityKey + ':' + tableKey(table), 'compact');
        }
    }

    function applyDensity(table: HTMLTableElement) {
        if (typeof table.setAttribute !== 'function') { return; }
        var d = storedDensity(table);
        if (d === 'compact') {
            table.setAttribute('data-table-density', 'compact');
        } else if (typeof table.removeAttribute === 'function') {
            table.removeAttribute('data-table-density');
        }
    }

    interface PinPrefs {
        check: boolean;
        actions: boolean;
    }

    function hasPinCheckCol(table: HTMLTableElement): boolean {
        return typeof table.querySelector === 'function' && !!table.querySelector('thead th.col-check');
    }

    function hasPinActionsCol(table: HTMLTableElement): boolean {
        return typeof table.querySelector === 'function' && !!table.querySelector('thead th.col-actions');
    }

    function defaultPinPrefs(table: HTMLTableElement): PinPrefs {
        return {
            check: typeof table.getAttribute !== 'function' || table.getAttribute('data-pin-check') !== 'false',
            actions: typeof table.getAttribute !== 'function' || table.getAttribute('data-pin-actions') !== 'false'
        };
    }

    function storedPins(table: HTMLTableElement): PinPrefs {
        var defs = defaultPinPrefs(table);
        try {
            var saved = readPref(pinsKey + ':' + tableKey(table));
            if (!saved) { return defs; }
            var parsed = JSON.parse(saved) as { check?: unknown; actions?: unknown } | null;
            if (!parsed || typeof parsed !== 'object') { return defs; }
            return {
                check: typeof parsed.check === 'boolean' ? parsed.check : defs.check,
                actions: typeof parsed.actions === 'boolean' ? parsed.actions : defs.actions
            };
        } catch (e) {
            return defs;
        }
    }

    function savePins(table: HTMLTableElement, pins: PinPrefs) {
        writePref(pinsKey + ':' + tableKey(table), JSON.stringify(pins));
    }

    function applyPins(table: HTMLTableElement) {
        if (!table.classList) { return; }
        var pins = storedPins(table);
        table.classList.toggle('is-pin-check', hasPinCheckCol(table) && pins.check);
        table.classList.toggle('is-unpin-actions', hasPinActionsCol(table) && !pins.actions);
    }

    function wrapOf(target: HTMLElement | null): HTMLElement | null {
        if (!target) { return null; }
        if (target.classList && target.classList.contains('table-wrap')) { return target; }
        if (typeof target.closest === 'function') { return target.closest<HTMLElement>('.table-wrap'); }
        return null;
    }

    function syncWrapScroll(target: HTMLElement | null) {
        if (supportsScrollState) { return; }
        var wrap = wrapOf(target);
        if (!wrap || !wrap.classList || typeof wrap.scrollLeft !== 'number') { return; }
        var maxScroll = (wrap.scrollWidth || 0) - (wrap.clientWidth || 0);
        wrap.classList.toggle('is-scroll-left', maxScroll > 1 && wrap.scrollLeft > 1);
        wrap.classList.toggle('is-scroll-right', maxScroll > 1 && wrap.scrollLeft < maxScroll - 1);
    }

    function syncAllWraps() {
        if (supportsScrollState || typeof document.querySelectorAll !== 'function') { return; }
        Array.prototype.forEach.call(document.querySelectorAll<HTMLElement>('.table-wrap'), function (wrap: HTMLElement) {
            syncWrapScroll(wrap);
        });
    }

    function bindTableWrap(table: HTMLTableElement) {
        if (supportsScrollState) { return; }
        var wrap = wrapOf(table);
        if (!wrap) { return; }
        syncWrapScroll(wrap);
        if (typeof wrap.hasAttribute === 'function' && wrap.hasAttribute('data-scroll-hint-bound')) { return; }
        if (typeof wrap.setAttribute === 'function') { wrap.setAttribute('data-scroll-hint-bound', '1'); }
        if (typeof wrap.addEventListener === 'function') {
            var rafPending = false;
            wrap.addEventListener('scroll', function () {
                if (typeof window !== 'undefined' && typeof window.requestAnimationFrame === 'function') {
                    if (rafPending) { return; }
                    rafPending = true;
                    window.requestAnimationFrame(function () {
                        rafPending = false;
                        syncWrapScroll(wrap);
                    });
                } else {
                    syncWrapScroll(wrap);
                }
            }, { passive: true });
        }
        if (typeof ResizeObserver === 'function') {
            var ro = new ResizeObserver(function () { syncWrapScroll(wrap); });
            ro.observe(wrap);
            ro.observe(table);
        }
    }

    function columnPanel(table: HTMLTableElement, anchor: HTMLElement) {
        var existing = document.querySelector<HTMLElement>('[data-list-columns-panel]');
        if (existing) { existing.remove(); }
        var hidden = storedColumns(table);
        var pins = storedPins(table);
        var density = storedDensity(table);
        var canPinCheck = hasPinCheckCol(table);
        var canPinActions = hasPinActionsCol(table);
        var cols = hideableColumns(table);
        var panel = document.createElement('div');
        panel.className = 'list-columns-pop';
        panel.setAttribute('data-list-columns-panel', '');
        panel.setAttribute('role', 'dialog');
        panel.setAttribute('aria-label', labels.toggle);

        function addPinOption(kind: 'check' | 'actions', labelText: string, checked: boolean) {
            var label = document.createElement('label');
            label.className = 'list-columns-item';
            var box = document.createElement('input');
            box.type = 'checkbox';
            box.checked = checked;
            box.setAttribute('data-col-pin', kind);
            box.addEventListener('change', function () {
                var next = storedPins(table);
                next[kind] = box.checked;
                savePins(table, next);
                applyPins(table);
                if (kind === 'actions') { fitActionColumn(table); }
                syncWrapScroll(table);
            });
            var text = document.createElement('span');
            text.textContent = labelText;
            label.appendChild(box);
            label.appendChild(text);
            panel.appendChild(label);
        }

        if (canPinCheck || canPinActions) {
            var pinGroup = document.createElement('div');
            pinGroup.className = 'list-columns-group';
            pinGroup.textContent = labels.pinGroup;
            panel.appendChild(pinGroup);
            if (canPinCheck) { addPinOption('check', labels.pinCheck, pins.check); }
            if (canPinActions) { addPinOption('actions', labels.pinActions, pins.actions); }
        }

        // 密度切换：舒适 / 紧凑
        if (typeof table.setAttribute === 'function') {
            var densitySep = document.createElement('div');
            densitySep.className = 'list-columns-sep';
            panel.appendChild(densitySep);
            var densityGroup = document.createElement('div');
            densityGroup.className = 'list-columns-group';
            densityGroup.textContent = labels.densityGroup;
            panel.appendChild(densityGroup);
            var densityRow = document.createElement('div');
            densityRow.className = 'list-columns-density';
            densityRow.setAttribute('role', 'radiogroup');
            densityRow.setAttribute('aria-label', labels.densityGroup);
            (['comfortable', 'compact'] as TableDensity[]).forEach(function (mode) {
                var btn = document.createElement('button');
                btn.type = 'button';
                btn.className = 'list-density-btn' + (density === mode ? ' is-active' : '');
                btn.setAttribute('role', 'radio');
                btn.setAttribute('data-table-density-opt', mode);
                btn.setAttribute('aria-checked', density === mode ? 'true' : 'false');
                btn.textContent = mode === 'compact' ? labels.densityCompact : labels.densityComfort;
                btn.addEventListener('click', function () {
                    saveDensity(table, mode);
                    applyDensity(table);
                    Array.prototype.forEach.call(densityRow.querySelectorAll<HTMLElement>('[data-table-density-opt]'), function (el: HTMLElement) {
                        var active = el.getAttribute('data-table-density-opt') === mode;
                        el.classList.toggle('is-active', active);
                        el.setAttribute('aria-checked', active ? 'true' : 'false');
                    });
                    syncWrapScroll(table);
                });
                densityRow.appendChild(btn);
            });
            panel.appendChild(densityRow);
        }

        if (cols.length > 0) {
            var sep = document.createElement('div');
            sep.className = 'list-columns-sep';
            panel.appendChild(sep);
            var colGroup = document.createElement('div');
            colGroup.className = 'list-columns-group';
            colGroup.textContent = labels.colGroup;
            panel.appendChild(colGroup);
        }

        cols.forEach(function (col) {
            var label = document.createElement('label');
            label.className = 'list-columns-item';
            var box = document.createElement('input');
            box.type = 'checkbox';
            box.checked = hidden.indexOf(col.key) < 0;
            box.setAttribute('data-col-vis', col.key);
            box.addEventListener('change', function () {
                var next = storedColumns(table).filter(function (k) { return k !== col.key; });
                if (!box.checked) { next.push(col.key); }
                next.sort();
                saveColumns(table, next);
                applyHidden(table, next);
                syncWrapScroll(table);
            });
            var text = document.createElement('span');
            text.textContent = col.label;
            label.appendChild(box);
            label.appendChild(text);
            panel.appendChild(label);
        });

        // 一键复位列显隐、固定列、列宽与密度
        var resetSep = document.createElement('div');
        resetSep.className = 'list-columns-sep';
        panel.appendChild(resetSep);
        var resetBtn = document.createElement('button');
        resetBtn.type = 'button';
        resetBtn.className = 'btn btn-sm btn-ghost list-columns-reset';
        resetBtn.setAttribute('data-col-reset', '');
        resetBtn.textContent = labels.colReset;
        resetBtn.addEventListener('click', function () {
            ephemeralHidden.delete(table);
            removePref(columnsKey + ':' + tableKey(table));
            removePref(widthsKey + ':' + tableKey(table));
            removePref(densityKey + ':' + tableKey(table));
            removePref(pinsKey + ':' + tableKey(table));
            applyHidden(table, []);
            applyWidths(table);
            applyDensity(table);
            applyPins(table);
            syncWrapScroll(table);
            panel.remove();
            document.removeEventListener('click', close, true);
            document.removeEventListener('keydown', onKey, true);
            anchor.focus();
        });
        panel.appendChild(resetBtn);

        var wrap = anchor.closest('.list-card-tools') || anchor;
        wrap.appendChild(panel);
        function close(e: Event) {
            var target = e.target as Element | null;
            if (panel.contains(target as Node) || anchor.contains(target as Node)) { return; }
            panel.remove();
            document.removeEventListener('click', close, true);
            document.removeEventListener('keydown', onKey, true);
        }
        function onKey(e: KeyboardEvent) {
            if (e.key === 'Escape') {
                panel.remove();
                document.removeEventListener('click', close, true);
                document.removeEventListener('keydown', onKey, true);
                anchor.focus();
            }
        }
        // 捕获阶段：同一次点击不会再把它立刻关掉。
        setTimeout(function () {
            document.addEventListener('click', close, true);
            document.addEventListener('keydown', onKey, true);
        }, 0);
    }

    function nextHref(scope: ParentNode): string | null {
        var pages = scope.querySelector('nav.pagination .pagination-pages');
        var last = pages && pages.lastElementChild;
        if (!last || last.tagName !== 'A') { return null; }
        return (last as HTMLAnchorElement).getAttribute('href');
    }

    function createState(card: HTMLElement, table: HTMLTableElement): ListViewState {
        var loader = document.createElement('div');
        loader.className = 'list-view-loader';
        loader.textContent = labels.loading;
        loader.hidden = true;
        card.appendChild(loader);
        var initialNext = nextHref(card);
        return {
            card: card, table: table,
            initialNext: initialNext, next: initialNext,
            loading: false, active: false, finished: false,
            appendedRows: [], formHost: null, loader: loader
        };
    }

    function resetInfinite(st: ListViewState) {
        st.appendedRows.forEach(function (row) { row.remove(); });
        st.appendedRows = [];
        if (st.formHost) { st.formHost.remove(); st.formHost = null; }
        st.next = st.initialNext;
        st.finished = false;
        st.loading = false;
        st.loader.hidden = true;
        st.card.classList.remove('is-infinite');
    }

    function updateInfiniteState(st: ListViewState) {
        var infinite = isCardMode() && mobileQuery.matches && !!st.initialNext;
        st.active = infinite;
        if (!infinite) {
            resetInfinite(st);
            return;
        }
        st.card.classList.add('is-infinite');
        if (!st.finished) { st.next = st.next || st.initialNext; }
        st.loader.hidden = !st.loading;
        bindScroll();
    }

    function endInfinite(st: ListViewState) {
        st.finished = true;
        st.next = null;
        st.loading = false;
        st.loader.hidden = true;
    }

    function formHost(st: ListViewState): HTMLElement {
        if (st.formHost) { return st.formHost; }
        var host = document.createElement('div');
        host.className = 'list-view-appended-forms';
        host.hidden = true;
        st.card.appendChild(host);
        st.formHost = host;
        return host;
    }

    function broadcastRescan(el: Element) {
        document.dispatchEvent(new CustomEvent('wb:rescan', { detail: { el: el } }));
    }

    function appendNextPage(st: ListViewState, doc: Document) {
        var remoteTable = doc.querySelector('table.data-table') as HTMLTableElement | null;
        if (!remoteTable) { endInfinite(st); return; }
        var rows = dataRows(remoteTable);
        if (!rows.length) { endInfinite(st); return; }

        var body = st.table.tBodies && st.table.tBodies[0];
        if (!body) { endInfinite(st); return; }

        var referenced: string[] = [];
        var appended: HTMLTableRowElement[] = [];
        rows.forEach(function (row) {
            var id = row.getAttribute('form');
            if (id) { referenced.push(id); }
            Array.prototype.forEach.call(row.querySelectorAll('[form]'), function (el: Element) {
                var formID = el.getAttribute('form');
                if (formID) { referenced.push(formID); }
            });
            var clone = document.importNode(row, true) as HTMLTableRowElement;
            clone.setAttribute('data-infinite-row', '');
            body.appendChild(clone);
            appended.push(clone);
            st.appendedRows.push(clone);
        });

        if (referenced.length) {
            var host = formHost(st);
            var unique: { [id: string]: boolean } = {};
            referenced.forEach(function (id) {
                if (unique[id] || document.getElementById(id)) { return; }
                unique[id] = true;
                var form = doc.getElementById(id);
                if (form) { host.appendChild(document.importNode(form, true)); }
            });
            broadcastRescan(host);
        }

        applyHidden(st.table, storedColumns(st.table));
        applyWidths(st.table);
        appended.forEach(broadcastRescan);
        // 追加行后通知所属选择范围重算全选框/半选态与已选数量。
        broadcastRescan(st.table);

        st.next = nextHref(doc);
        if (!st.next) { endInfinite(st); }
    }

    function loadNext(st: ListViewState) {
        if (!st.active || st.loading || st.finished || !st.next) { return; }
        if (!isCardMode() || !mobileQuery.matches) { return; }
        var url = st.next;
        st.loading = true;
        st.loader.hidden = false;
        fetch(url, { credentials: 'same-origin', headers: { 'Accept': 'text/html' } })
            .then(function (res) {
                if (!res.ok) { throw new Error('HTTP ' + res.status); }
                return res.text();
            })
            .then(function (html) {
                appendNextPage(st, new DOMParser().parseFromString(html, 'text/html'));
            })
            .catch(function () { /* 网络失败保留 next，下次滚动重试 */ })
            .finally(function () {
                st.loading = false;
                st.loader.hidden = true;
            });
    }

    function checkScroll() {
        if (!isCardMode() || !mobileQuery.matches) { return; }
        var scroller = scrollRoot || document.documentElement;
        var progress = (scroller.scrollTop + scroller.clientHeight) / Math.max(scroller.scrollHeight, 1);
        if (progress < 0.8) { return; }
        states.forEach(function (st) {
            if (st.active && !st.loading && !st.finished && st.next) { loadNext(st); }
        });
    }

    function scheduleScrollCheck() {
        checkScroll();
    }

    function bindScroll() {
        if (scrollBound) { return; }
        scrollBound = true;
        (scrollRoot || window).addEventListener('scroll', scheduleScrollCheck, { passive: true });
        window.addEventListener('resize', scheduleScrollCheck, { passive: true });
    }

    function hasTools(card: HTMLElement): boolean {
        return !!card.querySelector('[data-list-view-toggle]');
    }

    function buildTools(card: HTMLElement): HTMLElement {
        var tools = document.createElement('div');
        tools.className = 'list-card-tools';
        // 页面自带视图开关时（data-list-custom-view），只补字段显示与刷新，
        // 不再生成第二份「卡片 / 列表」切换。
        if (!card.querySelector('[data-list-custom-view]')) {
            var toggle = document.createElement('button');
            toggle.type = 'button';
            toggle.className = 'list-tool-btn';
            toggle.setAttribute('data-list-view-toggle', '');
            var label = document.createElement('span');
            label.className = 'list-tool-label';
            toggle.appendChild(label);
            tools.appendChild(toggle);
        }

        var cols = document.createElement('button');
        cols.type = 'button';
        cols.className = 'list-tool-btn';
        cols.setAttribute('data-list-columns-toggle', '');
        cols.setAttribute('aria-label', labels.columns);
        cols.setAttribute('title', labels.columns);
        cols.textContent = '▤';
        tools.appendChild(cols);

        var refresh = document.createElement('button');
        refresh.type = 'button';
        refresh.className = 'list-tool-btn';
        refresh.setAttribute('data-list-refresh', '');
        refresh.setAttribute('aria-label', labels.refresh);
        refresh.setAttribute('title', labels.refresh);
        refresh.textContent = '↻';
        tools.appendChild(refresh);
        ensureExportButton(card, tools);
        return tools;
    }

    function exportConfigOf(card: HTMLElement | null): Element | null {
        if (!card) { return null; }
        if (typeof card.hasAttribute === 'function' && card.hasAttribute('data-export-url')) {
            return card;
        }
        return typeof card.querySelector === 'function' ? card.querySelector('[data-export-url]') : null;
    }

    function ensureExportButton(card: HTMLElement, tools: Element | null) {
        var cfg = exportConfigOf(card);
        if (!tools || !cfg) { return; }
        var exportURL = (cfg.getAttribute('data-export-url') || '').trim();
        if (!exportURL || tools.querySelector('[data-list-export]')) { return; }
        var btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'list-tool-btn';
        btn.setAttribute('data-list-export', '');
        var exportLabel = (document.body && document.body.getAttribute('data-list-export-label')) || '导出';
        btn.setAttribute('aria-label', exportLabel);
        btn.setAttribute('title', exportLabel);
        var svgNS = 'http://www.w3.org/2000/svg';
        var svg = document.createElementNS(svgNS, 'svg');
        svg.setAttribute('viewBox', '0 0 24 24');
        svg.setAttribute('fill', 'none');
        svg.setAttribute('stroke', 'currentColor');
        svg.setAttribute('stroke-width', '2');
        svg.setAttribute('stroke-linecap', 'round');
        svg.setAttribute('stroke-linejoin', 'round');
        svg.setAttribute('aria-hidden', 'true');
        ['M12 3v12', 'm7 10 5 5 5-5', 'M5 21h14'].forEach(function (d) {
            var path = document.createElementNS(svgNS, 'path');
            path.setAttribute('d', d);
            svg.appendChild(path);
        });
        btn.appendChild(svg);
        var before = tools.querySelector('[data-list-columns-toggle]') || tools.querySelector('[data-list-refresh]');
        if (before) {
            tools.insertBefore(btn, before);
        } else {
            tools.appendChild(btn);
        }
    }

    interface ExportFieldSpec {
        key: string;
        label: string;
    }

    function parseExportFields(card: HTMLElement): ExportFieldSpec[] {
        var cfg = exportConfigOf(card);
        var raw = cfg ? (cfg.getAttribute('data-export-fields') || '') : '';
        if (!raw) { return []; }
        try {
            var arr: unknown = JSON.parse(raw);
            if (!Array.isArray(arr)) { return []; }
            var out: ExportFieldSpec[] = [];
            arr.forEach(function (item) {
                if (!item || typeof item !== 'object') { return; }
                var rec = item as Record<string, unknown>;
                if (typeof rec['key'] === 'string' && rec['key'].trim()) {
                    var key = rec['key'].trim();
                    var label = typeof rec['label'] === 'string' && rec['label'].trim() ? rec['label'].trim() : key;
                    out.push({ key: key, label: label });
                }
            });
            return out;
        } catch (e) {
            return [];
        }
    }

    function checkedItemIDs(card: HTMLElement): string[] {
        var out: string[] = [];
        Array.prototype.forEach.call(card.querySelectorAll<HTMLInputElement>('input[type="checkbox"][data-check-item]:checked'), function (cb: HTMLInputElement) {
            if (!cb.disabled && cb.value) { out.push(cb.value); }
        });
        return out;
    }

    function filterFormForCard(card: HTMLElement): HTMLFormElement | null {
        var prev = card.previousElementSibling;
        while (prev) {
            if (prev.matches && prev.matches('.filter-card')) {
                var f = prev.querySelector<HTMLFormElement>('form');
                if (f) { return f; }
            }
            prev = prev.previousElementSibling;
        }
        return document.querySelector<HTMLFormElement>('.filter-card form');
    }

    var exportDialogEl: HTMLDialogElement | null = null;
    var activeExportCard: HTMLElement | null = null;

    function buildExportDialog(): HTMLDialogElement {
        if (exportDialogEl && exportDialogEl.isConnected) { return exportDialogEl; }
        var dlg = document.createElement('dialog');
        dlg.className = 'export-dialog';
        dlg.setAttribute('aria-labelledby', 'wb-export-title');

        var form = document.createElement('form');
        form.method = 'dialog';
        form.className = 'export-dialog-form';

        var head = document.createElement('div');
        head.className = 'export-dialog-head';
        var title = document.createElement('h2');
        title.id = 'wb-export-title';
        title.className = 'export-dialog-title';
        title.textContent = '导出数据';
        var closeBtn = document.createElement('button');
        closeBtn.type = 'button';
        closeBtn.className = 'export-dialog-close';
        closeBtn.setAttribute('aria-label', '关闭');
        closeBtn.textContent = '×';
        closeBtn.addEventListener('click', function () { dlg.close(); });
        head.appendChild(title);
        head.appendChild(closeBtn);

        var body = document.createElement('div');
        body.className = 'export-dialog-body';
        body.setAttribute('data-export-body', '');

        var errEl = document.createElement('p');
        errEl.className = 'export-dialog-err';
        errEl.setAttribute('role', 'alert');
        errEl.setAttribute('data-export-err', '');
        errEl.hidden = true;

        var foot = document.createElement('div');
        foot.className = 'export-dialog-foot';
        var cancelBtn = document.createElement('button');
        cancelBtn.type = 'button';
        cancelBtn.className = 'btn';
        cancelBtn.textContent = '取消';
        cancelBtn.addEventListener('click', function () { dlg.close(); });
        var submitBtn = document.createElement('button');
        submitBtn.type = 'submit';
        submitBtn.className = 'btn btn-primary';
        submitBtn.textContent = '开始导出';
        foot.appendChild(cancelBtn);
        foot.appendChild(submitBtn);

        form.appendChild(head);
        form.appendChild(body);
        form.appendChild(errEl);
        form.appendChild(foot);
        dlg.appendChild(form);

        form.addEventListener('submit', function (ev) {
            ev.preventDefault();
            if (!activeExportCard) { dlg.close(); return; }
            var cfg = exportConfigOf(activeExportCard);
            var exportURL = cfg ? (cfg.getAttribute('data-export-url') || '').trim() : '';
            if (!exportURL) { dlg.close(); return; }
            var pickedFields: string[] = [];
            Array.prototype.forEach.call(dlg.querySelectorAll<HTMLInputElement>('input[name="exportField"]:checked'), function (cb: HTMLInputElement) {
                if (cb.value) { pickedFields.push(cb.value); }
            });
            if (pickedFields.length === 0) {
                errEl.textContent = '请至少勾选一个导出字段。';
                errEl.hidden = false;
                return;
            }
            errEl.hidden = true;

            var formatEl = dlg.querySelector<HTMLInputElement>('input[name="exportFormat"]:checked');
            var format = formatEl ? formatEl.value : 'xlsx';
            var scopeEl = dlg.querySelector<HTMLInputElement>('input[name="exportScope"]:checked');
            var scope = scopeEl ? scopeEl.value : 'all';

            var params = new URLSearchParams();
            var filterForm = filterFormForCard(activeExportCard);
            var scopeKeySet: Record<string, boolean> = { project: true, projectId: true };
            if (filterForm && typeof FormData === 'function') {
                new FormData(filterForm).forEach(function (val, key) {
                    if (typeof val !== 'string' || val.trim() === '') { return; }
                    if (scope === 'filtered' || scopeKeySet[key]) {
                        params.append(key, val);
                    }
                });
            }
            // 补齐工程参数（若不在筛选表单中，沿用当前 URL query）。
            var curQS = new URLSearchParams(window.location.search || '');
            ['project', 'projectId'].forEach(function (k) {
                if (!params.has(k) && curQS.get(k)) {
                    params.set(k, String(curQS.get(k)));
                }
            });
            params.set('format', format);
            params.set('fields', pickedFields.join(','));
            if (scope === 'selected') {
                checkedItemIDs(activeExportCard).forEach(function (id) {
                    params.append('ids', id);
                });
            }
            var sep = exportURL.indexOf('?') >= 0 ? '&' : '?';
            var dl = document.createElement('a');
            dl.href = exportURL + sep + params.toString();
            dl.setAttribute('download', '');
            dl.hidden = true;
            document.body.appendChild(dl);
            dl.click();
            if (dl.parentNode) { dl.parentNode.removeChild(dl); }
            dlg.close();
        });

        dlg.addEventListener('click', function (ev) {
            if (ev.target === dlg) { dlg.close(); }
        });

        document.body.appendChild(dlg);
        exportDialogEl = dlg;
        return dlg;
    }

    function openExportDialog(card: HTMLElement) {
        var fields = parseExportFields(card);
        if (fields.length === 0) { return; }
        activeExportCard = card;
        var dlg = buildExportDialog();
        var body = dlg.querySelector<HTMLElement>('[data-export-body]');
        var errEl = dlg.querySelector<HTMLElement>('[data-export-err]');
        if (!body) { return; }
        if (errEl) { errEl.hidden = true; }
        body.textContent = '';

        var selectedIDs = checkedItemIDs(card);
        var filterForm = filterFormForCard(card);
        var ignoredFilterKeys: Record<string, boolean> = { project: true, projectId: true, limit: true, page: true, offset: true, size: true, preset: true };
        var hasActiveFilter = false;
        if (filterForm && typeof FormData === 'function') {
            new FormData(filterForm).forEach(function (val, key) {
                if (ignoredFilterKeys[key]) { return; }
                if (typeof val === 'string' && val.trim() !== '') {
                    hasActiveFilter = true;
                }
            });
        }
        var defaultScope = selectedIDs.length > 0 ? 'selected' : (hasActiveFilter ? 'filtered' : 'all');

        // 1. 导出范围（三选一互斥：全部数据 / 筛选结果 / 已勾选）
        var scopeSec = document.createElement('div');
        scopeSec.className = 'export-section';
        var scopeLabel = document.createElement('div');
        scopeLabel.className = 'export-section-label';
        scopeLabel.textContent = '导出范围';
        scopeSec.appendChild(scopeLabel);
        var scopeGroup = document.createElement('div');
        scopeGroup.className = 'export-radio-row';
        var scopeHint = document.createElement('p');
        scopeHint.className = 'export-scope-hint';
        var scopeHints: Record<string, string> = {
            all: '导出当前工程下的全部记录（忽略筛选栏条件与表格勾选）。',
            filtered: '仅导出符合顶部筛选栏条件的全部记录（包含翻页后的记录）。',
            selected: '仅导出表格中勾选的 ' + selectedIDs.length + ' 条记录（与筛选栏无关）。'
        };
        var updateScopeHint = function (val: string) {
            scopeHint.textContent = scopeHints[val] || '';
        };
        var addScopeRadio = function (val: string, text: string, checked: boolean) {
            var lbl = document.createElement('label');
            lbl.className = 'export-pill-opt';
            var input = document.createElement('input');
            input.type = 'radio';
            input.name = 'exportScope';
            input.value = val;
            input.checked = checked;
            input.addEventListener('change', function () {
                if (input.checked) { updateScopeHint(val); }
            });
            var span = document.createElement('span');
            span.textContent = text;
            lbl.appendChild(input);
            lbl.appendChild(span);
            scopeGroup.appendChild(lbl);
        };
        addScopeRadio('all', '全部数据', defaultScope === 'all');
        if (hasActiveFilter) {
            addScopeRadio('filtered', '筛选结果', defaultScope === 'filtered');
        }
        if (selectedIDs.length > 0) {
            addScopeRadio('selected', '已勾选（' + selectedIDs.length + ' 项）', defaultScope === 'selected');
        }
        updateScopeHint(defaultScope);
        scopeSec.appendChild(scopeGroup);
        scopeSec.appendChild(scopeHint);
        body.appendChild(scopeSec);

        // 2. 导出格式
        var fmtSec = document.createElement('div');
        fmtSec.className = 'export-section';
        var fmtLabel = document.createElement('div');
        fmtLabel.className = 'export-section-label';
        fmtLabel.textContent = '导出格式';
        fmtSec.appendChild(fmtLabel);
        var fmtGroup = document.createElement('div');
        fmtGroup.className = 'export-radio-row';
        [
            { value: 'xlsx', label: 'Excel (.xlsx)' },
            { value: 'json', label: 'JSON (.json)' }
        ].forEach(function (opt, idx) {
            var lbl = document.createElement('label');
            lbl.className = 'export-pill-opt';
            var input = document.createElement('input');
            input.type = 'radio';
            input.name = 'exportFormat';
            input.value = opt.value;
            input.checked = idx === 0;
            var span = document.createElement('span');
            span.textContent = opt.label;
            lbl.appendChild(input);
            lbl.appendChild(span);
            fmtGroup.appendChild(lbl);
        });
        fmtSec.appendChild(fmtGroup);
        body.appendChild(fmtSec);

        // 3. 导出字段（默认全勾）
        var fieldSec = document.createElement('div');
        fieldSec.className = 'export-section';
        var fieldHead = document.createElement('div');
        fieldHead.className = 'export-section-head';
        var fieldLabel = document.createElement('div');
        fieldLabel.className = 'export-section-label';
        fieldLabel.textContent = '导出字段';
        var quickActs = document.createElement('div');
        quickActs.className = 'export-quick-acts';
        var selAllBtn = document.createElement('button');
        selAllBtn.type = 'button';
        selAllBtn.className = 'export-link-btn';
        selAllBtn.textContent = '全选';
        var selNoneBtn = document.createElement('button');
        selNoneBtn.type = 'button';
        selNoneBtn.className = 'export-link-btn';
        selNoneBtn.textContent = '清空';
        quickActs.appendChild(selAllBtn);
        quickActs.appendChild(selNoneBtn);
        fieldHead.appendChild(fieldLabel);
        fieldHead.appendChild(quickActs);
        fieldSec.appendChild(fieldHead);

        var grid = document.createElement('div');
        grid.className = 'export-fields-grid';
        fields.forEach(function (f) {
            var lbl = document.createElement('label');
            lbl.className = 'export-field-opt';
            var input = document.createElement('input');
            input.type = 'checkbox';
            input.name = 'exportField';
            input.value = f.key;
            input.checked = true;
            var span = document.createElement('span');
            span.textContent = f.label;
            lbl.appendChild(input);
            lbl.appendChild(span);
            grid.appendChild(lbl);
        });
        fieldSec.appendChild(grid);
        body.appendChild(fieldSec);

        selAllBtn.addEventListener('click', function () {
            Array.prototype.forEach.call(grid.querySelectorAll<HTMLInputElement>('input[type="checkbox"]'), function (cb: HTMLInputElement) {
                cb.checked = true;
            });
            if (errEl) { errEl.hidden = true; }
        });
        selNoneBtn.addEventListener('click', function () {
            Array.prototype.forEach.call(grid.querySelectorAll<HTMLInputElement>('input[type="checkbox"]'), function (cb: HTMLInputElement) {
                cb.checked = false;
            });
        });

        if (typeof dlg.showModal === 'function') {
            dlg.showModal();
        } else {
            dlg.setAttribute('open', '');
        }
    }

    document.addEventListener('click', function (ev) {
        var t = ev.target as Element | null;
        var btn = t && typeof t.closest === 'function' ? t.closest<HTMLElement>('[data-list-export]') : null;
        if (!btn) { return; }
        var card = btn.closest<HTMLElement>('.list-card');
        if (card) { openExportDialog(card); }
    });

    function initCard(card: HTMLElement) {
        if (card.hasAttribute('data-list-view-ready')) { return; }
        var table = card.querySelector('table.data-table') as HTMLTableElement | null;
        if (!table) { return; }
        card.setAttribute('data-list-view-ready', '1');
        table.setAttribute('data-list-view-table', '');
        applyHidden(table, storedColumns(table));
        applyWidths(table);
        applyDensity(table);
        bindColumnResizers(table);
        applyPins(table);
        bindTableWrap(table);

        if (!hasTools(card)) {
            // 选择器列表不按书写顺序优先：`.card-header` 会先匹配到 header 本身，
            // 已有动作区的卡片因此会多出一个动作区。先精确找动作区，再退回 header / 工具栏。
            var actions = card.querySelector<HTMLElement>(':scope > .card-header > .list-card-actions');
            if (!actions) {
                actions = card.querySelector<HTMLElement>(':scope > .card-header') ||
                          card.querySelector<HTMLElement>(':scope > .list-toolbar');
            }
            if (actions && actions.classList.contains('list-card-actions')) {
                actions.appendChild(buildTools(card));
            } else if (actions) {
                var holder = document.createElement('div');
                holder.className = 'list-card-actions';
                holder.appendChild(buildTools(card));
                actions.appendChild(holder);
            } else {
                var bar = document.createElement('div');
                bar.className = 'list-card-head';
                bar.appendChild(buildTools(card));
                var anchor: Element = table.closest('.table-wrap') || table;
                if (anchor.parentNode) { anchor.parentNode.insertBefore(bar, anchor); }
            }
        } else {
            ensureExportButton(card, card.querySelector('.list-card-tools'));
        }

        var st = createState(card, table);
        states.push(st);
        updateInfiniteState(st);
    }

    function closeActionDetails(keep: Element | null) {
        if (typeof document.querySelectorAll !== 'function') { return; }
        Array.prototype.forEach.call(document.querySelectorAll('td.col-actions > details[open]'), function (d: Element) {
            if (keep && d === keep) { return; }
            if (typeof d.removeAttribute === 'function') { d.removeAttribute('open'); }
        });
    }

    document.addEventListener('click', function (e) {
        var target = e.target as Element | null;
        if (!target) { return; }
        var inDetails = typeof target.closest === 'function' ? target.closest('td.col-actions > details') : null;
        closeActionDetails(inDetails);
        if (typeof target.closest !== 'function') { return; }
        var toggle = target.closest('[data-list-view-toggle]');
        if (toggle && toggle !== document.body) {
            e.preventDefault();
            setMode(isCardMode() ? 'list' : 'cards', true);
            return;
        }
        var columns = target.closest('[data-list-columns-toggle]');
        if (columns && columns !== document.body) {
            e.preventDefault();
            var card = columns.closest('.list-card');
            var table = card && card.querySelector('table.data-table') as HTMLTableElement | null;
            if (table) { columnPanel(table, columns as HTMLElement); }
            return;
        }
        var refresh = target.closest('[data-list-refresh]');
        if (refresh && refresh !== document.body && refresh !== document.documentElement) {
            e.preventDefault();
            location.reload();
        }
    });

    document.addEventListener('keydown', function (e) {
        if (e.key === 'Escape') { closeActionDetails(null); }
    });

    if (typeof mobileQuery.addEventListener === 'function') {
        mobileQuery.addEventListener('change', function () {
            if (storedMode() === null) { setMode(mobileQuery.matches ? 'cards' : 'list', false); }
        });
    }

    /* ── 手机筛选抽屉 ────────────────────────────────────────────────────
       手机上筛选条不进首屏：收进右侧抽屉，由列表标题行的「筛选」按钮打开。
       DOM 只移动、不克隆 —— 表单里的输入值、控件增强与提交地址全部原样保留；
       桌面宽度下抽屉关闭、筛选条回到原位。 */
    function setupMobileFilter(filterCard: HTMLElement) {
        if (filterCard.hasAttribute('data-mobile-filter-ready')) { return; }
        var card = filterCard.nextElementSibling as HTMLElement | null;
        if (!card || !card.classList.contains('list-card')) { return; }
        var actions = card.querySelector('.list-card-actions') as HTMLElement | null;
        if (!actions) { return; }
        filterCard.setAttribute('data-mobile-filter-ready', '1');
        document.body.classList.add('mobile-filter-ready');

        var submit = filterCard.querySelector('.filter-actions button, button[type="submit"]') as HTMLElement | null;
        var label = (submit && submit.textContent || '').trim() || labels.filter;

        var btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'btn btn-sm btn-ghost list-filter-toggle';
        btn.setAttribute('data-mobile-filter-toggle', '');
        btn.setAttribute('aria-haspopup', 'dialog');
        btn.setAttribute('aria-expanded', 'false');
        btn.textContent = label;
        actions.insertBefore(btn, actions.firstChild);

        var scrim = document.createElement('div');
        scrim.className = 'mobile-filter-scrim';
        scrim.hidden = true;
        var drawer = document.createElement('aside');
        drawer.className = 'mobile-filter-drawer';
        drawer.setAttribute('role', 'dialog');
        drawer.setAttribute('aria-modal', 'true');
        drawer.setAttribute('aria-label', label);
        drawer.hidden = true;
        var head = document.createElement('header');
        head.className = 'mobile-filter-head';
        var title = document.createElement('span');
        title.textContent = label;
        var close = document.createElement('button');
        close.type = 'button';
        close.className = 'btn btn-sm btn-ghost';
        close.setAttribute('data-mobile-filter-close', '');
        close.textContent = labels.close;
        head.appendChild(title);
        head.appendChild(close);
        var body = document.createElement('div');
        body.className = 'mobile-filter-body';
        drawer.appendChild(head);
        drawer.appendChild(body);
        document.body.appendChild(scrim);
        document.body.appendChild(drawer);

        var bar = filterCard.querySelector('.filter-bar') as HTMLElement | null;
        function open() {
            if (!bar || !mobileQuery.matches) { return; }
            body.appendChild(bar);
            scrim.hidden = false;
            drawer.hidden = false;
            document.body.classList.add('mobile-filter-open');
            btn.setAttribute('aria-expanded', 'true');
            var first = drawer.querySelector('input, select, textarea, button');
            if (first instanceof HTMLElement) { first.focus(); }
        }
        function closeDrawer() {
            if (!bar) { return; }
            filterCard.appendChild(bar);
            scrim.hidden = true;
            drawer.hidden = true;
            document.body.classList.remove('mobile-filter-open');
            btn.setAttribute('aria-expanded', 'false');
        }
        var onKeydown = function (e: KeyboardEvent) {
            if (e.key === 'Escape' && !drawer.hidden && !document.body.classList.contains('drawer-open')) { closeDrawer(); }
        };
        var onMediaChange = function () {
            if (!mobileQuery.matches) { closeDrawer(); }
        };
        btn.addEventListener('click', open);
        close.addEventListener('click', closeDrawer);
        scrim.addEventListener('click', closeDrawer);
        document.addEventListener('keydown', onKeydown);
        mobileQuery.addEventListener('change', onMediaChange);
        mobileFilterCleanups.push({
            card: filterCard,
            cleanup: function () {
                document.removeEventListener('keydown', onKeydown);
                mobileQuery.removeEventListener('change', onMediaChange);
                scrim.remove();
                drawer.remove();
                document.body.classList.remove('mobile-filter-open');
            }
        });
    }

    /* 测量表格操作列单行排列所需的最大自然宽度，写入 --col-actions-fit，
       供 ui.css 的 min(var(--col-actions-fit, 15cqi), 15cqi) 实现「不足 15% 贴合按钮，超出 15% 封顶换行」。 */
    function fitActionColumn(table: HTMLTableElement) {
        var firstCell = table.querySelector<HTMLElement>('tbody td.col-actions');
        if (!firstCell) {
            table.style.removeProperty('--col-actions-fit');
            return;
        }
        var firstStyle = window.getComputedStyle(firstCell);
        if (firstStyle.display !== 'table-cell' || firstCell.offsetParent === null) { return; }

        var maxNeed = 0;
        var th = table.querySelector<HTMLElement>('thead th.col-actions');
        if (th && typeof document.createRange === 'function') {
            var thcs = window.getComputedStyle(th);
            var range = document.createRange();
            range.selectNodeContents(th);
            var thNeed = range.getBoundingClientRect().width +
                (parseFloat(thcs.paddingLeft) || 0) + (parseFloat(thcs.paddingRight) || 0) +
                (parseFloat(thcs.borderLeftWidth) || 0) + (parseFloat(thcs.borderRightWidth) || 0) + 2;
            if (thNeed > maxNeed) { maxNeed = Math.ceil(thNeed); }
        }

        var cells = table.querySelectorAll<HTMLElement>('tbody td.col-actions');
        for (var i = 0; i < cells.length; i++) {
            var td = cells[i];
            if (td.offsetParent === null) { continue; }
            var tdcs = window.getComputedStyle(td);
            var pad = (parseFloat(tdcs.paddingLeft) || 0) + (parseFloat(tdcs.paddingRight) || 0) +
                (parseFloat(tdcs.borderLeftWidth) || 0) + (parseFloat(tdcs.borderRightWidth) || 0);
            var sum = 0;
            var count = 0;
            for (var j = 0; j < td.children.length; j++) {
                var ch = td.children[j] as HTMLElement;
                if (ch.hidden || ch.classList.contains('hidden-form')) { continue; }
                var ccs = window.getComputedStyle(ch);
                if (ccs.display === 'none') { continue; }
                var cw = ch.getBoundingClientRect().width +
                    (parseFloat(ccs.marginLeft) || 0) + (parseFloat(ccs.marginRight) || 0);
                if (cw > 0) {
                    sum += cw;
                    count++;
                }
            }
            if (count > 0) {
                var tdNeed = Math.ceil(sum + Math.max(0, count - 1) * 5 + pad + 2);
                if (tdNeed > maxNeed) { maxNeed = tdNeed; }
            }
        }
        if (maxNeed > 0) {
            table.style.setProperty('--col-actions-fit', maxNeed + 'px');
        }
    }

    function fitAllActionColumns() {
        if (isCardMode()) { return; }
        if (typeof document.querySelectorAll !== 'function' || typeof window.getComputedStyle !== 'function') { return; }
        var tables = document.querySelectorAll<HTMLTableElement>('table.data-table');
        for (var i = 0; i < tables.length; i++) {
            fitActionColumn(tables[i]);
        }
    }

    var FIT_VIEWPORT_CLASS = 'admin-list-fit-viewport';
    var fitRaf = 0;
    var fitRO: ResizeObserver | null = null;
    var fitObserved = new WeakSet<Element>();

    function visibleListCards(): HTMLElement[] {
        if (typeof document.querySelectorAll !== 'function') { return []; }
        var all = document.querySelectorAll<HTMLElement>('.list-card');
        var visible: HTMLElement[] = [];
        for (var i = 0; i < all.length; i++) {
            var card = all[i];
            if (card.hasAttribute && (card.hasAttribute('hidden') || card.hasAttribute('data-no-viewport-fit'))) { continue; }
            visible.push(card);
        }
        return visible;
    }

    function setViewportFitClass(on: boolean) {
        if (!root.classList) { return; }
        if (typeof root.classList.toggle === 'function') {
            root.classList.toggle(FIT_VIEWPORT_CLASS, on);
        } else if (on && typeof root.classList.add === 'function') {
            root.classList.add(FIT_VIEWPORT_CLASS);
        } else if (!on && typeof root.classList.remove === 'function') {
            root.classList.remove(FIT_VIEWPORT_CLASS);
        }
    }

    function clearViewportFit() {
        setViewportFitClass(false);
        if (typeof document.querySelectorAll !== 'function') { return; }
        var wraps = document.querySelectorAll<HTMLElement>('.list-card .table-wrap, .list-card .table-scroll');
        for (var i = 0; i < wraps.length; i++) {
            if (wraps[i].style && typeof wraps[i].style.removeProperty === 'function') {
                wraps[i].style.removeProperty('--list-max-h');
            }
        }
    }

    function syncListViewportHeight() {
        if (isCardMode() || mobileQuery.matches) {
            clearViewportFit();
            return;
        }
        var cards = visibleListCards();
        if (cards.length !== 1) {
            clearViewportFit();
            return;
        }
        var card = cards[0];
        // 编辑/详情页的 .stack 中与主表单或其它大卡片并存时，绝不压缩列表卡片到视口剩余高度。
        var stack = card.parentElement;
        if (stack && typeof stack.querySelector === 'function' && stack.querySelector('form.card-body, form.form-stack, section.card:not(.list-card)')) {
            clearViewportFit();
            return;
        }
        var wrap = card.querySelector('.table-wrap, .table-scroll') as HTMLElement | null;
        if (!wrap || typeof wrap.getBoundingClientRect !== 'function') {
            clearViewportFit();
            return;
        }
        setViewportFitClass(true);
        var viewportBottom = (scrollRoot && typeof scrollRoot.getBoundingClientRect === 'function')
            ? scrollRoot.getBoundingClientRect().bottom
            : (typeof window.innerHeight === 'number' ? window.innerHeight : 0);
        if (!viewportBottom) {
            clearViewportFit();
            return;
        }
        var wrapRect = wrap.getBoundingClientRect();
        var belowHeight = 2;
        var pager = card.querySelector('nav.pagination') as HTMLElement | null;
        if (pager && !pager.hidden && typeof pager.getBoundingClientRect === 'function') {
            belowHeight += pager.getBoundingClientRect().height;
        }
        var bottomGap = 20;
        var avail = Math.floor(viewportBottom - wrapRect.top - belowHeight - bottomGap);
        if (wrap.style && typeof wrap.style.setProperty === 'function') {
            wrap.style.setProperty('--list-max-h', Math.max(240, avail) + 'px');
        }
    }

    // 内容区是否真的需要滚动（scrollHeight > clientHeight）：theme.css 只在带上
    // html.admin-content-scrolls 时才给 AI 悬浮球预留底部转出余量。短页面（概览类）
    // 不再被那 80px 撑出空白；内容变高后由 ResizeObserver 补上。
    function syncContentScrollFlag() {
        if (!scrollRoot || !root.classList) { return; }
        var scrolls = scrollRoot.scrollHeight > scrollRoot.clientHeight + 1;
        if (typeof root.classList.toggle === 'function') {
            root.classList.toggle('admin-content-scrolls', scrolls);
        }
    }

    var scrollFlagRO: ResizeObserver | null = null;
    var scrollFlagObserved = new WeakSet<Element>();

    function observeContentHeight() {
        if (typeof ResizeObserver !== 'function' || !scrollRoot) { return; }
        if (!scrollFlagRO) {
            scrollFlagRO = new ResizeObserver(function () { scheduleViewportFit(); });
        }
        var kids = scrollRoot.children;
        for (var i = 0; i < kids.length; i++) {
            if (!scrollFlagObserved.has(kids[i])) {
                scrollFlagObserved.add(kids[i]);
                scrollFlagRO.observe(kids[i]);
            }
        }
    }

    function scheduleViewportFit() {
        if (typeof window.requestAnimationFrame !== 'function') {
            syncListViewportHeight();
            syncContentScrollFlag();
            return;
        }
        if (fitRaf) { return; }
        fitRaf = window.requestAnimationFrame(function () {
            fitRaf = 0;
            syncListViewportHeight();
            syncContentScrollFlag();
        });
    }

    function observeViewportFit() {
        if (typeof ResizeObserver !== 'function') { return; }
        if (!fitRO) {
            fitRO = new ResizeObserver(function () { scheduleViewportFit(); });
        }
        var targets = document.querySelectorAll('.filter-card, .list-card > .list-card-head, .list-card .bulk-bar, .list-card nav.pagination');
        for (var i = 0; i < targets.length; i++) {
            if (!fitObserved.has(targets[i])) {
                fitObserved.add(targets[i]);
                fitRO.observe(targets[i]);
            }
        }
    }

    var mobileFilterCleanups: Array<{ card: HTMLElement; cleanup: () => void }> = [];

    function pruneDetachedStates() {
        for (var i = states.length - 1; i >= 0; i--) {
            if (!states[i] || !states[i].card || !states[i].card.isConnected) {
                states.splice(i, 1);
            }
        }
        for (var j = mobileFilterCleanups.length - 1; j >= 0; j--) {
            var item = mobileFilterCleanups[j];
            if (!item || !item.card || !item.card.isConnected) {
                if (item) { item.cleanup(); }
                mobileFilterCleanups.splice(j, 1);
            }
        }
    }

    /* ── 筛选条件摘要：已用条件标签、单项移除、清空筛选（保留工程/站点范围） ── */
    var FILTER_SCOPE_KEYS = { project: true, projectId: true, site: true, siteId: true, page: true, size: true, limit: true, csrf_token: true };

    function filterFieldLabel(form: HTMLFormElement, el: Element, fallback: string): string {
        var explicit = el.getAttribute('data-filter-label');
        if (explicit) { return explicit; }
        var id = (el as HTMLElement).id;
        if (id) {
            var lbl = form.querySelector('label[for="' + id + '"]');
            if (lbl && lbl.textContent) { return lbl.textContent.trim(); }
        }
        var box = typeof el.closest === 'function' ? el.closest('.filter-field') : null;
        if (box) {
            var lbl2 = box.querySelector('label, .filter-axis-label');
            if (lbl2 && lbl2.textContent) { return lbl2.textContent.trim(); }
        }
        return fallback;
    }

    function submitFilterForm(form: HTMLFormElement) {
        if (typeof form.requestSubmit === 'function') {
            form.requestSubmit();
        } else {
            form.submit();
        }
    }

    function renderFilterSummary(form: HTMLFormElement) {
        if (typeof document.createElement !== 'function') { return; }
        var bar = typeof form.closest === 'function' ? form.closest('.filter-bar') : null;
        if (!bar) { return; }
        var chips: Array<{ text: string; remove: () => void }> = [];

        // 普通文本 / 搜索 / 日期输入
        Array.prototype.forEach.call(form.querySelectorAll<HTMLInputElement>('input[name]'), function (inp: HTMLInputElement) {
            var name = inp.name;
            if (!name || (FILTER_SCOPE_KEYS as Record<string, boolean>)[name]) { return; }
            var type = (inp.type || 'text').toLowerCase();
            if (type === 'hidden') {
                // 仅展示带 data-filter-label 的显式业务隐藏筛选（如 attrKey/attrValue）。
                var hLabel = inp.getAttribute('data-filter-label');
                if (hLabel && inp.value.trim()) {
                    chips.push({
                        text: hLabel + '：' + inp.value.trim(),
                        remove: function () {
                            inp.value = '';
                            var pairSel = inp.getAttribute('data-filter-clear-pair');
                            if (pairSel) {
                                Array.prototype.forEach.call(form.querySelectorAll<HTMLInputElement>(pairSel), function (p: HTMLInputElement) {
                                    p.value = '';
                                });
                            }
                            submitFilterForm(form);
                        }
                    });
                }
                return;
            }
            if (type === 'checkbox' || type === 'radio') {
                if (!inp.checked || !inp.value) { return; }
                var lblText = '';
                var wrapLbl = typeof inp.closest === 'function' ? inp.closest('label') : null;
                if (wrapLbl && wrapLbl.textContent) { lblText = wrapLbl.textContent.trim(); }
                var groupLabel = filterFieldLabel(form, inp, name);
                chips.push({
                    text: groupLabel + '：' + (lblText || inp.value),
                    remove: function () {
                        inp.checked = false;
                        inp.dispatchEvent(new Event('change', { bubbles: true }));
                        submitFilterForm(form);
                    }
                });
                return;
            }
            var val = (inp.value || '').trim();
            if (!val) { return; }
            var label = filterFieldLabel(form, inp, name);
            chips.push({
                text: label + '：' + val,
                remove: function () {
                    inp.value = '';
                    inp.dispatchEvent(new Event('input', { bubbles: true }));
                    submitFilterForm(form);
                }
            });
        });

        // 原生 select（单选/多选）
        Array.prototype.forEach.call(form.querySelectorAll<HTMLSelectElement>('select[name]'), function (sel: HTMLSelectElement) {
            var name = sel.name;
            if (!name || (FILTER_SCOPE_KEYS as Record<string, boolean>)[name]) { return; }
            var label = filterFieldLabel(form, sel, name);
            Array.prototype.forEach.call(sel.selectedOptions || [], function (opt: HTMLOptionElement) {
                if (!opt.value) { return; }
                chips.push({
                    text: label + '：' + (opt.textContent || opt.value).trim(),
                    remove: function () {
                        opt.selected = false;
                        sel.dispatchEvent(new Event('change', { bubbles: true }));
                        submitFilterForm(form);
                    }
                });
            });
        });

        var host = bar.querySelector<HTMLElement>('[data-filter-summary]');
        if (chips.length === 0) {
            if (host) { host.remove(); }
            return;
        }
        if (!host) {
            host = document.createElement('div');
            host.className = 'filter-summary';
            host.setAttribute('data-filter-summary', '');
            host.setAttribute('role', 'status');
            host.setAttribute('aria-live', 'polite');
            bar.appendChild(host);
        }
        host.innerHTML = '';
        var title = document.createElement('span');
        title.className = 'filter-summary-label';
        title.textContent = labels.filterSummary + '：';
        host.appendChild(title);

        chips.forEach(function (chip) {
            var el = document.createElement('span');
            el.className = 'filter-chip';
            var txt = document.createElement('span');
            txt.textContent = chip.text;
            el.appendChild(txt);
            var rm = document.createElement('button');
            rm.type = 'button';
            rm.className = 'filter-chip-remove';
            rm.setAttribute('aria-label', labels.filterRemove + ' ' + chip.text);
            rm.textContent = '×';
            rm.addEventListener('click', function () { chip.remove(); });
            el.appendChild(rm);
            host!.appendChild(el);
        });

        var resetLink = form.querySelector<HTMLAnchorElement>('a[data-filter-reset]');
        if (resetLink && resetLink.href) {
            var clearAll = document.createElement('a');
            clearAll.className = 'filter-summary-clear';
            clearAll.href = resetLink.getAttribute('href') || resetLink.href;
            clearAll.textContent = labels.filterClearAll;
            host.appendChild(clearAll);
        }
    }

    function initFilterSummaries() {
        if (typeof document.querySelectorAll !== 'function') { return; }
        Array.prototype.forEach.call(document.querySelectorAll<HTMLFormElement>('.filter-card form[data-auto-filter]'), function (form: HTMLFormElement) {
            renderFilterSummary(form);
            if (!form.hasAttribute('data-filter-summary-bound')) {
                form.setAttribute('data-filter-summary-bound', '1');
                form.addEventListener('change', function () { renderFilterSummary(form); });
            }
        });
    }

    function initAll(event?: Event) {
        pruneDetachedStates();
        Array.prototype.forEach.call(document.querySelectorAll<HTMLElement>('.filter-card'), setupMobileFilter);
        Array.prototype.forEach.call(document.querySelectorAll<HTMLElement>('.list-card'), initCard);
        initFilterSummaries();
        decorateTables((event as CustomEvent<WBRescanDetail> | undefined)?.detail?.el || document);
        Array.prototype.forEach.call(document.querySelectorAll<HTMLTableElement>('table.data-table'), function (table: HTMLTableElement) {
            applyWidths(table);
            applyDensity(table);
            bindColumnResizers(table);
            applyPins(table);
            bindTableWrap(table);
        });
        syncToggles();
        if (isCardMode()) { states.forEach(updateInfiniteState); }
        else { fitAllActionColumns(); syncAllWraps(); }
        observeViewportFit();
        observeContentHeight();
        syncListViewportHeight();
        syncContentScrollFlag();
    }

    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', initAll);
    } else {
        initAll();
    }
    if (typeof window.addEventListener === 'function') {
        window.addEventListener('resize', scheduleViewportFit, { passive: true });
    }
    if (typeof document.addEventListener === 'function') {
        document.addEventListener('change', function (e) {
            var t = e.target as Element | null;
            if (t && t.closest && t.closest('[data-check-all], [data-check-item]')) {
                scheduleViewportFit();
            }
        });
    }
    if (document.fonts && document.fonts.ready && typeof document.fonts.ready.then === 'function') {
        document.fonts.ready.then(function () {
            fitAllActionColumns();
            syncListViewportHeight();
            syncContentScrollFlag();
        });
    }
    document.addEventListener('wb:rescan', initAll);
})();

/* 菜单页回跳（?menu=<id>）：自动打开对应菜单项的编辑抽屉。
   面板块「新建并编辑」跳到工作台，块保存后带着 ?menu= 回到本页 —— 用户回来时抽屉已经
   开着，看到的就是刚操作过的那一项，不必在几十行里重新找。
   window load 之后执行：控件基座（drawer.js）的 click 委托在 DOMContentLoaded 注册，
   早于它触发点击会静默无效（按钮点了没反应，且没有任何报错）。 */
(function () {
    function autoOpen() {
        var btn = document.querySelector<HTMLElement>('[data-drawer-auto]');
        if (!btn || btn.getAttribute('data-drawer-auto-done')) return;
        btn.setAttribute('data-drawer-auto-done', '1');
        btn.click();
    }
    if (document.readyState === 'complete') window.setTimeout(autoOpen, 0);
    else window.addEventListener('load', function () { window.setTimeout(autoOpen, 0); });
})();

/* 翻译工作台：一键复制原文 / 单卡复制 / 套用记忆。
   三者都只改前端控件值，保存仍由 #l10n-batch-form 的原生提交完成 ——
   这里不发起任何写请求，也不碰 CSRF。html 槽位挂的是 Trix，值要经 editor API 灌入。 */
(function () {
    function targetOf(index: string): HTMLInputElement | HTMLTextAreaElement | null {
        return document.querySelector<HTMLInputElement | HTMLTextAreaElement>(
            '[data-l10n-target="' + index + '"]');
    }

    function trixOf(el: Element | null): { editor?: { loadHTML: (html: string) => void } } | null {
        if (!el || !el.id) return null;
        return document.querySelector('trix-editor[input="' + el.id + '"]') as unknown as
            { editor?: { loadHTML: (html: string) => void } } | null;
    }

    function markDirty(from: Element | null) {
        var root = (from && from.closest('#l10n-slots')) || document.getElementById('l10n-slots');
        if (!root) return;
        var hint = root.querySelector<HTMLElement>('[data-l10n-dirty-hint]');
        if (hint) hint.hidden = false;
        var bar = root.querySelector<HTMLElement>('.l10n-sheet-foot');
        if (bar) bar.classList.add('is-dirty');
    }

    function applyFilter(btn: HTMLElement) {
        var filter = btn.getAttribute('data-l10n-filter') || 'all';
        var root = btn.closest('#l10n-slots') || document;
        Array.prototype.forEach.call(root.querySelectorAll<HTMLElement>('[data-l10n-filter]'), function (b: HTMLElement) {
            var active = b === btn;
            b.classList.toggle('is-active', active);
            b.setAttribute('aria-pressed', active ? 'true' : 'false');
        });
        Array.prototype.forEach.call(root.querySelectorAll<HTMLElement>('.l10n-row[data-l10n-state]'), function (row: HTMLElement) {
            var state = row.getAttribute('data-l10n-state') || '';
            if (filter === 'all') row.hidden = false;
            else if (filter === 'synced') row.hidden = state !== 'synced';
            else row.hidden = state === 'synced';
        });
    }

    function fillSlot(index: string, text: string) {
        var target = targetOf(index);
        var trix = trixOf(target);
        if (trix && trix.editor) {
            trix.editor.loadHTML(text);
            markDirty(target);
            return;
        }
        if (target) {
            target.value = text;
            markDirty(target);
        }
    }

    function sourceTextOf(index: string): string {
        var source = document.querySelector('[data-l10n-source="' + index + '"]');
        return source ? (source.textContent || '') : '';
    }

    document.addEventListener('input', function (e) {
        var el = e.target as Element | null;
        if (el && el.matches('[data-l10n-target]')) markDirty(el);
    });

    document.addEventListener('trix-change', function (e) {
        var el = e.target as Element | null;
        if (el && el.closest('.l10n-row')) markDirty(el);
    });

    document.addEventListener('click', function (e) {
        var el = e.target as HTMLElement;
        var filterBtn = el.closest<HTMLElement>('[data-l10n-filter]');
        if (filterBtn) {
            applyFilter(filterBtn);
            return;
        }
        var one = el.closest<HTMLElement>('[data-l10n-copy-slot]');
        if (one) {
            var idx = one.getAttribute('data-l10n-copy-slot') || '';
            fillSlot(idx, sourceTextOf(idx));
            return;
        }
        var tm = el.closest<HTMLElement>('[data-l10n-tm-slot]');
        if (tm) {
            var tmIdx = tm.getAttribute('data-l10n-tm-slot') || '';
            fillSlot(tmIdx, tm.getAttribute('data-l10n-tm-text') || '');
            return;
        }
        var all = el.closest<HTMLElement>('[data-l10n-copy-all]');
        if (all) {
            Array.prototype.forEach.call(
                document.querySelectorAll<HTMLElement>('[data-l10n-source]'),
                function (node: HTMLElement) {
                    var i = node.getAttribute('data-l10n-source') || '';
                    fillSlot(i, node.textContent || '');
                });
        }
    });
})();

/* 折扣规则抽屉编辑器：动态增删条件/动作行，按选中类型同步提示与 BOGO/免运费控件显隐。 */
(function () {
    function syncDiscountRow(row: Element) {
        var select = row.querySelector<HTMLSelectElement>('[data-dr-kind]');
        if (!select) return;
        var opt = select.selectedOptions && select.selectedOptions[0];
        var ph = opt ? opt.getAttribute('data-ph') || '' : '';
        var valInput = row.querySelector<HTMLInputElement>('[data-dr-val]');
        var bogoBox = row.querySelector<HTMLElement>('[data-dr-bogo]');
        var kind = select.value;
        if (valInput) {
            if (ph) valInput.placeholder = ph;
            valInput.hidden = kind === 'free_shipping' || kind === 'bogo';
            if (kind === 'free_shipping' || kind === 'bogo') valInput.value = '';
        }
        if (bogoBox) {
            bogoBox.hidden = kind !== 'bogo';
        }
    }

    function syncAllDiscountRows(root: ParentNode) {
        Array.prototype.forEach.call(root.querySelectorAll('[data-dr-list] [data-dr-row]'), syncDiscountRow);
    }

    document.addEventListener('change', function (e) {
        var target = e.target as Element | null;
        if (!target || typeof target.matches !== 'function' || !target.matches('[data-dr-kind]')) return;
        var row = target.closest('[data-dr-row]');
        if (row) syncDiscountRow(row);
    });

    document.addEventListener('click', function (e) {
        var target = e.target as Element | null;
        if (!target || typeof target.closest !== 'function') return;
        var addBtn = target.closest<HTMLElement>('[data-dr-add]');
        if (addBtn) {
            var editor = addBtn.closest('[data-dr-editor]');
            var kind = addBtn.getAttribute('data-dr-add') || '';
            if (!editor || !kind) return;
            var list = editor.querySelector('[data-dr-list="' + kind + '"]');
            var tplRow = editor.querySelector('[data-dr-tpl="' + kind + '"] > [data-dr-row]');
            if (!list || !tplRow) return;
            var clone = tplRow.cloneNode(true) as Element;
            Array.prototype.forEach.call(clone.querySelectorAll('[disabled]'), function (el: Element) {
                el.removeAttribute('disabled');
            });
            list.appendChild(clone);
            syncDiscountRow(clone);
            return;
        }
        var rmBtn = target.closest<HTMLElement>('[data-dr-remove]');
        if (rmBtn) {
            var row = rmBtn.closest('[data-dr-row]');
            if (row && row.parentElement) row.parentElement.removeChild(row);
        }
    });

    document.addEventListener('wbui:drawer-open', function () { syncAllDiscountRows(document); });
    document.addEventListener('wb:content-ready', function () { syncAllDiscountRows(document); });
    syncAllDiscountRows(document);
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

/* 仪表盘 KPI 数值平滑滚入：仅增强已渲染的数字，结束后精确还原原始文本，零精度误差。 */
(function initDashCounters() {
    var nodes = document.querySelectorAll<HTMLElement>('[data-dash-count]');
    if (!nodes.length) return;
    if (window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;

    function formatValue(num: number, decimals: number, useGrouping: boolean): string {
        var fixed = decimals > 0 ? num.toFixed(decimals) : String(Math.round(num));
        if (!useGrouping) return fixed;
        var parts = fixed.split('.');
        parts[0] = parts[0].replace(/\B(?=(\d{3})+(?!\d))/g, ',');
        return parts.join('.');
    }

    Array.prototype.forEach.call(nodes, function (el: HTMLElement) {
        if (el.dataset.dashCounted === '1') return;
        el.dataset.dashCounted = '1';
        var raw = (el.textContent || '').trim();
        var m = raw.match(/^([^0-9\-]*)(-?\d[\d,]*(?:\.\d+)?)(.*)$/);
        if (!m) return;
        var prefix = m[1];
        var numStr = m[2];
        var suffix = m[3];
        var target = parseFloat(numStr.replace(/,/g, ''));
        if (!isFinite(target) || target === 0) return;

        var dotIdx = numStr.indexOf('.');
        var decimals = dotIdx >= 0 ? numStr.length - dotIdx - 1 : 0;
        var useGrouping = numStr.indexOf(',') >= 0;
        var duration = 460;
        var start = performance.now();

        function tick(now: number): void {
            var p = Math.min(1, (now - start) / duration);
            var eased = 1 - Math.pow(1 - p, 3);
            if (p >= 1) {
                el.textContent = raw;
                return;
            }
            el.textContent = prefix + formatValue(target * eased, decimals, useGrouping) + suffix;
            requestAnimationFrame(tick);
        }
        requestAnimationFrame(tick);
    });
})();
