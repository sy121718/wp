// 整站主题文件仅承载可迁移数据。读写端点、工程与站点来自已授权的宿主，不采纳文件中的操作指令。
(function (ui: WBUIRuntime) {
    const dialog = document.querySelector<HTMLDialogElement>('#site-theme');
    if (!dialog || dialog.dataset.ready) return;
    dialog.dataset.ready = '1';
    const words = dialog.dataset;
    const close = dialog.querySelectorAll<HTMLButtonElement>('[data-pack-close]');
    const run = dialog.querySelector<HTMLButtonElement>('[data-pack-run]')!;
    const examples = dialog.querySelector<HTMLInputElement>('#pack-examples');
    const picker = dialog.querySelector<HTMLElement>('[data-pack-picker]');
    let file: HTMLInputElement | undefined;
    const site = dialog.querySelector<HTMLSelectElement>('#pack-site');
    const design = dialog.querySelector<HTMLSelectElement>('#pack-design');
    const groups = dialog.querySelector<HTMLFieldSetElement>('#pack-groups');
    const hints = dialog.querySelectorAll<HTMLElement>('[data-pack-hint]');
    const name = dialog.querySelector<HTMLInputElement>('#pack-name')!;
    const info = dialog.querySelector<HTMLElement>('[data-pack-info]')!;
    const summary = dialog.querySelector<HTMLElement>('[data-pack-summary]')!;
    const list = dialog.querySelector<HTMLElement>('[data-pack-list]')!;
    const status = dialog.querySelector<HTMLElement>('[data-pack-status]')!;
    const errorBox = dialog.querySelector<HTMLElement>('[data-pack-error]')!;
    const openPages = dialog.querySelector<HTMLAnchorElement>('[data-pack-pages]');
    const format = 'go-wp-site-theme-v1';
    const projectId = words.project!;
    type Row = Record<string, unknown>;
    type Media = {url: string; fileName: string; mimeType: string; base64: string; id?: string};
    type Pack = {
        format: string; name: string; settings: Row; templates: Row[]; pages: Row[]; media: Media[];
        products: Row[]; attributes: Row[]; currency?: string;
    };
    let pack: Pack | undefined;
    let generation = 0;
    let writing = false;
    let installed = false;

    function message(key: string, values: Record<string, string | number> = {}): string {
        return (words[key] || '').replace(/\{(\w+)\}/g, (_, k: string) => String(values[k] ?? ''));
    }
    function fail(detail = message('invalid')): never { throw new Error(detail); }
    function row(value: unknown): Row {
        if (!value || typeof value !== 'object' || Array.isArray(value)) fail();
        return value as Row;
    }
    function rows(value: unknown): Row[] {
        if (!Array.isArray(value)) fail();
        return value.map(row);
    }
    function text(value: unknown): string {
        if (typeof value !== 'string' || !value.trim()) fail();
        return value;
    }
    function showFailure(error: unknown): void {
        status.textContent = '';
        errorBox.textContent = error instanceof Error && !(error instanceof TypeError) && !(error instanceof SyntaxError)
            ? error.message || message('error') : message(error instanceof SyntaxError ? 'invalid' : 'error');
        errorBox.hidden = false;
        errorBox.scrollIntoView({block: 'nearest'});
    }
    function enable(): void {
        const custom = design?.value === 'custom';
        if (design) design.disabled = writing || installed;
        if (groups) {
            groups.hidden = !custom;
            groups.disabled = !custom || writing || installed;
        }
        hints.forEach(hint => { hint.hidden = hint.dataset.packHint !== design?.value; });
        run.disabled = !pack || writing || installed || !name.value.trim() || (!!site && !site.value)
            || (custom && !groups?.querySelector('input:checked'));
    }
    function begin(): number {
        errorBox.hidden = info.hidden = true;
        status.textContent = message('loading');
        pack = undefined;
        enable();
        return ++generation;
    }
    function preview(data: Pack): void {
        pack = data;
        name.value = data.name;
        summary.textContent = message('summary', {
            pages: data.pages.length, templates: data.templates.length, media: data.media.length,
            products: data.products.length, variants: data.products.reduce((n, p) => n + rows(p.variants || []).length, 0)
        });
        const titles = [...data.pages.map(p => text(p.draftPath)), ...data.templates.map(t => text(t.name))];
        list.replaceChildren(...titles.map(title => {
            const li = document.createElement('li');
            li.textContent = title;
            return li;
        }));
        info.hidden = false;
        status.textContent = '';
        enable();
    }
    async function request(url: string, payload?: Row): Promise<unknown> {
        const headers = new Headers({Accept: 'application/json'});
        let body: BodyInit | undefined;
        if (payload) {
            headers.set('X-CSRF-Token', ui.pageToken('input'));
            headers.set('Content-Type', 'application/json');
            body = JSON.stringify(payload);
        }
        const response = await fetch(url, {method: payload ? 'POST' : 'GET', body, headers,
            credentials: 'same-origin', redirect: 'error', mode: 'same-origin'});
        const result = await ui.writeBase!.readJSON(response);
        if (!response.ok || result.code !== 200) fail(result.message || message('error'));
        return result.data;
    }
    function read(url: string, params: Record<string, string> = {}): Promise<unknown> {
        return request(url + '?' + new URLSearchParams({...params, projectId}));
    }

    // 仅处理同源媒体库的普通路径。外部链接不会经由后台会话发起读取。
    const storage = /(?:https?:\/\/[^\s/"'<>]+)?\/storage\/[\w./-]+/gi;
    function local(url: string): boolean {
        const parsed = new URL(url, location.origin);
        return parsed.origin === location.origin && parsed.pathname.startsWith('/storage/')
            && !parsed.username && !parsed.password && !parsed.search && !parsed.hash
            && !url.includes('..') && !url.includes('\\') && !url.startsWith('//');
    }
    function inspect(value: unknown, path: string, templates: Set<string>, media: Set<string>, field = ''): void {
        if (Array.isArray(value)) {
            for (const child of value) inspect(child, path, templates, media, field);
        } else if (value && typeof value === 'object') {
            for (const [key, child] of Object.entries(value)) {
                if (['__proto__', 'prototype', 'constructor'].includes(key)) fail();
                if (typeof child === 'string' && child && ['passwordHash', 'password', 'secret', 'apiKey', 'accessToken',
                    'instanceId', 'blockId', 'panelBlockId', 'contentTargetId', 'entityId', 'productId', 'pickedIds',
                    'categoryId', 'filterCategoryId', 'filterCategoryIds', 'filterTagId', 'filterTagIds', 'filterBrandId', 'filterBrandIds'].includes(key))
                    fail(message('bound', {path}));
                if (typeof child === 'string' && child && child !== 'none' &&
                    (field === 'slotTemplates' || key === 'templateId' || key.endsWith('TemplateId'))) templates.add(child);
                inspect(child, path, templates, media, key);
            }
        } else if (typeof value === 'string') {
            for (const url of value.match(storage) || []) if (local(url)) media.add(url);
        }
    }
    function validate(input: unknown): Pack {
        const raw = row(input);
        if (raw.format !== format) fail();
        const data: Pack = {
            format, name: text(raw.name), settings: row(raw.settings), pages: rows(raw.pages), templates: rows(raw.templates),
            products: rows(raw.products ?? []), attributes: rows(raw.attributes ?? []), currency: raw.currency ? text(raw.currency) : undefined,
            media: rows(raw.media).map(m => ({url: text(m.url), fileName: text(m.fileName), mimeType: text(m.mimeType),
                base64: text(m.base64), id: m.id ? text(m.id) : undefined}))
        };
        if (!data.pages.length || data.name.length > 100) fail();
        const refs = new Set<string>(), media = new Set<string>();
        const keys = new Set<string>(), paths = new Set<string>(), templateKeys = new Set<string>();
        inspect(data.settings, data.name, refs, media);
        for (const page of data.pages) {
            const path = text(page.draftPath), key = text(page.key);
            if (!path.startsWith('/') || paths.has(path) || keys.has(key)) fail();
            if (!['home', 'archive', 'search', 'notFound'].includes(text(page.kind)) || page.contentTargetId)
                fail(message('bound', {path}));
            paths.add(path);
            keys.add(key);
            rows(row(page.draftDocument).root);
            inspect(page.draftDocument, path, refs, media);
        }
        for (const template of data.templates) {
            const key = text(template.key);
            if (templateKeys.has(key)) fail();
            templateKeys.add(key);
            text(template.entityType);
            rows(row(template.draftDocument).root);
            inspect(template.draftDocument, text(template.name), refs, media);
        }
        inspect(data.products, data.name, refs, media);
        if ([...refs].some(key => !templateKeys.has(key))) fail();
        const embedded = new Set<string>();
        for (const item of data.media) {
            if (embedded.has(item.url) || !/^(?:https?:\/\/[^/"'<>\s]+)?\/storage\/[\w./-]+$/.test(item.url)
                || item.url.includes('..') || /[\\/]/.test(item.fileName) || !/^[A-Za-z0-9+/]+={0,2}$/.test(item.base64)) fail();
            embedded.add(item.url);
        }
        for (const url of media) if (!embedded.has(url)) fail(message('missing', {url}));
        return data;
    }
    async function downloadMedia(url: string): Promise<Media> {
        const response = await fetch(url, {mode: 'same-origin', redirect: 'error', credentials: 'same-origin'});
        if (!response.ok) fail(message('missing', {url}));
        const blob = await response.blob();
        if (!blob.size || !blob.type || blob.type.startsWith('text/html')) fail(message('missing', {url}));
        const base64 = await new Promise<string>((resolve, reject) => {
            const reader = new FileReader();
            reader.onload = () => resolve(String(reader.result).split(',')[1]);
            reader.onerror = () => reject(new Error(message('missing', {url})));
            reader.readAsDataURL(blob);
        });
        return {url, fileName: text(url.split('/').pop()), mimeType: blob.type, base64};
    }
    async function collect(ticket: number): Promise<void> {
        const canvas = window.__wb;
        if (!canvas || canvas.meta.projectId !== projectId || !canvas.meta.siteId || !canvas.doc) fail();
        const meta = canvas.meta;
        let settings = row(structuredClone(meta.themeSettings ?? {}));
        let title = document.title.slice(0, 100);
        const includeExamples = examples?.checked;
        const current = JSON.parse(JSON.stringify(canvas.doc)) as unknown;
        const pages: Row[] = [], templates: Row[] = [], media: Media[] = [];
        const refs = new Set<string>(), urls = new Set<string>();

        const records = rows(await read(words.drafts!, {siteId: text(meta.siteId)}));
        if (!records.some(r => r.id === meta.pageId)) fail();
        const origins = new Set<string>();
        for (const page of records) {
            if (page.projectId !== projectId) fail();
            const active = page.id === meta.pageId;
            const draftPath = text(active ? meta.draftPath : page.draftPath);
            const draftDocument = active ? current : page.draftDocument;
            if (page.contentTargetId) fail(message('bound', {path: draftPath}));
            const editor = row(row(draftDocument).editor ?? {});
            if (editor.sourceThemeId) origins.add(text(editor.sourceThemeId));
            if (Array.isArray(editor.themeTemplateIds)) for (const id of editor.themeTemplateIds) refs.add(text(id));
            delete editor.sourceThemeId;
            delete editor.themeTemplateIds;
            delete editor.designOrigins;
            inspect(draftDocument, draftPath, refs, urls);
            pages.push({key: text(page.id), kind: text(page.kind), draftPath, draftDocument});
        }
        // 新站只导入过一套主题且尚未应用站点外观时，保留那套设计作为主题库默认值。
        if (origins.size === 1 && words.readTheme === 'yes' && !Object.keys(settings).length) {
            const source = rows(await read(words.themeList!)).find(t => t.projectId === projectId && origins.has(text(t.id)));
            if (source) {
                title = text(source.name);
                settings = row(source.settings);
            }
        }
        inspect(settings, title, refs, urls);
        const samples: Row = includeExamples ? row(await read(words.catalogExport!, {siteId: text(meta.siteId)})) : {};
        if (includeExamples) {
            rows(samples.attributes);
            inspect(rows(samples.products), title, refs, urls);
        }
        const loaded = new Set<string>();
        while (loaded.size < refs.size) {
            if (ticket !== generation) return;
            const batch = [...refs].filter(id => !loaded.has(id)).slice(0, 80);
            const query = new URLSearchParams({projectId});
            for (const id of batch) query.append('ids', id);
            const entries = rows(await request(words.templateGet! + '?' + query));
            if (entries.length !== batch.length) fail();
            for (const template of entries) {
                const key = text(template.id);
                if (loaded.has(key) || !batch.includes(key)) fail();
                loaded.add(key);
                const {name, entityType, templateRole, draftDocument} = template;
                const editor = row(row(draftDocument).editor ?? {});
                delete editor.designOrigins;
                inspect(draftDocument, text(name), refs, urls);
                templates.push({key, name, entityType, templateRole, draftDocument});
            }
        }
        for (const url of urls) {
            if (ticket !== generation) return;
            status.textContent = message('uploading', {index: media.length + 1, total: urls.size});
            media.push(await downloadMedia(url));
        }
        if (ticket === generation) {
            // 离线包不携带当前后台域名或端口。外部媒体按原址保留。
            const payload = {format, name: name.value.trim() || title, settings, pages, templates, media,
                products: samples.products, attributes: samples.attributes, currency: samples.currency};
            const portable = JSON.stringify(payload, (key, value: unknown) => typeof value === 'string' && key !== 'base64'
                ? value.replace(storage, url => local(url) ? new URL(url, location.origin).pathname : url) : value);
            preview(validate(JSON.parse(portable)));
        }
    }
    function download(data: Pack): void {
        const href = URL.createObjectURL(new Blob([JSON.stringify({...data, name: name.value.trim()})], {type: 'application/json'}));
        const anchor = document.createElement('a');
        anchor.href = href;
        anchor.download = name.value.trim().replace(/[\\/:*?"<>|]/g, '-') + '.json';
        anchor.click();
        window.setTimeout(() => URL.revokeObjectURL(href), 60000);
        dialog!.close();
    }
    async function install(data: Pack): Promise<void> {
        const siteId = text(site?.value), title = text(name.value.trim());
        // 设计指令只读取当前对话框，上传素材前确定本次用户选择。
        const designMode = text(design?.value);
        const designGroups = designMode === 'custom'
            ? Array.from(groups!.querySelectorAll<HTMLInputElement>('input:checked'), field => field.value)
            : undefined;
        if (designGroups && !designGroups.length) fail();
        if ((data.media.length && words.mediaAllowed !== 'yes') || (data.products.length && words.productsAllowed !== 'yes'))
            fail(message('denied'));
        const existing = rows(await read(words.themeList!));
        if (existing.some(theme => text(theme.name).toLowerCase() === title.toLowerCase())) fail(message('conflict', {item: title}));
        const pages = rows(await read(words.pageList!, {siteId}));
        for (const page of data.pages) {
            if (pages.some(p => p.draftPath === page.draftPath || p.activePath === page.draftPath))
                fail(message('conflict', {item: text(page.draftPath)}));
        }
        const urls = new Map<string, string>(), ids = new Map<string, string>();
        for (const item of data.media) {
            status.textContent = message('uploading', {index: urls.size + 1, total: data.media.length});
            const bytes = Uint8Array.from(atob(item.base64), c => c.charCodeAt(0));
            if (!ui.uploadMedia) fail(message('error'));
            const uploaded = await ui.uploadMedia(new File([bytes], item.fileName, {type: item.mimeType}));
            urls.set(item.url, text(uploaded.url));
            if (item.id) ids.set(item.id, text(uploaded.id));
        }
        function resolve(key: string, value: unknown): unknown {
            if (typeof value !== 'string') return value;
            if (key === 'mediaId' && ids.has(value)) return ids.get(value);
            return value.replace(storage, url => urls.get(url) ?? url);
        }
        const rewrite = (value: unknown): unknown => JSON.parse(JSON.stringify(value, resolve));
        status.textContent = message('saving');
        const body = {format, projectId, siteId, name: title, designMode, designGroups, pages: data.pages, settings: data.settings, templates: data.templates};
        const result = row(await request(words.install!, row(rewrite(body))));
        text(result.id);
        const pageIDs = row(result.pages), templateIDs = row(result.templates);
        for (const page of data.pages) text(pageIDs[text(page.key)]);
        for (const t of data.templates) text(templateIDs[text(t.key)]);
        installed = true;
        run.hidden = true;
        if (openPages) {
            const target = new URL(openPages.href);
            target.searchParams.set('siteId', siteId);
            openPages.href = target.href;
        }
        if (data.products.length) {
            status.textContent = message('goods');
            try {
                const created = row(await request(words.catalog!, {projectId, siteId, currency: data.currency,
                    products: rewrite(data.products), attributes: data.attributes}));
                if (rows(created.products).length !== data.products.length) fail(message('error'));
            } catch (error) {
                fail(message('catalogFailed', {error: error instanceof Error ? error.message : message('error')}));
            }
        }
        status.textContent = message('done');
    }
    function refresh(): void {
        const ticket = begin();
        collect(ticket).catch(error => { if (ticket === generation) showFailure(error); });
    }
    examples?.addEventListener('change', refresh);
    function open(): void {
        if (dialog!.open) return;
        if (!picker) refresh();
        else if (!file) {
            ui.loadModule('/static/js/ui/mediafield.js').then(() => {
                if (file) return;
                if (!ui.localFileInput) fail(message('error'));
                file = ui.localFileInput('.json,application/json');
                file.id = 'pack-file';
                file.className = 'form-input';
                file.addEventListener('change', selectFile);
                picker.appendChild(file);
            }).catch(showFailure);
        }
        dialog!.showModal();
    }
    document.addEventListener('click', event => {
        if (!(event.target instanceof Element)) return;
        const trigger = event.target.closest('[data-pack-open]');
        if (trigger) {
            trigger.closest('details')?.removeAttribute('open');
            open();
        }
    });
    close.forEach(button => button.addEventListener('click', () => dialog.close()));
    dialog.addEventListener('cancel', event => { if (writing) event.preventDefault(); });
    dialog.addEventListener('close', () => {
        generation++;
        if (installed) location.reload();
    });
    name.addEventListener('input', enable);
    site?.addEventListener('change', enable);
    design?.addEventListener('change', enable);
    groups?.addEventListener('change', enable);
    async function selectFile(): Promise<void> {
        const ticket = begin(), source = file?.files?.[0];
        try {
            if (!source) { status.textContent = ''; return; }
            const data: unknown = JSON.parse(await source.text());
            if (ticket === generation) preview(validate(data));
        } catch (error) { if (ticket === generation) showFailure(error); }
    }
    run.addEventListener('click', async () => {
        if (writing || !pack || installed) return;
        if (!file || !site) { download(pack); return; }
        errorBox.hidden = true;
        writing = true;
        enable();
        info.querySelector('details')?.removeAttribute('open');
        status.textContent = message('loading');
        run.disabled = file.disabled = site.disabled = name.disabled = true;
        close.forEach(button => { button.disabled = true; });
        try { await install(pack); }
        catch (error) { showFailure(error); }
        finally {
            writing = false;
            file.disabled = site.disabled = name.disabled = installed;
            if (openPages) openPages.hidden = !installed;
            close.forEach(button => { button.disabled = false; });
            enable();
        }
    });
    if (picker && location.hash === '#site-theme') open();
})(window.WBUI as WBUIRuntime);
