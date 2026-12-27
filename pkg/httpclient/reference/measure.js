// 此脚本只在隔离世界读取已清洗、禁脚本的文档。URL 只传回本地资产编号。
async function measure() {
  // 后台页的 decode 可能一直等到前台绘制，位图已内联，限时后仍可测量 CSS 盒。
  await Promise.race([
    Promise.all([...document.images].map(img => img.decode().catch(() => {}))),
    new Promise(resolve=>setTimeout(resolve,600))
  ])
  // 后台标签页会暂停 rAF，读取布局前给图片和样式一次完成机会。
  if (!document.hidden) await new Promise(resolve => {
    const fallback=setTimeout(resolve,200)
    requestAnimationFrame(() => requestAnimationFrame(() => {clearTimeout(fallback); resolve()}))
  })
  const select = (n, q) => Array.from(n.querySelectorAll(q))
  const text = (s, cap = 300) => String(s || '').replace(/\s+/g, ' ').trim().slice(0, cap)
  const box = e => e.getBoundingClientRect()
  const style = e => getComputedStyle(e)
  const shown = e => e && box(e).width > 0 && box(e).height > 0
  // 桌面和手机快照可能保留不同的轮播时刻。仅对单列、水平、纯平移的
  // Swiper 归档对齐第一张非副本，不调整内容顺序，不触发站点交互。
  let uncertainFrame = false
  for (const track of select(document,'.swiper-wrapper').filter(shown)) {
    const first = track.querySelector(':scope > .swiper-slide:not(.swiper-slide-duplicate)')
    const active = track.querySelector(':scope > .swiper-slide-active')
    const frame = track.parentElement
    if (!first || !frame || !shown(first)) continue
    const x = box(frame).left - box(first).left
    if (Math.abs(x) < 2) continue
    const transform = style(track).transform
    const matrix = new DOMMatrixReadOnly(transform === 'none' ? undefined : transform)
    if (!matrix.is2D || matrix.a !== 1 || matrix.d !== 1 || matrix.b || matrix.c ||
        Math.abs(box(first).width - box(frame).width) > 4 || style(track).direction !== 'ltr') {
      uncertainFrame = true
      continue
    }
    track.style.setProperty('transform','translate3d(' + (matrix.e + x) + 'px,' + matrix.f + 'px,0)','important')
    if (active && active !== first) {
      active.classList.remove('swiper-slide-active')
      active.setAttribute('aria-hidden','true')
      first.classList.add('swiper-slide-active')
      first.removeAttribute('aria-hidden')
    }
    if (Math.abs(box(frame).left - box(first).left) > 2) uncertainFrame = true
  }
  const title = 'h1,h2,h3,h4,h5,h6,[role="heading"]'
  const carousel = '.swiper-wrapper,.slick-track,.carousel-inner,[aria-roledescription="carousel"],[class*="carousel"],[class*="slider"]'
  const slide = '.swiper-slide,.sky-ifc-slide,.slick-slide,.carousel-item,[aria-roledescription="slide"],[data-slide],.slide'
  const clone = '.swiper-slide-duplicate,.slick-cloned,.cloned'
  const uniq = xs => [...new Set(xs.filter(Boolean))]
  const number = n => Math.round(n) || 0
  const color = c => {
    const m = c.match(/^rgb\((\d+), (\d+), (\d+)\)$/)
    return m ? '#' + m.slice(1).map(v => (+v).toString(16).padStart(2, '0')).join('') : c
  }
  // 动画被冻结在透明首帧时，只保留 CSS 已声明滚动时间线且有可见关键帧的正文。
  // 只读本地样式表，不解除冻结，保证截图时的轮播和普通动效不会自行播放。
  const reveals = new Set(), timelines = [], keyframes = new Map(), interactive = []
  const scopedTimeline = new Map(), frozenFrames = []
  function inspectAnimations(rules, scope) {
    for (const rule of rules) {
      if (rule instanceof CSSKeyframesRule) {
        if (keyframes.size < 512) keyframes.set(rule.name,rule)
        if ([...rule.cssRules].some(key => Number(key.style.opacity)>0)) reveals.add(rule.name)
      } else if (rule instanceof CSSStyleRule) {
        if (interactive.length<512 && /:(hover|focus)/.test(rule.selectorText) &&
            (rule.style.transform || rule.style.boxShadow || rule.style.opacity)) interactive.push(rule)
        const track = rule.style.animationTimeline
        if (track && track !== 'auto' && track !== 'none' && rule.style.animationName && timelines.length<512) {
          timelines.push(rule)
          if (scope) scopedTimeline.set(rule,scope)
        }
      } else if (rule instanceof CSSContainerRule) {
        // 只识别能在元素上复核的单一自定义属性条件。
        const cond=rule.conditionText.match(/^style\((--[\w-]+):\s*([\w-]+)\)$/)
        if (cond && !scope) inspectAnimations(rule.cssRules,cond)
      } else if (rule instanceof CSSLayerBlockRule || (rule instanceof CSSMediaRule ? matchMedia(rule.conditionText).matches :
          rule instanceof CSSSupportsRule && CSS.supports(rule.conditionText))) inspectAnimations(rule.cssRules,scope)
    }
  }
  for (const sheet of document.styleSheets) inspectAnimations(sheet.cssRules)
  const scrollReveals = timelines.filter(rule => rule.style.animationName.split(',').some(name=>reveals.has(name.trim())))
  // 按祖先裁剪盒递归求交，普通文档保留可纵向滚动的内容。
  // 轮播单帧和折叠问答的内容由专门的读取路径处理。
  const clips = new WeakMap()
  const documentClip = {left:0, top:0, right:innerWidth, bottom:Infinity}
  const overlap = (a,b) => b && Math.min(a.right,b.right) - Math.max(a.left,b.left) > 0 &&
      Math.min(a.bottom,b.bottom) - Math.max(a.top,b.top) > 0
  const accessibleOnly = '.skip-link,.sky-skip-link,.screen-reader-text,.sr-only,.visually-hidden,.u-visuallyHidden'
  const intersect = (r, b, x=true, y=true) => {
    if (x) {r.left=Math.max(r.left,b.left); r.right=Math.min(r.right,b.right)}
    if (y) {r.top=Math.max(r.top,b.top); r.bottom=Math.min(r.bottom,b.bottom)}
  }
  function clip(el) {
    if (!el) return documentClip
    if (clips.has(el)) return clips.get(el)
    const parent = clip(el.parentElement)
    const s = style(el)
    if (!parent || el.matches(accessibleOnly) || s.display === 'none' || s.contentVisibility === 'hidden' ||
        (Number(s.opacity) === 0 && !scrollReveals.some(rule => el.matches(rule.selectorText))) || /opacity\(0%?\)/.test(s.filter)) {
      clips.set(el,null)
      return null
    }
    const r = {...parent}
    if (s.position === 'fixed') r.bottom = Math.min(r.bottom,innerHeight)
    const b = box(el)
    if (s.clip.startsWith('rect(')) {
      const [t,right,bottom,left] = s.clip.slice(5,-1).split(',').map(parseFloat)
      intersect(r,{left:b.left+(left||0), top:b.top+(t||0),
        right:Number.isFinite(right)?b.left+right:b.right, bottom:Number.isFinite(bottom)?b.top+bottom:b.bottom})
    }
    if (s.clipPath.startsWith('inset(')) {
      const [t, right=t, bottom=t, left=right] = s.clipPath.slice(6,-1).split(' round ')[0].split(' ')
      const offset = (x,size) => parseFloat(x)*(x.endsWith('%') ? size/100 : 1) || 0
      intersect(r,{left:b.left+offset(left,b.width),top:b.top+offset(t,b.height),
          right:b.right-offset(right,b.width), bottom:b.bottom-offset(bottom,b.height)})
    }
    if (el !== document.body && el !== document.documentElement && s.display !== 'inline') {
      intersect(r,b,s.overflowX !== 'visible',s.overflowY !== 'visible')
    }
    const mask = overlap(r,r) ? r : null
    clips.set(el,mask)
    return mask
  }
  const visible = el => !!el && style(el).visibility === 'visible' && overlap(box(el),clip(el))
  const range = document.createRange()
  const renderedText = (el, cap=300) => {
    const iter = document.createTreeWalker(el,NodeFilter.SHOW_TEXT)
    let result = '', lastBlock = null
    for (let node=iter.nextNode();node && result.length < cap*3;node=iter.nextNode()) {
      const parent = node.parentElement
      if (!node.data.trim()) {
        if (result && !result.endsWith(' ')) result+=' '
        continue
      }
      if (!visible(parent) || parent.closest(clone+',style,.material-icons,[aria-hidden="true"]')) continue
      range.selectNodeContents(node)
      if (![...range.getClientRects()].some(r => overlap(r,clip(parent)))) continue
      let block=parent
      while (block !== el && style(block).display === 'inline') block=block.parentElement
      if (lastBlock !== block) result+=' '
      lastBlock = block
      result+=node.data
    }
    return text(result,cap)
  }
  const assets = (e, bounds) => {
    const out = []
    for (const el of [e, ...select(e, '*')]) {
      if (el.closest(clone) || !el.getClientRects().length || (bounds && !visible(el))) continue
      const values = [style(el).backgroundImage]
      if (!el.matches('img,br,hr')) {
        for (const pseudo of ['::before', '::after']) {
          const pseudoStyle = getComputedStyle(el,pseudo)
          if (pseudoStyle.content !== 'none') values.push(pseudoStyle.backgroundImage)
        }
      }
      if (el.tagName === 'IMG') values.unshift(el.currentSrc || el.getAttribute('src') || '')
      for (const value of values) for (const match of value.matchAll(/#rf-(\d+)/g)) {
        if (bounds && !bounds.rect && shown(el) && box(el).right > 0 && box(el).left < innerWidth) bounds.rect = box(el)
        if (bounds && !bounds.owners.has(match[1])) bounds.owners.set(match[1],el)
        out.push(match[1])
      }
    }
    return uniq(out).slice(0, 32)
  }
  const layout = (el, heading, picture) => {
    const b = box(el), s = style(el), h = style(heading || el)
    let bg = el
    while (bg.parentElement && style(bg).backgroundColor === 'rgba(0, 0, 0, 0)') bg = bg.parentElement
    const holder = el.querySelector(':scope > .e-con-inner,:scope > .container,:scope > .inner,:scope > .wrap') || el
    const hs = style(holder)
    const width = holder.clientWidth - parseFloat(hs.paddingLeft) - parseFloat(hs.paddingRight)
    const p = style(select(el,'p,li').find(shown) || el)
    const label = heading && box(heading)
    let children = [...holder.children].filter(shown)
    if (children.length === 1 && !children[0].matches(carousel)) children = [...children[0].children].filter(shown)
    const first = children.length && box(children[0])
    const cols = children.filter(c => Math.abs(box(c).top - first.top) < 6).map(c => number(box(c).x))
    return {x:number(b.x), y:number(b.y), width:number(b.width), height:number(b.height),
      headingX:number(label?.x),headingY:number(label?.y),
      imageX:number(picture?.x),imageY:number(picture?.y),imageWidth:number(picture?.width),imageHeight:number(picture?.height),
      bodyFontSize:number(parseFloat(p.fontSize)),bodyColor:color(p.color),
      contentWidth:number(width || b.width), fontSize:number(parseFloat(h.fontSize)),
      color:color(h.color), background:color(style(bg).backgroundColor), fontFamily:text(h.fontFamily,160),
      columns:Math.min(16,Math.max(1,new Set(cols).size))}
  }
  // 用等特异性的隔离标记切换原选择器，在禁脚本、冻结过渡的文档里读层叠后的实际值。
  // 不触发点击、焦点、导航，不把 CSS 或选择器交给构建器。
  const states = /:(hover|focus-within|focus-visible|focus)\b/g
  const selectors = new Map()
  const stateAttrs = {hover:'data-rf-hover',focus:'data-rf-focus'}
  const stateName = name => name === 'hover' ? 'hover' : 'focus'
  const relevant = []
  for (const rule of interactive) {
    const original = rule.selectorText
    if (relevant.length>=512 || original.length > 1200 || /:not\(|:has\(/.test(original)) continue
    for (const part of original.split(',')) {
      if (relevant.length>=512) break
      const state = part.match(/:(hover|focus-within|focus-visible|focus)\b/)
      if (!state) continue
      const owner = part.slice(0,state.index).trim()
      if (!owner || owner.endsWith('*')) continue
      const imageRule = /^\s+(?:>\s*)?img\s*$/.test(part.slice(state.index+state[0].length))
      relevant.push({owner, name:stateName(state[1]), imageRule, zoom:rule.style.transform})
    }
    selectors.set(rule, original)
    rule.selectorText = original.replace(states, (_, name) => '['+stateAttrs[stateName(name)]+']')
  }
  const matches = (node, selector) => {try {return node.matches(selector)} catch {return false}}
  function readState(owner, image) {
    const css=style(owner), media=style(image)
    const transform=media.transform
    const scale=transform.startsWith('matrix') ? new DOMMatrixReadOnly(transform).a : 1
    const lights=['::after','::before'].map(p=>{
      const s=getComputedStyle(owner,p)
      return s.content!=='none' && s.backgroundImage.includes('gradient(') ? s.opacity : ''
    })
    return {scale, shadow:css.boxShadow, lights:lights.join('/')}
  }
  let probes=0
  function imageEffects(root, pics, owners) {
    const effects=[]
    for (let index=0; index<pics.length && probes<128; index++) {
      const image=owners.get(pics[index])
      if (!image) continue
      const fx={index}
      let hint=0
      for (let node=image, n=0; node && n<6 && probes<128; node=node.parentElement,n++) {
        if (node===root && pics.length>1) break
        const local=relevant.filter(r=>matches(node,r.owner))
        if (local.length && visible(node)) {
          const before=readState(node,image)
          for (const name of ['hover','focus']) {
            const attr=stateAttrs[name]
            if (!local.some(r=>r.name===name) || node.hasAttribute(attr)) continue
            probes++
            node.setAttribute(attr,'')
            let after
            try {after=readState(node,image)} finally {node.removeAttribute(attr)}
            const ratio=after.scale/before.scale
            const light=(before.shadow!==after.shadow && after.shadow!=='none') || before.lights!==after.lights
            if (ratio>1.001 && ratio<=1.5) {fx.zoom=Math.round(ratio*1000)/1000; fx[name]=true}
            if (light) {
              fx.glow=fx[name]=true
              const tint=after.shadow.match(/^rgba?\((\d+), (\d+), (\d+)/)
              if (tint) fx.tint=color('rgb('+tint.slice(1).join(', ')+')')
              if (node===image && image.tagName!=='IMG' && !node.querySelector('img')) {
                const rule=local.find(r=>r.name===name && r.imageRule)
                const zoom=Number(rule?.zoom.match(/^scale\(([\d.]+)\)$/)?.[1])
                if (zoom>1 && zoom<=1.5) hint=zoom
              }
            }
          }
        }
        if (node===root) break
      }
      if (hint && !fx.zoom) {fx.zoom=hint; fx.inferred=true}
      if (fx.hover || fx.focus) effects.push(fx)
    }
    return effects
  }
  function readFrames(rule) {
    const frames=[]
    for (const f of rule.cssRules) {
      const value={}
      const set=(key,v,min,max)=>{if(v && +v>=min && +v<=max) value[key]=+v}
      set('opacity',f.style.opacity,0,1)
      set('scale',f.style.transform.match(/^scale\(([\d.]+)\)$/)?.[1],0.05,16)
      set('y',f.style.transform.match(/^translateY\((-?[\d.]+)px\)$/)?.[1],-500,500)
      set('blur',f.style.filter.match(/blur\(([\d.]+)px\)/)?.[1],0,32)
      set('brightness',f.style.filter.match(/brightness\(([\d.]+)\)/)?.[1],0,3)
      if (!Object.keys(value).length) continue
      for (const key of f.keyText.split(',')) {
        const offset=parseFloat(key)
        if (offset>=0 && offset<=100) frames.push({...value,offset})
        if (frames.length>32) return []
      }
    }
    return frames.sort((a,b)=>a.offset-b.offset)
  }
  // 只接受绑定本区块中已命名时间线、包裹在同一个吸顶舞台内的图层。
  function scrollTracks(root) {
    if (!timelines.length || box(root).height <= innerHeight) return []
    const tracks=[]
    const elements=[root,...select(root,'*').slice(0,512)]
    const stage=elements.find(node=>style(node).position==='sticky' && shown(node))
    if (!stage) return []
    for (const rule of timelines) {
      const animation=keyframes.get(rule.style.animationName)
      const timeline=rule.style.animationTimeline
      if (!animation || !timeline.startsWith('--') || !rule.style.animationRange.startsWith('contain')) continue
      let owner=stage.parentElement
      while (owner && root.contains(owner) && style(owner).viewTimelineName!==timeline) owner=owner.parentElement
      if (!owner || !root.contains(owner)) continue
      for (const selector of rule.selectorText.split(',')) {
        const target=selector.trim().replace(/::(before|after)$/,'')
        const el=elements.find(n=>stage.contains(n) && matches(n,target) && visible(n))
        if (!el) continue
        const cond=scopedTimeline.get(rule)
        if (cond && style(el).getPropertyValue(cond[1]).trim()!==cond[2]) continue
        const role=target!==selector.trim() ? 'veil' : style(el).backgroundImage.includes('#rf-') || el.querySelector('img') ? 'background' :
          el.querySelector(title+',p') || el.matches(title+',p') ? 'body' : text(el.textContent) ? 'title' : style(el).position==='absolute' ? 'veil' : ''
        if (!role || tracks.some(t=>t.role===role)) continue
        const frames=readFrames(animation)
        if (frames.length<2) continue
        const track={role,frames}
        if (role==='title') {
          track.text=text(el.textContent,120)
          const bg=style(el).backgroundImage
          const gradient=bg.match(/^linear-gradient\((-?[\d.]+)deg,/)
          if (gradient && style(el).backgroundClip==='text') {
            track.angle=number(+gradient[1])%360
            track.colors=[...bg.matchAll(/rgb\(\d+, \d+, \d+\)/g)].slice(0,8).map(m=>color(m[0]))
          }
        }
        tracks.push(track)
        if (frames[0].offset===0 && target===selector.trim()) frozenFrames.push([el,frames[0]])
      }
    }
    return tracks
  }
  const parts = []
  const skip = 'style,script,link,meta,br'
  function split(el, depth = 0) {
    if (!el || depth > 24 || parts.length >= 64) return
    const children = [...el.children].filter(x => !x.matches(skip))
    if (el.matches(accessibleOnly)) return
    // 盒装布局常用一层居中内框。连续多行独立图文按源序保留，同一行并排卡片仍为一组。
    const inner = el.querySelector(':scope > .e-con-inner,:scope > .inner,:scope > .container')
    if (inner && !el.matches('header,footer') && !inner.querySelector(slide)) {
      const rows = [...inner.children].filter(c => c.matches('div,article,section') && c.querySelector(title))
      if (rows.length >= 2 && (rows.filter(c => c.querySelector('img')).length >= 2 || rows.filter(c => c.querySelector('h2')).length >= 2)
        && ![...inner.children].some(c=>c.matches(title))) {
        for (const c of inner.children) if (!c.matches(skip)) split(c,depth+1)
        return
      }
    }
    const inside = el.matches('header,footer,section,nav,[role="banner"],[role="contentinfo"]')
    const blocks = children.filter(c => c.matches('section,article,header,footer,main,nav,.e-con,[data-section],[data-component],[data-block-id]'))
    const stacked = children.filter(c => c.matches('div,article') && c.querySelector(title))
    if (!inside && (el === document.body || el.matches('main,.elementor,[role="main"]') ||
      blocks.length >= 3 || (blocks.length >= 2 && children.some(c => c.matches('section,.e-parent'))) ||
      (children.length === 1 && !el.matches(carousel) && children[0].querySelector('section,main,article,.elementor,.e-parent')) ||
      (stacked.length > 2 && !el.querySelector(slide) && style(el).display === 'block'))) {
      if (children.length && !children.some(c => c.matches(title + ',p'))) {
        for (const c of children) split(c,depth+1)
        return
      }
    }
    if (!visible(el)) return
    const hero = el.matches(carousel) || el.querySelector(carousel)
    const slides = hero ? select(el,slide).filter(s => !s.closest(clone) && shown(s)).slice(0, 20).map(s => {
      const a = s.matches('a') ? s : s.querySelector('a[href]')
      return {image:assets(s)[0] || '',title:text(s.querySelector(title+',.sky-imgcarousel-title')?.textContent || s.querySelector('img')?.alt),
        text:text(s.querySelector('p:not(.sky-imgcarousel-title),.elementor-widget-text-editor')?.textContent,600),url:a?.getAttribute('href') || ''}
    }) : []
    // 未激活的轮播帧也属于可切换内容，仍需保留标题和说明；普通按钮只按可见性提取。
    const frameText = node => slides.length > 1 && node.closest(slide) && !node.closest(clone)
    const headings = select(el,title).filter(h => !h.closest(clone) && (visible(h) || frameText(h)))
    const bounds = {owners:new Map()}
    const pics = assets(el,bounds)
    const faq = [el,...select(el, 'details')].filter(n=>n.matches('details') && visible(n)).slice(0,20).map(d => {
      const summary = d.querySelector('summary')
      return {question:text(summary?.textContent),answer:text([...d.childNodes].filter(x => x !== summary).map(x => x.textContent).join(' '),1800)}
    }).filter(x=>x.question && x.answer)
    const triggerSelector='button[aria-controls],[role="button"][aria-controls],[role="tab"][aria-controls]'
    const triggers=select(el,triggerSelector)
    if (el.matches(triggerSelector)) triggers.unshift(el)
    for (const trigger of triggers) {
      if (faq.length >= 20) break
      const answer = document.getElementById(trigger.getAttribute('aria-controls'))
      // 控件单独成区时，只接受紧邻的显式目标，不沿 ID 任意越区读取。
      if (!visible(trigger) || !answer || trigger.closest(carousel + ',nav,details')) continue
      if (!el.contains(answer) && !(el===trigger && el.nextElementSibling===answer)) continue
      const q = text(trigger.innerText)
      const a = text(answer.textContent,1800)
      if (q && a && trigger.hasAttribute('aria-expanded')) faq.push({question:q,answer:a})
    }
    const actions = select(el,'a[href]').filter(a => visible(a) && !a.closest(clone)).map(a => ({
      label:renderedText(a,100),url:a.getAttribute('href')
    })).filter(a=>a.label && a.url).slice(0,48)
    const paragraphs = uniq(select(el,'p,li,blockquote,.elementor-widget-text-editor').filter(p => (visible(p) || frameText(p)) && !p.closest('details,nav,'+clone) && !p.querySelector('li,p,details') && !(p.matches('li') && p.querySelector('a'))).map(e=>frameText(e) ? text(e.textContent,1200) : renderedText(e,1200))).slice(0,24)
    const content = renderedText(el,5000)
    const kind = el.matches('header,nav,[role="banner"]') ? 'header' : el.matches('footer,[role="contentinfo"]') ? 'footer' :
        faq.length ? 'faq' : slides.length > 1 ? 'carousel' :
        pics.length > 1 ? 'gallery' : (pics.length && (box(el).top < innerHeight || el.matches('[class*="hero"]'))) ? 'hero' : 'content'
    if (!content && !pics.length && !faq.length && !actions.length && kind === 'content') return
    if (kind === 'carousel' && slides.length) {
      const ordered = uniq(slides.map(s=>s.image))
      if (ordered.length) pics.splice(0,pics.length,...ordered)
    }
    const names = headings.map(h=>frameText(h) ? text(h.textContent) : renderedText(h)).filter(Boolean).slice(0,24)
    const playable = kind!=='header' && kind!=='footer' && kind!=='carousel'
    parts.push({kind, imageEffects:playable ? imageEffects(el,pics,bounds.owners) : [], tracks:playable ? scrollTracks(el) : [], title:names[0] || '', headings:names, paragraphs, actions, faq, slides, images:pics,
      text:content, desktop:layout(el,headings.find(shown),bounds.rect),order:ids.get(el)})
  }
  const ids = new Map(select(document,'body,body *').map((e,i)=>[e,i+1]))
  split(document.body)
  for (const [rule,original] of selectors) rule.selectorText=original
  // 所有几何、文本与动效事实采集完毕后，为截图还原冻结的初始帧，避免字标、正文重叠。
  for (const [el,f] of frozenFrames) {
    if (f.opacity!=null) el.style.opacity=String(f.opacity)
    if (f.scale!=null) el.style.transform='scale('+f.scale+')'
    if (f.y!=null) el.style.transform='translateY('+f.y+'px)'
    const filters=[]
    if (f.blur!=null) filters.push('blur('+f.blur+'px)')
    if (f.brightness!=null) filters.push('brightness('+f.brightness+')')
    if (filters.length) el.style.filter=filters.join(' ')
  }
  return {uncertainFrame,title:text(document.title),height:Math.max(innerHeight,document.documentElement.scrollHeight),sections:parts}
}
