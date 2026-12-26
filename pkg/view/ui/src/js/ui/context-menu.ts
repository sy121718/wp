// 右键菜单按需导入。原生浮层负责点外部、Esc 及顶层显示。
let current: HTMLElement | undefined;

export function mountContextMenu(x: number, y: number, build: (menu: HTMLElement, close: () => void) => void): void {
    current?.remove();
    const menu = document.createElement('div');
    menu.className = 'wb-menu-panel';
    menu.popover = 'auto';
    menu.setAttribute('role', 'menu');
    function close() {
        if (current === menu) current = undefined;
        menu.remove();
    }
    build(menu, close);
    menu.addEventListener('toggle', () => {
        if (!menu.matches(':popover-open')) close();
    });
    menu.addEventListener('keydown', event => {
        if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return;
        const items = Array.from(menu.querySelectorAll<HTMLButtonElement>('button:enabled'));
        if (!items.length) return;
        event.preventDefault();
        event.stopPropagation();
        const index = items.indexOf(document.activeElement as HTMLButtonElement);
        const next = event.key === 'Home' ? 0 : event.key === 'End' ? items.length - 1 :
            (index + (event.key === 'ArrowUp' ? -1 : 1) + items.length) % items.length;
        items[next].focus();
    });
    menu.style.maxHeight = 'calc(100dvh - 16px)';
    document.body.appendChild(menu);
    current = menu;
    menu.showPopover();
    menu.style.left = Math.max(8, Math.min(x, window.innerWidth - menu.offsetWidth - 8)) + 'px';
    menu.style.top = Math.max(8, Math.min(y, window.innerHeight - menu.offsetHeight - 8)) + 'px';
    menu.querySelector<HTMLButtonElement>('button:enabled')?.focus({ preventScroll: true });
}

export function addCtxItem(menu: HTMLElement, label: string, kbd: string, danger: boolean, fn: () => void): void {
    const item = document.createElement('button');
    item.type = 'button';
    item.className = danger ? 'wb-menu-item is-danger' : 'wb-menu-item';
    item.setAttribute('role', 'menuitem');
    item.textContent = label;
    if (kbd) {
        const key = document.createElement('span');
        key.className = 'wb-menu-key';
        key.textContent = kbd;
        item.appendChild(key);
    }
    item.addEventListener('click', fn);
    menu.appendChild(item);
}

export function addCtxSep(menu: HTMLElement): void {
    const sep = document.createElement('div');
    sep.className = 'wb-menu-sep';
    sep.setAttribute('role', 'separator');
    menu.appendChild(sep);
}
