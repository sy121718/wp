import {bindLaunch, rememberLaunch} from './ai-fab-launch.js';

// 跳转只使用当前登录人已授权的菜单。模型文本、链接参数和会话存储均不能产生入口。
export type Destination = { path: string; title: string; group: string; terms: string[] };

export function menu(): Destination[] {
    const pages = new Map<string, Destination>();
    const english = document.documentElement.lang.toLowerCase().startsWith('en');
    function collect(nodes: unknown, group = '', depth = 0) {
        if (!Array.isArray(nodes) || depth > 12) return;
        for (const node of nodes as unknown[]) {
            if (!node || typeof node !== 'object') continue;
            const item = node as Record<string, unknown>;
            const names = (english ? [item.en, item.zh, item.title] : [item.zh, item.title, item.en])
                .filter((s): s is string => typeof s === 'string' && !!s.trim() && s.length <= 120);
            const title = names[0];
            const path = item.path;
            // 菜单仅使用稳定后台路径，拒绝外部地址、查询参数、片段和路径穿越。
            if (title && typeof path === 'string' && /^\/admin(?:\/[a-zA-Z0-9_-]+)*$/.test(path) && path !== '/admin/logout') {
                pages.set(path, {path, title, group, terms: names.map(normalize)});
            }
            collect(item.children, title || group, depth + 1);
        }
    }
    try { collect(JSON.parse(document.getElementById('admin-command-data')?.textContent || '[]')); }
    catch { /* 没有可靠的导航目录时只讲解当前页面。 */ }
    return Array.from(pages.values());
}

// 同义词只参与已有菜单排序。每个主题也可在对应页面提供更具体的开场提示。
const topics = new Map<string, [string, RegExp]>([
    ['/admin/products', ['products', /商品|产品|货品|新品|product/]],
    ['/admin/sites', ['sites', /网站|站点|建站|域名|website|domain|site/]],
    ['/admin/pages', ['pages', /网页|页面|落地页|page/]],
    ['/admin/articles', ['articles', /文章|博客|博文|blog|article/]],
    ['/admin/inventory/alerts', ['alerts', /库存预警|缺货|断货|低库存|库存告警|stockalert|lowstock/]],
    ['/admin/discounts', ['discounts', /折扣|打折|促销规则|discount/]],
    ['/admin/orders', ['orders', /订单|order/]],
    ['/admin/coupons', ['coupons', /优惠[券码]|折扣码|coupon|promocode/]],
    ['/admin/inventory/purchases', ['purchases', /进货|采购|补货|采购单|订货|purchase|restock|replenish/]],
    ['/admin/inventory/warehouses', ['warehouses', /仓库|建仓|仓储|warehouse/]],
    ['/admin/inventory/sources', ['suppliers', /货源|供应商|供货商|供货方|supplier|vendor/]],
    ['/admin/inventory/skus', ['skus', /库存数量|查库存|看库存|sku|checkstock|viewstock/]],
    ['/admin/mail', ['mail', /邮箱|邮件账户|发件人|smtp|mailaccount/]],
    ['/admin/mail/campaigns', ['campaigns', /群发|邮件活动|发邮件|邮件营销|发信|campaign|sendemail|newsletter/]],
    ['/admin/mail/automation', ['automation', /自动邮件|自动发信|邮件自动化|自动发送邮件|emailautomation/]],
    ['/admin/mail/templates', ['templates', /邮件模板|邮件模版|mailtemplate/]],
    ['/admin/seo', ['seo', /搜索引擎优化|seo|网站体检|站点体检/]],
    ['/admin/knowledge', ['knowledge', /知识库|资料库|导入文档|导入资料|knowledgebase|importdocument/]],
    ['/admin/media', ['media', /媒体|图片|图库|素材|上传文件|media|image|photo|uploadfile/]],
    ['/admin/settings', ['project', /工程|项目|project/]],
    ['/admin/product-categories', ['categories', /商品分类|产品分类|商品类目|productcategor/]],
    ['/admin/traffic/search', ['search', /搜索表现|搜索流量|搜索点击|searchperformance/]],
    ['/admin/traffic/indexing', ['index', /收录|索引|indexing/]],
    ['/admin/traffic', ['traffic', /访客数|访问量|流量|traffic|visitors/]],
    ['/admin/translations', ['translate', /翻译|多语言|译文|translation/]],
    ['/admin/customers', ['customers', /客户|顾客|customer/]]
]);

