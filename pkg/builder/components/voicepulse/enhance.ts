// voicepulse 交互增强：点击中心麦克风按钮切换脉冲与均衡器启停。
function initVoicePulse(): void {
    var els = document.querySelectorAll<HTMLElement>('[data-voicepulse]');
    if (!els.length) return;

    els.forEach(function (el) {
        if (el.dataset.voicepulseBound === '1') return;
        el.dataset.voicepulseBound = '1';

        const rawOrb = el.querySelector<HTMLButtonElement>('[data-vp-toggle]');
        if (!rawOrb) return;
        const orbBtn: HTMLButtonElement = rawOrb;
        const statusEl = el.querySelector<HTMLElement>('[data-vp-status]');

        var activeText = el.dataset.activeText || '正在拾音 · 点击暂停';
        var pausedText = el.dataset.pausedText || '已暂停 · 点击继续';

        orbBtn.addEventListener('click', function () {
            var nextOn = el.getAttribute('data-active') !== '1';
            var label = nextOn ? activeText : pausedText;
            el.setAttribute('data-active', nextOn ? '1' : '0');
            orbBtn.setAttribute('aria-pressed', nextOn ? 'true' : 'false');
            orbBtn.setAttribute('aria-label', label);
            if (statusEl) statusEl.textContent = label;
            el.dispatchEvent(new CustomEvent('sky:voicepulse', {
                bubbles: true,
                detail: { active: nextOn }
            }));
        });
    });
}
