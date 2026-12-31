// 同一字段只有一个值载体。搜索、分组与复位都读取它的路径，不复制字段配置或业务数据。
import { bindCatalogControls } from './catalog-controls.js';
import { bindStyleLibrary } from './style-library.js';
import { componentSchemas } from '../../core.js';
import { wbFormat, wbText } from '../../i18n.js';
import { canEditInspectorFields, geometryField, commitGeometryEdit } from '../../geometry-inspector.js';
import { get } from './base.js';
import { productCardFields } from './card-template.js';
import { sectionFor } from './misc.js';
import { productFieldName, productFieldValue } from './field-source.js';
import type { ControlContext } from './base.ts';
import type { ControlSchema } from '../../contracts.generated.d.ts';

const refreshers = new WeakMap<Element, () => void>();
export function updatePropertyTools(panel: Element): void {
    refreshers.get(panel)?.();
}

function fieldKey(row: HTMLElement): string {
    const slot = row.matches('[data-wb-slot]') ? row : row.querySelector<HTMLElement>('[data-wb-slot]');
    // 多选实体与价格区间将值路径挂在整行，内部没有独立的提交载体。
    return row.dataset.propKey || row.dataset.wbPath || slot?.dataset.wbSlot ||
        row.querySelector<HTMLElement>('[data-wb-path]')?.dataset.wbPath ||
        (row.matches('.wb-field-hideon') ? 'advanced.hideOn' : '');
}

function shortLabels(type:string): Record<string,string> {
    return {
        ...(type==='core.productList'?{
            imageField: wbText('wbCardImage','主图'),
            imageAltField: wbText('wbFldImgAlt','图片说明'),
            titleField: wbText('wbSys013','标题'),
            priceField: wbText('wbFldPrice','售价'),
            comparePriceField: wbText('wbFldCompare','划线价'),
            tagsField: wbText('wbFldTags','标签'),
            linkField: wbText('wbCtl083','链接'),
            filterCategoryIds: wbText('wbFeedCats','多选分类'),
            filterBrandIds: wbText('wbFeedBrands','多选品牌'),
            filterTagIds: wbText('wbFeedTags','多选标签'),
            filterCategoryMode: wbText('wbFeedCatRule','分类匹配'),
            filterBrandMode: wbText('wbFeedBrandRule','品牌匹配'),
            filterTagMode: wbText('wbFeedTagRule','标签匹配'),
            filterFromArchive: wbText('wbFeedFollow','跟随页面'),
            filterStatus: wbText('wbFeedStatus','商品状态'),
            filterPosition: wbText('wbFeedPosition','筛选位置'),
            filterCollapse: wbText('wbFeedCollapse','默认开合'),
            filterOptions: wbText('wbFeedAttrCond','规格属性'),
            filters: wbText('wbFeedBy','筛选项'),
            priceRanges: wbText('wbFeedPrices','价格档位'),
        }:{}),
        anchorId: wbText('wbPropAnchor','页内锚点'),
        ...(type==='core.container'?{linkUrl: wbText('wbPropLink','整块链接')} : {}),
        linkLabel: wbText('wbPropLinkName','链接说明'),
        'advanced.border.side': wbText('wbPropEdge','边线位置'),
        'advanced.fontFamily': wbText('wbPropFont','字体'),
        'advanced.colSpan': wbText('wbPropColSpan','跨列'),
        'advanced.rowSpan': wbText('wbPropRowSpan','跨行'),
        'advanced.order': wbText('wbPropOrder','次序'),
        'advanced.flexGrow': wbText('wbPropGrow','占比'),
        'advanced.zIndex': wbText('wbPropLayer','层级'),
        'advanced.opacity': wbText('wbPropAlpha','不透明度'),
        'advanced.radius.desktop.topLeft': wbText('wbInsCorners','圆角'),
        'advanced.letterSpacing': wbText('wbPropLetter','字距'),
        'advanced.color': wbText('wbPropInk','文字色'),
        'advanced.backgroundColor': wbText('wbPropBg','底色'),
        'advanced.overlay': wbText('wbPropMask','遮罩'),
        'advanced.border.width': wbText('wbPropLineW','线宽'),
        'advanced.border.color': wbText('wbPropLineC','线色'),
        'advanced.border.style': wbText('wbPropLine','线型'),
        'advanced.hueRotate': wbText('wbPropHue','色相'),
        'box.overflow': wbText('wbPropClip','溢出'),
        'visual.bgPosition': wbText('wbPropPos','位置'),
        'visual.bgRepeat': wbText('wbPropTile','平铺'),
        'visual.bgSize': wbText('wbPropScale','填充'),
        'visual.bgAttachment': wbText('wbPropScroll','滚动'),
        'advanced.interaction.sticky': wbText('wbPropStick','吸顶'),
    };
}

