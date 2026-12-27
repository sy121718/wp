import type { EditorInstance } from '../../../../../pkg/builder/editor/src/js/editor/instance.ts';
import { wbText } from '../editor/i18n.js';

export function initEditorExit(editor: EditorInstance): void {
    const unsaved = () => editor.saveState === 'dirty' || editor._draftFailed;
    // 只有明确放弃的这一次导航跳过浏览器提示。刷新、关页或后续修改仍受保护。
    let discarded: string | undefined;
    window.addEventListener('beforeunload', event => {
        if (!unsaved()) return;
        if (discarded !== undefined && discarded === JSON.stringify(editor.doc)) {
            discarded = undefined;
            return;
        }
        event.preventDefault();
        event.returnValue = '';
    });

    const dialog = document.querySelector<HTMLDialogElement>('#wb-exit-dialog');
    if (!dialog) return;
    dialog.addEventListener('keydown', event => {
        event.stopPropagation();
        if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 's') event.preventDefault();
    });
    for (const link of document.querySelectorAll<HTMLAnchorElement>('a[data-wb-exit]')) {
        link.addEventListener('click', async event => {
            if (event.defaultPrevented || event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
            if (!unsaved() && !editor._exitPending && !editor._saveRunning && !editor.busy) return;
            event.preventDefault();
            if (editor._exitPending || (editor.busy && !editor._saveRunning)) return;
            editor._exitPending = true;
            editor.scheduleAutoSave();
            let leaving = false;
            try {
                const snapshot = JSON.stringify(editor.doc);
                if (editor._saveRunning) {
                    // 已在保存时只等待同一份回执，避免把退出排成一次额外写入。
                    if (!await editor._saveRunning) return;
                } else {
                    dialog.returnValue = 'cancel';
                    const closed = new Promise<void>(resolve => dialog.addEventListener('close', () => resolve(), { once: true }));
                    dialog.showModal();
                    await closed;
                    if (dialog.returnValue === 'discard') {
                        discarded = JSON.stringify(editor.doc);
                        editor.clearBackup();
                        window.location.assign(link.href);
                        leaving = true;
                        return;
                    }
                    if (dialog.returnValue !== 'save' || !await editor.saveDraft()) return;
                }
                if (unsaved() || editor._saveRunning || snapshot !== JSON.stringify(editor.doc)) {
                    editor.feedback?.fail('exit', wbText('wbExitChanged', '保存期间又有修改，请确认后再返回。'));
                    return;
                }
                window.location.assign(link.href);
                leaving = true;
            } finally {
                editor._exitPending = false;
                if (!leaving) {
                    discarded = undefined;
                    editor.scheduleAutoSave();
                }
            }
        });
    }
}
