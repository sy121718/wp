{
const win=window,doc=document
const facts=JSON.parse(doc.querySelector('#wd-offline-catalog')?.textContent||'{}')
const allItems=JSON.parse(doc.querySelector('[data-plan-hub]')?.dataset.planItems||'[]')
const data={products:Object.fromEntries(allItems.map(p=>[p.url,{...p,defaultPrice:Number(facts[p.slug].minPrice),sku:p.slug}]))}
for(const root of doc.querySelectorAll('[data-site-catalog]')){
 const find=s=>root.querySelector(s), all=s=>Array.from(root.querySelectorAll(s))
 const list=find('.sky-product-list-items'),input=find('[data-catalog-search-form] [name=q]')
 if(!list||!input)continue
 input.value=new URLSearchParams(location.search).get("q")||"";const rows=all('[data-quick-view-card]').map(el=>{
  const item=data.products[el.dataset.quickUrl]
  return {el,item,price:Number(item.defaultPrice),title:[item.name,item.subtitle,item.sku].join(' ').toLowerCase()}
 })
 const min=find('[name=minPrice]'),max=find('[name=maxPrice]'),clear=find('[data-catalog-search-clear]')
 const priceLimit=Math.ceil(Math.max(...rows.map(x=>x.price))/100)*100
 min.max=max.max=String(priceLimit);max.value=max.max
 max.nextElementSibling.value=max.value
 const menu=find('[data-catalog-sort]'),shortcut=find('[data-catalog-price-sort]')
 const orderLinks=all('[data-catalog-sort] a[data-catalog-query]')
 const orderKey=a=>new URLSearchParams(a.dataset.catalogQuery).get('orderBy')||'default'
 for(const option of orderLinks)if(!['default','priceAsc','priceDesc'].includes(orderKey(option)))option.parentElement.remove()
 for(const el of all('[data-catalog-sort] .is-disabled'))el.parentElement.remove()

 root.addEventListener('click',e=>{
  const hit=e.target.closest('[data-catalog-query*="layout="]')
  if(!hit)return
  consume(e)
  const params=new URLSearchParams(hit.dataset.catalogQuery)
  list.dataset.catalogView=params.get('layout')
  if(params.has('columns'))list.style.setProperty('--catalog-columns','repeat('+params.get('columns')+',minmax(0,1fr))')
  else list.style.removeProperty('--catalog-columns')
  list.style.setProperty('--sky-stagger-columns',params.get('columns')||'1')
  for(const el of all('[data-catalog-query*="layout="]')){
   el.classList.toggle('is-active',el===hit)
   if(el===hit)el.setAttribute('aria-current','true');else el.removeAttribute('aria-current')
  }
 },true)
 root.addEventListener('click',e=>{
  const link=e.target.closest('.sky-product-list-filters a[data-catalog-query]');if(!link)return
  const params=new URLSearchParams(link.dataset.catalogQuery);const option=Array.from(params).find(([key])=>key.startsWith('option.'));if(!option)return
  consume(e);const key=option[0].slice(7),value=option[1];if(attributes.get(key)?.includes(value))attributes.delete(key);else attributes.set(key,value.split(','));update();panelState()
 },true)
 const hint=doc.createElement('p'),recover=doc.createElement('button')
 hint.setAttribute('role','status');hint.setAttribute('aria-live','polite')
 recover.type='button';recover.className='btn btn-secondary';recover.textContent='清除筛选';recover.dataset.previewReset=''
 list.before(hint,recover)
 let composing=false,timer,order='default',floor=0,ceiling=priceLimit;const attributes=new Map()
 const matches=x=>Array.from(attributes).every(([key,values])=>x.item.variants.some(v=>v.enabled&&values.includes(v.options[key])))
 function update(){
  win.clearTimeout(timer)
  const q=input.value.trim().toLowerCase()
  clear.hidden=!input.value
  const shown=rows.filter(x=>x.title.includes(q)&&x.price>=floor&&x.price<=ceiling&&matches(x))
  if(order!=='default')shown.sort((a,b)=>order==='priceAsc'?a.price-b.price:b.price-a.price)
  list.replaceChildren(...shown.map(x=>x.el))
  hint.textContent=shown.length?'共 '+shown.length+' 件商品':'没有符合条件的商品，请调整关键词或价格。'
  recover.hidden=shown.length>0
  for(const a of all('.sky-product-list-filters a[data-catalog-query]')){
   const params=new URLSearchParams(a.dataset.catalogQuery);let active=false
   for(const [key,value] of params)if(key.startsWith('option.'))active=(attributes.get(key.slice(7))||[]).includes(value)
   a.classList.toggle('is-active',active);if(active)a.setAttribute('aria-current','true');else a.removeAttribute('aria-current')
  }
  for(const a of orderLinks){
   const on=order===orderKey(a)
   a.classList.toggle('is-active',on)
   if(on){a.setAttribute('aria-current','true');find('[data-catalog-sort-current]').textContent=a.textContent}
   else a.removeAttribute('aria-current')
  }
  shortcut.hidden=false
  shortcut.querySelector('span').textContent=order==='priceAsc'?'↑':order==='priceDesc'?'↓':'↕'
  shortcut.setAttribute('aria-label',order==='priceAsc'?'价格从高到低':'价格从低到高')
  shortcut.setAttribute('aria-pressed',String(order!=='default'))
 }
 const consume=e=>{e.preventDefault();e.stopImmediatePropagation()}
 function schedule(){
  win.clearTimeout(timer);clear.hidden=!input.value
  if(!composing)timer=win.setTimeout(update,input.value?350:0)
 }
 input.addEventListener('compositionstart',()=>{composing=true;win.clearTimeout(timer)})
 input.addEventListener('compositionend',()=>{composing=false;schedule()})
 input.addEventListener('input',e=>{e.stopPropagation();if(!e.isComposing)schedule()})
 input.addEventListener('search',e=>{consume(e);if(!composing)update()})
 // 手机筛选器的线上草稿会发起实时计数请求。离线页面从本地商品计算，并让视图点击直达原生切列逻辑。
 const original=find('.sky-product-list-filter-toggle input'),toggle=original.cloneNode(true)
 original.replaceWith(toggle)
 const panel=find('.sky-product-list-catalog'),footer=find('[data-catalog-footer]'),apply=find('[data-catalog-apply]')
 function panelState(){
  footer.hidden=!(toggle.checked&&win.getComputedStyle(panel).display==='grid')
  if(footer.hidden)return
  const q=input.value.trim().toLowerCase()
  const count=rows.filter(x=>x.title.includes(q)&&x.price>=min.valueAsNumber&&x.price<=max.valueAsNumber&&matches(x)).length
  apply.textContent=apply.dataset.show.replace('{n}',count)
 }
 toggle.addEventListener('change',panelState)
 win.addEventListener('resize',panelState)
 root.addEventListener('input',()=>win.queueMicrotask(panelState))
 root.addEventListener('keydown',e=>{
  if(e.key==='Escape'&&toggle.checked&&!menu.open){toggle.checked=false;panelState();toggle.focus({preventScroll:true})}
 })
 function applyPrice(){
  floor=min.valueAsNumber;ceiling=max.valueAsNumber

  if(toggle?.checked){toggle.checked=false;toggle.dispatchEvent(new win.Event('change',{bubbles:true}))}
 }
 doc.addEventListener('submit',e=>{
  if(!root.contains(e.target))return
  consume(e)
  if(e.target.hasAttribute('data-catalog-price-form'))applyPrice()
  if(!composing)update()
 },true)
 doc.addEventListener('click',e=>{
  if(!root.contains(e.target))return
  const target=e.target.closest('[data-preview-reset],[data-catalog-reset],[data-catalog-search-clear],[data-catalog-sort] a,[data-catalog-price-sort],[data-catalog-apply]')
  if(!target)return
  consume(e)
  if(target===recover||target.hasAttribute('data-catalog-reset')){
   input.value='';attributes.clear();min.value=min.min;max.value=max.max
   for(const slider of [min,max])slider.nextElementSibling.value=slider.value
   order='default';applyPrice();input.focus({preventScroll:true})
  }else if(target===clear){input.value='';input.focus({preventScroll:true})}
  else if(target.hasAttribute('data-catalog-apply'))applyPrice()
  else{
   order=target===shortcut?(order==='priceAsc'?'priceDesc':'priceAsc'):orderKey(target)
   if(menu.open){menu.open=false;menu.querySelector('summary').focus({preventScroll:true})}
  }
  update()
 },true)
 update()
}
}