// 只移动现有控件，保留其条件、编辑事件和搜索路径。手动和自定义卡片不补建预设字段。
function groupListContent(ctx: ControlContext): void {
    const product=ctx.node.type==='core.productList';
    if (!product && ctx.node.type!=='core.articleList') return;
    const rows=Array.from(ctx.panel.querySelectorAll<HTMLElement>('[data-wb-section] > :not(summary)'));
    const actions=ctx.panel.querySelector(':scope > .wb-inspector-actions, :scope > .wb-control-group');
    const split=(section:string,title:string,accept:(key:string)=>boolean)=>{
        const picked=rows.filter(row=>accept(fieldKey(row)));
        if (!picked.length) return;
        const group=sectionFor(ctx,section,title);
        group.append(...picked);
        actions?.before(group);
    };
    if (product) {
        split('cardFields',wbText('wbCardFields','卡片字段'),key=>productCardFields.has(key));
        split('cardDisplay',wbText('wbCardShow','卡片显示'),key=>
            ['titleTag','showDiscountBadge','hoverSecondImage','showBrand','emptyText'].includes(key));
        const order=['filterPosition','filterCollapse','filters','toolbar','priceSlider','priceBounds','priceRanges','ratingOptions','categoryMulti','caretIcon'];
        split('feedToolbar',wbText('wbFeedToolbar','访客筛选'),key=>order.includes(key));
        const toolbar=rows.find(row=>fieldKey(row)==='filters')?.parentElement as HTMLDetailsElement | null;
        if (toolbar) {
            toolbar.open=true;
            const note=document.createElement('small');
            note.className='wb-hint wb-feed-publish';
            note.textContent=wbText('wbFeedPublish','前台仅显示已投放到本站且已发布详情的商品。请在「商品编辑 → 投放站点」中设置。');
            toolbar.append(note);
            for(const key of order){
                const row=rows.find(row=>fieldKey(row)===key);
                if (row) toolbar.append(row);
            }
        }
        split('feedFeatures',wbText('wbFeedFeatures','购物功能'),key=>
            ['linkPrefix','quickView','quickViewLabel','listPageLink','currency'].includes(key));
    } else {
        split('cardDisplay',wbText('wbCardShow','卡片显示'),key=>
            ['titleTag','showImage','showExcerpt','excerptLines','imageSize','showMeta','showCategoryFilter','showReadTime','showDateBadge','label','linkPrefix','emptyText'].includes(key));
    }
    const content=rows.find(row=>fieldKey(row)==='dataMode')?.parentElement as HTMLDetailsElement | null;
    if (!content) return;
    const columns = product && rows.filter(row => ['columns','columnsTablet','columnsMobile'].includes(fieldKey(row)));
    if (columns && columns.length) {
        const perView = ctx.node.props?.layout === 'carousel';
        const group = sectionFor(ctx,'feedColumns',perView ? wbText('wbFeedPerView','每屏几件') : wbText('wbFeedPerRow','每行几件'));
        const badge = document.createElement('small');
        badge.className = 'wb-source-summary';
        group.querySelector('summary')!.append(badge);
        group.open = true;
        group.append(...columns);
        content.before(group);
    }
    content.open=true;
    const summary=content.querySelector('summary');
    if (summary) summary.textContent=wbText('wbFeedFilters','数据与筛选');
    const main=['dataMode','','pickedIds','filterFromArchive','category','filterCategoryId','filterBrandId','filterTagId','orderBy','collectionLimit','filterStatus','onlyOnSale','pageSize','page'];
    const fields=rows.filter(row=>row.parentElement===content);
    for(const key of main) {
        const field=fields.find(row=>fieldKey(row)===key);
        if (!field) continue;
        content.append(field);
        if (key==='filterFromArchive') {
            const note=document.createElement('small');
            note.className='wb-hint';
            note.textContent=wbText('wbFeedContext','在分类、品牌、标签页自动按当前页面筛选。');
            field.append(note);
        }
        if (product && key==='filterStatus') {
            const note=document.createElement('small');
            note.className='wb-hint';
            note.textContent=wbText('wbFeedArchived','已归档表示下架并保留记录，可重新发布。草稿和归档商品仅供预览。');
            field.append(note);
            field.dataset.searchText=note.textContent;
        }
    }
    const more=fields.filter(row=>!main.includes(fieldKey(row)));
    if (product) {
        const toolbar=rows.find(row=>fieldKey(row)==='filters')?.parentElement;
        if (toolbar) content.after(toolbar);
        if (more.length) {
            const extra=sectionFor(ctx,'feedExtra',wbText('wbFeedMore','更多条件'));
            const heading=extra.querySelector('summary')!;
            heading.classList.add('wb-feed-more');
            const hint=document.createElement('small');
            hint.className='wb-source-summary';
            hint.textContent=wbText('wbFeedMulti','多选 · 属性 · 价格');
            heading.append(hint);
            extra.open=more.some(row=>filled(get(ctx,'props.'+fieldKey(row)))) || !!get(ctx,'props.filterOptionKey');
            extra.append(...more);
            content.after(extra);
        }
    } else content.append(...more);
}

