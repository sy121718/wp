const {test} = require('node:test');
const assert = require('node:assert/strict');
const core = require('./assets/js/editor/core.js');
const {alignMutation} = require('./assets/js/editor/catalog.js');
const {inspectorMethods} = require('./assets/js/editor/methods/inspector.js');
const contracts = require('../../../internal/templates/static/js/editor-app/generated-contracts.js');

core.configureCatalog({items:contracts.paletteSpec.items, alignedRepeaters:contracts.alignedRepeaters});
for (const [type, source, filter] of [
    ['core.productList', 'content:product', {filterCategoryIds:'cat1', titleField:'product.name'}],
    ['core.articleList', 'content:article', {pickedIds:'a1'}],
]) {
    test(type+' 插入即绑定后台，来回切换只更新模式和来源', () => {
        const node = core.buildInsertNode(core.paletteItems.find(row => row.type === type), kind => kind+'-1');
        assert.equal(node.props.dataMode, 'collection');
        assert.equal(node.props.collectionSource, source);
        if (type === 'core.productList') assert.equal(node.props.filterStatus, 'published');
        Object.assign(node.props, filter);
        const initial = structuredClone(node.props);
        const editor = {selectedId:node.id, findNode:id => id === node.id ? node : null};
        function switchTo(mode) {
            editor._canvasNeedsFull = false;
            node.props.dataMode = mode;
            assert.equal(inspectorMethods.applyLinkedFields.call(editor, 'props.dataMode'), true);
            assert.equal(editor._canvasNeedsFull, true);
        }
        switchTo('static');
        assert.deepEqual(node.props, {...initial, dataMode:'static', collectionSource:''});
        const cards = [{id:'card',type:'core.container'}];
        const added = alignMutation(type, node.props.staticItems, cards, {op:'add'}, () => assert.fail('不应改写模板'));
        assert.equal(added.key, 'staticItems');
        assert.ok(added.list[0].title);
        assert.deepEqual(added.children, cards);
        node.props.staticItems = added.list;
        node.props.staticItems[0].title = '自定义条目';
        switchTo('collection');
        assert.deepEqual(node.props, {...initial, staticItems:[{title:'自定义条目'}]});
        switchTo('static');
        assert.equal(node.props.staticItems[0].title, '自定义条目');
    });
}

test('商品字段只提供商品目录，面板初始化不会把第一项写回文档', async () => {
    const {fillInspectorSlots} = require('./assets/js/editor/methods/controls/misc.js');
    const node = {id:'products',type:'core.productList', props:{priceField:'product.priceRange',tagsField:'',comparePriceField:null}};
    const before = structuredClone(node.props);
    const fields = ['titleField','priceField','imageField','tagsField','comparePriceField','imageAltField'];
    const slots = fields.map(key => ({getAttribute:() => key, appendChild(){}}));
    const panel = {querySelector:() => null, querySelectorAll:key => key === '[data-wb-slot]' ? slots : []};
    let calls = 0;
    const choices = [];
    core.configureHost({collections:async () => {
        calls++;
        return [
            {Source:'content:article_category', Fields:['sortOrder']},
            {Source:'content:product', Fields:['name','priceRange']},
        ];
    }});
    core.configureHostMeta(null, null, {[node.type]:fields.map(key => ({key,label:key,kind:'bindingfield'}))});
    global.document = {createElement:() => ({appendChild(){}})};
    global.window = {WBUI:{select:{create:(options,current) => {
        choices.push({values:options.map(o => o[0]), labels:new Map(options),current});
        return {root:{}};
    }}}};
    try {
        fillInspectorSlots({node,panel,self:{selectedId:node.id,findNode:()=>node}});
        await new Promise(resolve => setImmediate(resolve));
        assert.equal(calls, 1);
        assert.equal(choices.length, fields.length);
        choices.forEach(({values,current}, index) => {
            assert.equal(current, ['item.name','product.priceRange','item.images','','',''][index]);
            assert.ok(values.includes(current));
            assert.ok(!values.some(v => v.includes('sortOrder')));
        });
        assert.equal(choices[0].labels.get('item.name'),'商品名称');
        assert.equal(choices[2].labels.get('item.images'),'商品主图');
        assert.equal(choices[5].labels.get(''),'跟随标题');
        assert.deepEqual(node.props, before);
    } finally {
        delete global.document;
        delete global.window;
    }
});

