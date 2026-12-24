const test = require('node:test');
const assert = require('node:assert/strict');
const { canvasMethods: methods } = require('./assets/js/editor/methods/canvas.js');
const { stateMethods: state } = require('./assets/js/editor/methods/state.js');

function fixture() {
  const self = {doc:{root:[{id:'table',type:'core.table',props:{caption:'原始标题',headers:['项目'],rows:[['原始内容']]}}]},undoStack:[],redoStack:[],findNode(id){return this.doc.root.find(node=>node.id===id);},backupDoc(){},invalidateInspector(){},showEditPanel(){},renderTree(){},refreshCanvas(){},renderUI(){},syncInspector(){}};
  for (const key of ['snapshot','commitPendingHistory','undo','redo']) self[key] = state[key];
  return {self, apply:(field,value)=>methods.applyCanvasField.call(self,'table',field,value)};
}

for (const [field,value] of [['caption','新标题'],['header:0','新表头'],['cell:0:0','新内容'],['cell:0:0','']]) {
  test('字段修改首次撤销与重做: '+field+'='+value,()=>{
    const {self,apply}=fixture();
    const before=JSON.stringify(self.doc);
    assert.equal(apply(field,value),true);
    const after=JSON.stringify(self.doc);
    assert.notEqual(after,before);
    assert.equal(self.undoStack.length,1);
    self.undo();
    assert.equal(JSON.stringify(self.doc),before);
    self.redo();
    assert.equal(JSON.stringify(self.doc),after);
  });
}
for (const [field,value] of [['caption','原始标题'],['header:0',' 项目 '],['caption',''],['header:0',''],['cell:3:0','越界'],['unknown','内容']]) {
  test('拒绝或同值字段保留历史与重做: '+field+'='+value,()=>{
    const {self,apply}=fixture();
    assert.equal(apply('caption','新标题'),true);
    self.undo();
    const before=JSON.stringify(self.doc), undo=[...self.undoStack], redo=[...self.redoStack];
    assert.equal(apply(field,value),false);
    assert.equal(JSON.stringify(self.doc),before);
    assert.deepEqual(self.undoStack,undo);
    assert.deepEqual(self.redoStack,redo);
    self.redo();
    assert.equal(self.doc.root[0].props.caption,'新标题');
  });
}
