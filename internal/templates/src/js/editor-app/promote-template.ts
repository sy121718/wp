import { wbText, wbFormat } from '../editor/i18n.js';
// promote-template.ts — 「另存为云模板」：把当前画布文档沉淀成一套 ContentTemplate。
//
// 只做交互与提交：结构、文案、端点都由 workbench/layout.html 下发（data-promote-*），
// 文档取 window.__wb.doc（与保存草稿同一份事实）。
// 组件与字段绑定原样保留 —— 后端 Create 只存文档，不改写节点。
// 这里是编辑器内的 JSON 请求（与 /api/page/build 同一条通道）。
import type { EditorMeta } from '../../../../../pkg/builder/editor/src/js/editor/contracts.ts';

type RequestFn = (url: string, body: unknown) => Promise<Record<string, unknown>>;

interface CanvasHost {
    doc?: unknown;
}

export function initPromoteTemplate(meta: EditorMeta, request: RequestFn): void {
    var button = document.getElementById('wb-promote-template');
    var panel = document.getElementById('wb-promote-panel');
    var host = document.getElementById('wb-promote-form');
    var nameInput = document.getElementById('wb-promote-name') as HTMLInputElement | null;
    var entitySelect = document.getElementById('wb-promote-entity') as HTMLSelectElement | null;
    var roleSelect = document.getElementById('wb-promote-role') as HTMLSelectElement | null;
    var msg = document.getElementById('wb-promote-msg');
    var cancel = document.getElementById('wb-promote-cancel');
    var send = document.getElementById('wb-promote-send') as HTMLButtonElement | null;
    if (!button || !panel || !host || !nameInput || !entitySelect || !roleSelect || !send) return;

    var endpoint = button.getAttribute('data-promote-endpoint') || '';
    var doneText = button.getAttribute('data-promote-msg') || '';
    var emptyText = button.getAttribute('data-promote-empty') || '';
    var noNameText = button.getAttribute('data-promote-noname') || '';
    // 默认实体类型来自画布元数据（宿主打开的是哪个实体），自由页为空时用下拉首项。
    var defaultEntity = String(meta.entityType || '').trim();
    var closeTimer: number | null = null;

    function clearCloseTimer(): void {
        if (closeTimer !== null) {
            window.clearTimeout(closeTimer);
            closeTimer = null;
        }
    }

    function say(text: string): void {
        if (msg) msg.textContent = text;
    }

    function close(): void {
        clearCloseTimer();
        panel!.hidden = true;
        button!.setAttribute('aria-expanded', 'false');
        send!.disabled = false;
    }

    function currentDoc(): unknown {
        var canvas = (window as unknown as { __wb?: CanvasHost }).__wb;
        return canvas && canvas.doc ? canvas.doc : null;
    }

    button.setAttribute('aria-expanded', 'false');
    button.addEventListener('click', function () {
        clearCloseTimer();
        panel!.hidden = false;
        button!.setAttribute('aria-expanded', 'true');
        say('');
        if (defaultEntity) {
            for (var i = 0; i < entitySelect!.options.length; i++) {
                if (entitySelect!.options[i].value === defaultEntity) entitySelect!.selectedIndex = i;
            }
        }
        if (!nameInput!.value) {
            var base = String(meta.templateName || document.title || '').trim() || defaultEntity;
            nameInput!.value = wbFormat(wbText('wbCloudName', '{name} 云模板'), { name: base });
        }
        nameInput!.focus();
        nameInput!.select();
    });

    if (cancel) cancel.addEventListener('click', close);

    document.addEventListener('keydown', function (e: KeyboardEvent) {
        if (e.key === 'Escape' && !panel!.hidden) {
            close();
            button!.focus();
        }
    });

    send.addEventListener('click', function () {
        clearCloseTimer();
        var doc = currentDoc();
        if (!doc) {
            say(emptyText);
            return;
        }
        var name = String(nameInput!.value || '').trim();
        if (!name) {
            say(noNameText);
            nameInput!.focus();
            return;
        }
        if (endpoint === '') return;
        send!.disabled = true;
        say('');
        request(endpoint, {
            entityType: entitySelect!.value,
            templateRole: roleSelect!.value,
            name: name,
            projectId: String(meta.projectId || ''),
            draftDocument: doc
        }).then(function () {
            say(doneText);
            send!.disabled = false;
            nameInput!.value = '';
            closeTimer = window.setTimeout(close, 1600);
        }).catch(function (error: Error) {
            say(error && error.message ? error.message : '');
            send!.disabled = false;
        });
    });
}
