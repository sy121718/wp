// 检查器媒体字段共用视图；数据写入由调用方提交。
import { mediaPreviewKind } from '../../media-url.js';
import { normalizeAssetURL } from '../../core.js';
import { wbText, wbFormat } from '../../i18n.js';
import type { ControlContext } from './base.ts';

// mediaControl 用固定缩略图与文件信息，保留完整地址和键盘可用的媒体选择。
export function createMediaField(
    ctx: ControlContext, label: string, path: string, val: unknown, applyValue: (url: string) => void,
): void {
    var wrap = document.createElement('div'); wrap.className = 'wb-field wb-field-media';
    var caption = document.createElement('label'); caption.textContent = label; wrap.appendChild(caption);
    // 只接受字符串值：传入对象时绝不执行 String(obj) 产生 "[object Object]" 填进输入框。
    var raw = typeof val === 'string' ? val.trim() : '';
    var current = raw ? normalizeAssetURL(raw) : '';
    var safeStatic = !current && /^\/static\/[A-Za-z0-9./_-]+$/.test(raw) ? raw : '';
    var header = document.createElement('div'); header.className = 'wb-media-header';
    var box = document.createElement('button'); box.type = 'button'; box.className = 'wb-media-field';
    box.setAttribute('aria-label', wbFormat(wbText('wbCtl047', '从媒体库选择：{label}'), {label: label}));
    var img = document.createElement('img'); img.alt = '';
    var tip = document.createElement('span'); tip.className = 'wb-media-tip';
    box.appendChild(img); box.appendChild(tip);
    var info = document.createElement('div'); info.className = 'wb-media-info';
    var name = document.createElement('span'); name.className = 'wb-media-name';
    var row = document.createElement('div'); row.className = 'wb-media-row';
    var pick = document.createElement('button'); pick.type='button'; pick.className='wb-btn wb-btn-secondary wb-btn-sm'; pick.textContent=wbText('wbCtl048', '媒体库');
    var clear = document.createElement('button'); clear.type='button'; clear.className='wb-btn wb-btn-ghost wb-btn-sm'; clear.textContent=wbText('wbCtl049', '清除');
    row.appendChild(pick); row.appendChild(clear); info.appendChild(name); info.appendChild(row);
    header.appendChild(box); header.appendChild(info); wrap.appendChild(header);
    var ext = document.createElement('input');
    ext.className = 'form-input form-input--sm'; ext.type='url'; ext.placeholder=wbText('wbCtl050', '完整媒体地址（https://…）');
    ext.setAttribute('aria-label', wbFormat(wbText('wbCtl051', '{label}完整地址'), {label: label})); ext.spellcheck = false;
    ext.value = current || raw;
    img.addEventListener('error', function () { img.classList.add('is-empty'); box.classList.remove('has-image'); tip.textContent = wbText('wbCtl056', '预览不可用'); });
    function preview(url: string) {
        var kind = mediaPreviewKind(url, path);
        img.removeAttribute('src'); img.classList.add('is-empty');
        box.classList.toggle('has-image', !!url && kind === 'image');
        if (url && kind === 'image') { img.src = url; img.classList.remove('is-empty'); }
        tip.textContent = url ? ({image:'',video: wbText('wbCtl057', '视频'), audio: wbText('wbCtl058', '音频'), file: wbText('wbCtl059', '文件')}[kind]) : wbText('wbCtl060', '选择');
        var filename = '';
        try { filename = decodeURIComponent(new URL(url, typeof window !== 'undefined' && window.location ? window.location.origin : 'https://example.invalid').pathname.split('/').pop() || ''); } catch (e) { /* 未选资源 */ }
        name.textContent = (url ? filename : '') || wbText('wbCtl052', '尚未选择媒体'); name.title = url || '';
        clear.disabled = !url;
    }
    function apply(value: unknown) {
        var str = typeof value === 'string' ? value.trim() : '';
        var url = str ? (normalizeAssetURL(str) || (/^\/static\/[A-Za-z0-9./_-]+$/.test(str) ? str : '')) : '';
        if (str && !url) {
            ext.setCustomValidity(wbText('wbCtl053', '请填写有效的完整 HTTP(S) 媒体地址')); ext.reportValidity(); return;
        }
        ext.setCustomValidity('');
        applyValue(url); ext.value = url; current = url; preview(url);
    }
    function choose() { ctx.self.openMediaPicker!(function (url) { apply(url); }); }
    box.addEventListener('click', choose); pick.addEventListener('click', choose);
    clear.addEventListener('click', function () { apply(''); });
    ext.addEventListener('input', function () { ext.setCustomValidity(''); });
    ext.addEventListener('change', function () { apply(ext.value.trim()); });
    wrap.appendChild(ext); preview(current || safeStatic); ctx.panel.appendChild(wrap);
}
