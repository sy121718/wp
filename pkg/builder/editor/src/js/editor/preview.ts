// 模拟状态只活在编辑器内存与预览 query，保存/发布载荷不携带它。
import type { EditorMethods } from './instance.js';
import type { EditorInstance, PreviewState } from './instance.js';

/** 预览 query 拼装：默认态不写参数，其余态写 previewState。 */
export function previewRequestURL(path: string, state: PreviewState | null | undefined): string {
    var url = new URL(path, window.location.href);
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
        var frame = document.getElementById('wb-canvas') as HTMLIFrameElement | null;
        var wrapper = document.getElementById('wb-preview-states');
        var select = document.getElementById('wb-preview-state') as HTMLSelectElement | null;
        if (!frame || !wrapper || !select) return;
        var site = frame.contentWindow as SiteWindow | null;
        var helper = site && site.WPSitePreview;
        var data = site && site.WPSiteData;
        var states: PreviewState[] = helper && helper.active && data && data.supportedPreviewStates ? data.supportedPreviewStates() : [];
        this._previewStates = states;
        wrapper.hidden = states.length < 2;
        Array.from(select.options).forEach(function (option: HTMLOptionElement) {
            option.hidden = states.indexOf(option.value) === -1;
            option.disabled = option.hidden;
        });
        select.value = this.previewState || 'default';
        var link = document.getElementById('wb-preview-link');
        if (link) link.setAttribute('href', previewRequestURL(link.getAttribute('href') || '', this.previewState));
    },
    setPreviewState(state) {
        if ((this._previewStates || []).indexOf(state) === -1 || state === this.previewState) return;
        this.previewState = state;
        this.flushCanvas();
    },
    initPreviewControls() {
        var self = this;
        var select = document.getElementById('wb-preview-state') as HTMLSelectElement | null;
        if (select) {
            var target = select;
            target.addEventListener('change', function () { self.setPreviewState(target.value); });
        }
        self.syncPreviewControls();
    }
};
