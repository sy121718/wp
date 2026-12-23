// 在线客服后台工作台实时流订阅脚本：监听后台 /api/livechat/stream SSE 事件并轻刷新详情面板。
(function () {
  function initLivechatInbox() {
    const root = document.getElementById("livechat-workbench");
    if (!root || typeof EventSource === "undefined") return;
    const projectId = root.getAttribute("data-project-id") || "";
    const es = new EventSource(
      `/api/livechat/stream?projectId=${encodeURIComponent(projectId)}`
    );
    const refresh = (ev: MessageEvent) => {
      const card = document.querySelector("#livechat-detail [data-livechat-conv-id]");
      if (!card) return;
      const cid = card.getAttribute("data-livechat-conv-id");
      if (!cid) return;
      if (ev && typeof ev.data === "string" && ev.data.trim()) {
        try {
          const payload = JSON.parse(ev.data) as { conversationId?: string };
          if (payload && payload.conversationId && payload.conversationId !== cid) {
            return;
          }
        } catch {
          // 非 JSON 事件按当前会话刷新处理
        }
      }
      const detailURL = `/api/livechat/conversations/detail?projectId=${encodeURIComponent(projectId)}&id=${encodeURIComponent(cid)}`;
      // 若客服正在输入回复，只局部更新消息列表区域，避免整块替换冲掉未发送草稿。
      const draftInput = document.querySelector<HTMLTextAreaElement | HTMLInputElement>(
        '#livechat-detail textarea[name="content"], #livechat-detail input[name="content"]'
      );
      if (draftInput && draftInput.value.trim().length > 0) {
        fetch(detailURL, { credentials: "same-origin" })
          .then((r) => (r.ok ? r.text() : null))
          .then((html) => {
            if (!html) return;
            const tpl = document.createElement("template");
            tpl.innerHTML = html;
            const freshMsgs = tpl.content.querySelector(".livechat-messages");
            const curMsgs = document.querySelector("#livechat-detail .livechat-messages");
            if (freshMsgs && curMsgs) {
              curMsgs.replaceChildren(...Array.from(freshMsgs.childNodes));
            }
          })
          .catch(() => { /* ignore transient network error */ });
        return;
      }
      const htmxObj = (window as unknown as { htmx?: { ajax: (m: string, u: string, opts: { target: string; swap: string }) => void } }).htmx;
      if (!htmxObj || typeof htmxObj.ajax !== "function") return;
      htmxObj.ajax("GET", detailURL, { target: "#livechat-detail", swap: "innerHTML" });
    };
    es.addEventListener("message", refresh);
    es.addEventListener("status", refresh);
    const closeStream = () => { es.close(); };
    window.addEventListener("pagehide", closeStream);
    window.addEventListener("beforeunload", closeStream);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", initLivechatInbox);
  } else {
    initLivechatInbox();
  }
})();
