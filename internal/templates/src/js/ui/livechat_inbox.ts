// 在线客服事件只刷新当前会话。已有草稿时只替换消息，保留回复框与光标。
(function () {
    function initLivechatInbox() {
        const root = document.getElementById('livechat-workbench');
        const transport = ((window as WBUIGlobalHost).WBUI as WBUIRuntime | undefined)?.writeBase;
        if (!root || !transport || typeof EventSource === 'undefined') return;
        const projectId = root.getAttribute('data-project-id') || '';
        const stream = new EventSource(`/api/livechat/stream?projectId=${encodeURIComponent(projectId)}`);
        let pending: AbortController | undefined;

        const refresh = (event: MessageEvent) => {
            const detail = root.querySelector<HTMLElement>('#livechat-detail');
            const card = detail?.querySelector<HTMLElement>('[data-livechat-conv-id]');
            const action = card?.dataset.livechatSrc;
            if (!detail || !card || !action || detail.hasAttribute('aria-busy') && !pending ||
                detail.querySelector('form[aria-busy="true"]')) return;
            const id = card.dataset.livechatConvId;
            try {
                const data = JSON.parse(event.data) as {conversationId?: string};
                if (data?.conversationId && data.conversationId !== id) return;
            } catch { /* 非 JSON 事件按当前会话刷新。 */ }
            const input = card.querySelector<HTMLTextAreaElement | HTMLInputElement>('textarea[name="content"],input[name="content"]');
            const target = input?.value ? card.querySelector<HTMLElement>('.livechat-messages') : detail;
            if (!target) return;
            pending?.abort();
            const controller = new AbortController();
            pending = controller;
            const stop = () => controller.abort();
            if (target === detail) input?.addEventListener('input', stop, {once:true});
            void transport.request({
                method:'GET', action, target, source:card, signal:controller.signal,
                prepare(fragment) {
                    const fresh = fragment.querySelector<HTMLElement>('[data-livechat-conv-id]');
                    if (!fresh || fresh.dataset.livechatConvId !== id || !card.isConnected) return false;
                    if (target !== detail) {
                        const messages = fresh.querySelector('.livechat-messages');
                        if (!messages) return false;
                        fragment.replaceChildren(...messages.childNodes);
                    }
                    return true;
                },
                onError() { /* 自动刷新失败保留现有面板，等待下一次事件。 */ }
            }).finally(() => {
                input?.removeEventListener('input', stop);
                if (pending === controller) pending = undefined;
            });
        };
        stream.addEventListener('message', refresh);
        stream.addEventListener('status', refresh);
        window.addEventListener('pagehide', () => {
            pending?.abort();
            stream.close();
        }, {once:true});
    }
    if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', initLivechatInbox);
    else initLivechatInbox();
})();
