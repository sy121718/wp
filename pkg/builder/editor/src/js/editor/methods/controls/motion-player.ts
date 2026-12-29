// 播放器只操作沙箱里的副本，不写文档、撤销栈或发布数据。
import type { ControlContext } from './base.js';
import { onCanvasMessage, postToCanvas } from '../../bridge-channel.js';
import { wbText } from '../../i18n.js';

type Scope = 'node' | 'page';

export function playMotion(scope: Scope) {
    postToCanvas('wb-replay-anim', { scope, action: 'play' });
}

// 检查器会频繁重建。通道只订阅一次，按当前挂载的控件分发。
let listening = false;

export function motionPlayer(ctx: ControlContext, initial: Scope = 'node') {
    if (!listening) {
        listening = true;
        // 播放器离开检查器时撤下副本。仅在播放或停帧期间观察面板所在的祖先链。
        const observer = new MutationObserver(() => {
            if (document.querySelector('[data-motion-player]')) return;
            observer.disconnect();
            postToCanvas('wb-replay-anim', { action: 'reset' });
        });
        let watching = false;
        onCanvasMessage(message => {
            if (message.type !== 'wb-motion-state' && message.type !== 'wb-bridge-ready') return;
            const panels = document.querySelectorAll('[data-motion-player]');
            panels.forEach(panel => panel.dispatchEvent(new CustomEvent('wb:motion', { detail: message })));
            const current = message.status === 'playing' || message.status === 'paused';
            if (current && !panels.length) postToCanvas('wb-replay-anim', { action: 'reset' });
            if (!current || !watching) {
                observer.disconnect();
                watching = current && panels.length > 0;
                if (watching) panels.forEach(panel => {
                    for (let p = panel.parentElement; p; p = p.parentElement) observer.observe(p, {childList:true});
                });
            }
        });
    }
    const panel = document.createElement('div');
    panel.dataset.motionPlayer = initial;
    const row = document.createElement('div');
    row.className = 'wb-mt-row';
    const scope = document.createElement('select');
    scope.className = 'form-select';
    scope.setAttribute('aria-label', wbText('mpScope', '播放范围'));
    scope.add(new Option(wbText('mpNode', '选中节点'), 'node'));
    scope.add(new Option(wbText('mpPage', '整页'), 'page'));
    scope.value = initial;
    row.append(scope);
    const command = (action: string) => postToCanvas('wb-replay-anim', { scope: scope.value, action });
    scope.onchange = () => command('reset');
    function button(text: string, run: () => void) {
        const el = document.createElement('button');
        el.type = 'button';
        el.className = 'wb-btn wb-btn-secondary wb-btn-sm';
        el.textContent = text;
        el.onclick = run;
        row.append(el);
        return el;
    }
    const play = button(wbText('mpPlay', '从头播放'), () => playMotion(scope.value as Scope));
    play.classList.add('wb-play-motion');
    const pause = button(wbText('mpPause', '暂停'), () => command(pause.dataset.action || 'pause'));
    pause.disabled = true;
    button(wbText('mpReset', '恢复预览'), () => command('reset'));
    const seek = document.createElement('input');
    seek.type = 'range';
    seek.min = '0';
    seek.max = '1000';
    seek.value = '0';
    seek.setAttribute('aria-label', wbText('mpSeek', '播放进度'));
    seek.oninput = () => postToCanvas('wb-replay-anim', { action: 'seek', scope: scope.value, progress: seek.valueAsNumber / 1000 });
    const hint = document.createElement('output');
    panel.append(row, seek, hint);
    ctx.panel.append(panel);
    panel.addEventListener('wb:motion', event => {
        const { status, progress, scope: active } = (event as CustomEvent).detail;
        const current = status === 'playing' || status === 'paused';
        const own = current && active === scope.value;
        pause.disabled = !own;
        pause.dataset.action = own && status === 'paused' ? 'resume' : 'pause';
        pause.textContent = own && status === 'paused' ? wbText('mpResume', '继续') : wbText('mpPause', '暂停');
        if (!seek.matches(':active')) seek.value = String(current && !own ? 0 : Math.round((Number(progress) || 0) * 1000));
        hint.textContent = status === 'reduced' ? wbText('mpReduced', '系统已开启减少动态效果')
            : status === 'empty' ? wbText('mpEmpty', '当前范围没有可播放的动画') : '';
    });
    command('status');
}