// 只定位服务端已输出的具体入口。链接、抽屉与表单依旧由各自的权限和交互处理器管理。
const primary = new Map<string, [string, string]>([
    ['products', ['newProduct', 'a[href^="/admin/products/new"]']],
    ['sites', ['newSite', 'button[data-drawer-src^="/admin/sites/new"]']],
    ['pages', ['newPage', 'button[data-drawer-src^="/admin/pages/new-drawer"]']],
    ['articles', ['newArticle', 'a[href^="/admin/articles/new"]']],
    ['purchases', ['newPurchase', 'a[href^="/admin/inventory/purchases/new"]']],
    ['warehouses', ['newWarehouse', 'button[data-drawer-src^="/admin/inventory/warehouses/new"]']],
    ['campaigns', ['newCampaign', 'a[href^="/admin/mail/campaigns/new"]']],
    ['media', ['newMedia', 'a[href^="/admin/media/upload"]']],
    ['project', ['newProject', 'a[href^="/admin/projects/new"]']],
    ['categories', ['newCategory', 'button[data-drawer-src^="/admin/product-categories/new"]']],
    ['knowledge', ['newDoc', 'button[data-drawer-open="#tpl-kb-import"]']],
    ['discounts', ['newDiscount', '.list-card-actions button[data-drawer-src^="/admin/discounts/drawer"]']],
    ['seo', ['audit', '[data-seo-audit-action] button[type="submit"]']]
]);

function normalize(text: string): string {
    return text.toLowerCase().replace(/[\s。?？!！,，、：:]+/g, '');
}

function score(page: Destination, query: string): number {
    if (!query) return 1;
    const alias = topics.get(page.path)?.[1];
    const synonym = alias?.exec(query)?.[0];
    let match = synonym ? 50 + synonym.length : 0;
    for (const term of page.terms) {
        if (!term) continue;
        if (query.includes(term)) match = Math.max(match, 100 + term.length);
        else if (term.includes(query)) match = Math.max(match, 40);
        else if (term.endsWith('管理') && term.length > 3 && query.includes(term.slice(0, -2))) match = Math.max(match, 45);
    }
    return match;
}

// 只识别入口请求。语种仅用于识别问法，实际选项由授权的译文编辑器提供。
const translateNouns = new Map([
    ['商品','product'], ['产品','product'], ['product','product'],
    ['文章','article'], ['article','article'], ['页面','page'], ['网页','page'], ['page','page'],
    ['区块','block'], ['全局块','block'], ['block','block']
]);

function translationKind(query: string): string {
    const request = query.replace(/^(?:请)?(?:帮我|我要|我想|如何|怎么)?(?:用)?(?:ai)?/, '')
        .replace(/(?:成|到|为)(?:(?:英文|英语|法文|法语|德文|德语|日文|日语|韩文|韩语|中文|简体中文|繁体中文|西班牙语|葡萄牙语|意大利语|俄语|阿拉伯语|泰语|越南语|印尼语)|(?:所有|全部)(?:启用的?)?(?:语言|语种))$/, '');
    const direct = /^(?:翻译(?:一下)?|(?:please)?translate(?:this|thecurrent)?)(.+)$/.exec(request);
    const reverse = /^把?(.+)翻译(?:一下)?$/.exec(request);
    const noun = (direct?.[1] || reverse?.[1] || '').replace(/^(?:这篇|这个|当前的?|本篇|这一|本)/, '');
    return noun === '页' ? 'page' : translateNouns.get(noun) || '';
}

function localTranslation(kind: string, scope: GuideScope | null) {
    if (!scope || !scope.projectId) return null;
    const links = document.querySelectorAll<HTMLAnchorElement>('#adminMainContent .page-actions a[data-translate-entity]');
    if (links.length !== 1 || links[0].dataset.translateEntity !== kind) return null;
    const url = new URL(links[0].href);
    const key = kind === 'product' ? 'product' : 'id';
    const ids = new URLSearchParams(location.search).getAll(key);
    if (url.origin !== location.origin || url.username || url.password || url.hash ||
        url.pathname !== '/admin/translations/edit' || url.searchParams.size !== 3 ||
        url.searchParams.get('type') !== kind || url.searchParams.get('projectId') !== scope.projectId ||
        ids.length !== 1 || !/^[a-zA-Z0-9_-]{1,64}$/.test(ids[0]) || url.searchParams.get('entityId') !== ids[0]) return null;
    return url.href;
}

