const test = require('node:test');
const assert = require('node:assert/strict');
const {canvasMethods} = require('./assets/js/editor/methods/canvas.js');

test('复制替换两分支的内部节点和弹窗入口，保留外部目标', () => {
    const rules = [{
        trigger:{type:'click', target:'start'},
        actions:[{type:'openDialog', target:'dlg'}],
        otherwise:[{type:'show', target:'external'}]
    }, {
        disabled:true, otherwise:[{type:'closeDialog', target:'dlg'}]
    }];
    const nodes = [
        {id:'start',type:'core.button',props:{action:'modal',value:'popup',advanced:{workflow:{rules}}}},
        {id:'dlg',type:'core.dialog',props:{modalId:'popup'}}
    ];
    const doc = {root:structuredClone(nodes)};
    let seq = 0;
    canvasMethods.prepareInsertedNodes.call({doc,makeIdAllocator:()=>()=> 'copy-'+(++seq)}, nodes);
    assert.equal(rules[0].trigger.target,nodes[0].id);
    assert.equal(rules[0].actions[0].target,nodes[1].id);
    assert.equal(rules[0].otherwise[0].target,'external');
    assert.equal(rules[1].otherwise[0].target,nodes[1].id);
    assert.notEqual(nodes[1].props.modalId,'popup');
    assert.equal(nodes[0].props.value,nodes[1].props.modalId);
    assert.equal(doc.root[0].props.advanced.workflow.rules[0].actions[0].target,'dlg');
});
