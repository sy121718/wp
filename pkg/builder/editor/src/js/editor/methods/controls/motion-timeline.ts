// 控制面专用。编辑只提交文档描述，动画播放和滚动区间仍由编译器生成。
import type { AnimationFrame, AnimationTrack } from '../../contracts.generated.d.ts';
import { paletteSpecItems } from '../../catalog.js';
import { wbFormat, wbText } from '../../i18n.js';
import { checkbox, commit, get, type ControlContext } from './base.js';

const path = 'props.advanced.interaction.animationTracks';
const disabledPath = 'props.advanced.interaction.tracksDisabled';
export const maxTracks = 24;
export const maxFrames = 40;
export const frameCount = (list: AnimationTrack[]) => list.reduce((n, t) => n + framesOf(t).length, 0);

export function recipe(kind: string): AnimationTrack {
    const track: AnimationTrack = {name: kind, durationMs: 700, delayMs: 0, staggerMs: 0, easing: 'ease-out',
        frames: [{offset: 0, opacity: '0'}, {offset: 100, opacity: '1'}]};
    if (kind === 'lift' || kind === 'focus') {
        track.frames = [
            {offset: 0, opacity: '0', transform: 'translateY(24px)'},
            {offset: 100, opacity: '1', transform: 'translateY(0px)'}
        ];
        if (kind === 'lift') track.staggerMs = 100;
        else {
            track.frames[0].filter = 'blur(8px)';
            track.frames[1].filter = 'blur(0px)';
        }
    } else if (kind === 'near' || kind === 'far') {
        track.scroll = {trigger: 'section', scrub: true, once: false};
        track.easing = 'linear';
        track.frames = kind === 'near' ? [
            {offset: 0, opacity: '0', transform: 'translateY(12vh)'},
            {offset: 40, opacity: '1', transform: 'translateY(0vh)'},
            {offset: 100, opacity: '1', transform: 'translateY(-8vh)'}
        ] : [
            {offset: 0, transform: 'scale(1)'},
            {offset: 100, transform: 'scale(1.2)'}
        ];
    } else if (kind === 'spin') {
        track.iterations = 'infinite';
        track.easing = 'linear';
        track.durationMs = 5000;
        track.frames = [{offset: 0, transform: 'rotate(0deg)'}, {offset: 100, transform: 'rotate(360deg)'}];
    }
    return track;
}

export function element<K extends keyof HTMLElementTagNameMap>(parent: Element, tag: K, text = '', cls = '') {
    const node = document.createElement(tag);
    if (text) node.textContent = text;
    if (cls) node.className = cls;
    parent.append(node);
    return node;
}

export function button(parent: Element, label: string, run: () => void) {
    const btn = element(parent, 'button', label, 'wb-btn wb-btn-sm wb-btn-secondary');
    btn.type = 'button';
    btn.onclick = run;
    return btn;
}

export function pick(parent: Element, label: string, value: string, choices: [string, string][]) {
    const select = element(element(parent, 'label', label, 'wb-field'), 'select');
    for (const [key, text] of choices) select.add(new Option(text, key));
    select.value = value;
    return select;
}

// 自由输入限于内核接受的数值函数，不将作者字符串直接写入预览元素的样式。
function validDeclaration(key: 'transform' | 'filter', value: string) {
    if (!value) return true;
    if (value.length > 200 || !CSS.supports(key, value)) return false;
    if (key === 'filter') {
        return /^(none|blur\([0-9.]+(px|rem|em)?\)( brightness\([0-9]+(\.[0-9]+)?\))?|brightness\([0-9.]+\)|opacity\([0-9.]+\)|grayscale\([0-9.]+\)|sepia\([0-9.]+\)|saturate\([0-9.]+\)|hue-rotate\(-?[0-9.]+deg\))$/.test(value);
    }
    return value.split(/(?<=\))\s*/).every(fn => {
        const match = /^(?:translate(?:X|Y|3d)?|scale(?:X|Y|3d)?|rotate(?:X|Y|3d)?|skew[XY]?)\(([^()]+)\)$/.exec(fn);
        return match && match[1].split(',').every(n => /^-?[0-9]+(?:\.[0-9]+)?(?:px|em|rem|%|vw|vh|deg)?$/.test(n.trim()));
    });
}

