/* ai-fab.js — 全局 AI 悬浮球。
 *
 * 从 htmx 换成了 fetch + ReadableStream：htmx 的模型是「换一段 HTML」，
 * 而流式要的是「往同一个节点里持续追加」—— 用 htmx 表达流式要么轮询、
 * 要么把每个增量都当成一次 swap（每次 swap 都要重建 DOM，几百个增量会让
 * 输入框与滚动位置不断重置）。
 *
 * 三条与体验直接相关的约定：
 *   1. 发出去就清空输入框（草稿留在内存里，失败时填回）。不清的话用户会
 *      以为没发出去而再点一次，于是同一个问题跑两遍。
 *   2. 面板一打开就显示「正在思考」并禁用发送 —— 跑一次工具任务可能几十秒，
 *      那段时间里界面上必须有「它在干活」的信号。
 *   3. 「停止」能真正中断：AbortController 断开 HTTP 连接，服务端从 ctx 上
 *      收到取消，上游调用随之结束（不是只把界面藏起来）。
 */
(function (global: WBUIGlobalHost) {
    'use strict';

    // 待发送图片：缩略图条与提问气泡上的标识行共用这一形状。
    interface FabImage {
        label: string;
        uri: string;
    }

    // 一轮问答要写入正文的节点（cards 独立容器避免被 done 的 answer.textContent 覆盖）。
    interface FabTurn {
        answer: HTMLElement;
        think: HTMLElement;
        thinkBody: HTMLElement;
        cards: HTMLElement;
    }

    // 一轮流式答复里服务端下发的增量：kind 决定写到哪里。
    type ActionConfirmCard = import('./application-json.generated.d.ts').ActionConfirmCardResp;
    type PreviewCard = import('./application-json.generated.d.ts').PreviewCardResp;
    interface FabChunk {
        kind: string;
        text: string;
        answer: string;
        note: string;
        actionConfirm?: ActionConfirmCard;
        preview?: PreviewCard;
    }
    type FabHistoryItem = import('./browser-contracts.generated.d.ts').DialogueTurn;
    type FabHistory = import('./browser-contracts.generated.d.ts').FabHistoryResp;

    // 宿主元素：闭包外的状态挂在节点上，避免两个悬浮球互相串数据。
    interface FabHost extends HTMLElement {
        /** 当前待发送图片。 */
        __fabImages?: FabImage[];
        /** 在途请求的取消句柄。 */
        __fabAbort?: AbortController | null;
    }

    // CONTINUE_KEY 一条 sessionStorage 记录：用户在概览页提过问。
    // 用它把「页内提问框」与「悬浮球」串成同一个入口 —— 跳页之后球自动展开、
    // 会话接上。用 sessionStorage 而不是 localStorage：它是「这一次会话里
    // 接着看」的意思，关掉标签页就该忘掉。
    var CONTINUE_KEY = 'aiFabContinue';

    function fabOf(root: FabHost): FabHost { return root; }

    function panelOf(root: FabHost): HTMLElement | null { return root.querySelector<HTMLElement>('[data-ai-fab-panel]'); }
    function buttonOf(root: FabHost): HTMLButtonElement | null { return root.querySelector<HTMLButtonElement>('[data-ai-fab-toggle]'); }
    function inputOf(root: FabHost): HTMLTextAreaElement | null { return root.querySelector<HTMLTextAreaElement>('[data-ai-fab-input]'); }

    // autoGrow 让多行输入框随内容长高（上限 40vh，由 CSS 的 max-height 兜底）。
    //
    // 先把高度归零再读 scrollHeight：不归零时 scrollHeight 取「内容高度」与
    // 「当前高度」的较大者，于是删掉几行之后框**不会缩回去** —— 用户看到的是
    // 一个删空了却还占着半屏的输入框。
    function autoGrow(input: HTMLTextAreaElement | null) {
        if (!input || input.tagName !== 'TEXTAREA') { return; }
        input.style.height = 'auto';
        var max = Math.round(global.innerHeight * 0.4);
        input.style.height = Math.min(input.scrollHeight, max) + 'px';
    }
    function sendOf(root: FabHost): HTMLButtonElement | null { return root.querySelector<HTMLButtonElement>('[data-ai-fab-send]'); }
    function stopOf(root: FabHost): HTMLButtonElement | null { return root.querySelector<HTMLButtonElement>('[data-ai-fab-stop]'); }
    function stateOf(root: FabHost): HTMLElement | null { return root.querySelector<HTMLElement>('[data-ai-fab-state]'); }
    function attachOf(root: FabHost): HTMLElement | null { return root.querySelector<HTMLElement>('[data-ai-fab-attach]'); }
    function pickOf(root: FabHost): HTMLElement | null { return root.querySelector<HTMLElement>('[data-ai-fab-pick]'); }
    function fileOf(root: FabHost): HTMLInputElement | null { return root.querySelector<HTMLInputElement>('[data-ai-fab-file]'); }

    // fabImageFallbackLabel 与 ai_fab_image.go 里的同名常量对应：没有文件名时
    // 界面上画什么。两边都写死「图片」而不是空串 —— 空串会让标识行变成
    // 「📎 」这样一句没头没尾的话，看起来像渲染坏了。
    var fabImageFallbackLabel = '图片';

    // imagesOf 当前待发送的图片（{label, uri}），存在 root 上而不是闭包里：
    // 一个页面上可能有两个悬浮球宿主（概览页那个常驻输入框 + 右下角球），
    // 闭包变量会让它们互相串图。
    function imagesOf(root: FabHost): FabImage[] { return root.__fabImages || []; }

    function clearImages(root: FabHost) {
        root.__fabImages = [];
        renderAttach(root);
    }

    // addImageFiles 把选中的 / 粘贴的文件读成 data URI 并挂到待发送列表上。
    //
    // 为什么在前端读 base64 而不是上传到媒体库再传地址：上游模型在另一台机器上，
    // 站内相对地址它取不到；而让服务端去「按地址取图」等于凭空开一个 SSRF 面
    //（用户可控的 URL 能指到内网）。图片只给模型看，一次性的像素没必要落库。
    function addImageFiles(root: FabHost, files: FileList | File[] | null | undefined) {
        if (!files || !files.length) { return; }
        var list = imagesOf(root).slice();
        var pending = files.length;
        Array.prototype.forEach.call(files, function (file: File) {
            if (!file || file.type.indexOf('image/') !== 0) {
                pending -= 1;
                return;
            }
            var reader = new FileReader();
            reader.onload = function () {
                list.push({ label: file.name || fabImageFallbackLabel, uri: String(reader.result || '') });
                pending -= 1;
                if (pending <= 0) {
                    root.__fabImages = list;
                    renderAttach(root);
                }
            };
            // 读失败不进列表：宁可少一张也不要塞一个空 uri 进去（那会被服务端
            // 整批拒掉，用户看到的是「图片格式不认识」而图明明是他刚选的）。
            reader.onerror = function () {
                pending -= 1;
                if (pending <= 0) {
                    root.__fabImages = list;
                    renderAttach(root);
                }
            };
            reader.readAsDataURL(file);
        });
    }

    // renderAttach 画待发送图片的缩略图条。没有图时整块 hidden（不占高度）。
    function renderAttach(root: FabHost) {
        var found = attachOf(root);
        if (!found) { return; }
        // 收窄后的值提到局部常量：下面的 forEach 回调里不再依赖外层的空值判断。
        var box = found;
        var list = imagesOf(root);
        box.textContent = '';
        if (!list.length) {
            box.hidden = true;
            return;
        }
        list.forEach(function (item, idx) {
            var chip = document.createElement('span');
            chip.className = 'ai-fab-chip';

            var thumb = document.createElement('img');
            thumb.className = 'ai-fab-chip-thumb';
            thumb.src = item.uri;
            thumb.alt = item.label;
            chip.appendChild(thumb);

            var name = document.createElement('span');
            name.className = 'ai-fab-chip-name';
            name.textContent = item.label;
            chip.appendChild(name);

            var del = document.createElement('button');
            del.type = 'button';
            del.className = 'ai-fab-chip-del';
            del.setAttribute('aria-label', root.getAttribute('data-image-remove-label') || '');
            del.title = del.getAttribute('aria-label') || '';
            del.textContent = '✕';
            del.addEventListener('click', function () {
                var next = imagesOf(root).slice();
                next.splice(idx, 1);
                root.__fabImages = next;
                renderAttach(root);
            });
            chip.appendChild(del);

            box.appendChild(chip);
        });
        box.hidden = false;
    }

    function csrfToken(): string {
        var meta = document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]');
        if (meta && meta.content) { return meta.content; }
        return '';
    }

    function open(root: FabHost) {
        var panel = panelOf(root);
        var btn = buttonOf(root);
        if (!panel) { return; }
        panel.hidden = false;
        if (btn) { btn.setAttribute('aria-expanded', 'true'); }
        var input = inputOf(root);
        if (input) { input.focus(); }
    }

    function close(root: FabHost) {
        var panel = panelOf(root);
        var btn = buttonOf(root);
        if (!panel) { return; }
        panel.hidden = true;
        if (btn) {
            btn.setAttribute('aria-expanded', 'false');
            // 焦点归还到球上：不还的话关掉面板后键盘用户会从页首重新 Tab 一遍。
            btn.focus();
        }
    }

    // turnsOf 历史轮次的容器（有它才是「一段对话」而不是「一次问答」）。
    function turnsOf(root: FabHost): HTMLElement | null { return root.querySelector<HTMLElement>('[data-ai-fab-turns]'); }

    // beginTurn 开一轮：把用户的提问插进去，返回这一轮要写正文的三个节点。
    //
    // 发问前**不清空**面板：清空之后界面上永远只剩最新那一问一答，而服务端那边
    // 会话一直是连着的（会话键固定、历史逐轮进请求），模型记得上一轮、界面却看不出来
    // —— 「它像个搜索引擎」这个印象就是这么来的。
    //
    // 两条渲染路径（悬浮球与 dashboard 的同构提问框）都有 [data-ai-fab-turns]，
    // 所以这里只有一种写法。没有 turns 容器就是标记坏了 —— 直接返回，不拿「单个回答位」
    // 的旧形状兜底（那条路径随非流式 /admin/ai/ask 一起退役了，留着只会让真实缺口静默通过）。
    function beginTurn(root: FabHost, userText: string, imageLabels: string[] | null): FabTurn | null {
        var turns = turnsOf(root);
        if (!turns) { return null; }

        var turn = document.createElement('div');
        turn.className = 'ai-turn';

        var q = document.createElement('div');
        q.className = 'ai-turn-user';
        q.textContent = userText;
        turn.appendChild(q);

        // 图片标识：这一轮带了哪几张。**只画标识不画像素** —— 历史回填时像素
        // 早已不在（图片是前端一次性读的，没落库），而用户要看的是「我当时发了图」，
        // 不是那张图本身。本轮刚发出去的图同理：发完就把缩略图条清掉了，
        // 留一行标识才不会让提问看起来什么附件都没带。
        if (imageLabels && imageLabels.length) {
            turn.appendChild(imageRow(imageLabels));
        }

        // 思考过程每轮一个折叠块：几轮之后只看最后一轮的思考等于丢掉「它为什么
        // 选这个工具」——那部分恰恰在前面几轮里。
        var think = document.createElement('details');
        think.className = 'ai-fab-think';
        think.hidden = true;
        var summary = document.createElement('summary');
        summary.textContent = root.getAttribute('data-think-label') || '';
        think.appendChild(summary);
        var thinkBody = document.createElement('div');
        thinkBody.className = 'ai-fab-think-body';
        think.appendChild(thinkBody);
        turn.appendChild(think);

        var answer = document.createElement('div');
        answer.className = 'ai-turn-answer';
        turn.appendChild(answer);

        var cards = document.createElement('div');
        cards.className = 'ai-fab-cards';
        turn.appendChild(cards);

        turns.appendChild(turn);
        setState(root, '');
        return { answer: answer, think: think, thinkBody: thinkBody, cards: cards };
    }

    // appendTurn 往面板里补一轮完整对话（用于历史回填：历史是「一条提问、
    // 一条回答」两条记录，界面上要合回一轮）。
    function appendTurn(root: FabHost, userText: string, answerText: string, reasoning: string, imageLabels: string[] | null): FabTurn | null {
        var cur = beginTurn(root, userText, imageLabels);
        if (!cur) { return null; }
        if (reasoning) {
            if (cur.think) { cur.think.hidden = false; }
            appendText(cur.thinkBody, reasoning);
        }
        if (answerText) { appendText(cur.answer, answerText); }
        return cur;
    }

    // loadHistory 把这条会话已有的对话铺回面板。
    //
    // 服务端那边会话一直是连着的（会话键固定、历史逐轮进请求），只有界面每次
    // 从空白开始 —— 于是「它记得上一轮」这件事用户看不见，只觉得是个搜索框。
    // 历史为空时什么都不做（首访不留痕迹）。
    function loadHistory(root: FabHost) {
        var turns = turnsOf(root);
        if (!turns || root.getAttribute('data-ai-fab-history') === 'off') { return; }
        var url = root.getAttribute('data-ai-fab-history-url') || '/admin/ai/fab/history';
        global.fetch(url, { headers: { 'Accept': 'application/json' } })
            .then(function (resp) { return resp.ok ? resp.json() : null; })
            .then(function (body: WPHTTP<FabHistory> | null) {
                var raw = Array.isArray(body?.data?.items) ? body.data.items : null;
                var items = raw ? raw.map(historyItemOf).filter(notNull) : null;
                if (!items || !items.length) { return; }
                // 概览页的宿主：有历史回答时**只亮出「继续上次对话」入口，不自动展开**。
                //
                // 曾经这里是直接加 is-asking 的，理由是「回答回填了、卡片图表得让位」。
                // 但 is-asking 是内存态：关掉浏览器重新登录进来，用户期待看到的是
                // **概览**（卡片与图表），而历史回填把页面变成一屏聊天记录 ——
                // 看起来像「登录后进错了页」。
                // 让位这件事本身是对的，错的是**由页面加载来触发**：
                // 展开回答应该是用户主动的选择（提问、或点继续上次对话）。
                if (root.hasAttribute('data-ai-fab-dock')) {
                    root.setAttribute('data-ai-fab-has-history', '1');
                }
                // 一条提问后面可能没有回答（上一轮中断了）：那就只画提问，
                // 不要凭空造一个空回答块。
                var pending: string | null = null;
                items.forEach(function (it) {
                    if (it.role === 'user') {
                        pending = it.text;
                        return;
                    }
                    if (pending === null) { pending = ''; }
                    appendTurn(root, pending, it.text, it.reasoning || '', it.imageLabels || null);
                    pending = null;
                });
                if (pending !== null) { beginTurn(root, pending, null); }
                var scroller = root.querySelector<HTMLElement>('[data-ai-fab-body]');
                if (scroller) { scroller.scrollTop = scroller.scrollHeight; }
            })
            .catch(function () {
                // 历史读不到不是错误：面板照常可用，用户照样能提问。
            });
    }

    // chipImageIcon 图片标识：与后台其余图标同一套线条；图标库未就绪时先留字符占位。
    function chipImageIcon(): HTMLElement {
        var icon = document.createElement('span');
        icon.className = 'ai-fab-chip-icon';
        icon.setAttribute('aria-hidden', 'true');
        function paint(): void {
            if (global.WPIcons && global.WPIcons.names.indexOf('image') >= 0) {
                icon.innerHTML = global.WPIcons.svg('image');
            } else {
                icon.textContent = '图';
            }
        }
        if (global.WPIcons) { paint(); }
        else if (global.WBUI && global.WBUI.ensureIcons) { global.WBUI.ensureIcons().then(paint, paint); }
        else { paint(); }
        return icon;
    }

    // imageRow 一轮提问下的图片标识行。
    function imageRow(labels: string[]): HTMLElement {
        var row = document.createElement('div');
        row.className = 'ai-turn-images';
        labels.forEach(function (label) {
            var chip = document.createElement('span');
            chip.className = 'ai-fab-chip ai-fab-chip-plain';

            chip.appendChild(chipImageIcon());

            var name = document.createElement('span');
            name.className = 'ai-fab-chip-name';
            name.textContent = label;
            chip.appendChild(name);

            row.appendChild(chip);
        });
        return row;
    }

    function setState(root: FabHost, text: string) {
        var state = stateOf(root);
        if (!state) { return; }
        state.textContent = text || '';
        state.hidden = !text;
    }

    function setBusy(root: FabHost, busy: boolean) {
        var send = sendOf(root);
        var stop = stopOf(root);
        var input = inputOf(root);
        if (send) { send.disabled = busy; }
        if (stop) { stop.hidden = !busy; }
        if (input) { input.disabled = busy; }
    }

    // appendText 往节点里追加文本（对话内容一律走 textContent，不拼 HTML ——
    // 模型输出是不可信内容，拼进 innerHTML 就等于把它的标记渲染出来）。
    function appendText(el: HTMLElement, text: string) {
        if (!el || !text) { return; }
        el.appendChild(document.createTextNode(text));
        // 滚到最新：两个宿主（悬浮球的 .ai-fab-panel、概览页的 .dash-ai .ai-fab-body）
        // 的可滚容器不同，按最近的祖先找 —— 不滚的话长回答一超出就得手动往下拖。
        var scroller = el.closest<HTMLElement>('[data-ai-fab-body], .ai-fab-panel');
        if (scroller) { scroller.scrollTop = scroller.scrollHeight; }
    }

    /** 取字符串字段；不是字符串时给空串（外部输入一律先收窄）。 */
    function strOf(value: unknown): string {
        return typeof value === 'string' ? value : '';
    }

    function actionConfirmOf(value: unknown): ActionConfirmCard | undefined {
        if (!value || typeof value !== 'object') { return undefined; }
        var r = value as Record<string, unknown>;
        var actionId = strOf(r['actionId']);
        if (!actionId) { return undefined; }
        var rawWarnings = r['warnings'];
        var warnings: Array<string> | undefined;
        if (Array.isArray(rawWarnings)) {
            warnings = rawWarnings.map(strOf).filter(function (s) { return s !== ''; });
        }
        var countRaw = r['wouldAffectCount'];
        var count = typeof countRaw === 'number' && isFinite(countRaw) ? countRaw : 1;
        return {
            actionId: actionId,
            method: strOf(r['method']) || 'POST',
            path: strOf(r['path']),
            summary: strOf(r['summary']),
            wouldAffectCount: count,
            warnings: warnings,
            diffPreview: r['diffPreview'],
            previewUrl: strOf(r['previewUrl']) || undefined,
            expiresAt: strOf(r['expiresAt']) || undefined,
        };
    }

    function previewCardOf(value: unknown): PreviewCard | undefined {
        if (!value || typeof value !== 'object') { return undefined; }
        var r = value as Record<string, unknown>;
        var previewUrl = strOf(r['previewUrl']);
        if (!previewUrl) { return undefined; }
        return {
            title: strOf(r['title']) || undefined,
            previewUrl: previewUrl,
            summary: strOf(r['summary']) || undefined,
        };
    }

    function isSafeRelativeURL(raw: string): boolean {
        return raw.length > 0 && raw.charAt(0) === '/' && raw.indexOf('//') !== 0;
    }

    function submitPendingAction(
        actionId: string,
        verb: 'confirm' | 'cancel',
        confirmBtn: HTMLButtonElement,
        cancelBtn: HTMLButtonElement,
        statusEl: HTMLElement
    ): void {
        confirmBtn.disabled = true;
        cancelBtn.disabled = true;
        statusEl.textContent = verb === 'confirm' ? '执行中…' : '正在取消…';
        var url = '/admin/ai/actions/' + encodeURIComponent(actionId) + '/' + verb;
        global.fetch(url, {
            method: 'POST',
            headers: {
                'Accept': 'application/json',
                'X-CSRF-Token': csrfToken(),
            },
        })
            .then(function (resp) {
                return resp.json().then(
                    function (body: WPHTTP<{ status?: string; statusCode?: number }> | null) { return { ok: resp.ok, code: resp.status, body: body }; },
                    function () { return { ok: resp.ok, code: resp.status, body: null }; }
                );
            })
            .then(function (res) {
                var data = res.body && res.body.data ? res.body.data : null;
                if (res.ok && data && data.status === 'executed') {
                    statusEl.textContent = '已执行完成（HTTP ' + String(data.statusCode || 200) + '）';
                    statusEl.className = 'ai-action-status is-done';
                    return;
                }
                if (res.ok && data && data.status === 'cancelled') {
                    statusEl.textContent = '已取消操作';
                    statusEl.className = 'ai-action-status is-cancelled';
                    return;
                }
                var msg = (res.body && typeof res.body.message === 'string' && res.body.message) ? res.body.message : ('请求失败（HTTP ' + String(res.code) + '）');
                statusEl.textContent = msg;
                statusEl.className = 'ai-action-status is-error';
            })
            .catch(function () {
                statusEl.textContent = '网络异常，请重试';
                statusEl.className = 'ai-action-status is-error';
                confirmBtn.disabled = false;
                cancelBtn.disabled = false;
            });
    }

    function renderActionConfirmCard(container: HTMLElement, card: ActionConfirmCard): void {
        var box = document.createElement('div');
        box.className = 'ai-action-card';
        box.setAttribute('data-action-id', card.actionId);

        var head = document.createElement('div');
        head.className = 'ai-action-head';
        var code = document.createElement('code');
        code.textContent = card.method + ' ' + card.path;
        head.appendChild(code);
        if (card.wouldAffectCount > 0) {
            var countBadge = document.createElement('span');
            countBadge.className = 'ai-action-count';
            countBadge.textContent = '影响 ' + String(card.wouldAffectCount) + ' 项';
            head.appendChild(countBadge);
        }
        box.appendChild(head);

        if (card.summary) {
            var summary = document.createElement('p');
            summary.className = 'ai-action-summary';
            summary.textContent = card.summary;
            box.appendChild(summary);
        }

        if (card.warnings && card.warnings.length > 0) {
            var ul = document.createElement('ul');
            ul.className = 'ai-action-warnings';
            card.warnings.forEach(function (w) {
                var li = document.createElement('li');
                li.textContent = w;
                ul.appendChild(li);
            });
            box.appendChild(ul);
        }

        var statusEl = document.createElement('p');
        statusEl.className = 'ai-action-status';

        var btns = document.createElement('div');
        btns.className = 'ai-action-btns';
        var confirmBtn = document.createElement('button');
        confirmBtn.type = 'button';
        confirmBtn.className = 'btn btn-sm btn-primary';
        confirmBtn.textContent = '确认执行';

        var cancelBtn = document.createElement('button');
        cancelBtn.type = 'button';
        cancelBtn.className = 'btn btn-sm';
        cancelBtn.textContent = '取消';

        confirmBtn.addEventListener('click', function () {
            submitPendingAction(card.actionId, 'confirm', confirmBtn, cancelBtn, statusEl);
        });
        cancelBtn.addEventListener('click', function () {
            submitPendingAction(card.actionId, 'cancel', confirmBtn, cancelBtn, statusEl);
        });
        btns.appendChild(confirmBtn);
        btns.appendChild(cancelBtn);

        if (card.previewUrl && isSafeRelativeURL(card.previewUrl)) {
            var link = document.createElement('a');
            link.className = 'btn btn-sm btn-ghost';
            link.href = card.previewUrl;
            link.target = '_blank';
            link.rel = 'noopener noreferrer';
            link.textContent = '预览工作台';
            btns.appendChild(link);
        }

        box.appendChild(btns);
        box.appendChild(statusEl);
        container.appendChild(box);
    }

    function renderPreviewCard(container: HTMLElement, card: PreviewCard): void {
        if (!isSafeRelativeURL(card.previewUrl)) { return; }
        var box = document.createElement('div');
        box.className = 'ai-preview-card';
        if (card.summary || card.title) {
            var p = document.createElement('p');
            p.className = 'ai-action-summary';
            p.textContent = card.summary || card.title || '';
            box.appendChild(p);
        }
        var link = document.createElement('a');
        link.className = 'btn btn-sm btn-ghost';
        link.href = card.previewUrl;
        link.target = '_blank';
        link.rel = 'noopener noreferrer';
        link.textContent = '打开预览';
        box.appendChild(link);
        container.appendChild(box);
    }

    /** 把一条 SSE data 收窄成增量形状；不是对象时返回 null。 */
    function chunkOf(value: unknown): FabChunk | null {
        if (!value || typeof value !== 'object') { return null; }
        var record = value as Record<string, unknown>;
        return {
            kind: strOf(record['kind']),
            text: strOf(record['text']),
            answer: strOf(record['answer']),
            note: strOf(record['note']),
            actionConfirm: actionConfirmOf(record['actionConfirm']),
            preview: previewCardOf(record['preview']),
        };
    }

    /** 过滤掉收窄失败（null）的条目。 */
    function notNull<T>(value: T | null): value is T {
        return value !== null;
    }

    /** 把历史接口的一条记录收窄成视图形状。 */
    function historyItemOf(value: unknown): FabHistoryItem | null {
        if (!value || typeof value !== 'object') { return null; }
        var record = value as Record<string, unknown>;
        var labels = record['imageLabels'];
        return {
            role: strOf(record['role']),
            text: strOf(record['text']),
            reasoning: strOf(record['reasoning']),
            imageLabels: Array.isArray(labels) ? labels.map(strOf) : undefined,
        };
    }

    // handleChunk 处理一条 SSE 数据（cur 是 beginTurn 返回的当前轮节点）。
    function handleChunk(root: FabHost, chunk: FabChunk, cur: FabTurn) {
        var answer = cur.answer;
        switch (chunk.kind) {
        case 'reasoning':
            if (cur.think) { cur.think.hidden = false; }
            appendText(cur.thinkBody, chunk.text);
            break;
        case 'text':
            setState(root, '');
            appendText(answer, chunk.text);
            break;
        case 'tool':
            // 工具进展是状态行，不是回答内容：写进回答区会与正文混在一起，
            // 而且收尾时要清掉（它描述的是过程，不是结论）。
            setState(root, chunk.text);
            break;
        case 'action_confirm':
            setState(root, '');
            if (chunk.actionConfirm && cur.cards) {
                renderActionConfirmCard(cur.cards, chunk.actionConfirm);
            }
            break;
        case 'preview':
            if (chunk.preview && cur.cards) {
                renderPreviewCard(cur.cards, chunk.preview);
            }
            break;
        case 'error':
            setState(root, '');
            if (answer) {
                var p = document.createElement('p');
                p.className = 'ai-fab-error';
                p.setAttribute('role', 'alert');
                p.textContent = chunk.text;
                answer.appendChild(p);
            }
            break;
        case 'done':
            setState(root, '');
            // 用服务端的完整正文**校准**逐字拼出来的那份：两者不一致说明
            // 增量累积漏了或多了（本身就是缺陷信号，但用户不该因此看到半截回答）。
            if (answer && typeof chunk.answer === 'string' && chunk.answer !== '') {
                answer.textContent = chunk.answer;
            }
            if (chunk.note && answer) {
                var note = document.createElement('p');
                note.className = 'ai-fab-note';
                note.textContent = chunk.note;
                answer.appendChild(note);
            }
            break;
        }
    }

    // readStream 消费 SSE 正文。分帧规则按协议：两条换行分隔一个事件，
    // 每个事件里可能有多个 data: 行（按顺序拼接）。
    function readStream(
        root: FabHost,
        reader: ReadableStreamDefaultReader<Uint8Array>,
        done: () => void,
        cur: FabTurn
    ): Promise<void> {
        var buffer = '';
        var decoder = new TextDecoder('utf-8');

        function pump(): Promise<void> {
            return reader.read().then(function (result) {
                if (result.done) { done(); return; }
                buffer += decoder.decode(result.value, { stream: true });
                var idx;
                while ((idx = buffer.indexOf('\n\n')) >= 0) {
                    var block = buffer.slice(0, idx);
                    buffer = buffer.slice(idx + 2);
                    var payload = '';
                    block.split('\n').forEach(function (line) {
                        line = line.replace(/\r$/, '');
                        if (line.indexOf('data:') === 0) {
                            payload += line.slice(5).replace(/^ /, '');
                        }
                    });
                    if (!payload) { continue; }
                    try {
                        // 外部输入：先按 unknown 收窄成对象，再当作增量形状使用。
                        var chunk = chunkOf(JSON.parse(payload));
                        if (chunk) { handleChunk(root, chunk, cur); }
                    } catch (e) {
                        // 坏片跳过：与协议层同一条规矩，已经显示出来的部分不该被丢掉。
                    }
                }
                return pump();
            });
        }
        return pump();
    }

    function ask(root: FabHost) {
        var found = inputOf(root);
        if (!found) { return; }
        // 收窄后的值提到局部常量：finish / fail 稍后执行，不能依赖这里的空值判断。
        var input = found;
        var text = input.value.trim();
        if (!text) { return; }
        var draft = text;

        // 图片在**发出去之前**先取快照，且必须取在 beginTurn 之前：
        // 气泡上的标识行由 beginTurn 画，而 finish() 里会 clearImages 把列表清掉。
        // 取晚了（或忘了提升）的表现是——图发得出去、模型也答对了，只有气泡下
        // 少一行标识，看起来像「这条消息本来就没带图」。
        var pendingImages = imagesOf(root);
        var imageLabels = pendingImages.map(function (it) { return it.label; });

        var cur = beginTurn(root, draft, imageLabels);
        if (!cur) { return; }
        var turn: FabTurn = cur;
        // 带 data-ai-fab-dock 的实例（概览页那只会常驻的提问框）：提问期间给根加
        // .is-asking —— 它的作用是**收起下面那三块数据**（CSS 里的相邻兄弟选择器），
        // 而不是把这个提问框挪到页面底部。挪位置的做法会把卡片与图表留在视口里
        // 跟回答抢地方，用户说的「一直占着概览卡片和图标的空间」就是它。
        if (root.hasAttribute('data-ai-fab-dock')) {
            root.classList.add('is-asking');
            // 记一笔「刚在概览页提过问」：用户随后点进订单 / 商品页时，
            // 悬浮球要自动展开并把同一段会话接上（见 init 里的 CONTINUE_KEY 分支）。
            try { global.sessionStorage.setItem(CONTINUE_KEY, '1'); } catch (e) { /* 隐私模式下忽略 */ }
        }
        setState(root, root.getAttribute('data-thinking-label') || '');
        setBusy(root, true);
        // 先清空再发：见文件头第 1 条。高度一并收回去 —— 否则发完还占着
        // 刚才那份长文本的高度，看起来像输入框里还有东西。
        input.value = '';
        autoGrow(input);

        var controller = new AbortController();
        root.__fabAbort = controller;

        var params = new URLSearchParams();
        params.set('input', draft);
        params.set('ctxPath', location.pathname);
        params.set('ctxQuery', location.search);
        params.set('ctxTitle', document.title);
        if (pendingImages.length) {
            // form 里传数组只能是 JSON 字符串（URLSearchParams 对数组会摊成重复键，
            // 而服务端读的是单个字段）。
            params.set('images', JSON.stringify(pendingImages.map(function (it) { return it.uri; })));
            params.set('imageLabels', JSON.stringify(imageLabels));
        }

        function finish() {
            root.__fabAbort = null;
            setBusy(root, false);
            setState(root, '');
            // 发出去就把待发送列表清掉：不清的话下一句提问会把同一批图再发一遍，
            // 而用户以为自己只附了一次。图本身的标识已经画在那一轮的气泡上了。
            clearImages(root);
            // 焦点回到输入框：连着问两句是常见用法，让用户还得再点一次很烦。
            input.focus();
        }

        function fail(msg: string) {
            var answer = turn.answer;
            if (answer) {
                var p = document.createElement('p');
                p.className = 'ai-fab-error';
                p.setAttribute('role', 'alert');
                p.textContent = msg;
                answer.appendChild(p);
            }
            // 失败时把草稿填回去：一次网络抖动不该让用户刚写的那段话没了。
            if (!input.value) { input.value = draft; autoGrow(input); }
        }

        global.fetch('/admin/ai/ask/stream', {
            method: 'POST',
            headers: {
                'Content-Type': 'application/x-www-form-urlencoded',
                'X-CSRF-Token': csrfToken(),
            },
            body: params.toString(),
            signal: controller.signal,
        }).then(function (resp) {
            if (!resp.ok || !resp.body) {
                throw new Error('bad status');
            }
            return readStream(root, resp.body.getReader(), finish, turn);
        }).catch(function (err: unknown) {
            // abort 是用户主动停止，不是失败 —— 不弹错误、也不把草稿填回去。
            if (err instanceof Error && err.name === 'AbortError') { finish(); return; }
            fail(root.getAttribute('data-error-label') || '请求失败');
            finish();
        });
    }

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    WBUI.register(function (scope) {
        var roots = (scope || global.document).querySelectorAll<FabHost>('[data-ai-fab]');
        Array.prototype.forEach.call(roots, function (root: FabHost) {
            if (root.getAttribute('data-ai-fab-ready') === '1') { return; }
            root.setAttribute('data-ai-fab-ready', '1');

            // 概览页不显示悬浮球：那一页自己有常驻的提问框（[data-ai-fab-dock]）。
            // 两个入口同时出现会让人以为是两段会话，而它们本质上是同一个 ——
            // 同一个会话键、同一个历史接口，只是一个在页面里、一个浮在角落。
            // 从其它页回到概览页时球藏起来、页内框接上，是同一个道理的另一半。
            if ((scope || global.document).querySelector('[data-ai-fab-dock]')
                && !root.hasAttribute('data-ai-fab-dock')) {
                root.hidden = true;
                return;
            }

            // 从概览页提问后跳到别的页面：这条记录让悬浮球自动展开、会话接着上一轮，
            // 用户不需要再点一下球才知道「它还记着我刚问的」。
            var continued = false;
            try {
                continued = global.sessionStorage.getItem(CONTINUE_KEY) === '1';
                if (continued) { global.sessionStorage.removeItem(CONTINUE_KEY); }
            } catch (e) { /* 隐私模式下忽略 */ }

            // 铺历史：会话在服务端一直是连着的，界面每次却从空白开始 ——
            // 把已有的对话放回来，用户才知道它记得上一轮（见 loadHistory）。
            loadHistory(root);
            // 跨页接续只对**悬浮球**有效：概览页那个常驻框是页面的一部分，
            // 它跟着页面一起加载，没有「球要不要弹开」这回事 —— 由它去读这个键
            // 会把「刷新概览页」误当成「从别页跳回来」。
            if (continued && !root.hasAttribute('data-ai-fab-dock')) { open(root); }

            // 表单只由按钮点击与 Enter 键触发流式提问；拦截原生 submit，避免浏览器刷新页面。
            var form = root.querySelector<HTMLFormElement>('[data-ai-fab-form]');
            if (form) {
                form.addEventListener('submit', function (e) { e.preventDefault(); });
            }

            var btn = buttonOf(root);
            if (btn) {
                btn.addEventListener('click', function () {
                    var panel = panelOf(root);
                    if (panel && panel.hidden) { open(root); } else { close(root); }
                });
            }
            // 概览页的「继续上次对话」：把上一轮回答重新铺开（加 is-asking，
            // 那三块数据随之让位）。它是 loadHistory 不自动展开之后的对应入口 ——
            // 历史仍然加载着，只是要用户点一下才显示。
            var resume = root.querySelector<HTMLElement>('[data-ai-fab-resume]');
            if (resume) {
                resume.addEventListener('click', function () {
                    root.classList.add('is-asking');
                    var scroller = root.querySelector<HTMLElement>('[data-ai-fab-body]');
                    if (scroller) { scroller.scrollTop = scroller.scrollHeight; }
                });
            }
            // 概览页的「关闭回答」：把这一页交还给概览数据（收起回答 + 用
            // 去掉 .is-asking 让那三块数据展开回来）。
            // 只收界面、**不删会话** —— 再问一句就是接着上一轮。
            var dismiss = root.querySelector<HTMLElement>('[data-ai-fab-dismiss]');
            if (dismiss) {
                dismiss.addEventListener('click', function () {
                    var turns = turnsOf(root);
                    if (turns) { turns.innerHTML = ''; }
                    root.classList.remove('is-asking');
                    var input = inputOf(root);
                    if (input) { input.focus(); }
                });
            }
            var closer = root.querySelector<HTMLElement>('[data-ai-fab-close]');
            if (closer) {
                closer.addEventListener('click', function () { close(root); });
            }

            var send = sendOf(root);
            if (send) {
                send.addEventListener('click', function (e) {
                    e.preventDefault();
                    ask(root);
                });
            }

            var stop = stopOf(root);
            if (stop) {
                stop.addEventListener('click', function (e) {
                    e.preventDefault();
                    if (root.__fabAbort) { root.__fabAbort.abort(); }
                });
            }

            var pick = pickOf(root);
            var file = fileOf(root);
            if (pick && file) {
                // 收窄后的值提到局部常量：监听器稍后执行，不能依赖这里的空值判断。
                var fileInput = file;
                pick.addEventListener('click', function (e) {
                    e.preventDefault();
                    fileInput.click();
                });
                fileInput.addEventListener('change', function () {
                    addImageFiles(root, fileInput.files);
                    // 清空 value：不然连选同一个文件两次时第二次不触发 change
                    //（值没变），表现是「再选一次没反应」。
                    fileInput.value = '';
                });
            }

            var input = inputOf(root);
            if (input) {
                // 粘贴图片：与选文件等价的一条路，且是用户最自然的动作。
                // 剪贴板里同时有文字与图片时**不拦默认行为** —— 文字照常进输入框，
                // 两种内容一起收到才是用户预期的结果。
                input.addEventListener('paste', function (e: ClipboardEvent) {
                    var dt = e.clipboardData;
                    if (!dt || !dt.files || !dt.files.length) { return; }
                    var picked: File[] = [];
                    Array.prototype.forEach.call(dt.files, function (f: File) {
                        if (f && f.type && f.type.indexOf('image/') === 0) { picked.push(f); }
                    });
                    if (picked.length) { addImageFiles(root, picked); }
                });
                input.addEventListener('keydown', function (e) {
                    // Enter 发送、Shift+Enter 换行。中文输入法组字期间要放过 ——
                    // 否则用拼音打字时每按一次选词键都会把半截问题发出去。
                    if (e.key !== 'Enter' || e.shiftKey || e.isComposing || e.keyCode === 229) { return; }
                    e.preventDefault();
                    ask(root);
                });
                // 输入框随内容增高（概览页把它压到一行高，长问题要能自己撑开）。
                input.addEventListener('input', function () { autoGrow(input); });
                autoGrow(input);
            }

            // 快捷提问：点了**填进输入框**，不直接发出去。
            // 直接发的话用户没有机会改措辞，而这些示例只是起点。
            Array.prototype.forEach.call(root.querySelectorAll<HTMLElement>('[data-ai-fab-chip]'), function (chip: HTMLElement) {
                chip.addEventListener('click', function () {
                    var input = inputOf(root);
                    if (!input) { return; }
                    input.value = (chip.textContent || '').trim();
                    autoGrow(input);
                    input.focus();
                });
            });

            // Esc 关面板：与后台的抽屉 / 弹窗同一套键盘约定。
            root.addEventListener('keydown', function (e) {
                if (e.key === 'Escape') { close(root); }
            });
        });
    });
})(window as WBUIGlobalHost);