function fieldGroups(ctx: ControlContext): void {
    const {panel,self,node}=ctx;
    if (self.tab==='content') groupListContent(ctx);
    if (self.tab==='motion') {
        const primary = panel.querySelector<HTMLDetailsElement>('[data-wb-section="motion"]');
        if (primary) { panel.prepend(primary); primary.open=true; }
    }
    if(self.tab==='style'){
        const style=panel.querySelector('[data-wb-section="style"]');
        if(!style) return;
        const rows=Array.from(style.children) as HTMLElement[];
        const common=rows.filter(row=>fieldKey(row).startsWith('advanced.'));
        const specific=rows.filter(row=>row.tagName!=='SUMMARY'&&!common.includes(row));
        if(common.length&&specific.length>4){
            const extra=document.createElement('details');
            extra.className='wb-inspector-group';extra.dataset.wbSection='componentStyle';
            const summary=document.createElement('summary');
            summary.className='wb-inspector-section';
            summary.textContent=wbText('wbPropSpecific','组件外观');
            extra.append(summary,...specific);
            style.after(extra);
        }
    }
    if (self.tab!=='layout') return;
    const group=panel.querySelector<HTMLDetailsElement>('[data-wb-section="layout"]');
    if (!group) return;
    const parent=self.findParent(node.id);
    const engine=(parent?.props?.layout as {engine?:string}|undefined)?.engine;
    const grid=engine==='grid',flex=parent?.type==='core.container'&&!grid;
    const buckets = [
        {title:wbText('wbPropSize','尺寸'),key:'size',open:true,keys:['width','height','aspectRatio']},
        {title:wbText('wbPropSpace','间距'),key:'space',open:true,keys:['margin','padding']},
        {title:wbText('wbPropLimit','尺寸限制'),key:'limits',open:false,keys:['minWidth','maxWidth','minHeight','maxHeight']},
        {title:wbText('wbPropMore','高级布局'),key:'placement',open:false,keys:['box.overflow','drawer.enabled','styleEx.containerQuery','styleEx.order','styleEx.cardLayout','position','offsetXDir','offsetX','offsetYDir','offsetY','zIndex','alignSelf','flexGrow','order','rowSpan','colSpan']},
    ];
    const rows=Array.from(group.children) as HTMLElement[];
    let tail=group;
    for (const bucket of buckets) {
        const part=document.createElement('details');
        part.className='wb-inspector-group';part.dataset.wbSection=bucket.key;
        part.open=bucket.open;
        const title=document.createElement('summary');
        title.className='wb-inspector-section';title.textContent=bucket.title;
        part.append(title);
        for(const key of bucket.keys){
            const row=rows.find(el=>fieldKey(el)===(key.includes('.')?key:'advanced.'+key));
            if(!row) continue;
            const irrelevant=(key==='flexGrow'&&!flex)||(['rowSpan','colSpan'].includes(key)&&!grid)||
                (['alignSelf','order'].includes(key)&&!grid&&!flex);
            // 保留已写入的值，作者可以在移出原容器后清除它。
            if(irrelevant&&!get(ctx,'props.advanced.'+key)){row.remove();continue}
            part.append(row);
        }
        if(part.childElementCount>1){tail.after(part);tail=part}
    }
}

