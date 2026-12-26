// 在隔离执行上下文中只取可见文本和渲染事实，避免调用页面自定义的选择器或读取表单值。
(async () => {
    const text = (value, n = 96) => (value || '').trim().replace(/\s+/g, ' ').slice(0, n);
    const shown = e => !e.closest('[hidden],[aria-hidden="true"]') && e.getClientRects().length && getComputedStyle(e).visibility === 'visible';
    const list = (selector, n) => Array.from(document.querySelectorAll(selector)).filter(shown).slice(0,n);
    const tag = e => e.localName;
    const result = {
        title:text(document.title),
        description:text(document.querySelector('meta[name="description"]')?.content,220),
        sections:list('header,nav,main,section,article,aside,footer,form',40).map(tag),
        headings:list('h1,h2,h3,h4,h5,h6',24).map(e=>tag(e)+' '+text(e.innerText)),
        actions:list('button,[role="button"],a[class*="btn"]',12).map(e=>text(e.innerText)).filter(Boolean),
        excerpts:list('p,li,figcaption',6).filter(e=>!e.closest('form')).map(e=>text(e.innerText,120)).filter(Boolean),
        layout:[], interactions:[]
    };
    for(const e of list('header,nav,main,section,article,aside,footer,main>div,body>div,h1,h2,button,[role="tab"],details,table',window.innerWidth<600 ? 10 : 18)){
        const s=getComputedStyle(e), b=e.getBoundingClientRect();
        const cols=s.display.includes('grid')?' columns='+s.gridTemplateColumns.split(' ').length:'';
        result.layout.push(text([tag(e),text(e.getAttribute('role'),24), Math.round(b.x)+','+Math.round(b.y), Math.round(b.width)+'x'+Math.round(b.height),s.display+cols,s.flexDirection,s.gap,s.padding,s.color,s.backgroundColor,s.fontSize,s.fontWeight,text(s.fontFamily,32),s.borderRadius].join(' '),210));
    }
    if(window.innerWidth<600)return result;
    for(const e of list('summary,button[aria-expanded="false"],button[aria-controls],button[onclick],[role="tab"],[role="button"][aria-expanded="false"]',12)){
        if(result.interactions.length>=6 || !shown(e) || e.closest('a,form,[disabled],[aria-disabled="true"],[aria-selected="true"]') || e.matches('[type="submit"],[form],[formaction],[download]')) continue;
        const label = text(e.innerText,48);
        if(e.matches('button[onclick]:not([aria-controls]):not([aria-expanded]):not([role=tab])') && !/展开|详情|参数|规格|show|expand|more|details/i.test(label)) continue;
        if (!label || /支付|购买|提交|登录|删除|确认|pay|buy|submit|delete|sign in|log in/i.test(label)) continue;
        const target = e.closest('details') || document.getElementById(e.getAttribute('aria-controls')||'');
        const before = new Set(document.body.innerText.split('\n').map(line=>text(line)));
        e.click();
        await new Promise(r=>setTimeout(r,80));
        const content = target && shown(target) ? target.innerText : document.body.innerText;
        const changed = text(content.split('\n').filter(line=>!before.has(text(line))).join(' '),220);
        if(changed) result.interactions.push(label+' → '+changed);
    }
    return result;
})()