function framesOf(track: AnimationTrack): AnimationFrame[] {
    // 与 core.expandTrack 一致，预算包含预设的隐式帧。只在编辑帧时写回展开值。
    if (track.frames?.length) return track.frames;
    if (track.preset === 'rotate') return recipe('spin').frames!;
    if (track.preset === 'stagger') return recipe('lift').frames!;
    if (track.preset === 'pulse') return [
        {offset: 0, transform: 'scale(1)'}, {offset: 50, transform: 'scale(1.08)'}, {offset: 100, transform: 'scale(1)'}
    ];
    if (track.preset === 'marquee') {
        const from = Number(track.fromX), to = Number(track.toX);
        return [from, (from + to) / 2, to].map((x, i) => ({offset: i * 50, transform: 'translateX(' + x + '%)'}));
    }
    return track.frames ?? [];
}

// 轨道标题在节点和整页时间轴上使用同一套部件及设备名称。
export function motionLabels() {
    const parts: Record<string, string> = {
        title: wbText('mfTitle', '标题'),
        subtitle: wbText('mfSubtitle', '副标题'),
        image: wbText('mfImage', '图片'),
        icon: wbText('mfIcon', '图标'),
        price: wbText('mfPrice', '价格'),
        text: wbText('mfText', '正文'),
        button: wbText('mfButton', '按钮'),
        caption: wbText('mfCaption', '说明'),
        label: wbText('mfLabel', '标签'),
        badge: wbText('mfBadge', '角标'),
        value: wbText('mfValue', '数值'),
        item: wbText('mfItem', '每张卡片'),
    };
    const devices: Record<string,string> = {
        desktop: wbText('mfDesktop', '桌面'), tablet: wbText('mfTablet', '平板'), mobile: wbText('mfMobile', '手机'),
    };
    const describe = (track: AnimationTrack, index: number) => [
        track.name || String(index+1), track.target && parts[track.target], track.device && devices[track.device]
    ].filter(Boolean).join(' · ');
    return {parts, devices, describe};
}