function filled(value: unknown): boolean {
    if (value && typeof value==='object') return Object.values(value).some(filled);
    return value!==undefined && value!==null && value!=='';
}

function pathsFor(ctx: ControlContext,key:string,ctl:ControlSchema|undefined):string[] {
    if(!key) return [];
    const {device}=ctx.self;
    if(key.endsWith('radius.desktop.topLeft'))return [key.replace(/desktop\.topLeft$/,device)];
    if(ctl && ['rsize','ralign','rselect','rtext','spacing','margin'].includes(ctl.kind) ||
        /^layout\.(grid|flex)\./.test(key)) {
        const raw=get(ctx,'props.'+key);
        if(typeof raw==='string')return device==='desktop'?[key]:[];
        return [key+'.'+device];
    }
    return [key];
}

function resetFields(ctx: ControlContext,keys:string[]):void {
    const {self,node,panel}=ctx;
    const target=self.findNode(node.id);
    if (!target||!panel.isConnected||self.selectedId!==node.id||!keys.length) return;
    const changes:Record<string,undefined>={};
    for(const key of keys) changes['props.'+key]=undefined;
    if(!canEditInspectorFields(self,target,Object.keys(changes))) return;
    if(Object.keys(changes).some(geometryField)){
        void commitGeometryEdit(self,target,changes);
        return;
    }
    self.snapshot();
    for(const key of keys){
        const parts=key.split('.');
        const name=parts.pop()!;
        let obj:unknown=target.props;
        for(const part of parts){
            if(!obj||typeof obj!=='object')break;
            obj=(obj as Record<string,unknown>)[part];
        }
        if(obj&&typeof obj==='object')delete (obj as Record<string,unknown>)[name];
    }
    self.saveState='dirty';
    self.renderTree();self.patchCanvas(node.id);self.syncInspector();self.renderUI();
}

function resetButton(label:string, action:()=>void,group=false):HTMLButtonElement {
    const button=document.createElement('button');
    button.type='button';button.className='btn btn-ghost btn-icon wb-prop-reset';
    button.textContent=group?wbText('wbPropClear','复位'):'↶';
    button.title=wbFormat(wbText('wbPropReset','恢复默认 · {name}'),{name:label});
    button.setAttribute('aria-label',button.title);
    button.onclick=event=>{event.preventDefault();event.stopPropagation();action()};
    return button;
}

function decorateChoices(row:HTMLElement,key:string):void {
    if (key === 'advanced.alignSelf') {
        const option = row.querySelector<HTMLOptionElement>('option[value="auto"]');
        if (option) option.textContent=wbText('wbOptParent','随父容器');
    }
    const style=/(^|\.)(borderStyle|border\.style)$/.test(key);
    const shadow=/(^|\.)(shadow|shadowLevel|hoverShadow)$/.test(key);
    if(!style&&!shadow)return;
    for(const button of row.querySelectorAll<HTMLButtonElement>('[data-wb-seg-value]')){
        const code=button.dataset.wbSegValue;
        if(!code) {
            button.textContent=shadow ? wbText('wbOptOff','不启用') : wbText('wbLayDefault','默认');
            continue;
        }
        const sample=document.createElement('span');
        sample.className='wb-prop-sample';
        sample.setAttribute('aria-hidden','true');
        if(style){
            if(!['solid','dashed','dotted','double'].includes(code))continue;
            sample.style.borderTopStyle=code;
        }else{
            const scale=['sm','md','lg','xl','neon','hard'].indexOf(code);
            if(scale<0)continue;
            sample.classList.add('is-shadow');
            sample.style.boxShadow=code==='neon'?'0 0 6px var(--sky-c-primary)':
                code==='hard'?'2px 2px 0 var(--sky-c-text)':
                '0 2px '+(scale*3+2)+'px color-mix(in srgb,var(--sky-c-text) 40%,transparent)';
        }
        button.prepend(sample);
    }
}