export function matches(pages: Destination[], query: string) {
    const key = normalize(query);
    if (translationKind(key)) return pages.filter(p => p.path === '/admin/translations').map(page => ({page, value:100}));
    return pages.map(p => ({page:p, value:score(p, key)})).filter(hit => hit.value)
        .sort((a,b) => b.value - a.value);
}

// 只匹配不含商品名、数量等业务参数的入门问法。
const launchQuestion = /^(?:(?:请问)?(?:我想|我要|我该|如何|怎么|怎样|带我|教我)?(?:要|才能|可以)?(?:上线|上架|发布)(?:一?个|一?款)?(?:新(?:的)?(?:商品|产品)|新品)|(?:howdoi|howcani|howto|iwantto)?(?:launch|list|publish)(?:a)?newproduct)$/;

export function guideIntent(text: string, pages: Destination[]): 'page' | 'find' | '' {
    if (text.length > 72 || text.includes('\n')) return '';
    const query = normalize(text);
    if (/[,，;；。!！].+[^？?]/.test(text) || /(?:数据|销售额|分析|趋势|增长|转化率|提升|为何|为什么|失败|报错|无法|异常|对比|原因|sales|trend|revenue|growth|conversion|error)/.test(query)) return '';
    if (/^(?:请|帮我)?(?:介绍|讲解|带我看看|解释)?(?:一下)?(?:这页|这里|这个页面|当前页[面]?|这一页|本页|这个界面)(?:怎么用|有什么用|是做什么的|如何使用|有什么功能)?$|^(?:showmearound|explainthispage|howdoiusethispage)$/.test(query)) return 'page';
    if (translationKind(query)) return 'find';
    // 导航问句才交给本地检索；不截留业务指令、带参数的分析或一般咨询。
    if (/(?:在哪[里儿]?|在哪里能找到|入口在哪|从哪进|怎么进入|哪里可以|哪里能|怎么进|怎么打开)$|^(?:请问|请|帮我)?(?:打开|跳到|跳转到|带我去|进入|找到|去哪里|在哪[里儿]?|怎么进|从哪里|whereis|whereare|wherecani|wheredoi|takemeto|open)/.test(query)) return 'find';
    const novice = /^(?:请问)?(?:我想|我要|我该|如何|怎么|怎样|howdoi|howcani|howto|iwantto)(?:要|一下|才能|可以|来)?(?:加|新建|创建|添加|新增|查看|查|设置|配置|管理|上传|写|发布|绑定|建|打折|补货|进货|采购|发邮件|群发|导入|做|建仓|add|set|create|upload|manage|find|import|restock|replenish|send|check|view|build|run)/.test(query);
    return (novice || launchQuestion.test(query)) && query.length <= 36 && matches(pages, query).length ? 'find' : '';
}

function wantsAction(query: string): boolean {
    if (launchQuestion.test(normalize(query))) return true;
    return /新增|新建|创建|添加|加商品|加产品|建站|建仓|开网站|建网站|建个|建一个|写文章|进货|采购单|补货|群发|导入|上传|设置折扣|体检|add|new|create|build|upload|import|restock|send|run/.test(normalize(query));
}

type GuideScope = {projectId:string; siteId:string};

// 逐一核对目标列表的查询契约。站点管理只按工程列出站点，SEO 站点选项属于体检表单。
const projectLists = new Set([
    '/admin/products', '/admin/my/products', '/admin/product-categories', '/admin/orders', '/admin/my/orders',
    '/admin/inventory/alerts', '/admin/inventory/warehouses', '/admin/inventory/skus', '/admin/inventory/purchases',
    '/admin/my/purchases', '/admin/knowledge', '/admin/discounts', '/admin/seo', '/admin/pages'
]);

function destination(path: string, scope?: GuideScope | null, kind = '') {
    const project = scope?.projectId || '', site = scope?.siteId || '';
    const valid = (id: string) => /^[a-zA-Z0-9_-]{1,64}$/.test(id);
    if (scope === null || (project && !valid(project)) || (site && (!project || !valid(site)))) return null;
    const params = new URLSearchParams();
    if (project) {
        if (projectLists.has(path)) params.set('project', project);
        if (path === '/admin/articles' || path === '/admin/sites' || path === '/admin/translations') params.set('projectId', project);
        if (site && path === '/admin/pages') params.set('siteId', site);
    }
    if (path === '/admin/translations' && kind) params.set('type', kind);
    return {
        href: params.size ? path + '?' + params.toString() : path,
        checkScope: !!((project && !params.size) || (site && !params.has('siteId')))
    };
}