test('商品同义路径合并但保留已选前缀，普通控件区分当前项和页面实体', () => {
    const {sourceChoices, productFieldValue, productFieldName} = require('./assets/js/editor/methods/controls/field-source.js');
    assert.equal(productFieldName(productFieldValue('titleField', undefined)), '商品名称');
    assert.equal(productFieldValue('props.titleField', ''), '');
    assert.equal(productFieldValue('titleField', null), '');
    assert.equal(productFieldName('product.legacyField'), 'product.legacyField');
    const fields = ['name','images','priceRange','comparePrice','tags','url','slug'];
    const list = [{Source:'content:product',Fields:fields}, {Source:'content:article_category',Fields:['sortOrder']}];
    for (const prefix of ['product.', 'item.']) {
        const options = sourceChoices(list,prefix+'name',true);
        assert.deepEqual(options.slice(1).map(o=>o[0]),fields.map(f=>prefix+f));
        assert.deepEqual(options.slice(1).map(o=>o[1]),['商品名称','商品主图','售价区间','划线价','商品标签','商品链接','网址别名']);
    }
    const generic = new Map(sourceChoices(list,'custom.code',false));
    assert.equal(generic.get('product.name'),'商品 · 名称');
    assert.equal(generic.get('item.name'),'列表项 · 名称');
    assert.equal(generic.get('custom.code'),'custom.code');
    assert.equal(generic.get('article_category.sortOrder'),'文章分类 · 排序号');
    const collection = new Map(sourceChoices(list,'slug',false,'content:product'));
    assert.equal(collection.get('slug'),'网址别名');
    assert.equal(collection.has('sortOrder'),false);
});

function mountField(t, collections, value='site.external') {
    const {fillInspectorSlots} = require('./assets/js/editor/methods/controls/misc.js');
    function element(tag) {
        return {tag, children:[], attributes:{}, events:{}, focus(){},select(){},
            set textContent(v){this.text=v;this.children=[];},
            get textContent(){return this.text;},
            setAttribute(key,v){this.attributes[key]=v;},
            appendChild(child){this.children.push(child);},
            replaceChildren(...children){this.children=children;},
            setCustomValidity(error){this.validationMessage=error;},
            addEventListener(event,listener){this.events[event]=listener;}};
    }
    const slot=element('div');
    slot.getAttribute=()=> 'field';
    const panel = {querySelector:() => null,querySelectorAll:key=>key==='[data-wb-slot]'?[slot]:[]};
    const node = {type:'core.heading',id:'heading',props:{field:value}};
    const self={selectedId:node.id,doc:{root:[node]},findNode:()=>node,findParent:()=>null,history:[],
        snapshot(){this.history.push(node.props.field);},renderTree(){},renderUI(){},patchCanvas(){}};
    core.configureHost({collections});
    core.configureHostMeta(null,null,{[node.type]:[{kind:'bindingfield',key:'field',label:'字段'}]});
    global.document={createElement:element};
    global.window={WBUI:{select:{create:(options,current,{onChange})=>({
        root:{options,current,onChange},destroy(){},trigger:{focus(){}}
    })}}};
    t.after(()=>{delete global.document;delete global.window;});
    fillInspectorSlots({node,panel,self});
    return {self,node,holder:slot.children[0].children[1]};
}

test('手动路径只在选择自定义时出现，返回选择保留实际值且不重复提交', async t => {
    const {self,node,holder}=mountField(t,async()=>[{Source:'content:article',Fields:['title']}]);
    await new Promise(resolve=>setImmediate(resolve));
    assert.equal(holder.children.length,1);
    const picker=holder.children[0];
    assert.equal(picker.current,'site.external');
    picker.onChange(picker.options.find(o=>o[1]==='自定义')[0]);
    const [input,back]=holder.children;
    assert.equal(input.value,'site.external');
    assert.deepEqual(self.history,[]);
    input.value='article.external';
    input.events.change();
    back.events.click();
    assert.equal(holder.children.length,1);
    assert.equal(holder.children[0].current,'article.external');
    assert.equal(node.props.field,'article.external');
    assert.deepEqual(self.history,['site.external']);
});