export function motionTimeline(ctx: ControlContext): void {
    const root = element(ctx.panel, 'details', '', 'wb-motion-timeline');
    const summary = element(root, 'summary', wbText('mtTitle', '关键帧时间轴'));
    const body = element(root, 'div', '', 'wb-mt-body');
    const local = {...ctx, panel: root};
    let trackIndex = 0, frameIndex = 0;
    const read = (): AnimationTrack[] => {
        const tracks = get(local, path);
        return Array.isArray(tracks) ? tracks : [];
    };
    const notify = () => root.parentElement?.querySelector('.wb-page-motion')?.dispatchEvent(new Event('wb-motion-change'));
    root.addEventListener('wb-motion-change', () => { if (root.open || body.children.length) draw(); });
    root.open = read().length > 0;
    root.ontoggle = () => { if (root.open && !body.children.length) draw(); };

    const parts = paletteSpecItems()[ctx.node.type]?.motionParts || [];

    function draw() {
        const tracks = structuredClone(read());
        const count = frameCount(tracks);
        const labels = motionLabels();
        body.replaceChildren();
        summary.textContent = wbFormat(wbText('mtCount', '关键帧时间轴 · {tracks} 轨 · {frames}/40 帧'), {tracks: tracks.length, frames: count});
        element(body, 'p', wbText('mtHelp', '轨道与入场、循环预设一起播放。同一对象的同一属性以后面的轨道为准。'), 'wb-field-hint');
        const add = element(body, 'div', '', 'wb-mt-row');
        const preset = pick(add, wbText('mtRecipe','新增轨道'), 'fade', [
            ['fade', wbText('mtFade','淡入')], ['focus', wbText('mtFocus','柔焦升起')], ['lift', wbText('mtLift','同级交错升起')],
            ['spin', wbText('mtSpin','匀速旋转')], ['near', wbText('mtNear','舞台前景上浮')], ['far', wbText('mtFar','舞台远景推进')],
            ...(parts.includes('item') ? [['items',wbText('mfCards','列表逐项升起')] as [string,string]] : [])
        ]);
        const status = element(body, 'p', '', 'wb-field-error');
        status.setAttribute('role', 'alert');
        const save = (next: AnimationTrack[], sync = draw) => {
            if (!root.isConnected || JSON.stringify(read()) !== JSON.stringify(tracks)) return;
            if (next.length > maxTracks || frameCount(next) > maxFrames) {
                status.textContent = wbText('mtMax','每个节点最多 24 条轨道，共 40 个关键帧。');
                return;
            }
            commit(local, path, next.length ? structuredClone(next) : undefined, () => { sync(); notify(); });
        };
        button(add, wbText('mtAdd','添加'), () => {
            const next = recipe(preset.value === 'items' ? 'lift' : preset.value);
            if (preset.value === 'items') next.target = 'item';
            if (count + frameCount([next]) > maxFrames) {
                status.textContent = wbText('mtMax','每个节点最多 24 条轨道，共 40 个关键帧。');
                return;
            }
            trackIndex = tracks.length;
            frameIndex = 0;
            save([...tracks, next]);
        }).disabled = tracks.length >= maxTracks || count >= maxFrames;
        if (tracks.length || get(local, disabledPath)) checkbox({...local, panel: body}, wbText('wbPauseTracks','停用本层动效轨道'), disabledPath, notify);
        if (!tracks.length) return;
        const nav = element(body, 'div', '', 'wb-mt-lanes');
        trackIndex = Math.max(0, Math.min(trackIndex, tracks.length - 1));
        tracks.forEach((t, i) => {
            const lane = button(nav, '', () => {
                trackIndex = i;
                frameIndex = 0;
                draw();
                body.querySelector<HTMLButtonElement>('.wb-mt-lanes [aria-pressed=true]')?.focus();
            });
            lane.setAttribute('aria-pressed', String(i === trackIndex));
            element(lane, 'span', labels.describe(t,i), 'wb-mt-name');
            const rail = element(lane, 'span', '', 'wb-mt-rail');
            for (const frame of framesOf(t)) {
                const marker = element(rail, 'i');
                marker.style.left = frame.offset + '%';
            }
        });
        const current = tracks[trackIndex];
        const frames = framesOf(current);
        frameIndex = Math.max(0, Math.min(frameIndex, frames.length - 1));
        const change = (patch: Partial<AnimationTrack>, sync = draw) => {
            const next = tracks.slice();
            next[trackIndex] = {...current, ...patch};
            save(next, sync);
        };
        // 标量输入在失焦时提交，保留下一次点击的目标及键盘焦点。
        const edit = (patch: Partial<AnimationTrack>) => change(patch, () => Object.assign(current, patch));
        const tools = element(body, 'div', '', 'wb-mt-row');
        const move = (delta: number) => {
            const next = tracks.slice();
            next.splice(trackIndex + delta, 0, next.splice(trackIndex, 1)[0]);
            trackIndex += delta;
            save(next);
        };
        button(tools, wbText('mtUp','上移'), () => move(-1)).disabled = trackIndex === 0;
        button(tools, wbText('mtDown','下移'), () => move(1)).disabled = trackIndex === tracks.length - 1;
        button(tools, wbText('mtRemove','删除轨道'), () => save(tracks.filter((_, i) => i !== trackIndex)));
        button(tools, wbText('wbPropPlay','重播动画'), () => ctx.self.replayCanvasMotion());

        function input(parent: Element, label: string, value: number | string, apply: (s: string) => void,
                       range?: [number, number, number]) {
            const el = element(element(parent, 'label', label, 'wb-field'), 'input');
            el.type = range ? 'number' : 'text';
            if (range) {
                el.min = String(range[0]); el.max = String(range[1]); el.step = String(range[2]); el.required = true;
            }
            el.value = String(value);
            el.oninput = () => el.setCustomValidity('');
            el.onchange = () => {
                el.setCustomValidity('');
                if (el.checkValidity()) apply(el.value.trim());
                if (el.isConnected && !el.checkValidity()) el.reportValidity();
            };
            return el;
        }
        const settings = element(body, 'div', '', 'wb-mt-settings');
        const name = input(settings, wbText('mtName','轨道名'), current.name || '', s => {
            if (!/^[A-Za-z0-9_ -]{1,40}$/.test(s)) name.setCustomValidity(wbText('mtNameRule','请输入 1 至 40 个英文字母、数字、空格、短横线或下划线。'));
            else change({name: s}, () => {
                current.name = s;
                nav.querySelector<HTMLElement>('[aria-pressed=true] .wb-mt-name')!.textContent = labels.describe(current,trackIndex);
            });
        });
        name.maxLength = 40;
        if (parts.length) {
            const target = pick(settings, wbText('mfPart', '作用对象'), current.target || '',
                [['', wbText('mfRoot', '整个组件')], ...parts.map((key): [string,string] => [key,labels.parts[key] || key])]);
            target.onchange = () => change({target: target.value || undefined});
        }
        const device = pick(settings, wbText('mfDevice', '生效设备'), current.device || '', [
            ['', wbText('mfAll', '全部设备')], ...Object.entries(labels.devices)
        ]);
        device.onchange = () => change({device: device.value || undefined});
        const mode = current.scroll?.scrub && current.scroll.trigger === 'section' ? 'section' :
            current.scroll?.once ? 'entry' : current.scroll?.scrub ? 'view' : 'time';
        const trigger = pick(settings, wbText('mtTrigger','播放方式'), mode, [
            ['time', wbText('mtTimed','按时间')], ['entry', wbText('mtEntry','进入视口')],
            ['view', wbText('mtView','随滚动')], ['section', wbText('mtStage','跟随舞台')]
        ]);
        trigger.onchange = () => change({scroll: trigger.value === 'time' ? undefined : trigger.value === 'entry' ? {once: true, scrub: false}
            : trigger.value === 'section' ? {trigger: 'section', scrub: true, once: false} : {scrub: true, once: false}});
        if (mode === 'section') element(body,'p',wbText('mtStageHelp','在外层容器启用分层滚动舞台，设置高于一屏的最小高度。请将各层放进舞台唯一的子容器。'), 'wb-field-hint');
        if (mode === 'time') {
            input(settings, wbText('mtDuration','时长 (ms)'), current.durationMs || 600, s => edit({durationMs: +s}), [1,120000,1]);
            input(settings, wbText('mtDelay','延迟 (ms)'), current.delayMs || 0, s => edit({delayMs: +s}), [0,120000,1]);
            input(settings, current.target && parts.includes('item') ? wbText('mfStep', '逐项错峰 (ms)') : wbText('mtStagger','同级错峰 (ms)'), current.staggerMs || 0, s => edit({staggerMs: +s}), [0,5000,1]);
            const loop = pick(settings, wbText('mtLoop','循环'), current.iterations === 'infinite' ? 'infinite' : 'finite',
                [['finite', wbText('mtFinite','指定次数')], ['infinite', wbText('mtInfinite','无限')]]);
            loop.onchange = () => change({iterations: loop.value === 'infinite' ? 'infinite' : '1'});
            if (loop.value !== 'infinite') input(settings, wbText('mtTimes','次数'), current.iterations || '1', s => edit({iterations: String(+s)}), [1,1000,1]);
        }
        if (current.target) element(settings, 'small', wbText('mfHint', '仅在所选部件实际显示时播放。'), 'wb-field-hint');
        const easing = pick(settings, wbText('mtEasing','缓动'), current.easing || 'linear',
            ['linear','ease','ease-in','ease-out','ease-in-out','spring','soft','bouncy','circ-out','circ-in-out','back-out','quint-in-out'].map(k => [k,k]));
        easing.onchange = () => edit({easing: easing.value});

        const frameTools = element(body, 'div', '', 'wb-mt-row');
        const selector = pick(frameTools, wbText('mtFrame','关键帧'), String(frameIndex), frames.map((f,i) => [String(i), f.offset + '%']));
        selector.onchange = () => { frameIndex = Number(selector.value); draw(); };
        button(frameTools, wbText('mtInsert','添加帧'), () => {
            const at = frames[frameIndex]?.offset ?? 0;
            const end = frames.find(f => f.offset > at)?.offset ?? 100;
            const offset = at === 100 ? ((frames[frameIndex-1]?.offset || 0) + 100) / 2 : (at + end) / 2;
            const frame = {...frames[frameIndex], id: undefined, offset: Math.round(offset * 100) / 100};
            if (!frames.length) frame.opacity = '1';
            const next = [...frames, frame].sort((a,b) => a.offset - b.offset);
            frameIndex = next.indexOf(frame);
            change({frames: next});
        }).disabled = count >= maxFrames;
        button(frameTools, wbText('mtDelete','删除帧'), () => change({frames: frames.filter((_,i) => i !== frameIndex)})).disabled = frames.length <= 1;
        const selected = frames[frameIndex];
        if (!selected) return;
        const replace = (patch: Partial<AnimationFrame>) => {
            const frame = {...selected, ...patch};
            if (!frame.opacity && !frame.filter && !frame.transform) {
                const key = Object.keys(patch)[0] as keyof AnimationFrame;
                values.querySelector<HTMLInputElement>('[data-frame-field="' + key + '"]')!.value = String(selected[key] ?? '');
                status.textContent = wbText('mtEmpty','一个关键帧至少需要一项动画属性。');
                return;
            }
            const next = frames.slice();
            next[frameIndex] = frame;
            if (patch.offset === undefined) {
                change({frames: next}, () => {
                    Object.assign(selected, patch);
                    current.frames = frames;
                    status.textContent = '';
                });
                return;
            }
            next.sort((a,b) => a.offset - b.offset);
            // 拖动或方向键移动只刷新刻度和选项，保留原来的输入焦点。
            change({frames: next}, () => {
                frameIndex = next.indexOf(frame);
                Object.assign(selected, patch);
                frames.sort((a,b) => a.offset - b.offset);
                current.frames = frames;
                const markers = nav.querySelectorAll<HTMLElement>('[aria-pressed=true] i');
                frames.forEach((f, i) => {
                    selector.options[i].text = f.offset + '%';
                    markers[i].style.left = f.offset + '%';
                });
                selector.value = String(frameIndex);
                slider.value = position.value = String(selected.offset);
            });
        };
        const values = element(body, 'div', '', 'wb-mt-settings');
        const position = input(values, wbText('mtOffset','位置 (%)'), selected.offset, s => replace({offset:+s}), [0,100,0.01]);
        const slider = element(values, 'input', '', 'wb-range');
        slider.type = 'range'; slider.max = '100'; slider.step = '0.01'; slider.value = String(selected.offset);
        slider.setAttribute('aria-label', wbText('mtSeek','移动关键帧'));
        slider.oninput = () => {
            position.value = slider.value;
            const marker = nav.querySelectorAll<HTMLElement>('[aria-pressed=true] i')[frameIndex];
            if (marker) marker.style.left = slider.value + '%';
        };
        slider.onchange = () => replace({offset:+slider.value});
        const opacity = input(values, wbText('mtOpacity','不透明度'), selected.opacity ?? '', s => {
            if (s && !/^(?:0(?:\.\d{1,6})?|1(?:\.0{1,6})?)$/.test(s)) opacity.setCustomValidity(wbText('mtOpacityRule','请输入 0 到 1 之间的小数。'));
            else replace({opacity:s || undefined});
        });
        opacity.dataset.frameField = 'opacity';
        opacity.inputMode = 'decimal';
        for (const key of ['transform', 'filter'] as const) {
            const label = key === 'transform' ? wbText('mtTransform','变换') : wbText('mtFilter','滤镜');
            const control = input(values, label, selected[key] || '', s => {
                if (!validDeclaration(key, s)) control.setCustomValidity(wbText('mtValueRule','请使用支持的 CSS 函数和数值，例如 translateY(12px) 或 blur(4px)。'));
                else replace({[key]:s || undefined});
            });
            control.dataset.frameField = key;
            control.maxLength = 200;
            control.placeholder = key === 'transform' ? 'translateY(12px)' : 'blur(4px)';
        }
    }
}
