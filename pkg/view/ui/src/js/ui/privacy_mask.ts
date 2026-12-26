/* ui/privacy_mask.ts — 隐私脱敏切换（自动回遮）与拖放上传区微动效。 */
(function (global: WBUIGlobalHost) {
    'use strict';

    const WBUI = global.WBUI as WBUIRuntime;

    WBUI.registerControl('[data-wb-private]', 'PrivateMask', (host, signal) => {
        const rawBtn = host.querySelector<HTMLElement>('[data-private-toggle]');
        if (!rawBtn) return;
        const btn: HTMLElement = rawBtn;
        var timeoutMs = Math.max(0, parseInt(host.getAttribute('data-private-timeout') || '0', 10) || 0);
        var hideTimer = 0;

        function setRevealed(show: boolean): void {
            if (hideTimer) {
                global.clearTimeout(hideTimer);
                hideTimer = 0;
            }
            host.setAttribute('data-revealed', show ? '1' : '0');
            btn.setAttribute('aria-pressed', show ? 'true' : 'false');
            if (show && timeoutMs > 0) {
                hideTimer = global.setTimeout(function () {
                    if (host.isConnected) setRevealed(false);
                }, timeoutMs);
            }
        }

        signal.addEventListener('abort', () => setRevealed(false), { once: true });
        setRevealed(host.getAttribute('data-revealed') === '1');
        btn.addEventListener('click', function () {
            setRevealed(host.getAttribute('data-revealed') !== '1');
        }, { signal });
    });

    WBUI.registerControl('[data-wb-dropzone]', 'Dropzone', (zone, signal) => {
        var depth = 0;
        var dropTimer = 0;
        signal.addEventListener('abort', () => {
            global.clearTimeout(dropTimer);
            zone.removeAttribute('data-drag');
        }, { once: true });

        zone.addEventListener('dragenter', function (e: DragEvent) {
            e.preventDefault();
            depth++;
            zone.setAttribute('data-drag', 'over');
        }, { signal });
        zone.addEventListener('dragover', function (e: DragEvent) {
            e.preventDefault();
            if (zone.getAttribute('data-drag') !== 'over') {
                zone.setAttribute('data-drag', 'over');
            }
        }, { signal });
        zone.addEventListener('dragleave', function () {
            depth = Math.max(0, depth - 1);
            if (depth === 0) zone.removeAttribute('data-drag');
        }, { signal });
        zone.addEventListener('drop', function (e: DragEvent) {
            e.preventDefault();
            depth = 0;
            zone.setAttribute('data-drag', 'dropped');
            if (dropTimer) global.clearTimeout(dropTimer);
            dropTimer = global.setTimeout(function () {
                if (zone.isConnected) zone.removeAttribute('data-drag');
            }, 500);

            var files = e.dataTransfer ? e.dataTransfer.files : null;
            var fileInput = zone.querySelector<HTMLInputElement>('input[type=file]');
            if (fileInput && files && files.length > 0) {
                try {
                    fileInput.files = files;
                    fileInput.dispatchEvent(new Event('change', { bubbles: true }));
                } catch { /* 某些受限浏览器禁止直接写 input.files，保留外层自定义事件 */ }
            }
            zone.dispatchEvent(new CustomEvent('wb:dropfiles', {
                bubbles: true,
                detail: { files: files }
            }));
        }, { signal });
    });
})(window as WBUIGlobalHost);