test('目录失败保留现有值，切换节点后不接收迟到结果',async t=>{
    let resolve,calls=0;
    const {self,node,holder}=mountField(t,async()=>{
        if (++calls===1) throw new Error('目录不可用');
        if(calls===2) return new Promise(done=>{resolve=done;});
    });
    await new Promise(done=>setImmediate(done));
    assert.equal(holder.children[0].current,'site.external');
    holder.children[1].events.click();
    await new Promise(done=>setImmediate(done));
    self.selectedId='elsewhere';
    resolve([{Source:'content:article',Fields:['title']}]);
    await new Promise(done=>setImmediate(done));
    assert.equal(calls,2);
    assert.equal(holder.children.length,0);
    assert.equal(node.props.field,'site.external');
    assert.deepEqual(self.history,[]);
});

test('目录失败仍展示原字段名，重试成功后不改变绑定', async t=>{
    let calls=0;
    const {holder,self,node}=mountField(t,async()=>{
        if (++calls===1) throw new Error('目录不可用');
        return [{Source:'content:article',Fields:['title','author']}];
    },'article.title');
    await new Promise(done=>setImmediate(done));
    assert.equal(new Map(holder.children[0].options).get('article.title'),'文章 · 标题');
    holder.children[1].events.click();
    await new Promise(done=>setImmediate(done));
    assert.equal(holder.children.length,1);
    assert.equal(new Map(holder.children[0].options).get('article.author'),'文章 · 作者');
    assert.equal(node.props.field,'article.title');
    assert.deepEqual(self.history,[]);
});

test('加购只允许有当前商品的详情模板与实例，不能用缺少元信息的条目绕过',()=>{
    const {paletteUnavailableReason} = require('./assets/js/editor/catalog.js');
    const item = {type:'core.addToCart'};
    for (const type of ['template','instance']) {
        const ctx = {target:{type},entityType:'product',entityId:'one'};
        assert.equal(paletteUnavailableReason(item,ctx),'');
        for (const wrong of [{entityType:'article'},{entityId:''},{noEntity:true},{target:{type:'page'}}]) {
            assert.ok(paletteUnavailableReason(item,{...ctx,...wrong}));
        }
    }
    assert.ok(paletteUnavailableReason(item,{}));
    assert.equal(paletteUnavailableReason({type:'core.productSelector'},{}),'');
});

test('换集合按新目录迁移五个映射，缺失字段不自动取第一项，保留合法与显式清空项',()=>{
    const {cardCollectionPatch} = require('./assets/js/editor/methods/controls/field-source.js');
    const product={Source:'content:product',Fields:['sku','name','images','subtitle','url']};
    const node={type:'core.cardstack',props:{collectionSource:'content:article',cardTitleField:'title',cardImageField:'featuredImage',cardTextField:'excerpt',cardMetaField:'author',cardLinkField:'url'}};
    const before=structuredClone(node);
    const plan=cardCollectionPatch(node,product);
    assert.deepEqual(plan.props,{cardTitleField:'name',cardImageField:'images',cardTextField:'subtitle',cardMetaField:''});
    assert.deepEqual(node,before);
    Object.assign(node.props,plan.props,{collectionSource:product.Source,cardLinkField:'slug',cardMetaField:'id'});
    const article={Source:'content:article',Fields:['title','excerpt','featuredImage']};
    assert.deepEqual(cardCollectionPatch(node,article).props,{cardTitleField:'title',cardImageField:'featuredImage',cardTextField:'excerpt'});
    node.props.cardTitleField='';
    assert.equal(Object.hasOwn(cardCollectionPatch(node,article).props,'cardTitleField'),false);
});

test('换集合迁移当前项字段，保留固定实体与内层集合，不兼容的子组件阻止整次切换',()=>{
    const {cardCollectionPatch} = require('./assets/js/editor/methods/controls/field-source.js');
    const target={Source:'content:product',Fields:['name']};
    const title={field:'item.title',before:'标题'};
    const child={type:'core.heading',bindings:{text:title}};
    const node={type:'core.cardstack',props:{collectionSource:'content:article'},children:[child,
        {type:'core.heading',bindings:{text:{field:'article.author',entityId:'article1'}}},
        {type:'core.articleList',children:[{type:'core.heading',bindings:{text:{field:'item.author'}}}]}]};
    assert.deepEqual(cardCollectionPatch(node,target).edits,[{binding:title,field:'item.name'}]);
    assert.equal(title.field,'item.title');
    child.bindings.text={field:'item.author'};
    assert.equal(cardCollectionPatch(node,target),null);
});
