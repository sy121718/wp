function inspectVisual(selector, role, interactive) {
    // M3 的五种角色：以小号样式为字号提醒线，行高只提示明显偏紧的情况。
    // 这是项目的 CSS px 建议，不是无障碍合规条件。
    const minimum = {body: 12, label: 11, title: 14, headline: 24, display: 36};
    if (!Object.hasOwn(minimum, role)) throw new Error('未知排版角色: ' + role);
    const result = {errors: [], advice: [], review: [], measured: 0};
    const targets = typeof selector === 'string' ? document.querySelectorAll(selector) : selector;
    if (!targets.length) result.errors.push('未命中目标');
    const width = document.documentElement.scrollWidth;
    if (width > innerWidth + 1) result.errors.push(`整页横向溢出 ${width} > ${innerWidth}`);

    function rgba(css) {
        if (!/^rgba?\(/.test(css)) return null;
        const v = css.match(/[\d.]+/g).map(Number);
        return [v[0], v[1], v[2], v[3] ?? 1];
    }
    function over(top, base) {
        return base.map((value, i) => top[i] * top[3] + value * (1 - top[3]));
    }
    function luminance(rgb) {
        const [r, g, b] = rgb.map(n => n / 255).map(v =>
            v <= .04045 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4);
        return .2126 * r + .7152 * g + .0722 * b;
    }
    // 沿祖先合成纯色背景。图片、渐变、组透明度等不能用单一色值替代。
    function background(el) {
        const layers = [];
        let opaque = false;
        for (let p = el; p; p = p.parentElement) {
            const s = getComputedStyle(p);
            if (s.opacity !== '1' || s.mixBlendMode !== 'normal' || s.filter !== 'none') return null;
            if (opaque) continue;
            const color = rgba(s.backgroundColor);
            if (!color || s.backgroundImage !== 'none') return null;
            layers.push(color);
            opaque = color[3] === 1;
        }
        if (!opaque && getComputedStyle(document.documentElement).colorScheme !== 'normal') return null;
        return layers.reduceRight((base, top) => over(top, base), [255,255,255]);
    }
    targets.forEach((el, index) => {
        const id = `${el.localName}[${index}]`;
        const style = getComputedStyle(el);
        if (!el.checkVisibility({opacityProperty: true, visibilityProperty: true}) ||
            !el.getBoundingClientRect().width || !el.getBoundingClientRect().height) {
            result.errors.push(`${id} 不可见`);
            return;
        }
        if (interactive) {
            el.scrollIntoView({block: 'center', inline: 'center', behavior: 'instant'});
            const box = el.getBoundingClientRect();
            const hit = document.elementFromPoint(box.x + box.width/2, box.y + box.height/2);
            if (!el.contains(hit)) result.errors.push(`${id} 中心被遮挡，命中 ${hit?.localName ?? '视口外'}`);
            if (el.matches(':disabled,[aria-disabled=true]')) result.errors.push(`${id} 未启用`);
        }
        if ((['hidden','clip'].includes(style.overflowX) && el.scrollWidth > el.clientWidth + 1) ||
            (['hidden','clip'].includes(style.overflowY) && el.scrollHeight > el.clientHeight + 1)) {
            result.errors.push(`${id} 内容被裁剪`);
        }
        if (!el.innerText.trim()) {
            result.errors.push(`${id} 没有可读文字`);
            return;
        }
        const size = parseFloat(style.fontSize), line = parseFloat(style.lineHeight);
        const ratio = ['label','body'].includes(role) ? 1.35 : 1.1;
        if (size < minimum[role] || line < size * ratio) {
            result.advice.push(`${id} ${role} ${style.fontSize}/${style.lineHeight}，建议字号至少 ${minimum[role]}px，行高至少 ${ratio} 倍`);
        }
        const fg = rgba(style.webkitTextFillColor || style.color), bg = background(el);
        if (!fg || !bg || style.textShadow !== 'none') {
            result.review.push(`${id} 背景或文字合成需复核`);
            return;
        }
        const a = luminance(over(fg, bg)), b = luminance(bg);
        const contrast = (Math.max(a,b)+.05)/(Math.min(a,b)+.05);
        const required = size >= 24 || (size >= 14*96/72 && Number(style.fontWeight) >= 700) ? 3 : 4.5;
        result.measured++;
        if (contrast < required) result.errors.push(`${id} ${style.color} / rgb(${bg.join(',')}) 对比度 ${contrast.toFixed(3)} < ${required}`);
    });
    return result;
}
