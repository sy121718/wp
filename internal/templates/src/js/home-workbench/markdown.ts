// ── 安全 DOM Markdown 渲染（零 innerHTML，防止 XSS）──
export function isSafeHref(url: string): boolean {
    var s = url.trim();
    return s.indexOf('https://') === 0 || s.indexOf('http://') === 0 || s.indexOf('/') === 0;
}

function appendInlineMarkdown(parent: Node, text: string) {
    var re = /(\*\*[^*]+\*\*|`[^`]+`|\[[^\]]+\]\([^)\s]+\))/g;
    var last = 0;
    var m: RegExpExecArray | null;
    while ((m = re.exec(text)) !== null) {
        if (m.index > last) {
            parent.appendChild(document.createTextNode(text.slice(last, m.index)));
        }
        var tok = m[0];
        if (tok.indexOf('**') === 0 && tok.lastIndexOf('**') === tok.length - 2 && tok.length > 4) {
            var strong = document.createElement('strong');
            var inner = tok.slice(2, -2);
            if (inner.indexOf('`') >= 0) {
                var codeRe = /`([^`]+)`/g;
                var ci = 0;
                var cm: RegExpExecArray | null;
                while ((cm = codeRe.exec(inner)) !== null) {
                    if (cm.index > ci) { strong.appendChild(document.createTextNode(inner.slice(ci, cm.index))); }
                    var sc = document.createElement('code');
                    sc.textContent = cm[1];
                    strong.appendChild(sc);
                    ci = cm.index + cm[0].length;
                }
                if (ci < inner.length) { strong.appendChild(document.createTextNode(inner.slice(ci))); }
            } else {
                strong.textContent = inner;
            }
            parent.appendChild(strong);
        } else if (tok.charAt(0) === '`' && tok.charAt(tok.length - 1) === '`' && tok.length > 2) {
            var code = document.createElement('code');
            code.textContent = tok.slice(1, -1);
            parent.appendChild(code);
        } else if (tok.charAt(0) === '[') {
            var sep = tok.indexOf('](');
            var label = sep > 1 ? tok.slice(1, sep) : tok;
            var href = sep > 1 ? tok.slice(sep + 2, -1) : '';
            if (href && isSafeHref(href)) {
                var a = document.createElement('a');
                a.href = href;
                a.textContent = label;
                a.target = '_blank';
                a.rel = 'noopener noreferrer';
                parent.appendChild(a);
            } else {
                parent.appendChild(document.createTextNode(tok));
            }
        } else {
            parent.appendChild(document.createTextNode(tok));
        }
        last = m.index + tok.length;
    }
    if (last < text.length) {
        parent.appendChild(document.createTextNode(text.slice(last)));
    }
}

function splitTableRow(line: string): string[] {
    var trimmed = line.trim();
    if (trimmed.charAt(0) === '|') { trimmed = trimmed.slice(1); }
    if (trimmed.charAt(trimmed.length - 1) === '|') { trimmed = trimmed.slice(0, -1); }
    return trimmed.split('|').map(function (c) { return c.trim(); });
}

function isTableSepLine(line: string): boolean {
    var t = line.trim();
    if (t.indexOf('|') < 0 && t.indexOf('-') < 0) { return false; }
    var cells = splitTableRow(t);
    return cells.length > 0 && cells.every(function (c) { return /^:?-{3,}:?$/.test(c); });
}

export function renderMarkdownInto(container: HTMLElement, text: string, labelCsv: string) {
    container.textContent = '';
    if (!text) { return; }
    var lines = text.replace(/\r\n/g, '\n').split('\n');
    var i = 0;

    while (i < lines.length) {
        var line = lines[i];
        var trimmed = line.trim();
        if (!trimmed) { i++; continue; }

        // 围栏代码块
        if (trimmed.indexOf('```') === 0) {
            var codeLines: string[] = [];
            i++;
            while (i < lines.length && lines[i].trim().indexOf('```') !== 0) {
                codeLines.push(lines[i]);
                i++;
            }
            if (i < lines.length) { i++; }
            var pre = document.createElement('pre');
            pre.className = 'ai-md-pre';
            var codeEl = document.createElement('code');
            codeEl.textContent = codeLines.join('\n');
            pre.appendChild(codeEl);
            container.appendChild(pre);
            continue;
        }

        // 分割线
        if (/^(-{3,}|\*{3,})$/.test(trimmed)) {
            var hr = document.createElement('hr');
            hr.className = 'ai-md-hr';
            container.appendChild(hr);
            i++;
            continue;
        }

        // 标题 (# ~ ####)
        var hMatch = /^(#{1,4})\s+(.+)$/.exec(trimmed);
        if (hMatch) {
            var lvl = hMatch[1].length;
            var tag = lvl <= 1 ? 'h3' : (lvl === 2 ? 'h4' : 'h5');
            var heading = document.createElement(tag);
            appendInlineMarkdown(heading, hMatch[2].trim());
            container.appendChild(heading);
            i++;
            continue;
        }

        // 管道表格
        if (trimmed.indexOf('|') >= 0 && i + 1 < lines.length && isTableSepLine(lines[i + 1])) {
            var headers = splitTableRow(line);
            i += 2;
            var wrap = document.createElement('div');
            wrap.className = 'ai-md-table-wrap';
            var tbl = document.createElement('table');
            tbl.className = 'ai-md-table';
            var thead = document.createElement('thead');
            var htr = document.createElement('tr');
            headers.forEach(function (h) {
                var th = document.createElement('th');
                appendInlineMarkdown(th, h);
                htr.appendChild(th);
            });
            thead.appendChild(htr);
            tbl.appendChild(thead);
            var tbody = document.createElement('tbody');
            while (i < lines.length && lines[i].trim() && lines[i].indexOf('|') >= 0) {
                var rowCells = splitTableRow(lines[i]);
                var tr = document.createElement('tr');
                for (var cIdx = 0; cIdx < Math.max(headers.length, rowCells.length); cIdx++) {
                    var td = document.createElement('td');
                    appendInlineMarkdown(td, rowCells[cIdx] || '');
                    tr.appendChild(td);
                }
                tbody.appendChild(tr);
                i++;
            }
            tbl.appendChild(tbody);
            wrap.appendChild(tbl);
            var csv = document.createElement('button');
            csv.type = 'button';
            csv.className = 'btn btn-sm btn-ghost';
            csv.textContent = labelCsv;
            csv.addEventListener('click', function () {
                var table = this.previousElementSibling;
                if (!(table instanceof HTMLTableElement)) { return; }
                var rows = Array.from(table.rows, function (row) {
                    return Array.from(row.cells, function (cell) {
                        var value = cell.textContent || '';
                        if (/^\s*[=+@-]/.test(value)) { value = "'" + value; }
                        return '"' + value.replace(/"/g, '""') + '"';
                    }).join(',');
                });
                var dl = URL.createObjectURL(new Blob(['\uFEFF' + rows.join('\r\n')], { type:'text/csv;charset=utf-8' }));
                var a = document.createElement('a');
                a.download = 'report.csv';
                a.href = dl;
                a.click();
                setTimeout(function () { URL.revokeObjectURL(dl); }, 1000);
            });
            wrap.appendChild(csv);
            container.appendChild(wrap);
            continue;
        }

        // 引用块
        if (trimmed.indexOf('>') === 0) {
            var qLines: string[] = [];
            while (i < lines.length && lines[i].trim().indexOf('>') === 0) {
                qLines.push(lines[i].trim().replace(/^>\s?/, ''));
                i++;
            }
            var bq = document.createElement('blockquote');
            bq.className = 'ai-md-quote';
            qLines.forEach(function (ql, idx) {
                if (idx > 0) { bq.appendChild(document.createElement('br')); }
                appendInlineMarkdown(bq, ql);
            });
            container.appendChild(bq);
            continue;
        }

        // 无序列表
        if (/^[-*]\s+/.test(trimmed)) {
            var ul = document.createElement('ul');
            while (i < lines.length && /^[-*]\s+/.test(lines[i].trim())) {
                var uli = document.createElement('li');
                appendInlineMarkdown(uli, lines[i].trim().replace(/^[-*]\s+/, ''));
                ul.appendChild(uli);
                i++;
            }
            container.appendChild(ul);
            continue;
        }

        // 有序列表
        if (/^\d+\.\s+/.test(trimmed)) {
            var ol = document.createElement('ol');
            while (i < lines.length && /^\d+\.\s+/.test(lines[i].trim())) {
                var oli = document.createElement('li');
                appendInlineMarkdown(oli, lines[i].trim().replace(/^\d+\.\s+/, ''));
                ol.appendChild(oli);
                i++;
            }
            container.appendChild(ol);
            continue;
        }

        // 普通段落（段内单换行保留 <br>）
        var pLines: string[] = [];
        while (i < lines.length) {
            var cur = lines[i];
            var curTrim = cur.trim();
            if (!curTrim) { break; }
            if (curTrim.indexOf('```') === 0 || /^(#{1,4})\s+/.test(curTrim) || /^(-{3,}|\*{3,})$/.test(curTrim) ||
                curTrim.indexOf('>') === 0 || /^[-*]\s+/.test(curTrim) || /^\d+\.\s+/.test(curTrim) ||
                (curTrim.indexOf('|') >= 0 && i + 1 < lines.length && isTableSepLine(lines[i + 1]))) {
                break;
            }
            pLines.push(cur);
            i++;
        }
        var p = document.createElement('p');
        pLines.forEach(function (pl, idx) {
            if (idx > 0) { p.appendChild(document.createElement('br')); }
            appendInlineMarkdown(p, pl);
        });
        container.appendChild(p);
    }
}
