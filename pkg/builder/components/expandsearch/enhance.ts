// 展开搜索框：点击圆形按钮展开输入框，Enter 提交、Escape 收起并归焦到按钮。
// 无脚本时根节点没有 .is-collapsed，输入框常驻可用；脚本只在有 data-expandsearch 时运行。
// 源码由 go run ./cmd/assetbuild 转译到 assets/enhance.js，请修改本文件。
function initExpandSearches(): void {
    var els = document.querySelectorAll<HTMLElement>('[data-expandsearch]');
    if (!els.length) return;
    els.forEach(function (root) {
        if (root.dataset.esReady === '1') return;
        root.dataset.esReady = '1';
        const trigger = root.querySelector<HTMLButtonElement>('.sky-es-trigger');
        const form = root.querySelector<HTMLFormElement>('.sky-es-form');
        const input = root.querySelector<HTMLInputElement>('.sky-es-input');
        if (!trigger || !form || !input) return;

        // 折叠态用类名驱动 CSS 过渡；默认没有这个类，所以无脚本时输入框常驻可用。
        // aria-expanded 同步给读屏；收起时焦点回到触发按钮，展开时焦点进入输入框。
        const setOpen = (open: boolean, moveFocus: boolean): void => {
            root.classList.toggle('is-collapsed', !open);
            trigger.setAttribute('aria-expanded', open ? 'true' : 'false');
            if (moveFocus) {
                (open ? input : trigger).focus();
            }
        };

        // 脚本接管后初始收起；无脚本时没有这一步，输入框保持可见。
        setOpen(false, false);

        trigger.addEventListener('click', function () {
            const open = root.classList.contains('is-collapsed');
            setOpen(open, true);
        });

        // Escape 收起并把焦点还给触发按钮；不形成焦点陷阱。
        root.addEventListener('keydown', function (e: KeyboardEvent) {
            if (e.key === 'Escape' && !root.classList.contains('is-collapsed')) {
                e.preventDefault();
                setOpen(false, true);
            }
        });

        // 表单没有 action 时不触发页面导航：提交仅触发原生 submit 事件，
        // 由宿主决定如何响应；空关键词也直接收起。
        form.addEventListener('submit', function (e: Event) {
            if (!form.getAttribute('action')) {
                e.preventDefault();
            }
            if (!input.value.trim()) {
                e.preventDefault();
            }
            setOpen(false, true);
        });

        // 失焦且输入为空时自动收起；键盘 Tab 离开组件也回到折叠态。
        root.addEventListener('focusout', function (e: FocusEvent) {
            const next = e.relatedTarget as Node | null;
            if (next && root.contains(next)) return;
            if (!input.value.trim() && !root.classList.contains('is-collapsed')) {
                setOpen(false, false);
            }
        });
    });
}
