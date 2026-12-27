// 模拟状态只活在编辑器内存与预览 query，保存/发布载荷不携带它。
import type { EditorMethods } from './instance.ts';
import type { EditorInstance, PreviewState } from './instance.ts';
import { getHost } from './core.js';
import { wbText } from './i18n.js';
import { requestCanvas } from './bridge-channel.js';

/** 预览 query 拼装：默认态不写参数，其余态写 previewState。 */
export function previewRequestURL(path: string, state: PreviewState | null | undefined): string {
    var url = new URL(path, window.location.href);
    url.searchParams.delete('editor');
    if (state && state !== 'default') url.searchParams.set('previewState', state);
    else url.searchParams.delete('previewState');
    return url.pathname + url.search;
}

/** 画布 iframe 内注入的站点预览辅助对象（真实加载顺序见 layout.html）。 */
interface PreviewHelper {
    active?: boolean;
}

/** 站点数据对象里编辑器会用到的预览态声明。 */
interface PreviewData {
    supportedPreviewStates?: () => PreviewState[];
}

/** 画布窗口上的站点全局：只在 iframe 已加载站点脚本时存在。 */
type SiteWindow = Window & {
    WPSitePreview?: PreviewHelper;
    WPSiteData?: PreviewData;
};

export const previewMethods: EditorMethods<'syncPreviewControls' | 'setPreviewState' | 'initPreviewControls'> &
    ThisType<EditorInstance> = {
    syncPreviewControls() {
        var self = this;
        const wrapperEl = document.getElementById('wb-preview-states');
        const selectEl = document.getElementById('wb-preview-state') as HTMLSelectElement | null;
        if (!wrapperEl || !selectEl) return;
        const wrapper = wrapperEl;
        const select = selectEl;
        // iframe 加载与桥握手都会查询。上个文档的应答或超时不能覆盖本次可选状态。
        const request = self._previewStatesRequest = (self._previewStatesRequest || 0) + 1;
        var apply = function (rawStates: unknown) {
            if (request !== self._previewStatesRequest) return;
            var states: PreviewState[] = Array.isArray(rawStates) ? (rawStates as PreviewState[]) : [];
            self._previewStates = states;
            wrapper.hidden = states.length < 2;
            Array.from(select.options).forEach(function (option: HTMLOptionElement) {
                option.hidden = states.indexOf(option.value as PreviewState) === -1;
                option.disabled = option.hidden;
            });
            select.value = self.previewState || 'default';
            var link = document.getElementById('wb-preview-link');
            if (link) link.setAttribute('href', previewRequestURL(link.getAttribute('href') || '', self.previewState));
        };
        // 模拟预览态来自画布文档内的站点脚本；sandbox 后只能经桥脚本查询。
        requestCanvas<unknown>('preview-states').then(apply).catch(function () { apply([]); });
    },
    setPreviewState(state) {
        if ((this._previewStates || []).indexOf(state) === -1 || state === this.previewState) return;
        this.previewState = state;
        // 模拟状态来自文档 meta，即使仍有局部字段待刷新也需重新编译整页。
        this._canvasNeedsFull = true;
        this.flushCanvas();
    },
    initPreviewControls() {
        var self = this;
        const link = document.getElementById('wb-preview-link') as HTMLAnchorElement | null;
        if (link) {
            link.href = previewRequestURL(link.href, self.previewState);
            const preview = (event: MouseEvent) => {
                if (event.defaultPrevented || event.button > 1) return;
                if (self.saveState !== 'dirty' && !self._draftFailed && !self._saveRunning && self.saveState !== 'error') return;
                // 用户手势内直接提交当下快照。预览不能等待或发起保存，也不能回退到已保存版本。
                event.preventDefault();
                const submit = getHost().submitPreview;
                try {
                    if (submit) { submit(self, null); return; }
                } catch { /* 无法提交当前快照时不回退到旧稿。 */ }
                self.feedback?.fail('preview', wbText('wbPreviewRetry', '画布未响应，请检查网络和页面内容后重试。'));
            };
            link.addEventListener('click', preview);
            link.addEventListener('auxclick', preview);
        }
        var select = document.getElementById('wb-preview-state') as HTMLSelectElement | null;
        if (select) {
            var target = select;
            target.addEventListener('change', function () { self.setPreviewState(target.value); });
        }
        self.syncPreviewControls();
    }
};