function rememberGuide(path: string, query: string, checkScope: boolean, scope?: GuideScope | null) {
    const {guideStorage:key, guideOwner:owner} = document.querySelector<HTMLElement>('[data-guide-storage]')?.dataset || {};
    if (!key) return;
    try {
        const project = path === '/admin/products' ? scope?.projectId || undefined : undefined;
        sessionStorage.setItem(key, JSON.stringify({path, at:Date.now(), create:wantsAction(query), checkScope, owner, project}));
    } catch { /* 禁用存储时仍可正常访问链接。 */ }
}

export function renderGuideLinks(results: HTMLElement, template: HTMLTemplateElement, hits: ReturnType<typeof matches>,
    query: string, samePage?: (create: boolean, checkScope: boolean) => void, scope?: GuideScope | null) {
    results.replaceChildren();
    const warning = document.querySelector<HTMLElement>('[data-guide-warning]');
    const kind = translationKind(normalize(query));
    if (kind && samePage) {
        const url = localTranslation(kind, scope ?? null);
        if (url) {
            const link = template.content.firstElementChild!.cloneNode(true) as HTMLAnchorElement;
            link.href = url;
            link.target = '_blank';
            link.rel = 'noopener noreferrer';
            link.querySelector('strong')!.textContent = template.dataset.translateHere || '';
            link.querySelector('small')!.textContent = template.dataset.translateInfo || '';
            link.addEventListener('click', event => {
                if (localTranslation(kind, scope ?? null) !== url) event.preventDefault();
            });
            results.append(link);
            return;
        }
    }
    for (const {page: p} of hits) {
        const target = destination(p.path, scope, kind);
        if (!target) {
            results.textContent = document.querySelector<HTMLElement>('[data-ai-fab-scope-error]')?.dataset.aiFabScopeError || '';
            return;
        }
        const link = template.content.firstElementChild!.cloneNode(true) as HTMLAnchorElement;
        link.href = target.href;
        link.querySelector('strong')!.textContent = p.title;
        link.querySelector('small')!.textContent = target.checkScope ? warning?.textContent || p.group : kind ? template.dataset.translateList || p.group : p.group;
        link.addEventListener('click', event => {
            if (event.defaultPrevented || event.button || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
            if (!kind && samePage && p.path === location.pathname) {
                event.preventDefault();
                samePage(wantsAction(query), target.checkScope);
                return;
            }
            rememberGuide(p.path, query, target.checkScope, scope);
        });
        results.append(link);
    }
}

const regions = [
    ['scope', '.page-context, [data-auto-filter] select[name="project"], [data-auto-filter] select[name="site"]'],
    ['stats', '.stat-grid'],
    ['tabs', '[role="tablist"]'],
    ['filter', '.filter-bar, .filter-fields, [data-auto-filter]'],
    ['actions', '.list-card-actions:has(.btn), .page-actions:has(.btn)'],
    ['table', 'table.data-table, table[data-table]'],
    ['pager', '.pagination'],
    ['form', 'form[method="post" i]:not([data-list-bulk]):has(textarea, input:not([type="hidden"]), select)'],
    ['save', '.form-actions']
];

function visible(element: HTMLElement): boolean {
    return element.isConnected && !element.closest('[hidden],[inert],[aria-hidden="true"],[data-private],[data-sensitive]')
        && !!element.getClientRects().length && getComputedStyle(element).visibility === 'visible';
}

export function bindGuide(root: HTMLElement, currentScope: () => string | null) {
    const host = root.querySelector<HTMLElement>('[data-guide]');
    if (!host) return;
    const pages = menu();
    const follow = root.querySelector<HTMLTextAreaElement>('[data-ai-fab-input]');
    const select = <T extends HTMLElement = HTMLElement>(attr: string) => host.querySelector<T>('[data-guide-' + attr + ']')!;
    const finder = select('finder'), tour = select('tour');
    const search = select<HTMLInputElement>('search'), results = select('results');
    const steps = select<HTMLTemplateElement>('steps').content;
    const start = select<HTMLButtonElement>('start'), find = select<HTMLButtonElement>('find');
    const prev = select<HTMLButtonElement>('prev'), next = select<HTMLButtonElement>('next');
    const main = document.getElementById('adminMainContent');
    const page = pages.find(p => p.path === location.pathname);
    // 除查询参数外，仅采用当前页主筛选表单的工程与站点。与 URL 冲突时不提供跳转。
    function readScope(): GuideScope | null {
        const raw = currentScope();
        if (raw === null) return null;
        const scope = new URLSearchParams(raw);
        const ids: GuideScope = {projectId:'', siteId:''};
        const filters = main?.querySelectorAll<HTMLFormElement>('form.page-context, form[data-auto-filter], form.filter-fields');
        for (const key of ['projectId', 'siteId'] as const) {
            const values = new Set(scope.getAll(key));
            for (const form of filters || []) {
                if (form.method !== 'get') continue;
                for (const name of [key, key.slice(0, -2)]) {
                    const field = form.elements.namedItem(name);
                    if (field instanceof HTMLSelectElement || (field instanceof HTMLInputElement && field.type === 'hidden')) {
                        if (field.value) values.add(field.value);
                        else if (scope.has(key)) return null;
                    }
                }
            }
            if (values.size > 1) return null;
            ids[key] = Array.from(values)[0] || '';
        }
        return ids;
    }
    let index = 0;
    let preferAction = false;
    let current: HTMLElement | undefined;
    let stepName = '';

    function clearHighlight() {
        current?.removeAttribute('data-guide-focus');
        root.removeAttribute('data-guide-left');
        current = undefined;
    }

    const launch = bindLaunch(root, host, currentScope, {
        open: () => mode(select('product-panel')),
        focus: (area, ask) => highlight(area, ask),
        ask: askHere,
        exit: () => { mode(); select('product').focus(); }
    });

    function mode(active?: HTMLElement) {
        clearHighlight();
        if (active !== select('product-panel')) launch?.close();
        const field = root.querySelector<HTMLSelectElement>('[data-ai-fab-target]');
        if (active && field?.value) {
            field.value = '';
            field.dispatchEvent(new Event('change'));
        }
        root.removeAttribute('data-guide-compact');
        root.removeAttribute('data-guide-above');
        tour.hidden = active !== tour;
        finder.hidden = active !== finder;
        start.setAttribute('aria-expanded', String(!tour.hidden));
        find.setAttribute('aria-expanded', String(!finder.hidden));
        if (tour.hidden) select('warning').hidden = true;
        if (finder.hidden) {
            results.replaceChildren();
            search.value = '';
        }
    }

    function highlight(area: HTMLElement | null, ask: HTMLElement) {
        clearHighlight();
        root.removeAttribute('data-guide-above');
        if (area && visible(area)) {
            current = area;
            area.dataset.guideFocus = '';
            area.scrollIntoView({block:'nearest', inline:'nearest'});
        }
        if (matchMedia('(max-width: 680px), (max-height: 600px)').matches) {
            // 小屏只留引导卡，尽量放到目标对侧。追问时再展开对话。
            root.setAttribute('data-guide-compact', '');
            if (current && current.getBoundingClientRect().top > innerHeight * .5) root.setAttribute('data-guide-above', '');
            if (document.activeElement === follow) ask.focus();
        } else if (area) {
            // 桌面上新建按钮常在右上角。打开面板后按实际重叠位置避让。
            requestAnimationFrame(() => {
                if (current !== area) return;
                const target = area.getBoundingClientRect();
                const box = root.querySelector('[data-ai-fab-panel]')?.getBoundingClientRect();
                if (box && target.right > box.left && target.bottom > box.top && target.top < box.bottom
                    && target.left > box.width + 32) root.setAttribute('data-guide-left', '');
            });
        }
    }

    function explain(position: number, firstAction = preferAction) {
        if (!main) return;
        const opening = topics.get(location.pathname)?.[0] || 'intro';
        preferAction = firstAction;
        const action = primary.get(opening);
        const entry = action && Array.from(main.querySelectorAll<HTMLElement>(action[1]))
            .find(el => visible(el) && !el.matches(':disabled,[aria-disabled="true"]'));
        const parts = [{name: opening, area: main}];
        if (action && entry) {
            const focused = {name: action[0], area: entry};
            if (preferAction) parts.unshift(focused);
            else parts.push(focused);
        }
        for (const [name, selector] of regions) {
            if (name === 'actions' && entry) continue;
            const area = Array.from(main.querySelectorAll<HTMLElement>(selector)).find(visible);
            if (area) parts.push({name, area});
        }
        mode(tour);
        index = Math.max(0, Math.min(position, parts.length - 1));
        const part = parts[index];
        const source = steps.querySelector<HTMLElement>('[data-step="' + part.name + '"]')!;
        stepName = source.dataset.title || '';
        select('title').textContent = part.area === main ? page?.title || stepName : stepName;
        select('desc').textContent = source.textContent;
        select('count').textContent = (index + 1) + ' / ' + parts.length;
        prev.disabled = index === 0;
        next.disabled = index === parts.length - 1;
        if (part.area !== main) highlight(part.area, select('ask'));
    }

    if (page?.path === '/admin/products') main?.addEventListener('click', event => {
        if (tour.hidden || !preferAction || event.defaultPrevented || event.button || event.ctrlKey || event.metaKey ||
            event.shiftKey || event.altKey || !(event.target instanceof Element)) return;
        const link = event.target.closest('a');
        const scope = readScope();
        if (scope && link === current && link instanceof HTMLAnchorElement && visible(link) &&
            link.matches('a[href^="/admin/products/new"]:not([target]):not([download])')) {
            rememberLaunch(root, link, scope.projectId, false);
        }
    });
    let menuScope: GuideScope | null = null;
    results.addEventListener('click', event => {
        const active = readScope();
        if (active && menuScope && active.projectId === menuScope.projectId && active.siteId === menuScope.siteId) return;
        event.preventDefault();
        render(search.value);
    }, true);
    function render(query: string) {
        const hits = matches(pages, query);
        menuScope = readScope();
        renderGuideLinks(results, select<HTMLTemplateElement>('item'), hits, query, (create, checkScope) => {
            select('warning').hidden = !checkScope;
            explain(0, create);
            start.focus();
        }, menuScope);
        select('empty').hidden = !!results.childElementCount || !!results.textContent;
    }

    function lookup(query: string) {
        mode(finder);
        search.value = query;
        render(query);
        search.focus();
        search.select();
    }

    // 已打开的搜索卡随范围变更立即失效，不能沿用之前工程的链接。
    main?.addEventListener('change', event => {
        if (event.target instanceof HTMLSelectElement && ['project', 'projectId', 'site', 'siteId'].includes(event.target.name)) mode();
    });
    start.hidden = !main;
    start.addEventListener('click', () => tour.hidden ? explain(0, false) : mode());
    find.addEventListener('click', () => finder.hidden ? lookup('') : mode());
    search.addEventListener('input', () => render(search.value));
    prev.addEventListener('click', () => explain(index - 1));
    next.addEventListener('click', () => explain(index + 1));
    function askHere() {
        root.removeAttribute('data-guide-compact');
        root.removeAttribute('data-guide-above');
        follow?.focus();
    }
    select('ask').addEventListener('click', askHere);
    select('exit').addEventListener('click', () => { mode(); start.focus(); });
    return {
        close: () => mode(),
        minimize() {
            if (!launch?.active()) return mode();
            launch.minimize();
            clearHighlight();
        },
        launch,
        resume(create: boolean, checkScope: boolean) {
            if (!page || !main || location.pathname !== page.path) return false;
            const scope = readScope();
            select('warning').hidden = !checkScope && !!scope;
            explain(0, create && !!scope);
            return true;
        },
        local(text: string) {
            const intent = guideIntent(text, pages);
            if (intent === 'page' && main) explain(0, false);
            else if (intent === 'find') lookup(text);
            else return false;
            return true;
        },
        context(text: string) {
            if (launch?.active()) return launch.context();
            if (!tour.hidden && current && !visible(current)) explain(0);
            if (tour.hidden && !/(?:这页|这里|本页|这个页面|当前页面|这个区域|这个功能|this page|this section).*(?:怎么|如何|何用|意思|功能|说明|讲解|做什么|works?|help)|(?:介绍|说明|讲解|解释|how|what|explain).*(?:这里|这页|本页|这个页面|当前页面|这个区域|这个功能|this page|this section)/i.test(text)) return '';
            const area = !tour.hidden ? stepName : steps.querySelector<HTMLElement>('[data-step="intro"]')?.dataset.title;
            return Array.from(new Set([page?.title, area].filter(Boolean))).join(' · ');
        }
    };
}
