function inspectQuality({root, items, primary, required = [], geometryOnly = false}) {
    // 调用方可能显式传 null；默认参数只覆盖 undefined。
    required = required || [];
    // 只报告元素序号、样式和尺寸，不把正文、表单值或媒体地址带入质量报告。
    const coverage = {space: 0, hierarchy: 0, consistency: 0, content: 0, balance: 0};
    const findings = [];
    const host = document.querySelector(root);
    const visible = el => el && !el.closest('[inert],[hidden]') &&
        el.checkVisibility({opacityProperty: true, visibilityProperty: true}) &&
        el.getBoundingClientRect().width > 1 && el.getBoundingClientRect().height > 1;
    if (!visible(host)) throw new Error(`视觉采样区域不可见: ${root}`);
    const blocks = Array.from(host.querySelectorAll(items)).filter(visible);
    // 纯间隔组件只测几何尺寸，不能宣称已检查文字或视觉层级。
    if (geometryOnly) {
        coverage.space = blocks.length;
        return {coverage, findings};
    }
    const issue = (category, rule, target, detail, level = 'review') => {
        findings.push({category, rule, target, detail, level});
    };
    const peers = new Map();
    const range = document.createRange();
    const ink = [];
    const blockInk = new Map(blocks.map(el => [el, []]));
    function mark(el, box) {
        ink.push(box);
        // 分配给实际所属区块，不能拿相邻列或浮层替空白卡片填充。
        for (let p = el; p && p !== host; p = p.parentElement) blockInk.get(p)?.push(box);
    }
    // 字段自身不一定溢出：例如金额被更外层的卡片截断。允许在表格等局部滚动区查看全文。
    function clippedText(field) {
        const walker = document.createTreeWalker(field, NodeFilter.SHOW_TEXT);
        for (let text = walker.nextNode(); text; text = walker.nextNode()) {
            if (!text.data.trim()) continue;
            range.selectNodeContents(text);
            const lines = Array.from(range.getClientRects()).filter(r => r.width > 1 && r.height > 1);
            for (let p = text.parentElement; p && p !== host.parentElement; p = p.parentElement) {
                const style = getComputedStyle(p);
                if (style.display === 'inline') continue;
                if (['auto', 'scroll'].includes(style.overflowX) && p.scrollWidth > p.clientWidth) break;
                if (!['hidden', 'clip'].includes(style.overflowX) || !p.offsetWidth) continue;
                const box = p.getBoundingClientRect();
                const scale = box.width / p.offsetWidth;
                const left = box.left + p.clientLeft * scale, right = left + p.clientWidth * scale;
                if (lines.some(line => line.left < left - 1 || line.right > right + 1)) return true;
            }
        }
        return false;
    }
    const media = 'img,svg,canvas,video,iframe,input,textarea,select,button,summary';
    const titles = 'h1,h2,h3,h4,[role=heading],.card-title';
    const actions = 'button,a[role=button],a.btn';
    const candidates = [host, ...host.querySelectorAll('*')];
    // 在文字行和媒体上测量内容分布，不能把铺满背景的空容器当成有效内容。
    for (const el of candidates) {
        if (el.matches('script,style,template,noscript,svg *,option') || !visible(el)) continue;
        if (el.matches(media)) mark(el, el.getBoundingClientRect());
        for (const node of el.childNodes) {
            if (node.nodeType !== Node.TEXT_NODE || !node.data.trim()) continue;
            range.selectNodeContents(node);
            const lines = Array.from(range.getClientRects()).filter(r => r.width > 1 && r.height > 1);
            if (!lines.length) continue;
            for (const line of lines) mark(el, line);
            coverage.content++;
            if (el.closest('code,pre,kbd,samp,[contenteditable]')) continue;
            if (/^(?:Lorem ipsum\b|示例标题$|请输入标题$|标题文字$|示例内容$)/i.test(node.data.trim())) {
                issue('content', 'sample-copy', `${el.localName}[${coverage.content}]`, '疑似示例文案，核对发布前是否已替换');
            }
            if (/^(?:undefined|NaN|\[object Object\]|\{\{\s*[\w.]+\s*\}\})$/.test(node.data.trim())) {
                issue('content', 'template-token', `${el.localName}[${coverage.content}]`, '疑似未解析的绑定值，检查字段和空值处理');
            }
        }
        if (el instanceof HTMLImageElement) {
            coverage.content++;
            const box = el.getBoundingClientRect();
            if (box.width >= 96 && box.height >= 48 && el.naturalHeight && getComputedStyle(el).objectFit === 'fill') {
                coverage.balance++;
                const scale = (box.width / box.height) / (el.naturalWidth / el.naturalHeight);
                if (scale > 1.5 || scale < 1 / 1.5) {
                    issue('balance', 'image-stretch', `img[${Array.from(document.images).indexOf(el)}]`, `图片 ${el.naturalWidth}×${el.naturalHeight} 被拉伸至 ${Math.round(box.width)}×${Math.round(box.height)}px，检查宽高比和裁切方式`);
                }
            }
            if (el.complete && !el.naturalWidth && (el.currentSrc || el.getAttribute('src'))) {
                issue('content', 'broken-image', `img[${Array.from(document.images).indexOf(el)}]`, '图片解码失败，检查媒体来源', 'error');
            } else if (/\/(placeholder|no[-_]image|default[-_]image)\.[a-z]+(?:[?#]|$)/i.test(el.currentSrc || el.src)) {
                issue('content', 'placeholder', `img[${Array.from(document.images).indexOf(el)}]`, '疑似占位图片，核对是否缺少正式素材');
            }
        }
        if (el.matches(actions) || blockInk.has(el)) {
            const parent = el.parentElement;
            if (!peers.has(parent)) peers.set(parent, []);
            peers.get(parent).push(el);
        }
    }
    const bounds = host.getBoundingClientRect();
    const top = Math.max(0, bounds.top), bottom = Math.min(innerHeight, bounds.bottom);
    const screen = ink.filter(r => r.bottom > top && r.top < bottom && r.right > 0 && r.left < innerWidth);
    // 固定定位的底栏与浮动按钮不代表正文的首屏起点。
    if (top < bottom && ink.length && scrollY === 0 && host.scrollTop === 0 && getComputedStyle(host).position !== 'fixed') {
        coverage.balance++;
        const start = Math.min(innerHeight, ...screen.map(r => r.top));
        if (start > innerHeight * .45 && !host.querySelector('[role=progressbar],[aria-busy=true]')) {
            issue('balance', 'late-start', root, `首屏前 ${Math.round(start)}px 未测到内容，检查顶部占位和垂直对齐`);
        }
        // 仅提示成组内容全部缩在同一角落；短文、单个空态和居中表单不作此推断。
        if (screen.length && blocks.length >= 2) {
            const left = Math.min(...screen.map(r => r.left)) - bounds.left;
            const right = bounds.right - Math.max(...screen.map(r => r.right));
            const end = Math.max(...screen.map(r => r.bottom));
            if (Math.max(left, right) > bounds.width * .45 && end < innerHeight * .55) {
                issue('balance', 'corner', root, `内容集中在首屏一角，单侧空白 ${Math.round(Math.max(left, right))}px，检查图文比例和网格`);
            }
        }
    }
    for (const [i, block] of blocks.entries()) {
        const id = `${block.localName}[${i}]`, box = block.getBoundingClientRect();
        coverage.space++;
        coverage.content++;
        if (!block.innerText?.trim() && !block.matches(media) && !Array.from(block.querySelectorAll(media)).some(visible) &&
            !block.matches('[aria-busy=true]') && getComputedStyle(block).backgroundImage === 'none') {
            issue('content', 'empty-block', id, '区块没有可见内容，核对绑定、空态或隐藏条件');
        }
        for (const selector of required) {
            const field = block.querySelector(selector);
            if (!visible(field) || !field.innerText.trim() || /^(?:undefined|NaN|\[object Object\]|\{\{.*\}\})$/.test(field.innerText.trim())) {
                issue('content', 'required-field', id, `必需字段 ${selector} 缺失或未渲染`, 'error');
            } else if (clippedText(field)) {
                issue('content', 'clipped-field', id, `必需字段 ${selector} 的文字超出裁剪边界，检查容器列宽和换行`, 'error');
            }
        }
        if (box.height > innerHeight * .4 && !block.matches('table') && getComputedStyle(block).backgroundImage === 'none') {
            const inside = blockInk.get(block);
            if (inside.length) {
                const used = Math.max(...inside.map(r => r.bottom)) - Math.min(...inside.map(r => r.top));
                if (used < box.height * .35) {
                    issue('space', 'empty-card', id, `内容纵向跨度 ${Math.round(used)}/${Math.round(box.height)}px，检查固定高度或空占位`);
                } else {
                    // 一次大间距可能是有意分区，至少两段空档才提示密度异常。
                    let end = box.top, gaps = 0, blank = 0;
                    for (const r of inside.sort((a,b) => a.top - b.top)) {
                        if (r.top - end > 80) { gaps++; blank += r.top - end; }
                        end = Math.max(end, r.bottom);
                    }
                    if (gaps >= 2 && blank > box.height * .28) {
                        issue('space', 'sparse-block', id, `${gaps} 段大间距合计 ${Math.round(blank)}/${Math.round(box.height)}px，检查多层内边距叠加`);
                    }
                }
            }
        }
        const title = Array.from(block.querySelectorAll(titles)).find(el => visible(el) && el.innerText.trim());
        const body = Array.from(block.querySelectorAll('p,td,.card-text')).find(el => visible(el) && !el.matches(titles) && el.innerText.trim());
        if (title && body && title.closest(items) === block && body.closest(items) === block) {
            coverage.hierarchy++;
            const h = getComputedStyle(title), b = getComputedStyle(body);
            if (parseFloat(h.fontSize) <= parseFloat(b.fontSize) && +h.fontWeight <= +b.fontWeight && h.color === b.color) {
                issue('hierarchy', 'flat-title', id, `标题 ${h.fontSize}/${h.fontWeight} 不比正文 ${b.fontSize}/${b.fontWeight} 突出，检查字号或字重`);
            }
        }
    }
    for (const group of peers.values()) {
        const buttons = group.filter(el => el.matches(actions) && !el.matches(':disabled,[aria-disabled=true]'));
        if (primary && buttons.length > 1) {
            const main = buttons.filter(el => el.matches(primary));
            if (main.length) coverage.hierarchy++;
            if (main.length === 1) {
                const same = buttons.find(el => el !== main[0] && ['color', 'backgroundColor', 'borderColor', 'fontWeight', 'boxShadow'].every(key => getComputedStyle(el)[key] === getComputedStyle(main[0])[key]));
                if (same) issue('hierarchy', 'flat-action', primary, '主次操作的前景、背景、边框、字重和阴影相同，检查强调样式');
            }
            if (main.length > 1) issue('hierarchy', 'primary-actions', primary, `同一操作区有 ${main.length} 个主操作，核对优先级`);
        }
        // 只比较同父、同标签、同类名的同角色控件，避开强调卡、不同尺寸按钮和换行导致的自然增高。
        const styles = new Map();
        for (const el of group) {
            const key = [el.localName, ...Array.from(el.classList).sort()].join('.');
            if (!styles.has(key)) styles.set(key, []);
            styles.get(key).push(el);
        }
        for (const nodes of styles.values()) {
            if (nodes.length < 2) continue;
            coverage.consistency++;
            const first = getComputedStyle(nodes[0]);
            const props = ['borderRadius', 'padding', 'fontSize'];
            if (nodes[0].matches(actions) && nodes.every(el => el.scrollHeight <= parseFloat(getComputedStyle(el).lineHeight) * 2)) props.push('height');
            for (const prop of props) {
                const other = nodes.findIndex(el => getComputedStyle(el)[prop] !== first[prop]);
                if (other !== -1) issue('consistency', 'peer-style', `${nodes[other].localName}[${candidates.indexOf(nodes[other])}]`, `同组 ${prop} 为 ${first[prop]} 和 ${getComputedStyle(nodes[other])[prop]}，核对统一样式`);
            }
        }
    }
    return {coverage, findings};
}
