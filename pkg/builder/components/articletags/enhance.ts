// 复制点击时的实际链接（含查询串与锚点），失败时选中原生只读框供手动复制。
function initArticleTags() {
    document.querySelectorAll<HTMLElement>('[data-article-tags]').forEach(host => {
        const button = host.querySelector<HTMLButtonElement>('[data-atags-copy]');
        const manual = host.querySelector<HTMLInputElement>('[data-atags-manual]');
        if (!button || !manual || host.dataset.atagsBound) return;
        host.dataset.atagsBound = '1';
        const original = button.textContent;
        button.addEventListener('click', async () => {
            const url = window.location.href;
            try {
                await navigator.clipboard.writeText(url);
                manual.hidden = true;
                button.textContent = button.dataset.copied || original;
                window.setTimeout(() => { button.textContent = original; }, 1800);
            } catch {
                button.textContent = original;
                manual.value = url;
                manual.hidden = false;
                manual.select();
            }
        });
    });
}
