// 只保存当前站点的商品和变体标识。价格、图片和可选项每次从当前发布产物读取。
function initProductplan(): void {
    type Options = Record<string,string>
    type PickItem = {slug:string; options?:string}
    type Variant = {id:string; price?:string; options:Options}
    type Product = {slug:string;name:string;subtitle:string;image:string;url:string;variants:Variant[];groups:{key:string;name:string;values:{key:string;label:string}[]}[]|null}
    const hub=document.querySelector<HTMLElement>('[data-plan-hub]')
    if(!hub || hub.dataset.planBound || !hub.dataset.planItems)return
    const doc=hub.ownerDocument
    const ownerView=doc.defaultView
    const modalNode=hub.querySelector<HTMLDialogElement>('[data-plan-modal]')
    const bodyNode=modalNode?.querySelector<HTMLElement>('[data-plan-body]')
    if(!ownerView || !modalNode || !bodyNode || !modalNode.showModal)return
    const view=ownerView,modal=modalNode,body=bodyNode
    // 独立边界只承载原有 dialog，避免页眉祖先或入口自身显隐阻断 top layer。
    // 后缀类与组件编译 CSS 共用作用域，不复制入口的高级显隐/布局规则。
    const surface=doc.createElement('div')
    surface.dataset.planSurface=''
    surface.className=Array.from(hub.classList,name=>name+'--plan-surface').join(' ')
    function mount(){
        const inherited=view.getComputedStyle(hub!)
        for(const name of Array.from(inherited)){
            if(name.startsWith('--'))surface.style.setProperty(name,inherited.getPropertyValue(name))
        }
        surface.style.direction=inherited.direction
        if(!surface.isConnected)doc.body.append(surface)
        if(modal.parentElement!==surface)surface.append(modal)
    }
    view.addEventListener('resize',()=>{if(modal.open)mount()})
    const words=modal.dataset
    const products:Product[]=JSON.parse(hub.dataset.planItems)
    const bySlug=new Map(products.map(p=>[p.slug,p]))
    const byURL=new Map(products.map(p=>[new URL(p.url,doc.baseURI).pathname,p]))
    const currency=hub.dataset.currency||''
    const key='sky-productplan/'+hub.dataset.planHub
    const selections=new Map<Product,Variant>()
    let opener:HTMLElement|null=null
    const match=(p:Product,options:Options)=>p.variants.find(v=>Object.keys(options).every(k=>v.options[k]===options[k]))
    try{
        const stored:unknown=JSON.parse(view.sessionStorage.getItem(key)||'[]')
        if(Array.isArray(stored))for(const entry of stored){
            if(!Array.isArray(entry))continue
            const p=bySlug.get(entry[0])
            const v=p?.variants.find(row=>row.id===entry[1])
            if(p&&v)selections.set(p,v)
        }
    }catch(err){console.warn('读取当前会话搭配清单失败',err)}
    function refresh(){
        doc.querySelectorAll('[data-plan-count]').forEach(el=>el.textContent=String(selections.size))
    }
    function save(){
        refresh()
        try{view.sessionStorage.setItem(key,JSON.stringify(Array.from(selections,([p,v])=>[p.slug,v.id])))}
        catch(err){console.warn('搭配清单仅在当前页可用',err)}
    }
    function add<K extends keyof HTMLElementTagNameMap>(parent:HTMLElement,tag:K,text?:string){
        const el=doc.createElement(tag)
        if(text)el.textContent=text
        parent.append(el)
        return el
    }
    function button(parent:HTMLElement,text:string|undefined,action:()=>void){
        const b=add(parent,'button',text)
        b.type='button'
        b.addEventListener('click',action)
        return b
    }
    function image(parent:HTMLElement,p:Product){
        if(!p.image)return
        const img=add(parent,'img')
        img.alt=p.name
        img.src=p.image
    }
    function show(){
        mount()
        if(!modal.open){
            opener=doc.activeElement as HTMLElement
            modal.showModal()
        }
        body.scrollTop=0
        const title=body.querySelector('h2')
        if(title){title.tabIndex=-1;title.focus({preventScroll:true})}
    }
    const price=(v:Variant)=>v.price?currency+' '+v.price:''
    function list(failed=false){
        body.replaceChildren()
        modal.dataset.view='list'
        add(body,'h2',modal.getAttribute('aria-label')||'')
        if(failed)add(body,'p',words.fail)
        else if(!selections.size)add(body,'p',words.empty)
        let cents=0,priced=selections.size>0
        selections.forEach((v,p)=>{
            const row=add(body,'div')
            row.className='sky-plan-row'
            image(row,p)
            const info=add(row,'div')
            add(info,'strong',p.name)
            add(info,'small',(p.groups||[]).map(g=>g.values.find(option=>option.key===v.options[g.key])?.label).filter(Boolean).join(' · '))
            button(info,[price(v),words.edit].filter(Boolean).join('　'),()=>detail(p,v))
            button(row,words.remove,()=>{selections.delete(p);save();list()}).setAttribute('aria-label',words.remove+' '+p.name)
            if(!v.price||!/^\d+(?:\.\d{1,2})?$/.test(v.price)){priced=false;return}
            const [whole,fraction='']=v.price.split('.')
            cents+=Number(whole+fraction.padEnd(2,'0'))
        })
        if(priced&&Number.isSafeInteger(cents))add(body,'p',words.total+'　'+currency+' '+(cents/100).toFixed(2))
        button(body,words.return,()=>modal.close()).className='sky-plan-action'
        show()
    }
    function detail(p:Product,initial:Variant){
        body.replaceChildren()
        modal.dataset.view='detail'
        if(p.image){
            const figure=add(body,'figure')
            image(figure,p)
            figure.addEventListener('pointermove',e=>{
                if(e.pointerType!=='mouse')return
                const box=figure.getBoundingClientRect()
                figure.querySelector('img')!.style.transformOrigin=((e.clientX-box.left)*100/box.width)+'% '+((e.clientY-box.top)*100/box.height)+'%'
            })
        }
        const info=add(body,'section')
        add(info,'h2',p.name)
        const cost=add(info,'output')
        let chosen=initial
        const inputs:HTMLInputElement[]=[]
        const update=()=>{
            cost.textContent=price(chosen)
            inputs.forEach(el=>{el.checked=chosen.options[el.name]===el.value})
        }
        for(const group of p.groups||[]){
            const values=group.values.filter(o=>p.variants.some(v=>v.options[group.key]===o.key))
            if(!values.length)continue
            const set=add(info,'fieldset')
            add(set,'legend',group.name)
            for(const o of values){
                const label=add(set,'label')
                const el=add(label,'input')
                el.type='radio';el.name=group.key;el.value=o.key
                inputs.push(el)
                label.append(o.label)
                el.addEventListener('change',()=>{
                    chosen=match(p,{...chosen.options,[group.key]:o.key})||match(p,{[group.key]:o.key})||chosen
                    update()
                })
            }
        }
        update()
        button(info,selections.has(p)?words.edit:words.add,()=>{selections.set(p,chosen);save();list()}).className='sky-plan-action'
        if(p.subtitle)add(info,'p',p.subtitle)
        const more=add(info,'a',words.more)
        more.href=p.url
        more.setAttribute('data-plan-detail','')
        more.addEventListener('click',()=>{
            try{view.sessionStorage.setItem(key+'/detail',JSON.stringify([p.slug,chosen.id]))}
            catch(err){console.warn('无法传递所选商品规格',err)}
        })
        show()
    }
    function currentVariant(p:Product,trigger:HTMLElement):Variant|undefined{
        const variants=new Map(p.variants.map(v=>[v.id,v]))
        const project=(hub!.dataset.planHub||'').split('/')[0]
        const boundary=trigger.closest('.sky-marquee-track, .sky-cardstack-card, body')
        const candidates=Array.from(doc.querySelectorAll<HTMLElement>('[data-variant-picker="selector"]')).filter(selector=>{
            if(selector.closest('dialog')||selector.dataset.projectId!==project||selector.closest('.sky-marquee-track, .sky-cardstack-card, body')!==boundary)return false
            const rows=Array.from(selector.querySelectorAll<HTMLElement>('[data-variant-row]'))
            return rows.length>0&&rows.every(row=>variants.has(row.dataset.variantRow||''))
        })
        // 使用入口最近的共同布局；同商品的另一组选择器不能替当前区域补齐选项。
        let scoped=candidates
        for(let area=trigger.parentElement;area;area=area.parentElement){
            const scope=area
            const local=candidates.filter(selector=>scope.contains(selector))
            if(local.length){scoped=local;break}
        }
        let result:Variant|undefined
        for(const selector of scoped){
            const groups=Array.from(selector.querySelectorAll<HTMLElement>('[data-variant-group]'))
            const options:Options={}
            for(const group of groups){
                const key=group.dataset.variantGroup||''
                const checked=group.querySelectorAll<HTMLInputElement>('input[type=radio]:checked')
                if(!key||key in options||checked.length!==1)return
                options[key]=checked[0].value
            }
            if(!groups.length)return
            const rows=Array.from(selector.querySelectorAll<HTMLElement>('[data-variant-row]')).filter(row=>{
                const v=variants.get(row.dataset.variantRow||'')
                if(!v||row.hasAttribute('data-variant-blocked')||Object.keys(v.options).length!==groups.length)return false
                const choices=Array.from(row.querySelectorAll<HTMLElement>('[data-variant-dimension]'))
                return choices.length===groups.length&&choices.every(choice=>options[choice.dataset.variantDimension||'']===choice.dataset.variantValue)&&Object.keys(options).every(key=>v.options[key]===options[key])
            })
            if(rows.length!==1)return
            const selected=variants.get(rows[0].dataset.variantRow||'')!
            if(result&&result.id!==selected.id)return
            result=selected
        }
        return result
    }
    function activate(el:HTMLElement){
        const picks:PickItem[]=JSON.parse(el.dataset.planItems||'[]')||[]
        if(!picks.length){
            if(el.dataset.productplan==='detail'){
                const current=byURL.get(view.location.pathname)
                const selected=current&&(currentVariant(current,el)||selections.get(current)||current.variants[0])
                if(current&&selected)return detail(current,selected)
            }
            return list(true)
        }
        const group=new Map<Product,Variant>()
        for(const pick of picks){
            const p=bySlug.get(pick.slug)
            if(!p)return list(true)
            const options=Object.fromEntries(new URLSearchParams(pick.options))
            const old=selections.get(p)
            const v=(old&&match(p,{...old.options,...options}))||match(p,options)
            if(!v)return list(true)
            if(el.dataset.productplan==='detail')return detail(p,v)
            group.set(p,v)
        }
        group.forEach((v,p)=>selections.set(p,v))
        save();list()
    }
    modal.querySelector<HTMLButtonElement>('[data-plan-close]')!.onclick=()=>modal.close()
    modal.addEventListener('close',()=>{if(opener?.isConnected)opener.focus({preventScroll:true});opener=null})
    modal.addEventListener('click',event=>{
        if(event.target!==modal)return
        const r=modal.getBoundingClientRect()
        if(event.clientX<r.left||event.clientX>r.right||event.clientY<r.top||event.clientY>r.bottom)modal.close()
    })
    doc.querySelectorAll<HTMLElement>('[data-productplan]').forEach(el=>{
        const trigger=el.querySelector<HTMLButtonElement>('.sky-plan-open')
        if(!trigger)return
        trigger.disabled=false
        trigger.onclick=()=>el.hasAttribute('data-plan-hub')?list():activate(el)
    })
    const hasLinks=hub.hasAttribute('data-plan-links')
    doc.addEventListener('click',e=>{
        if(e.defaultPrevented||e.button!==0||e.metaKey||e.ctrlKey||e.altKey||e.shiftKey)return
        const a=e.target instanceof Element?e.target.closest<HTMLAnchorElement>('a[href]'):null
        if(!a||a.closest('[data-quick-view-dialog], [data-quick-view-card], .sky-product-list-title')||a.hasAttribute('data-plan-detail')||a.target||a.hasAttribute('download')||(!hasLinks&&!a.hasAttribute('data-plan-options')))return
        const url=new URL(a.href)
        const p=byURL.get(url.pathname)
        if(!p||url.origin!==view.location.origin||url.hash||url.search)return
        e.preventDefault()
        const v=a.dataset.planOptions?match(p,Object.fromEntries(new URLSearchParams(a.dataset.planOptions))):selections.get(p)||p.variants[0]
        if(v)detail(p,v);else list(true)
    })
    doc.addEventListener('sky:product-preview',event=>{
        if(!(event instanceof CustomEvent) || typeof event.detail?.url!=='string')return
        const url=new URL(event.detail.url,doc.baseURI)
        const p=byURL.get(url.pathname)
        if(!p||url.origin!==view.location.origin)return
        event.preventDefault()
        detail(p,selections.get(p)||p.variants[0])
    })
    // 详情页的选择器自行处理价格与库存，只恢复与已发布变体完全匹配的选项。
    try{
        const raw=view.sessionStorage.getItem(key+'/detail')
        const p=byURL.get(view.location.pathname)
        if(raw&&p){
            view.sessionStorage.removeItem(key+'/detail')
            const [slug,id]=JSON.parse(raw)
            const v=p.slug===slug&&p.variants.find(row=>row.id===id)
            if(v)doc.querySelectorAll<HTMLElement>('[data-variant-picker="selector"]').forEach(selector=>{
                if(!Array.from(selector.querySelectorAll<HTMLElement>('[data-variant-row]')).some(row=>row.dataset.variantRow===id))return
                const selected=Array.from(selector.querySelectorAll<HTMLInputElement>('input[type=radio]')).filter(el=>v.options[el.name]===el.value)
                selected.forEach(el=>el.checked=true)
                selected[0]?.dispatchEvent(new Event('change',{bubbles:true}))
            })
        }
    }catch(err){console.warn('读取所选商品规格失败',err)}
    refresh()
    hub.dataset.planBound='1'
}
