import type { WorkbenchFileExportReq, WorkbenchFileImportResp } from '../ui/application-json.generated';
import { responseData } from './protocol';

function token() {
    return ((window as WBUIGlobalHost).WBUI as WBUIRuntime).pageToken();
}

function validDocument(value: unknown): value is WorkbenchFileImportResp {
    return !!value && typeof value === 'object' && 'name' in value && typeof value.name === 'string' &&
        !!value.name && value.name.length <= 255 && !/[\/\\\r\n\0]/.test(value.name) &&
        'text' in value && typeof value.text === 'string' && !!value.text.trim() && !value.text.includes('\0') &&
        new TextEncoder().encode(value.text).length <= 65536;
}

export async function readAttachment(file: File, endpoint: string, signal: AbortSignal) {
    if (/\.(txt|md|csv|json)$/i.test(file.name) && file.size <= 65536) {
        const text = new TextDecoder('utf-8', {fatal:true}).decode(await file.arrayBuffer());
        if (!validDocument({name:file.name, text})) throw new Error('text');
        return {name:file.name, content:text};
    }
    if (!endpoint || !/\.(xlsx|docx|pdf)$/i.test(file.name) || file.size > 4 * 1024 * 1024) throw new Error('file');
    const body = new FormData();
    body.append('file',file);
    const res = await fetch(endpoint,{method:'POST',credentials:'same-origin',redirect:'error',signal,
        headers:{'X-CSRF-Token':token()},body});
    if (!res.ok && res.headers.get('Content-Type')?.split(';')[0] === 'application/json') {
        const failure: unknown = await res.json();
        if (failure && typeof failure === 'object' && 'code' in failure && failure.code === res.status &&
            'message' in failure && typeof failure.message === 'string') throw new FileReadError(failure.message);
    }
    const value = await responseData(res);
    if (!validDocument(value)) throw new Error('document');
    return {name:value.name,content:value.text};
}

export class FileReadError extends Error {}

// 搜索表单只提交公开关键词。关闭后移除上次的请求宿主，公共表单引擎会丢弃迟到响应。
export function bindPublicSearch(host: HTMLElement, closePopovers: () => void, attach: (content: string)=>boolean) {
    const dialog = host.querySelector<HTMLDialogElement>('[data-wb-search-dialog]');
    const original = dialog?.querySelector('form')?.cloneNode(true) as HTMLFormElement | undefined;
    function clear() {
        dialog?.close();
        if (original) dialog?.querySelector('form')?.replaceWith(original.cloneNode(true));
    }
    host.querySelector('[data-wb-search-open]')?.addEventListener('click', () => {
        if (!dialog) return;
        closePopovers();
        dialog.showModal();
        dialog.querySelector<HTMLInputElement>('[name=query]')?.focus();
    });
    dialog?.querySelector('[data-wb-search-close]')?.addEventListener('click', clear);
    dialog?.addEventListener('cancel', clear);
    dialog?.addEventListener('submit', () => dialog.querySelector('[data-write-result]')?.replaceChildren());
    dialog?.addEventListener('change', () => {
        const button = dialog.querySelector<HTMLButtonElement>('[data-wb-cite]');
        if (button) button.disabled = !dialog.querySelector('[data-wb-source]:checked');
    });
    dialog?.addEventListener('click', e => {
        if (!(e.target instanceof Element) || !e.target.closest('[data-wb-cite]') || !dialog.open) return;
        const rows = Array.from(dialog.querySelectorAll('[data-wb-source]:checked'), el =>
            el.closest('article')?.innerText.trim()).filter(Boolean);
        if (!rows.length) return;
        const source = dialog.querySelector('[data-wb-provider]')?.textContent;
        if (attach([source, ...rows].join('\n\n'))) clear();
        else dialog.querySelector('[data-wb-cite-error]')?.removeAttribute('hidden');
    });
    return clear;
}

function download(button: HTMLButtonElement, endpoint: string, format: 'xlsx' | 'docx', text: ()=>string) {
    button.addEventListener('click',async () => {
        const group = button.parentElement!;
        const status = group.querySelector<HTMLElement>('[role=status]')!;
        status.textContent = '';
        button.disabled = true;
        try {
            const data:WorkbenchFileExportReq = {format,text:text()};
            const res = await fetch(endpoint,{method:'POST',credentials:'same-origin',redirect:'error',
                headers:{'Content-Type':'application/json','X-CSRF-Token':token()}, body:JSON.stringify(data)});
            const mime = format==='xlsx' ? 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' :
                'application/vnd.openxmlformats-officedocument.wordprocessingml.document';
            if (!res.ok || res.headers.get('Content-Type')?.split(';')[0] !== mime) throw new Error('format');
            const blob = await res.blob();
            if (!button.isConnected) return;
            if (!blob.size || blob.size > 4*1024*1024) throw new Error('size');
            const a = document.createElement('a');
            a.href = URL.createObjectURL(blob);
            a.download = 'report.'+format;
            a.click();
            window.setTimeout(()=>URL.revokeObjectURL(a.href),2000);
        } catch {
            status.textContent = group.dataset.error || '';
        } finally {button.disabled = false;}
    });
}

