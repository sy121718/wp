import { wbText } from '../editor/i18n.js';
// instance-actions.ts — 实例编辑模式的二级操作：「固化所有绑定为静态快照」与「恢复跟随云模板」。
// 仅在独立/模板实例编辑页存在对应 DOM 时生效，非阻断主保存按钮。
import type { EditorMeta } from '../../../../../pkg/builder/editor/src/js/editor/contracts.ts';

type RequestFn = (url: string, body: unknown) => Promise<Record<string, unknown>>;

interface InstanceCanvasHost {
    doc?: unknown;
    setNotice?: (text: string) => void;
}

export function initInstanceActions(meta: EditorMeta, request: RequestFn): void {
    var menu = document.getElementById('wb-instance-more') as HTMLDetailsElement | null;
    var freezeBtn = document.getElementById('wb-freeze-bindings') as HTMLButtonElement | null;
    var reapplyBtn = document.getElementById('wb-reapply-preset') as HTMLButtonElement | null;
    if (!menu || (!freezeBtn && !reapplyBtn)) return;

    function wbHost(): InstanceCanvasHost {
        return (window as unknown as { __wb?: InstanceCanvasHost }).__wb || {};
    }

    if (freezeBtn) {
        freezeBtn.addEventListener('click', function () {
            var endpoint = freezeBtn!.dataset.freezeEndpoint || '';
            var wb = wbHost();
            if (!endpoint || !wb.doc) return;
            var ask = freezeBtn!.dataset.confirm || wbText('wbFreezeAsk', '要把当前页面的所有动态字段绑定全部固化为静态快照吗？固化后不再跟随商品/文章数据变化。');
            var runFreeze = function () {
                menu!.open = false;
                freezeBtn!.disabled = true;
                request(endpoint, {
                    id: meta.pageId,
                    projectId: String(meta.projectId || ''),
                    draftDocument: wb.doc,
                    confirmDetach: true,
                    freezeBindings: true,
                }).then(function () {
                    if (typeof wb.setNotice === 'function') wb.setNotice(freezeBtn!.dataset.doneMsg || wbText('wbFrozen', '已固化所有动态绑定，正在刷新画布…'));
                    window.location.reload();
                }).catch(function (err: Error) {
                    freezeBtn!.disabled = false;
                    if (typeof wb.setNotice === 'function') wb.setNotice(err && err.message ? err.message : (freezeBtn!.dataset.failMsg || wbText('wbFreezeFail', '固化失败，请重试。')));
                });
            };
            if (window.WBUI && typeof window.WBUI.confirm === 'function') {
                window.WBUI.confirm(ask, runFreeze);
                return;
            }
            if (window.confirm(ask)) runFreeze();
        });
    }

    if (reapplyBtn) {
        reapplyBtn.addEventListener('click', function () {
            var endpoint = reapplyBtn!.dataset.reapplyEndpoint || '';
            if (!endpoint) return;
            var ask = reapplyBtn!.dataset.confirm || wbText('wbRelinkAsk', '确定恢复跟随云模板吗？当前独立文档里的手动布局改动会被云模板覆盖。');
            var runReapply = function () {
                menu!.open = false;
                reapplyBtn!.disabled = true;
                request(endpoint, {
                    instanceId: meta.pageId,
                    projectId: String(meta.projectId || ''),
                }).then(function () {
                    var wb = wbHost();
                    if (typeof wb.setNotice === 'function') wb.setNotice(reapplyBtn!.dataset.doneMsg || wbText('wbRelinked', '已恢复跟随云模板，正在刷新画布…'));
                    window.location.reload();
                }).catch(function (err: Error) {
                    reapplyBtn!.disabled = false;
                    var wb = wbHost();
                    if (typeof wb.setNotice === 'function') wb.setNotice(err && err.message ? err.message : (reapplyBtn!.dataset.failMsg || wbText('wbRelinkFail', '恢复失败，请重试。')));
                });
            };
            if (window.WBUI && typeof window.WBUI.confirm === 'function') {
                window.WBUI.confirm(ask, runReapply);
                return;
            }
            if (window.confirm(ask)) runReapply();
        });
    }
}
