const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
function methods() {
 const source = fs.readFileSync(__dirname + '/assets/js/editor/methods/canvas.js','utf8').replace(/\bimport\s*(?:\{[^}]*\}|\*\s*as\s+\w+|\w+(?:\s*,\s*\{[^}]*\})?)?\s*from\s*[\"'][^\"']+[\"']\s*;?/g,'').replace(/export\s*\{[\s\S]*?\};?/g,'');
 const context = vm.createContext({clone:structuredClone,componentSchemas:{},console});
 vm.runInContext(source + '\nglobalThis.methods=canvasMethods;',context);
 return context.methods;
}
test('复制标题锚点避开现有锚点和新节点ID，内部链接同步，外部链接保留',()=>{
 const m=methods();
 const doc={root:[{id:'existing',type:'core.heading',props:{anchorId:'heading-copy-3'}},{id:'reserved',type:'core.heading',props:{anchorId:'copy-2'}}]};
 let seq=0;
 const self={doc,makeIdAllocator(){return ()=> 'copy-'+(++seq);}};
 const nodes=[{id:'source',type:'core.container',props:{},children:[{id:'title',type:'core.heading',props:{anchorId:'original'}},{id:'jump',type:'core.button',props:{action:'anchor',value:'original'}},{id:'external',type:'core.button',props:{action:'anchor',value:'outside'}}]}];
 m.prepareInsertedNodes.call(self,nodes);
 const [title,jump,external]=nodes[0].children;
 assert.equal(jump.props.value,title.props.anchorId);
 assert.equal(external.props.value,'outside');
 const all=[nodes[0],...nodes[0].children];
 assert.equal(new Set(all.map(n=>n.id)).size,4);
 assert.equal(all.some(n=>n.id===title.props.anchorId),false);
 assert.equal(all.some(n=>n.id==='copy-2'),false);
 assert.equal(doc.root[0].props.anchorId,'heading-copy-3');
 assert.equal(title.props.anchorId,'heading-copy-3-2');
});
test('样式粘贴保留目标标题锚点，不复制来源锚点',()=>{
 const m=methods(),node={id:'target',type:'core.heading',props:{anchorId:'target-anchor',advanced:{opacity:60}}};
 const self={selectedId:'target',findNode(){return node;},styleClipboard:{type:'core.heading',props:{anchorId:'source-anchor',advanced:{opacity:20}}},snapshot(){},renderTree(){},refreshCanvas(){},syncInspector(){},renderUI(){}};
 m.pasteStyle.call(self);
 assert.equal(node.props.anchorId,'target-anchor');
 assert.equal(node.props.advanced.opacity,20);
});