function printAnswer(answer: HTMLElement) {
    const frame = document.createElement('iframe');
    frame.setAttribute('sandbox','allow-same-origin allow-modals');
    frame.setAttribute('aria-hidden','true');
    frame.className = 'ai-wb-print';
    document.body.append(frame);
    const doc = frame.contentDocument!;
    const article = answer.cloneNode(true) as HTMLElement;
    article.querySelectorAll('button,select,.ai-wb-doc-controls,.ai-wb-plot').forEach(node=>node.remove());
    const style = doc.createElement('style');
    style.textContent = 'body{font:12pt/1.7 system-ui;overflow-wrap:anywhere}table{border-collapse:collapse}th,td{padding:.4em;border:1px solid #aaa}pre{white-space:pre-wrap}tr{break-inside:avoid}';
    doc.head.append(style);
    doc.body.append(article);
    frame.contentWindow!.addEventListener('afterprint',()=>frame.remove(),{once:true});
    frame.contentWindow!.print();
    window.setTimeout(()=>frame.remove(),60000);
}

function chart(controls: HTMLElement, table: HTMLTableElement) {
    const toggle=controls.querySelector<HTMLButtonElement>('[data-wb-plot]')!;
    const select=controls.querySelector<HTMLSelectElement>('[data-wb-series]')!;
    const rows=Array.from(table.rows);
    const head=rows.shift()!;
    toggle.hidden=true;
    if(rows.length<2 || rows.length>100 || head.cells.length<2 || head.cells.length>64 ||
        rows.some(row=>row.cells.length!==head.cells.length || !row.cells[0].textContent.trim())) return;
    // 只绘制整列均为有限数值且单位一致的指标。原表始终保留，缺值不补零。
    for(let i=1;i<head.cells.length;i++){
        const first=rows[0].cells[i].textContent.trim();
        if(rows.every(row=>{
            const v=row.cells[i].textContent.trim();
            return /^[-+]?(?:\d+(?:\.\d+)?|\.\d+)%?$/.test(v) && v.endsWith('%')===first.endsWith('%') &&
                Number.isFinite(parseFloat(v)) && Math.abs(parseFloat(v))<=Number.MAX_SAFE_INTEGER;
        })) select.add(new Option(head.cells[i].textContent,String(i)));
    }
    if(!select.length)return;
    const plot=document.createElement('div');
    plot.className='ai-wb-plot';
    plot.hidden=true;
    controls.after(plot);
    toggle.hidden=false;
    function draw(){
        const i=Number(select.value);
        const values=rows.map(row=>parseFloat(row.cells[i].textContent));
        const lo=Math.min(0,...values), hi=Math.max(0,...values);
        const span=hi-lo||1;
        plot.replaceChildren();
        const heading=document.createElement('strong');
        heading.textContent=head.cells[i].textContent;
        plot.append(heading);
        rows.forEach((row,n)=>{
            const line=document.createElement('div');
            const label=document.createElement('span');
            label.textContent=row.cells[0].textContent;
            const value=document.createElement('b');
            value.textContent=row.cells[i].textContent;
            const bar=document.createElement('i');
            const fill=document.createElement('i');
            fill.style.marginLeft=(Math.min(0,values[n])-lo)/span*100+'%';
            fill.style.width=Math.abs(values[n])/span*100+'%';
            fill.classList.toggle('is-negative',values[n]<0);
            bar.append(fill);
            line.append(label,bar,value);
            plot.append(line);
        });
    }
    select.addEventListener('change',draw);
    toggle.addEventListener('click',()=>{
        plot.hidden=!plot.hidden;
        toggle.setAttribute('aria-expanded',String(!plot.hidden));
        select.hidden=plot.hidden||select.length<2;
        if(!plot.hidden)draw();
    });
}

// 按原有阅读顺序保留段落、换行、序号和表格单元格，排除下载控件、图表与状态文字。
function documentText(answer: HTMLElement) {
    return Array.from(answer.children,block=>{
        const table=block.querySelector<HTMLTableElement>('table.ai-md-table');
        if (table) return Array.from(table.rows,row=>
            Array.from(row.cells,cell=>cell.textContent.replace(/[\t\n\r]+/g,' ')).join('\t')).join('\n');
        if (block.matches('ul,ol')) {
            return Array.from(block.children,(item,i)=>(block.matches('ol') ? String(i+1)+'. ' : '• ')+item.textContent).join('\n');
        }
        const copy = block.cloneNode(true) as Element;
        copy.querySelectorAll('br').forEach(br=>br.replaceWith('\n'));
        return copy.textContent.replace(/\t/g,'    ');
    }).join('\n\n');
}

export function documentTools(host:HTMLElement, answer:HTMLElement, raw:string) {
    const endpoint=host.querySelector<HTMLElement>('[data-wb-file-export]')?.dataset.wbFileExport;
    if (!endpoint || !raw.trim()) return;
    const doc = host.querySelector<HTMLTemplateElement>('template[data-wb-doc-controls]');
    const tabular = host.querySelector<HTMLTemplateElement>('template[data-wb-table-controls]');
    if (!doc || !tabular) return;
    const group = doc.content.firstElementChild!.cloneNode(true) as HTMLElement;
    download(group.querySelector('[data-wb-docx]')!,endpoint,'docx',()=>documentText(answer));
    group.querySelector('[data-wb-pdf]')!.addEventListener('click',()=>printAnswer(answer));
    answer.after(group);
    answer.querySelectorAll<HTMLTableElement>('table.ai-md-table').forEach(table=>{
        const tools=tabular.content.firstElementChild!.cloneNode(true) as HTMLElement;
        download(tools.querySelector('[data-wb-xlsx]')!,endpoint,'xlsx',()=>
            Array.from(table.rows,row=>Array.from(row.cells,cell=>'"'+cell.textContent.replace(/"/g,'""')+'"').join(',')).join('\r\n'));
        table.parentElement!.append(tools);
        chart(tools,table);
    });
}