export function arrangeProperties(ctx:ControlContext):void {
    fieldGroups(ctx);
    const labels=shortLabels(ctx.node.type);
    for(const row of ctx.panel.querySelectorAll<HTMLElement>('[data-wb-section] > :not(summary)')){
        const key=fieldKey(row);
        if(key)row.dataset.propKey=key;
        const label=row.querySelector<HTMLLabelElement>('label');
        if(label&&!label.children.length){
            const full=label.textContent?.trim()||'';
            // 括号中的长说明移到提示，单位与短约束继续显示。
            const short=labels[key]||full.replace(/\s*[(（][^()（）]{5,}[）)]$/, '');
            if(short&&short!==full){
                label.title=full;
                label.textContent=short;
            }
        }
        decorateChoices(row,key);
    }
}

// 只让单一控件和标题并排。条件包装、增强槽和原生字段共用这条规则，
// 控件标题按内容选择标签宽度，窄栏通过容器查询将长标题移到上方。
function compactProperty(row: HTMLElement, key: string): void {
    const field = row.matches('.wb-field') ? row :
        row.querySelector<HTMLElement>(':scope > .wb-field, :scope > .wb-field-slot > .wb-field');
    if (!field || field.classList.contains('wb-column-field')) return;
    const controls = Array.from(field.children).filter(el =>
        !el.matches('label,.wb-field-head,.wb-dyn-head,.wb-prop-reset,.wb-field-hint,small.wb-hint,select[hidden]'));
    if (controls.length !== 1) return;
    const control = controls[0];
    if (control.matches('input[type=number]') || key === 'advanced.lineHeight' && control.matches('input[type=text]')) {
        field.classList.add('wb-prop-scalar');
    } else if (control.matches('.wb-seg')) {
        if (control.children.length > 4 || control.querySelector('.wb-prop-sample')) return;
    } else if (!control.matches('.wbs,.wb-size-row,.wb-range-row:has(input.wb-range),.wb-field-compact > input[type=text]')) {
        return;
    }
    field.classList.add('wb-prop-inline');
}

