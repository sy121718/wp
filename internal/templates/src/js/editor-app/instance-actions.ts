import { wbText } from '../editor/i18n.js';
// instance-actions.ts — 实例编辑模式的二级操作：「固化所有绑定为静态快照」与「恢复跟随云模板」。
// 仅在独立/模板实例编辑页存在对应 DOM 时生效，非阻断主保存按钮。
import type { EditorMeta } from '../../../../../pkg/builder/editor/src/js/editor/contracts.ts';

type RequestFn = (url: string, body: unknown) => Promise<Record<string, unknown>>;

interface InstanceCanvasHost {
    doc?: unknown;
    draftVersion?: number;
    feedback?: import('../../../../../pkg/builder/editor/src/js/editor/feedback.ts').EditorFeedback;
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
            var ask = freezeBtn!.dataset.confirm || wbText('wbFreezeAsk', '固化后，已转换的字段将不再随源数据变化。确认固化并发布本站此页的所有语言版本？');
            var runFreeze = function () {
                menu!.open = false;
                freezeBtn!.disabled = true;
                request(endpoint, {
                    id: meta.pageId,
                    projectId: String(meta.projectId || ''),
                    draftDocument: wb.doc,
                    expectedVersion: wb.draftVersion,
                    confirmDetach: true,
                    freezeBindings: true,
                }).then(function () {
                    if (typeof wb.setNotice === 'function') wb.setNotice(freezeBtn!.dataset.doneMsg || wbText('wbFrozen', '已固化所有动态绑定，正在刷新画布…'));
                    window.location.reload();
                }).catch(function (err: Error) {
                    freezeBtn!.disabled = false;
                    wb.feedback?.fail('instance', wb.feedback.requestReason(err, freezeBtn!.dataset.failMsg || wbText('wbFreezeFail', '固化失败，请重试。')));
                });
            };
            window.WBUI.confirm(ask, runFreeze);
        });
    }

    if (reapplyBtn) {
        reapplyBtn.addEventListener('click', function () {
            var endpoint = reapplyBtn!.dataset.reapplyEndpoint || '';
            if (!endpoint) return;
            var ask = reapplyBtn!.dataset.confirm || wbText('wbRelinkAsk', '恢复跟随模板会覆盖独立排版，并重新发布本站此页的所有语言版本。确认恢复？');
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
                    wb.feedback?.fail('instance', wb.feedback.requestReason(err, reapplyBtn!.dataset.failMsg || wbText('wbRelinkFail', '恢复失败，请重试。')));
                });
            };
            window.WBUI.confirm(ask, runReapply);
        });
    }
}
