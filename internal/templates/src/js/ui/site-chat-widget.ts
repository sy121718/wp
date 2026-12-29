// 静态站点在线客服悬浮球（Shadow DOM 隔离宿主样式）。
interface WidgetConfig {
  projectId: string;
  enabled: boolean;
  widgetTitle: string;
  welcomeText: string;
  themeColor: string;
  position: string;
  handoffEnabled: boolean;
}

interface ChatMessage {
  id: number;
  senderType: string;
  senderName: string;
  content: string;
  createTime?: string;
}

(function () {
  const uiWords = globalThis.document?.getElementById?.('words-site-chat-widget')?.dataset;
  if (typeof document === "undefined") return;
  const currentScript =
    document.currentScript ||
    document.querySelector('script[src*="site-chat-widget.js"]');
  const projectId = currentScript?.getAttribute("data-project") || "";

  let cfg: WidgetConfig | null = null;
  let sessionId = "";
  let csrfToken = "";
  let currentStatus = "bot_auto";
  const messageIds = new Set<number>();
  let es: EventSource | null = null;
  let sending = false;

  let rootShadow: ShadowRoot | null = null;
  let msgListEl: HTMLElement | null = null;
  let statusEl: HTMLElement | null = null;
  let handoffBtnEl: HTMLButtonElement | null = null;
  let inputEl: HTMLTextAreaElement | null = null;

  function statusLabel(st: string): string {
    switch (st) {
      case "pending_agent":
        return (uiWords?.chatCalling || '正在呼叫人工客服…');
      case "human_handoff":
        return (uiWords?.chatWithAgent || '专属客服在线接待中');
      case "closed":
        return (uiWords?.chatFinished || '本次对话已结束');
      default:
        return (uiWords?.chatBotOnline || '智能客服在线');
    }
  }

  function escapeHtml(raw: string): string {
    return raw
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  function updateStatusUI() {
    if (statusEl) {
      statusEl.textContent = statusLabel(currentStatus);
    }
    if (handoffBtnEl) {
      const canHandoff =
        !!cfg?.handoffEnabled &&
        currentStatus === "bot_auto";
      handoffBtnEl.style.display = canHandoff ? "inline-flex" : "none";
    }
    if (inputEl) {
      inputEl.disabled = currentStatus === "closed";
      inputEl.placeholder =
        currentStatus === "closed"
          ? (uiWords?.chatEnded || '会话已结束')
          : (uiWords?.chatInput || '请输入咨询内容，回车发送…');
    }
  }

  // 首次会话、写回执和 SSE 共用同一条增量路径，不重建已展示的消息。
  function appendUniqueMessage(msg: ChatMessage) {
    if (!msgListEl || !msg || typeof msg.content !== "string" || !msg.content.trim()) return;
    if (msg.id > 0) {
      if (messageIds.has(msg.id)) return;
      messageIds.add(msg.id);
    }
    const row = document.createElement("div");
    if (msg.senderType === "system") {
      row.className = "lc-sys";
      row.textContent = msg.content;
    } else {
      row.className = msg.senderType === "visitor" ? "lc-row lc-vis" : "lc-row lc-bot";
      const sender = document.createElement("div");
      sender.className = "lc-sender";
      sender.textContent = msg.senderName || "";
      const bubble = document.createElement("div");
      bubble.className = "lc-bubble";
      bubble.textContent = msg.content;
      row.append(sender, bubble);
    }
    msgListEl.append(row);
    msgListEl.scrollTop = msgListEl.scrollHeight;
  }

  function acceptMessages(data: Record<string, unknown>) {
    if (Array.isArray(data["messages"])) data["messages"].forEach(appendUniqueMessage);
    if (typeof data["status"] === "string" && data["status"]) currentStatus = data["status"];
    updateStatusUI();
  }

  function connectStream() {
    if (!sessionId || typeof EventSource === "undefined") return;
    if (es) {
      es.close();
      es = null;
    }
    const url = `/api/site/chat/sessions/${encodeURIComponent(sessionId)}/stream?projectId=${encodeURIComponent(projectId)}`;
    es = new EventSource(url);
    es.addEventListener("message", (ev: MessageEvent) => {
      try {
        const msg = JSON.parse(ev.data) as ChatMessage;
        appendUniqueMessage(msg);
      } catch {
        // ignore malformed sse frame
      }
    });
    es.addEventListener("status", (ev: MessageEvent) => {
      try {
        const data = JSON.parse(ev.data) as { status?: string };
        if (data.status) {
          currentStatus = data.status;
          updateStatusUI();
        }
      } catch {
        // ignore malformed status frame
      }
    });
  }

  let pendingSession: Promise<void> | null = null;

  function showChatNotice(msg: string) {
    if (!statusEl) return;
    statusEl.textContent = msg;
  }

  function isRecord(value: unknown): value is Record<string, unknown> {
    return value !== null && typeof value === "object" && !Array.isArray(value);
  }

  async function parseChatEnvelope(res: Response): Promise<Record<string, unknown> | null> {
    if (res.redirected ||
        res.headers.get("X-UI-Action") !== null ||
        !/^application\/json(?:;|$)/i.test(res.headers.get("Content-Type") || "")) {
      return null;
    }
    let raw: unknown;
    try {
      raw = await res.json();
    } catch {
      return null;
    }
    if (!isRecord(raw) || raw["code"] !== res.status || typeof raw["message"] !== "string" || !res.ok || raw["code"] !== 200) {
      return null;
    }
    return isRecord(raw["data"]) ? raw["data"] : null;
  }

  async function ensureSession() {
    if (sessionId) return;
    if (pendingSession) {
      await pendingSession;
      return;
    }
    pendingSession = (async () => {
      try {
        const res = await fetch("/api/site/chat/sessions", {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            Accept: "application/json",
            ...(csrfToken ? { "X-CSRF-Token": csrfToken } : {}),
          },
          credentials: "same-origin",
          redirect: "error",
          body: JSON.stringify({
            projectId,
            sourceUrl: window.location.href,
          }),
        });
        const nextToken = res.headers.get("X-CSRF-Token");
        if (nextToken) csrfToken = nextToken;
        if (!res.ok) {
          showChatNotice((uiWords?.chatConnectFail || '连接失败，请稍后重试'));
          return;
        }
        const data = await parseChatEnvelope(res);
        if (data && typeof data["sessionId"] === "string" && data["sessionId"]) {
          sessionId = data["sessionId"];
          acceptMessages(data);
          connectStream();
        } else {
          showChatNotice((uiWords?.chatConnectFail || '连接失败，请稍后重试'));
        }
      } catch {
        showChatNotice((uiWords?.chatOffline || '网络异常，连接失败'));
      } finally {
        pendingSession = null;
      }
    })();
    await pendingSession;
  }

  async function sendMessage() {
    if (sending || !inputEl) return;
    const draft = inputEl.value;
    const text = draft.trim();
    if (!text || inputEl.disabled) return;
    sending = true;
    try {
      await ensureSession();
      if (!sessionId || inputEl.disabled) return;
      if (inputEl.value === draft) inputEl.value = "";
      const res = await fetch(
        `/api/site/chat/sessions/${encodeURIComponent(sessionId)}/messages`,
        {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            Accept: "application/json",
            ...(csrfToken ? { "X-CSRF-Token": csrfToken } : {}),
          },
          credentials: "same-origin",
          redirect: "error",
          body: JSON.stringify({ projectId, content: text }),
        }
      );
      const nextToken = res.headers.get("X-CSRF-Token");
      if (nextToken) csrfToken = nextToken;
      if (!res.ok) {
        if (!inputEl.value) inputEl.value = draft;
        showChatNotice((uiWords?.chatSendFail || '消息发送失败，请重试'));
        return;
      }
      const data = await parseChatEnvelope(res);
      if (!data) {
        if (!inputEl.value) inputEl.value = draft;
        showChatNotice((uiWords?.chatSendFail || '消息发送失败，请重试'));
        return;
      }
      acceptMessages(data);
    } catch {
      if (!inputEl.value) inputEl.value = draft;
      showChatNotice((uiWords?.chatNotSent || '网络异常，消息未送达'));
    } finally {
      sending = false;
    }
  }

  async function requestHandoff() {
    await ensureSession();
    if (!sessionId) return;
    try {
      const res = await fetch(
        `/api/site/chat/sessions/${encodeURIComponent(sessionId)}/handoff`,
        {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            Accept: "application/json",
            ...(csrfToken ? { "X-CSRF-Token": csrfToken } : {}),
          },
          credentials: "same-origin",
          redirect: "error",
          body: JSON.stringify({ projectId }),
        }
      );
      const nextToken = res.headers.get("X-CSRF-Token");
      if (nextToken) csrfToken = nextToken;
      if (!res.ok) {
        showChatNotice((uiWords?.chatAgentFail || '转人工失败，请稍后重试'));
        return;
      }
      const data = await parseChatEnvelope(res);
      if (!data) {
        showChatNotice((uiWords?.chatAgentFail || '转人工失败，请稍后重试'));
        return;
      }
      acceptMessages(data);
    } catch {
      showChatNotice((uiWords?.chatAgentNet || '网络异常，转人工失败'));
    }
  }

  function mountWidget(c: WidgetConfig) {
    cfg = c;
    const host = document.createElement("div");
    host.id = "gowp-livechat-host";
    document.body.appendChild(host);
    rootShadow = host.attachShadow({ mode: "open" });

    const isLeft = c.position === "bottom-left";
    const accent = /^#[0-9a-fA-F]{3,8}$/.test((c.themeColor || "").trim()) ? c.themeColor.trim() : "#2563eb";
    const title = escapeHtml(c.widgetTitle || (uiWords?.chatSupport || '在线客服'));

    rootShadow.innerHTML = `
      <style>
        :host { all: initial; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; }
        .lc-fab {
          position: fixed; bottom: 24px; ${isLeft ? "left: 24px;" : "right: 24px;"}
          width: 56px; height: 56px; border-radius: 9999px; border: none;
          background: ${accent}; color: #fff; cursor: pointer; z-index: 99990;
          box-shadow: 0 10px 25px rgba(15, 23, 42, 0.22);
          display: flex; align-items: center; justify-content: center; font-size: 24px;
          transition: transform 0.15s ease;
        }
        .lc-fab::-webkit-details-marker { display: none; }
        .lc-fab:hover { transform: scale(1.06); }
        .lc-panel {
          position: fixed; bottom: 92px; ${isLeft ? "left: 24px;" : "right: 24px;"}
          width: 360px; max-width: calc(100vw - 32px); height: 520px; max-height: calc(100vh - 120px);
          background: #ffffff; border-radius: 16px; z-index: 99991;
          box-shadow: 0 20px 45px rgba(15, 23, 42, 0.2); border: 1px solid #e2e8f0;
          display: flex; flex-direction: column; overflow: hidden;
        }
        .lc-head {
          background: ${accent}; color: #fff; padding: 14px 16px;
          display: flex; align-items: center; justify-content: space-between; gap: 8px;
        }
        .lc-title { font-size: 15px; font-weight: 600; margin: 0; }
        .lc-sub { font-size: 12px; opacity: 0.9; margin-top: 2px; }
        .lc-head-acts { display: flex; align-items: center; gap: 6px; }
        .lc-handoff {
          background: rgba(255,255,255,0.18); color: #fff; border: 1px solid rgba(255,255,255,0.35);
          border-radius: 9999px; padding: 4px 10px; font-size: 12px; cursor: pointer;
        }
        .lc-close {
          background: transparent; border: none; color: #fff; font-size: 18px;
          cursor: pointer; padding: 2px 6px; line-height: 1;
        }
        .lc-msgs {
          flex: 1; padding: 14px; overflow-y: auto; background: #f8fafc;
          display: flex; flex-direction: column; gap: 10px;
        }
        .lc-sys {
          align-self: center; font-size: 12px; color: #64748b;
          background: #e2e8f0; padding: 4px 10px; border-radius: 9999px; text-align: center;
        }
        .lc-row { display: flex; flex-direction: column; max-width: 82%; }
        .lc-vis { align-self: flex-end; align-items: flex-end; }
        .lc-bot { align-self: flex-start; align-items: flex-start; }
        .lc-sender { font-size: 11px; color: #64748b; margin-bottom: 3px; }
        .lc-bubble {
          white-space: pre-wrap;
          padding: 9px 12px; border-radius: 12px; font-size: 13px; line-height: 1.5; word-break: break-word;
        }
        .lc-vis .lc-bubble { background: ${accent}; color: #fff; border-bottom-right-radius: 3px; }
        .lc-bot .lc-bubble { background: #fff; color: #0f172a; border: 1px solid #e2e8f0; border-bottom-left-radius: 3px; }
        .lc-foot {
          padding: 10px 12px; background: #fff; border-top: 1px solid #e2e8f0;
          display: flex; align-items: flex-end; gap: 8px;
        }
        .lc-input {
          flex: 1; resize: none; border: 1px solid #cbd5e1; border-radius: 10px;
          padding: 8px 10px; font-size: 13px; line-height: 1.4; height: 38px;
          font-family: inherit; outline: none; box-sizing: border-box;
        }
        .lc-input:focus { border-color: ${accent}; }
        .lc-send {
          background: ${accent}; color: #fff; border: none; border-radius: 10px;
          height: 38px; padding: 0 14px; font-size: 13px; font-weight: 500; cursor: pointer;
        }
      </style>
      <details>
      <summary class="lc-fab" aria-label="${escapeHtml((uiWords?.chatOpen || '打开在线客服'))}">💬</summary>
      <div class="lc-panel" role="dialog" aria-label="${title}">
        <div class="lc-head">
          <div>
            <div class="lc-title">${title}</div>
            <div class="lc-sub" id="lc-status">${escapeHtml((uiWords?.chatBotOnline || '智能客服在线'))}</div>
          </div>
          <div class="lc-head-acts">
            <button type="button" class="lc-handoff" id="lc-handoff" style="display:none">${escapeHtml((uiWords?.chatHandoff || '转人工'))}</button>
            <button type="button" class="lc-close" id="lc-close" aria-label="${escapeHtml((uiWords?.uiActClose || '关闭'))}">×</button>
          </div>
        </div>
        <div class="lc-msgs" id="lc-msgs" role="log"></div>
        <div class="lc-foot">
          <textarea class="lc-input" id="lc-input" rows="1" placeholder="${escapeHtml((uiWords?.chatInput || '请输入咨询内容，回车发送…'))}"></textarea>
          <button type="button" class="lc-send" id="lc-send">${escapeHtml((uiWords?.chatSend || '发送'))}</button>
        </div>
      </div>
      </details>
    `;

    const fab = rootShadow.querySelector<HTMLElement>(".lc-fab")!;
    const panel = rootShadow.querySelector("details")!;
    const closeBtn = rootShadow.getElementById("lc-close") as HTMLButtonElement;
    const sendBtn = rootShadow.getElementById("lc-send") as HTMLButtonElement;
    msgListEl = rootShadow.getElementById("lc-msgs");
    statusEl = rootShadow.getElementById("lc-status");
    handoffBtnEl = rootShadow.getElementById("lc-handoff") as HTMLButtonElement;
    inputEl = rootShadow.getElementById("lc-input") as HTMLTextAreaElement;

    panel.addEventListener("toggle", () => {
      if (!panel.open) return;
      inputEl?.focus();
      void ensureSession();
    });
    closeBtn.addEventListener("click", () => {
      panel.open = false;
      fab.focus();
    });
    handoffBtnEl?.addEventListener("click", () => void requestHandoff());
    sendBtn.addEventListener("click", () => void sendMessage());
    inputEl?.addEventListener("keydown", (e: KeyboardEvent) => {
      if (e.key === "Enter" && !e.shiftKey && !e.isComposing && e.keyCode !== 229) {
        e.preventDefault();
        void sendMessage();
      }
    });
    updateStatusUI();
  }

  async function init() {
    try {
      const url = `/api/site/chat/config?projectId=${encodeURIComponent(projectId)}`;
      const res = await fetch(url, { credentials: "same-origin", redirect: "error", headers: { Accept: "application/json" } });
      const tokenHeader = res.headers.get("X-CSRF-Token");
      if (tokenHeader) csrfToken = tokenHeader;
      if (!res.ok) return;
      const data = await parseChatEnvelope(res);
      if (!data || data["enabled"] !== true) return;
      const widgetCfg: WidgetConfig = {
        projectId: typeof data["projectId"] === "string" ? data["projectId"] : projectId,
        enabled: true,
        widgetTitle: typeof data["widgetTitle"] === "string" ? data["widgetTitle"] : "",
        welcomeText: typeof data["welcomeText"] === "string" ? data["welcomeText"] : "",
        themeColor: typeof data["themeColor"] === "string" ? data["themeColor"] : "",
        position: typeof data["position"] === "string" ? data["position"] : "right",
        handoffEnabled: data["handoffEnabled"] === true,
      };
      mountWidget(widgetCfg);
    } catch {
      // 悬浮球加载失败不影响主站浏览
    }
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => void init());
  } else {
    void init();
  }
})();
