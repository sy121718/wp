// 在线客服后台工作台实时流订阅脚本：监听后台 /api/livechat/stream SSE 事件并轻刷新详情面板。
(function () {
  function initLivechatInbox() {
    const root = document.getElementById("livechat-workbench");
    if (!root || typeof EventSource === "undefined") return;
    const projectId = root.getAttribute("data-project-id") || "";
    const es = new EventSource(
      `/api/livechat/stream?projectId=${encodeURIComponent(projectId)}`
    );
    const refresh = () => {
      const card = document.querySelector("#livechat-detail [data-livechat-conv-id]");
      if (!card) return;
      const cid = card.getAttribute("data-livechat-conv-id");
      if (!cid) return;
      const htmxObj = (window as unknown as { htmx?: { ajax: (m: string, u: string, opts: { target: string; swap: string }) => void } }).htmx;
      if (!htmxObj || typeof htmxObj.ajax !== "function") return;
      htmxObj.ajax(
        "GET",
        `/api/livechat/conversations/detail?projectId=${encodeURIComponent(projectId)}&id=${encodeURIComponent(cid)}`,
        { target: "#livechat-detail", swap: "innerHTML" }
      );
    };
    es.addEventListener("message", refresh);
    es.addEventListener("status", refresh);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", initLivechatInbox);
  } else {
    initLivechatInbox();
  }
})();