export function bindPropertyTools(ctx:ControlContext):void {
    const {panel,node,self}=ctx;
    const tools=panel.parentElement?.querySelector<HTMLElement>('.wb-prop-tools');
    const search=tools?.querySelector<HTMLInputElement>('[data-prop-search]');
    const changed=tools?.querySelector<HTMLButtonElement>('[data-prop-changed]');
    if(!tools||!search||!changed)return;
    const groups=Array.from(panel.querySelectorAll<HTMLDetailsElement>('[data-wb-section]'));
    tools.hidden=!groups.length;
    if(tools.dataset.boundNode!==node.id||tools.dataset.boundTab!==self.tab){
        search.value='';changed.setAttribute('aria-pressed','false');
        tools.dataset.boundNode=node.id;tools.dataset.boundTab=self.tab;
    }
    const updateLibrary=bindStyleLibrary(ctx);
    const updateCatalog=bindCatalogControls(ctx);
    const schema=new Map((componentSchemas[node.type]||[]).map(field=>[field.key,field]));
    const records=groups.map(group=>{
        const summary=group.querySelector('summary')!;
        const title=summary.firstChild?.textContent?.trim()||summary.textContent?.trim()||'';
        const fields=(Array.from(group.children) as HTMLElement[]).filter(el=>el.tagName!=='SUMMARY').map(row=>{
            const key=fieldKey(row);
            const ctl=schema.get(key);
            const caption=row.matches('label')?row:row.querySelector('label');
            const text=caption?.textContent?.trim()||ctl?.label||key;
            const keywords=[key,text,caption?.title,ctl?.label,title,row.dataset.searchText].join(' ').toLowerCase();
            const paths=pathsFor(ctx,key,ctl);
            const canReset=!!key&&!node.locked&&self.tab!=='content'&&
                (key.startsWith('advanced.')||/^layout\.(grid|flex)\./.test(key)||!!ctl&&!ctl.dynamicKind&&['layout','style','border','background','hover','motion','transform','radius'].includes(ctl.section||''))&&
                !['workflow','advanced.workflow'].includes(key);
            const reset=canReset?resetButton(text,()=>resetFields(ctx,paths)):null;
            if(reset){
                const head=row.querySelector('.wb-field-head');
                if(head)head.append(reset);
                else if(caption&&caption!==row)caption.after(reset);
                else row.append(reset);
                if(!head)reset.classList.add('is-standalone');
            }
            compactProperty(row,key);
            return {row,key,text,keywords,paths,reset};
        });
        const badge=group.dataset.wbSection==='cardFields'?document.createElement('small'):null;
        if(badge){
            badge.className='wb-source-summary';
            summary.append(badge);
        }
        const modified=()=>fields.flatMap(f=>f.reset&&!f.reset.hidden&&!f.row.hidden&&!f.row.classList.contains('wb-prop-filtered')?f.paths:[]);
        const reset=resetButton(title,()=>resetFields(ctx,modified()),true);
        summary.append(reset);
        return {group,fields,reset,badge};
    });
    const empty=document.createElement('p');
    empty.className='wb-empty';empty.textContent=wbText('wbPropNone','本页签无匹配属性');
    empty.setAttribute('role','status');panel.append(empty);
    let filtering=false;
    const refresh=()=>{
        updateLibrary();
        updateCatalog();
        const term=search.value.trim().toLowerCase();
        const only=changed.getAttribute('aria-pressed')==='true';
        const active=!!term||only;
        const picked=self.tab==='content' && get(ctx,'props.dataMode')!=='static' && !!String(get(ctx,'props.pickedIds')||'').trim();
        let match=false;
        for(const record of records){
            const {group,fields,reset,badge}=record;
            const assigned:string[]=[];
            let visible=false,canReset=false;
            for(const f of fields){
                const modified=f.paths.some(key=>filled(get(ctx,'props.'+key))) || f.key==='filterOptions' && !!get(ctx,'props.filterOptionKey');
                let keywords=f.keywords;
                if(badge){
                    const value=productFieldValue(f.key,get(ctx,'props.'+f.key));
                    if(value) assigned.push(f.text);
                    if(term){
                        const name=f.key==='imageAltField'&&!value ? wbText('wbFldAutoTitle','跟随标题') : productFieldName(value);
                        keywords+=' '+value.toLowerCase()+' '+name.toLowerCase();
                    }
                }
                // 指定模式只改变展示与取数，不清除换回按条件时要复用的参数。
                const inactive=picked && (node.type==='core.productList'
                    ? ['feedToolbar','feedExtra'].includes(group.dataset.wbSection||'') ||
                       group.dataset.wbSection==='content' && !['dataMode','pickedIds'].includes(f.key)
                    : node.type==='core.articleList' && ['orderBy','offset'].includes(f.key));
                const show=!inactive&&(!only||modified)&&(!term||keywords.includes(term));
                f.row.classList.toggle('wb-prop-filtered',!show);
                if(f.reset)f.reset.hidden=!modified;
                if(show&&!f.row.hidden){
                    visible=true;
                    if(modified&&f.reset)canReset=true;
                }
            }
            if(badge){
                badge.title=assigned.join(' · ');
                badge.textContent=[...assigned.slice(0,2),assigned.length+'/'+fields.length].join(' · ');
            }
            reset.hidden=!canReset;
            if(active&&!filtering)group.dataset.beforeSearch=String(group.open);
            if(active&&visible)group.open=true;
            if(!active&&filtering){
                group.open=group.dataset.beforeSearch==='true';
                delete group.dataset.beforeSearch;
            }
            group.classList.toggle('wb-prop-filtered',(active || picked && ['feedToolbar','feedExtra'].includes(group.dataset.wbSection||''))&&!visible);
            match ||=visible;
        }
        panel.classList.toggle('wb-prop-searching',active);
        empty.hidden=!active||match;
        filtering=active;
    };
    search.oninput=refresh;
    changed.onclick=()=>{changed.setAttribute('aria-pressed',String(changed.getAttribute('aria-pressed')!=='true'));refresh()};
    refreshers.set(panel,refresh);
    refresh();
}
