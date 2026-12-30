function initStepmeter():void {
    document.querySelectorAll<HTMLElement>('[data-stepmeter]').forEach(root=>{
        if(root.dataset.meterBound)return
        const steps=Array.from(root.querySelectorAll<HTMLButtonElement>('[data-meter-value]'))
        const next=root.querySelector<HTMLButtonElement>('[data-meter-next]')
        const panel=root.querySelector<HTMLElement>('.sky-meter-console')
        const status=root.querySelector('output')
        if(!steps.length||!next||!panel||!status)return
        root.dataset.meterBound='1'
        const bars=root.hasAttribute("data-meter-bars") ? root.previousElementSibling?.querySelectorAll(".sky-barlist-row") : null
        const forward=next.textContent
        const total=Number(steps[steps.length-1].dataset.meterValue)
        let current=0
        const select=(i:number)=>{
            current=i
            steps.forEach((el,j)=>el.setAttribute('aria-pressed',String(i===j)))
            const el=steps[i]
            root.style.setProperty("--liquid",el.dataset.meterFill || "")
            if(bars?.length===steps.length)bars.forEach((bar,j)=>bar.setAttribute("aria-current",i===j?"step":"false"))
            status.textContent=[el.firstElementChild?.textContent,el.querySelector('strong')?.textContent].join('  ·  ')
            root.style.setProperty('--reading',String(total?Number(el.dataset.meterValue)/total:(i+1)/steps.length))
            next.textContent=(i===steps.length-1?next.dataset.again:forward)||''
        }
        panel.hidden=false
        steps.forEach((el,i)=>{el.disabled=false;el.addEventListener('click',()=>select(i))})
        next.addEventListener('click',()=>select((current+1)%steps.length))
        select(0)
        const tabs=root.closest<HTMLElement>('.sky-tabs')
        const outer=tabs?.parentElement?.closest('.sky-tabs')
        if(!root.hasAttribute('data-meter-sync')||!tabs||!outer||tabs.dataset.meterSyncBound)return
        tabs.dataset.meterSyncBound='1'
        tabs.addEventListener('change',ev=>{
            const idx=Array.from(tabs.querySelectorAll(':scope > .sky-tabs-nav input')).indexOf(ev.target as Element)
            if(idx<0)return
            outer.querySelectorAll<HTMLElement>('[data-meter-sync]').forEach(other=>{
                const peer=other.closest('.sky-tabs')
                if(!peer||peer===tabs||peer.parentElement?.closest('.sky-tabs')!==outer)return
                const target=peer.querySelectorAll<HTMLInputElement>(':scope > .sky-tabs-nav input')[idx]
                if(target&&!target.checked){
                    target.checked=true
                    target.dispatchEvent(new Event('change',{bubbles:true}))
                }
            })
        })
    })
}
