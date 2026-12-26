// 服务端禁用的选项在切换类型后仍然不可选。销毁时恢复初始限制。
(function (ui: WBUIRuntime) {
    ui.register(scope => ui.eachInScope(scope, '#menu-form', form => {
        const type = form.querySelector<HTMLSelectElement>('#menu-type');
        const parent = form.querySelector<HTMLSelectElement>('#menu-parent');
        if (!type || !parent) return;
        ui.mount(form, 'MenuParent', signal => {
            const options = Array.from(parent.options).filter(option => option.value !== '0');
            const blocked = new Set(options.filter(option => option.disabled));
            function filter() {
                const allowed = type!.value === '1' ? ['1'] : type!.value === '3' ? ['2'] : ['1', '2'];
                for (const option of options) {
                    option.hidden = !allowed.includes(option.dataset.type || '');
                    option.disabled = option.hidden || blocked.has(option);
                    if (option.disabled && option.selected) parent!.value = '0';
                }
                ui.select?.sync(parent!);
            }
            signal.addEventListener('abort', () => {
                for (const option of options) {
                    option.hidden = false;
                    option.disabled = blocked.has(option);
                }
            }, { once: true });
            type.addEventListener('change', filter, { signal });
            filter();
        });
    }));
})(window.WBUI as WBUIRuntime);
