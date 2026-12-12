function inspectLayout({root, items, columns = 0, media = ''}) {
    // 根据外层内容区测量，不能拿已经缩成内容宽度的列表自身作分母。
    const result = {measured: 0, errors: [], advice: [], review: []};
    const visible = el => el.checkVisibility({opacityProperty: true, visibilityProperty: true}) &&
        el.getBoundingClientRect().width > 1 && el.getBoundingClientRect().height > 1;
    const host = document.querySelector(root);
    if (!host || !visible(host)) {
        result.errors.push(`${root} 内容区缺失或不可见`);
        return result;
    }
    const rect = host.getBoundingClientRect(), style = getComputedStyle(host);
    const left = rect.left + host.clientLeft + parseFloat(style.paddingLeft);
    const width = host.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
    if (width <= 0) {
        result.errors.push(`${root} 内容区无可用宽度`);
        return result;
    }
    const groups = new Map();
    host.querySelectorAll(items).forEach((el, index) => {
        const id = `${el.localName}${el.classList.length ? '.' + el.classList[0] : ''}[${index}]`;
        if (!visible(el)) {
            if (columns) result.errors.push(`${id} 不可见`);
            return;
        }
        const box = el.getBoundingClientRect();
        result.measured++;
        const gap = parseFloat(getComputedStyle(el.parentElement).columnGap) || 0;
        const track = columns ? (width - gap * (columns - 1)) / columns : 0;
        if (columns && box.width < track * .9) {
            result.errors.push(`${id} 占宽不足 ${Math.round(box.width)}/${Math.round(track)}px，检查父容器拉伸和列宽`);
        }
        if (media) {
            const img = el.querySelector(media);
            if (!img || !visible(img) || !img.complete || !img.naturalWidth) {
                result.errors.push(`${id} 必需图片 ${media} 缺失、不可见或未加载`);
            } else if (img.getBoundingClientRect().width < box.width * .5) {
                result.errors.push(`${id} 主图不足卡片宽度的一半`);
            }
        }
        if (!groups.has(el.parentElement)) groups.set(el.parentElement, []);
        groups.get(el.parentElement).push({box, id});
    });
    if (columns && !result.measured) result.errors.push(`${items} 没有可测的列表项`);
    for (const [parent, group] of groups) {
        // 按实际行聚合，末行未填满不算缺列。通用巡检不假设列表应有几列。
        const rows = [];
        for (const {box, id} of group.sort((a, b) => a.box.top - b.box.top)) {
            let row = rows.at(-1);
            if (!row || box.top - row.top > 2) {
                row = {top: box.top, bottom: box.bottom, id, count: 0};
                rows.push(row);
            }
            row.count++;
            row.bottom = Math.max(row.bottom, box.bottom);
        }
        if (columns) {
            for (const [i, row] of rows.entries()) {
                const want = Math.min(columns, group.length - i * columns);
                if (row.count !== want) {
                    result.errors.push(`${row.id} 第 ${i + 1} 行实测 ${row.count} 列，预期 ${want} 列`);
                    break;
                }
            }
        } else if (rows.length >= 2 && rows.every(r => r.count === 1)) {
            // 只有整组都挤在同一侧才提示；居中的表单、正常多列和空态不受影响。
            const start = Math.min(...group.map(v => v.box.left)) - left;
            const end = left + width - Math.max(...group.map(v => v.box.right));
            if (Math.min(start, end) >= -1 && Math.abs(start - end) > width * .35) {
                result.advice.push(`${group[0].id} 起 ${group.length} 行单侧留白，左右 ${Math.round(start)}/${Math.round(end)}px，可用 ${Math.round(width)}px`);
            }
        }
        for (let i = 1; i < rows.length; i++) {
            const gap = rows[i].top - rows[i - 1].bottom;
            if (gap <= Math.max(96, innerHeight * .15)) continue;
            // 筛选出的两行之间可能还有其他内容，例如排行榜、图表或表单。
            const occupied = Array.from(parent.children).some(el => {
                if (!visible(el)) return false;
                const r = el.getBoundingClientRect();
                return r.bottom > rows[i - 1].bottom + 1 && r.top < rows[i].top - 1 &&
                    (el.innerText?.trim() || el.matches('img,svg,canvas,video') || el.querySelector('img,svg,canvas,video,input'));
            });
            if (!occupied) {
                result.advice.push(`${rows[i].id} 上方行间空档 ${Math.round(gap)}px，检查间距或空占位`);
            }
        }
    }
    return result;
}
