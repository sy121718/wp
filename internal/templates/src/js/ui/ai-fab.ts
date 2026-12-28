import { checkTarget } from './ai-target.js';
import { isRoleMatch } from './ai-role.js';
import { bindGuide } from './ai-fab-guide.js';
import { readModelChoice } from './ai-model-choice.js';

/* ai-fab.js — 全局 AI 悬浮球。
 *
 * 用 fetch 和 ReadableStream 向同一节点追加增量，保留输入框与滚动位置。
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
    type FabChunk = Omit<import('./application-json.generated.d.ts').FabStreamChunk, 'text' | 'answer' | 'note'> & {
        text: string;
        answer: string;
        note: string;
    };
    type FabHistoryItem = import('./browser-contracts.generated.d.ts').DialogueTurn;
    type FabHistory = import('./browser-contracts.generated.d.ts').FabHistoryResp;

    // 宿主元素：闭包外的状态挂在节点上，避免两个悬浮球互相串数据。
    interface FabHost extends HTMLElement {
        /** 当前待发送图片。 */
        __fabImages?: FabImage[];
        __fabGuide?: ReturnType<typeof bindGuide>;
        /** 在途请求的取消句柄。 */
        __fabAbort?: AbortController | null;
        __fabScope?: string | null;
        __checkingTarget?:boolean;
        __confirmTarget?:string;
        __fabSelection?: { range: Range; url: string };
        __fabQuote?: { text: string; url: string };
    }

    // 首次按下悬浮按钮时仅固定选区。用户点击引用前不提取文字。
    const privateAreas = '[data-ai-fab], input, textarea, select, button, [contenteditable], [hidden], [inert], '
        + '[aria-hidden="true"], [data-sensitive], [data-private], [data-secret], [data-token], [data-password], '
        + '[id*="password" i], [id*="secret" i], [id*="token" i], [id*="api-key" i], '
        + '[class*="password" i], [class*="secret" i], [class*="token" i], [class*="api-key" i], '
        + 'script, style, template, noscript, [role="textbox"]';

    function visibleText(range: Range): string {
        const parent = range.commonAncestorContainer;
        const start = parent instanceof Element ? parent : parent.parentElement;
        if (!start?.isConnected || start.closest(privateAreas) || !range.getClientRects().length) return '';
        const walker = document.createTreeWalker(start, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT, {
            acceptNode: node => range.intersectsNode(node) ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_REJECT
        });
        let units = 0;
        let visited = 0;
        for (let node: Node | null = start; node; node = walker.nextNode()) {
            if (++visited > 500) return '';
            if (node instanceof Element) {
                if (node.matches(privateAreas) || !node.checkVisibility({checkOpacity:true,checkVisibilityCSS:true})) return '';
            } else if (node instanceof Text) {
                const from = node === range.startContainer ? range.startOffset : 0;
                const to = node === range.endContainer ? range.endOffset : node.length;
                units += to - from;
                if (units > 4000) return '';
            }
        }
        const text = range.toString().trim();
        if (Array.from(text).length > 2000 || /(?:bearer\s+|sk-[a-z0-9_-]{8,}|eyJ[\w-]+\.\w+\.|(?:密钥|口令|令牌|密码|验证码|api[_ -]?key|token|password|secret)\s*[:：=]|-----BEGIN.*PRIVATE KEY)/i.test(text)) return '';
        return text;
    }

    function resetQuote(root: FabHost) {
        root.__fabQuote = undefined;
        root.__fabSelection = undefined;
        const quote = root.querySelector<HTMLElement>('[data-ai-fab-quote]');
        const preview = root.querySelector<HTMLElement>('[data-ai-fab-quote-box]');
        const body = root.querySelector<HTMLElement>('[data-ai-fab-quote-text]');
        if (body) body.textContent = '';
        if (preview) preview.hidden = true;
        if (quote) quote.hidden = true;
    }

    function offerQuote(root: FabHost) {
        const quote = root.querySelector<HTMLElement>('[data-ai-fab-quote]');
        if (!quote) return;
        const selection = document.getSelection();
        if (!root.__fabSelection && selection?.rangeCount === 1 && !selection.isCollapsed) {
            root.__fabSelection = { range: selection.getRangeAt(0).cloneRange(), url: location.href };
        }
        quote.hidden = !root.__fabSelection || root.__fabSelection.url !== location.href || !!root.__fabQuote;
    }

    function bindQuote(root: FabHost) {
        const quote = root.querySelector<HTMLButtonElement>('[data-ai-fab-quote]');
        const preview = root.querySelector<HTMLElement>('[data-ai-fab-quote-box]');
        const body = root.querySelector<HTMLElement>('[data-ai-fab-quote-text]');
        if (!quote || !preview || !body) return;
        quote.addEventListener('click', () => {
            const selected = root.__fabSelection;
            const text = selected?.url === location.href ? visibleText(selected.range) : '';
            resetQuote(root);
            if (!text) {
                setState(root, root.dataset.aiFabQuoteError || '');
                return;
            }
            root.__fabQuote = { text, url: location.href };
            body.textContent = text;
            preview.hidden = false;
            setState(root, '');
        });
        root.querySelector('[data-ai-fab-unquote]')?.addEventListener('click', () => resetQuote(root));
    }

    type WritingField = HTMLInputElement | HTMLTextAreaElement;
    type WritingTarget = {
        field: WritingField;
        form: HTMLFormElement;
        name: string;
        label: string;
        value: string;
        version: number;
        identity: string;
    };
    const options = new WeakMap<HTMLOptionElement | HTMLInputElement, WritingField>();
    const versions = new WeakMap<WritingField, number>();
    const writingNames = new Set(['title', 'subtitle', 'description', 'shortDescription', 'summary', 'excerpt',
        'seoTitle', 'seoDescription', 'metaTitle', 'metaDescription', 'altText', 'focusKeyword', 'featuredImageAlt']);

    function eligible(field: WritingField): boolean {
        const form = field.form;
        if (!field.isConnected || !form || form.method !== 'post' || typeof form.action !== 'string' ||
            !(field instanceof HTMLTextAreaElement || field.type === 'text') || field.readOnly || field.matches(':disabled') ||
            field.closest('[data-ai-fab], [hidden], [inert], [aria-hidden=true], [aria-disabled=true], [data-private], [data-sensitive], [data-secret]') ||
            /password|secret|token|credential|api.?key|one-time-code|credit.?card|cc-|username|email/i.test(field.id + ' ' + field.autocomplete)) return false;
        let action: URL;
        try { action = new URL(form.action); } catch { return false; }
        if (action.origin !== location.origin || action.username || action.password || !/^https?:$/.test(action.protocol)) return false;
        // name 一类通用字段必须与实际表单动作绑定，避免把账号名称等当作文案。
        const path = action.pathname;
        if (!writingNames.has(field.name) &&
            !(field.name === 'name' && (path === '/api/product/update' || path === '/api/product/create')) &&
            !(field.name === 'alt' && path === '/admin/media/edit') &&
            !(field.name === 'subject' && path === '/admin/mail/campaign/save') &&
            !(field.name === 'welcomeText' && path === '/api/livechat/settings')) return false;
        return form.elements.namedItem(field.name) === field &&
            field.checkVisibility({checkOpacity:true, checkVisibilityCSS:true}) && field.getClientRects().length > 0;
    }

    function targetOf(root: FabHost) {
        return root.querySelector<HTMLSelectElement>('[data-ai-fab-target]');
    }

    function choice(root: FabHost) {
        const template = root.querySelector<HTMLTemplateElement>('[data-ai-fab-option]')!;
        const label = template.content.firstElementChild!.cloneNode(true) as HTMLLabelElement;
        return {label, check:label.querySelector('input')!, text:label.querySelector('span')!};
    }

    function showHint(root: FabHost) {
        const select = targetOf(root);
        const first = select && options.get(select.selectedOptions[0]);
        const hint = root.querySelector<HTMLElement>('[data-ai-fab-hint]');
        if (hint) hint.hidden = !first;
        const more = root.querySelector<HTMLDetailsElement>('[data-ai-fab-more]');
        const list = more?.querySelector('[data-ai-fab-fields]');
        if (!more || !list || !select) return;
        list.replaceChildren();
        more.open = false;
        if (first) for (const option of Array.from(select.options)) {
            const other = options.get(option);
            if (!other || other === first || other.form !== first.form || !eligible(other)) continue;
            const {label, text, check} = choice(root);
            text.textContent = option.text;
            options.set(check, other);
            list.append(label);
        }
        more.hidden = !list.childElementCount;
    }

    function listTargets(root: FabHost) {
        const select = targetOf(root);
        const group = root.querySelector<HTMLElement>('[data-ai-fab-writing]');
        if (!select || !group) return;
        select.options.length = 1;
        document.querySelectorAll<WritingField>('input[name],textarea[name]').forEach(field => {
            if (!eligible(field)) return;
            const visibleLabel = Array.from(field.labels?.[0]?.childNodes || []).filter(node => node instanceof Text)
                .map(node => node.textContent).join('').trim();
            const label = field.getAttribute('aria-label') || visibleLabel || field.name;
            const option = new Option(label, String(select.options.length));
            options.set(option, field);
            select.add(option);
            if (!versions.has(field)) {
                versions.set(field, 0);
                const changed = () => versions.set(field, (versions.get(field) || 0) + 1);
                field.addEventListener('input', changed);
                field.addEventListener('change', changed);
            }
        });
        group.hidden = select.options.length <= 1;
        select.value = '';
        showHint(root);
    }

    // 记录本地表单身份。原值、修订号和记录 ID 不进入模型请求。
    function identity(field: WritingField, form: HTMLFormElement): string {
        const keys = ['id', 'version', 'revision', 'updatedAt', 'project', 'projectId', 'site', 'siteId'];
        return JSON.stringify([location.href, form.action, form.id, field.id, field.type, field.minLength, field.maxLength,
            field.required, field.getAttribute('pattern'), ...keys.map(key => {
                const input = form.elements.namedItem(key);
                return input instanceof HTMLInputElement || input instanceof HTMLSelectElement ? input.value : null;
            })]);
    }

    function snapshot(root: FabHost): WritingTarget[] | null {
        const option = targetOf(root)?.selectedOptions[0];
        if (!option?.value) return [];
        const selected = [option, ...Array.from(root.querySelectorAll<HTMLInputElement>('[data-ai-fab-fields] input:checked'))];
        const targets: WritingTarget[] = [];
        for (const control of selected) {
            const field = options.get(control);
            if (!field?.form || !eligible(field) || currentScope(field.form) !== root.__fabScope ||
                (targets.length && field.form !== targets[0].form) || targets.some(t => t.name === field.name)) return null;
            targets.push({field, form:field.form, name:field.name, value:field.value, version:versions.get(field) || 0,
                identity:identity(field,field.form), label:control instanceof HTMLOptionElement ? control.text : control.parentElement!.textContent || field.name});
        }
        return targets;
    }

    function fresh(root: FabHost, target: WritingTarget): boolean {
        const {field, form} = target;
        return root.isConnected && field.form === form && eligible(field) && currentScope() === root.__fabScope &&
            currentScope(form) === root.__fabScope && field.name === target.name && field.value === target.value &&
            versions.get(field) === target.version && identity(field, form) === target.identity;
    }

    // 只接受完整的有序数组。响应不能提供定位字段的选择器，也不能让部分有效结果跳过校验。
    function readSuggestions(targets: WritingTarget[], answer: string): string[] | null {
        if (!answer.trim() || answer.length > 65536) return null;
        let rows: unknown = [[targets[0].name, answer]];
        if (targets.length > 1) {
            try { rows = JSON.parse(answer); } catch { return null; }
        }
        if (!Array.isArray(rows) || rows.length !== targets.length) return null;
        const values: string[] = [];
        for (const [i,target] of targets.entries()) {
            const pair: unknown = rows[i];
            if (!Array.isArray(pair) || pair.length !== 2 || pair[0] !== target.name || typeof pair[1] !== 'string') return null;
            const field = target.field;
            const text = pair[1];
            if (!text.trim() || /[<>]|[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f]/.test(text) ||
                text.length > (field.maxLength >= 0 ? field.maxLength : field instanceof HTMLInputElement ? 512 : 8192) ||
                text.length < field.minLength || (field instanceof HTMLInputElement && /[\r\n]/.test(text))) return null;
            const probe = field.cloneNode(false) as WritingField;
            probe.value = text;
            if (!probe.validity.valid) return null;
            values.push(text);
        }
        return values;
    }

    function offerApply(root: FabHost, turn: FabTurn, targets: WritingTarget[], answer: string) {
        const multi = targets.length > 1;
        const values = readSuggestions(targets, answer);
        if (multi) turn.answer.textContent = '';
        if (!values || !targets.every(t => fresh(root,t))) {
            const invalid = multi ? root.dataset.aiFabBadResult : root.dataset.aiFabInvalid;
            turn.answer.textContent = (values ? root.dataset.aiFabStale : invalid) || '';
            return;
        }
        const template = root.querySelector<HTMLTemplateElement>(multi ? '[data-ai-fab-batch]' : '[data-ai-fab-apply-template]');
        if (!template) return;
        const controls = template.content.cloneNode(true) as DocumentFragment;
        const button = controls.querySelector('button')!;
        const status = controls.querySelector('small')!;
        const checks: HTMLInputElement[] = [];
        if (multi) {
            const list = controls.querySelector('[data-ai-fab-preview-list]')!;
            targets.forEach((target,i) => {
                const {label, text, check} = choice(root);
                const name = document.createElement('strong');
                name.textContent = target.label;
                text.append(name, values[i]);
                checks.push(check);
                check.addEventListener('change', () => { button.disabled = !checks.some(c => c.checked); });
                list.append(label);
            });
        } else button.querySelector('span')!.textContent = targets[0].label;
        button.addEventListener('click', () => {
            button.disabled = true;
            checks.forEach(c => { c.disabled = true; });
            if (!turn.cards.isConnected || !targets.every(t => fresh(root,t))) {
                status.textContent = root.dataset.aiFabStale || '';
                return;
            }
            const selected: WritingField[] = [];
            targets.forEach(({field},i) => {
                if (multi && !checks[i].checked) return;
                field.value = values[i];
                selected.push(field);
            });
            for (const field of selected) {
                field.dispatchEvent(new Event('input', { bubbles: true }));
                field.dispatchEvent(new Event('change', { bubbles: true }));
            }
            status.textContent = root.dataset.aiFabApplied || '';
        }, {once:true});
        turn.cards.appendChild(controls);
        const body = root.querySelector<HTMLElement>('[data-ai-fab-body]');
        if (body) body.scrollTop = body.scrollHeight;
    }

    function selectedModel(root: FabHost) {
        const {providerKey, model} = readModelChoice();
        const label = root.querySelector<HTMLElement>('[data-ai-fab-model]');
        const display = model && providerKey ? providerKey + ' / ' + model : root.dataset.aiFabDefault || '';
        const changed = !!label && label.textContent !== display;
        if (label) label.textContent = display;
        return { providerKey, model, changed };
    }

    function panelOf(root: FabHost): HTMLElement | null { return root.querySelector<HTMLElement>('[data-ai-fab-panel]'); }
    function buttonOf(root: FabHost): HTMLButtonElement | null { return root.querySelector<HTMLButtonElement>('[data-ai-fab-toggle]'); }
    function inputOf(root: FabHost): HTMLTextAreaElement | null { return root.querySelector<HTMLTextAreaElement>('[data-ai-fab-input]'); }

    // autoGrow 让多行输入框随内容长高（高度由 CSS 的 max-height 约束）。
    //
    // 先把高度归零再读 scrollHeight：不归零时 scrollHeight 取「内容高度」与
    // 「当前高度」的较大者，于是删掉几行之后框**不会缩回去** —— 用户看到的是
    // 一个删空了却还占着半屏的输入框。
    function autoGrow(input: HTMLTextAreaElement | null) {
        if (!input || input.tagName !== 'TEXTAREA') { return; }
        input.style.height = 'auto';
        input.style.height = input.scrollHeight + 'px';
    }
    function sendOf(root: FabHost): HTMLButtonElement | null { return root.querySelector<HTMLButtonElement>('[data-ai-fab-send]'); }
    function stopOf(root: FabHost): HTMLButtonElement | null { return root.querySelector<HTMLButtonElement>('[data-ai-fab-stop]'); }
    function stateOf(root: FabHost): HTMLElement | null { return root.querySelector<HTMLElement>('[data-ai-fab-state]'); }
    function attachOf(root: FabHost): HTMLElement | null { return root.querySelector<HTMLElement>('[data-ai-fab-attach]'); }
    function pickOf(root: FabHost): HTMLElement | null { return root.querySelector<HTMLElement>('[data-ai-fab-pick]'); }
    function fileOf(root: FabHost): HTMLInputElement | null { return root.querySelector<HTMLInputElement>('[data-ai-fab-file]'); }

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
                list.push({ label: file.name || root.dataset.aiFabImage || '', uri: String(reader.result || '') });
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

    // 仅传明确的工程、站点标识。两种路由拼法或主表单声明相互冲突时，禁止退回全局会话。
    function currentScope(form?: HTMLFormElement): string | null {
        const query = new URLSearchParams(location.search);
        const scope = new URLSearchParams();
        const forms = new Set<HTMLFormElement>(document.querySelectorAll<HTMLFormElement>(
            'form#product-edit-main, form#product-create-form, form#article-form, form#article-new-form, form#livechat-settings-form'));
        if (form) forms.add(form);
        for (const target of forms) {
            if (target.method !== 'post' || typeof target.action !== 'string' || !target.action.startsWith(location.origin + '/')) return null;
        }
        for (const key of ['project', 'site']) {
            const names = [key+'Id', key];
            const values = new Set(names.flatMap(name => query.getAll(name)).filter(Boolean));
            for (const target of forms) {
                for (const name of names) {
                    const field = target.elements.namedItem(name);
                    if (!field) continue;
                    if (!(field instanceof HTMLInputElement && field.type === 'hidden') && !(field instanceof HTMLSelectElement)) return null;
                    if (field.value) values.add(field.value);
                }
            }
            if (values.size > 1) return null;
            const [id] = values;
            if (id) {
                if (!/^[A-Za-z0-9_-]{1,64}$/.test(id) || (key === 'site' && !scope.has('projectId'))) return null;
                scope.set(key+'Id', id);
            }
        }
        return scope.toString();
    }

    function syncScope(root: FabHost) {
        const scope = currentScope();
        if (scope === root.__fabScope) return;
        if (root.__fabScope !== undefined) resetQuote(root);
        root.__fabScope = scope;
        root.__confirmTarget=undefined;
        root.__fabAbort?.abort();
        turnsOf(root)?.replaceChildren();
        clearImages(root);
        setState(root, scope === null ? root.dataset.aiFabScopeError || '' : '');
        if (scope !== null) loadHistory(root, scope);
    }

    function open(root: FabHost) {
        var panel = panelOf(root);
        var btn = buttonOf(root);
        if (!panel) { return; }
        if (btn?.hasAttribute('data-guide-resume')) {
            const launch = btn.dataset.guideResume === 'launch';
            const create = btn.dataset.guideResume === 'create';
            btn.removeAttribute('data-guide-resume');
            const checkScope = btn.hasAttribute('data-guide-check');
            btn.removeAttribute('data-guide-check');
            if (launch ? !root.__fabGuide?.launch?.open() : !root.__fabGuide?.resume(create, checkScope)) return;
        } else if (root.__fabGuide?.launch?.active() && !root.__fabGuide.launch.open()) {
            root.__fabGuide.close();
        }
        panel.hidden = false;
        syncScope(root);
        if (!root.__fabAbort) {
            offerQuote(root);
            selectedModel(root);
            listTargets(root);
        }
        if (btn) btn.setAttribute('aria-expanded', 'true');
        var input = inputOf(root);
        if (root.__fabGuide?.launch?.active()) {
            root.querySelector<HTMLButtonElement>('[data-launch-pick][aria-expanded="true"]')?.focus();
        } else if (input) { input.focus(); }
    }

    function close(root: FabHost) {
        var panel = panelOf(root);
        var btn = buttonOf(root);
        if (!panel) { return; }
        resetQuote(root);
        root.__fabGuide?.minimize();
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
    function beginTurn(root: FabHost, userText: string, imageLabels: string[] | null): FabTurn | null {
        const turns = turnsOf(root);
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
    function loadHistory(root: FabHost, scope: string) {
        const turns = turnsOf(root);
        const url = root.dataset.aiFabHistoryUrl;
        if (!turns || !url) return;
        global.fetch(scope ? url + '?' + scope : url, { credentials: 'same-origin', cache:'no-store', redirect:'error', headers: { 'Accept': 'application/json' } })
            .then(function (resp) {
                if (!resp.ok) return null;
                return WBUI.writeBase!.readJSON(resp).then(function (body) { return body as WPHTTP<FabHistory>; }).catch(function () { return null; });
            })
            .then(function (body: WPHTTP<FabHistory> | null) {
                var raw = Array.isArray(body?.data?.items) ? body.data.items : null;
                var items = raw ? raw.map(historyItemOf).filter(notNull) : null;
                if (!items || !items.length) { return; }
                if (currentScope() !== scope || !root.isConnected || turns.childElementCount || body?.code !== 200) return;
                // 一条提问后面可能没有回答（上一轮中断了）：那就只画提问，
                // 不要凭空造一个空回答块。
                var pending: FabHistoryItem | null = null;
                for (const it of items) {
                    if (it.role === 'user') {
                        pending = it;
                        continue;
                    }
                    const turn = appendTurn(root, pending?.text || '', it.text, it.reasoning || '', pending?.imageLabels || null);
                    showFabRole(root, turn, pending?.roleMatch);
                    pending = null;
                }
                if (pending) showFabRole(root, beginTurn(root, pending.text, pending.imageLabels || null), pending.roleMatch);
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
                icon.textContent = '▧';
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
        const targets = targetOf(root);
        if (targets) targets.disabled = busy;
        root.querySelectorAll<HTMLInputElement>('[data-ai-fab-fields] input').forEach(field => {field.disabled = busy;});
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
        return raw.length > 0 && raw.charAt(0) === '/' && raw.indexOf('//') !== 0 && !/[\\\x00-\x20]/.test(raw);
    }

    function submitPendingAction(
        labels: DOMStringMap,
        actionId: string,
        verb: 'confirm' | 'cancel',
        confirmBtn: HTMLButtonElement,
        cancelBtn: HTMLButtonElement,
        statusEl: HTMLElement
    ): void {
        confirmBtn.disabled = true;
        cancelBtn.disabled = true;
        if (!labels.actionBase) return;
        statusEl.textContent = (verb === 'confirm' ? labels.working : labels.cancelling) || '';
        var url = labels.actionBase + encodeURIComponent(actionId) + '/' + verb;
        global.fetch(url, {
            method: 'POST',
            credentials: 'same-origin',
            redirect: 'error',
            headers: {
                'Accept': 'application/json',
                'X-CSRF-Token': WBUI.pageToken(),
            },
        })
            .then(function (resp) {
                var reader = WBUI.writeBase!.readJSON(resp);
                return reader.then(
                    function (body) { return { ok: resp.ok, code: resp.status, body: body as WPHTTP<{ status?: string; statusCode?: number }> }; },
                    function () { return { ok: resp.ok, code: resp.status, body: null }; }
                );
            })
            .then(function (res) {
                var data = res.body && res.body.data ? res.body.data : null;
                if (res.ok && data && data.status === 'executed') {
                    statusEl.textContent = labels.done || '';
                    statusEl.className = 'ai-action-status is-done';
                    return;
                }
                if (res.ok && data && data.status === 'cancelled') {
                    statusEl.textContent = labels.cancelled || '';
                    statusEl.className = 'ai-action-status is-cancelled';
                    return;
                }
                var msg = (res.body && typeof res.body.message === 'string' && res.body.message) ? res.body.message : (labels.failed || '');
                statusEl.textContent = msg;
                statusEl.className = 'ai-action-status is-error';
            })
            .catch(function () {
                statusEl.textContent = labels.network || '';
                statusEl.className = 'ai-action-status is-error';
                confirmBtn.disabled = false;
                cancelBtn.disabled = false;
            });
    }

    function renderActionConfirmCard(root: FabHost, container: HTMLElement, card: ActionConfirmCard): void {
        const template = root.querySelector<HTMLTemplateElement>('[data-ai-fab-action-template]');
        if (!template) return;
        const labels = template.dataset;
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
            countBadge.textContent = (labels.impact || '').replace('{count}', String(card.wouldAffectCount));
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

        const controls = template.content.cloneNode(true) as DocumentFragment;
        const btns = controls.querySelector<HTMLElement>('.ai-action-btns');
        const confirmBtn = controls.querySelector<HTMLButtonElement>('[data-ai-confirm]');
        const cancelBtn = controls.querySelector<HTMLButtonElement>('[data-ai-cancel]');
        const statusEl = controls.querySelector<HTMLElement>('.ai-action-status');
        if (!btns || !confirmBtn || !cancelBtn || !statusEl) return;
        confirmBtn.addEventListener('click', () => submitPendingAction(labels, card.actionId, 'confirm', confirmBtn, cancelBtn, statusEl));
        cancelBtn.addEventListener('click', () => submitPendingAction(labels, card.actionId, 'cancel', confirmBtn, cancelBtn, statusEl));
        if (card.previewUrl) appendPreview(root, btns, card.previewUrl);
        box.appendChild(controls);
        container.appendChild(box);
    }

    function appendPreview(root: FabHost, parent: HTMLElement, url: string) {
        if (!isSafeRelativeURL(url)) return;
        const template = root.querySelector<HTMLTemplateElement>('[data-ai-fab-preview-template]');
        const link = template?.content.querySelector('a')?.cloneNode(true);
        if (!(link instanceof HTMLAnchorElement)) return;
        link.href = url;
        parent.appendChild(link);
    }

    function renderPreviewCard(root: FabHost, container: HTMLElement, card: PreviewCard): void {
        if (!isSafeRelativeURL(card.previewUrl)) { return; }
        var box = document.createElement('div');
        box.className = 'ai-preview-card';
        if (card.summary || card.title) {
            var p = document.createElement('p');
            p.className = 'ai-action-summary';
            p.textContent = card.summary || card.title || '';
            box.appendChild(p);
        }
        appendPreview(root, box, card.previewUrl);
        container.appendChild(box);
    }

    /** 把一条 SSE data 收窄成增量形状；不是对象时返回 null。 */
    function chunkOf(value: unknown): FabChunk | null {
        if (!value || typeof value !== 'object') { return null; }
        var record = value as Record<string, unknown>;
        return {
            kind: strOf(record['kind']),
            roleMatch: isRoleMatch(record.roleMatch) ? record.roleMatch : undefined,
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
        if (record['role'] !== 'user' && record['role'] !== 'assistant') return null;
        var labels = record['imageLabels'];
        return {
            role: strOf(record['role']),
            roleMatch: isRoleMatch(record.roleMatch) ? record.roleMatch : undefined,
            text: strOf(record['text']),
            reasoning: strOf(record['reasoning']),
            imageLabels: Array.isArray(labels) ? labels.map(strOf) : undefined,
        };
    }

    function showFabRole(root: FabHost, turn: FabTurn | null, match: FabChunk['roleMatch']) {
        if (!turn || !match || (!match.name && match.source !== 'ambiguous')) return;
        const template = root.querySelector<HTMLTemplateElement>('[data-fab-role-note]');
        if (!template || turn.think.parentElement?.querySelector('[data-fab-role]')) return;
        const note = template.content.firstElementChild!.cloneNode(true) as HTMLElement;
        note.querySelector<HTMLElement>('[data-fab-role-name]')!.textContent = match.name || '';
        note.querySelector<HTMLElement>('[data-fab-role-hit]')!.hidden = !match.name;
        note.querySelector<HTMLElement>('[data-fab-role-conflict]')!.hidden = match.source !== 'ambiguous';
        if (match.skillKey) {
            const skill = note.querySelector<HTMLElement>('[data-fab-role-skill]')!;
            skill.textContent = (match.skillKey === 'knowledge_search' ? skill.dataset.kb : skill.dataset.repo) || '';
            skill.hidden = false;
        }
        turn.think.before(note);
    }

    // handleChunk 处理一条 SSE 数据（cur 是 beginTurn 返回的当前轮节点）。
    function handleChunk(root: FabHost, chunk: FabChunk, cur: FabTurn) {
        var answer = cur.answer;
        switch (chunk.kind) {
        case 'role_match':
            showFabRole(root, cur, chunk.roleMatch);
            break;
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
                renderActionConfirmCard(root, cur.cards, chunk.actionConfirm);
            }
            break;
        case 'preview':
            if (chunk.preview && cur.cards) {
                renderPreviewCard(root, cur.cards, chunk.preview);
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

    async function ask(root: FabHost) {
        var found = inputOf(root);
        if (!found) { return; }
        // 收窄后的值提到局部常量：finish / fail 稍后执行，不能依赖这里的空值判断。
        var input = found;
        var text = input.value.trim();
        const endpoint = root.dataset.aiFabUrl;
        if (!text || !endpoint || root.__fabAbort || root.__checkingTarget) return;
        const launch = root.__fabGuide?.launch;
        if (launch?.active()) {
            if (!launch.context()) {
                setState(root, root.dataset.aiFabStale || '');
                return;
            }
            if (targetOf(root)?.value || root.__fabQuote || imagesOf(root).length) {
                setState(root, root.querySelector<HTMLElement>('[data-guide]')?.dataset.guideTextOnly || '');
                return;
            }
        }
        if (!targetOf(root)?.value && !root.__fabQuote && !imagesOf(root).length && root.__fabGuide?.local(text)) {
            input.value = '';
            autoGrow(input);
            return;
        }
        if (root.__fabScope !== currentScope()) {
            syncScope(root);
            listTargets(root);
            setState(root, root.dataset.aiFabStale || '');
            return;
        }
        if (root.__fabScope == null) {
            setState(root, root.dataset.aiFabScopeError || '');
            return;
        }
        if (root.__fabQuote && root.__fabQuote.url !== location.href) {
            resetQuote(root);
            setState(root, root.dataset.aiFabStale || '');
            return;
        }
        const selected = selectedModel(root);
        if (selected.changed) {
            setState(root, root.dataset.aiFabChanged || '');
            return;
        }
        const targets = snapshot(root);
        if (!targets) {
            setState(root, root.dataset.aiFabStale || '');
            listTargets(root);
            return;
        }
        const scope=root.__fabScope;
        const params=new URLSearchParams(scope);
        const guide = !targets.length && root.__fabGuide?.context(text);
        let display=text;
        if(root.dataset.aiTarget && !guide && !launch?.active() && !targets.length && !root.__fabQuote && !imagesOf(root).length){
            root.__checkingTarget=true;
            try{
                const target=await checkTarget(root,text,params.get('projectId')||'',params.get('siteId')||'');
                if(!root.isConnected || currentScope()!==scope || input.value.trim()!==text || root.__fabQuote || imagesOf(root).length ||
                    targetOf(root)?.value || selectedModel(root).changed || launch?.active())return;
                if(target){
                    const label=[target.projectName,target.siteName].filter(Boolean).join(' / ');
                    const key=JSON.stringify([scope,text,target]);
                    if(!target.readOnly && root.__confirmTarget!==key){
                        root.__confirmTarget=key;
                        setState(root,label+' · '+(root.dataset.targetConfirm||''));return;
                    }
                    params.set('projectId',target.projectId);
                    params.set('siteId',target.siteId);
                    if(target.readOnly)params.set('readOnly','true');
                    display=label+' · '+text;
                }
            } catch(err){
                if(currentScope()===scope && input.value.trim()===text)setState(root,typeof err==='string'?err:root.dataset.aiFabScopeError||'');
                return;
            } finally {root.__checkingTarget=false;}
        }
        root.__confirmTarget=undefined;
        var draft = text;

        // 图片在**发出去之前**先取快照，且必须取在 beginTurn 之前：
        // 气泡上的标识行由 beginTurn 画，而 finish() 里会 clearImages 把列表清掉。
        // 取晚了（或忘了提升）的表现是——图发得出去、模型也答对了，只有气泡下
        // 少一行标识，看起来像「这条消息本来就没带图」。
        var pendingImages = imagesOf(root);
        var imageLabels = pendingImages.map(function (it) { return it.label; });

        var cur = beginTurn(root, display, imageLabels);
        if (!cur) { return; }
        var turn: FabTurn = cur;
        setState(root, root.getAttribute('data-thinking-label') || '');
        setBusy(root, true);
        // 先清空再发：见文件头第 1 条。高度一并收回去 —— 否则发完还占着
        // 刚才那份长文本的高度，看起来像输入框里还有东西。
        input.value = '';
        autoGrow(input);

        var controller = new AbortController();
        root.__fabAbort = controller;


        if (targets.length) params.set('writing', 'true');
        if (!targets.length && !guide && root.querySelector<HTMLInputElement>('[data-ai-fab-auto-role]')?.checked === false) {
            params.set('disableAutoRole', 'true');
        }
        if (guide) {
            params.set('guide', 'true');
            params.set('ctxTitle', guide);
        }
        if (root.__fabQuote) params.set('quote', root.__fabQuote.text);
        resetQuote(root);
        const multi = targets.length > 1;
        const instruction = multi ? '\n\n' + root.dataset.aiFabMulti + ' ' + JSON.stringify(targets.map(t => t.name)) : '';
        params.set('input', draft + instruction);
        if (multi) {
            const more = root.querySelector<HTMLDetailsElement>('[data-ai-fab-more]');
            if (more) more.open = false;
        }
        params.set('ctxPath', location.pathname);
        if (selected.providerKey && selected.model) {
            params.set('providerKey', selected.providerKey);
            params.set('model', selected.model);
        }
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

        try {
            const url = WBUI.assetURL('/static/js/ui/ai-stream.js');
            const { readEvents }: typeof import('./ai-stream.js') = await import(url);
            if (controller.signal.aborted || root.__fabAbort !== controller || !root.isConnected) return;
            if (currentScope() !== scope || !targets.every(t => fresh(root,t))) {
                fail(root.dataset.aiFabStale || '');
                return;
            }
            const resp = await global.fetch(endpoint, {
                redirect:'error',
                method: 'POST',
                headers: {
                    'Content-Type': 'application/x-www-form-urlencoded',
                    'X-CSRF-Token': WBUI.pageToken(),
                },
                body: params.toString(),
                signal: controller.signal,
            });
            if (!resp.ok || !resp.body || resp.headers.get('content-type')?.split(';')[0]?.trim() !== 'text/event-stream') {
                throw new Error('bad response');
            }
            let completed = false, answer = '', failed = false;
            await readEvents(resp.body, controller.signal, value => {
                if (!root.isConnected || root.__fabAbort !== controller || failed) return;
                if (currentScope() !== scope) { syncScope(root); return; }
                const chunk = chunkOf(value);
                if (!chunk || completed) throw new Error('invalid event');
                if (chunk.kind === 'error') failed = true;
                if (chunk.kind === 'done') {
                    completed = true;
                    answer = chunk.answer;
                }
                if ((targets.length || guide) && (chunk.kind === 'action_confirm' || chunk.kind === 'preview')) throw new Error('unexpected writing action');
                if (!multi || (chunk.kind !== 'text' && chunk.kind !== 'done')) handleChunk(root, chunk, turn);
            });
            if (controller.signal.aborted || root.__fabAbort !== controller || !root.isConnected) return;
            if (failed) {
                input.value = draft;
                autoGrow(input);
            } else if (!completed) {
                throw new Error('incomplete response');
            } else if (targets.length) {
                offerApply(root, turn, targets, answer);
            }
        } catch {
            if (!controller.signal.aborted && root.__fabAbort === controller) {
                fail(root.getAttribute('data-error-label') || '');
            }
        } finally {
            if (root.__fabAbort === controller) finish();
        }
    }

    var WBUI = (global.WBUI as WBUIRuntime | undefined) || (global.WBUI = {} as WBUIRuntime);
    WBUI.register(function (scope) {
        var roots = (scope || global.document).querySelectorAll<FabHost>('[data-ai-fab]');
        Array.prototype.forEach.call(roots, function (root: FabHost) {
            if (root.getAttribute('data-ai-fab-ready') === '1') { return; }
            root.setAttribute('data-ai-fab-ready', '1');

            root.__fabGuide = bindGuide(root, currentScope);
            bindQuote(root);
            targetOf(root)?.addEventListener('change', () => {
                if (targetOf(root)?.value) root.__fabGuide?.close();
                showHint(root);
            });

            // 表单只由按钮点击与 Enter 键触发流式提问；拦截原生 submit，避免浏览器刷新页面。
            var form = root.querySelector<HTMLFormElement>('[data-ai-fab-form]');
            if (form) {
                form.addEventListener('submit', function (e) { e.preventDefault(); });
            }

            var btn = buttonOf(root);
            if (btn) {
                btn.addEventListener('click', function () {
                    var panel = panelOf(root);
                    if (panel && (panel.hidden || btn?.hasAttribute('data-guide-resume'))) { open(root); } else { close(root); }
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
                input.addEventListener('input', function () { root.__confirmTarget=undefined; autoGrow(input); });
                autoGrow(input);
            }

            // Esc 关面板：与后台的抽屉 / 弹窗同一套键盘约定。
            root.addEventListener('keydown', function (e) {
                if (e.key === 'Escape') { close(root); }
            });
        });
    });
})(window as WBUIGlobalHost);