function localOnly(e){
 e.preventDefault();e.stopImmediatePropagation()
 let panel=document.querySelector('#demo-notice')
 if(!panel){
  panel=document.createElement('dialog');panel.id='demo-notice'
  panel.style='padding:28px;max-width:min(88vw,410px);font-size:16px;border:1px solid #232323'
  const title=document.createElement('h2');title.textContent='本地演示'
  const message=document.createElement('p');message.textContent='账户、表单与交易需在导入并发布后使用。当前页面不会提交信息。'
  const close=document.createElement('button');close.type='button';close.className='btn btn-primary';close.onclick=()=>panel.close();close.textContent='继续浏览'
  panel.append(title,message,close);document.body.append(panel)
 }
 panel.showModal()
}
document.addEventListener('submit',e=>{
 if(e.target.hasAttribute('data-site-search-form')){
  e.preventDefault();e.stopImmediatePropagation()
  location.assign('products.html?q='+encodeURIComponent(new FormData(e.target).get('q')||''));return
 }
 if(!e.target.closest('[data-site-catalog]'))localOnly(e)
},true)
document.addEventListener('click',e=>{
 if(e.target.closest('[data-cart-add],[data-buy-now],[data-cart-payment-start],[data-cart-submit],[data-site-write]'))localOnly(e)
},true)
for(const f of document.querySelectorAll('input[type="password"],input[type="email"],input[type="tel"],textarea')){
 f.disabled=true;f.placeholder='本地演示不提交个人信息'
}
