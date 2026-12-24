const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path');
const vm=require('node:vm');
// 公共控件属主在 pkg/view/ui；本测试读取真实源，不复制到旧位置。
const UI_SRC = path.join(__dirname, '../../../../..', 'pkg/view/ui/assets/js/ui');
function preview(mode,state){
 const events={};
 const window={location:{href:'https://site.test/zh/shop'},document:{querySelector(selector){return selector.includes('-mode')?(mode?{content:mode}:null):(state?{content:state}:null);},addEventListener:(key,fn)=>events[key]=fn}};
 vm.runInNewContext(fs.readFileSync(path.join(UI_SRC, 'site-preview.js'),'utf8'),{window,URL});
 return {api:window.WPSitePreview,events};
}
test('模拟状态只来自预览meta，发布页面忽略遗留状态且上下文不可变',()=>{
 const published=preview(null,'success').api;assert.equal(published.active,false);assert.equal(published.state,'default');
 const {api}=preview('readonly','success');assert.equal(api.active,true);assert.equal(api.state,'success');assert.equal(Object.isFrozen(api),true);assert.equal(Object.isFrozen(api.states),true);
 assert.equal(preview('readonly','arbitrary-json').api.state,'default');
 assert.equal(preview('readonly','forbidden').api.state,'forbidden');
 assert.equal(preview('readonly','variant-required').api.state,'variant-required');
});
test('模拟预览阻止私人数据和业务片段读取，不影响静态资源', async () => {
 const e = require('./write-base-test-env.cjs').env();
 e.window.WPSitePreview = preview('readonly').api;
 for (const action of ['/api/site/user/account','/_fragments/orderList']) {
  assert.equal(await e.start({method:'GET',action}).done, false);
 }
 assert.equal(e.sends.length,0);
 const read = e.start({method:'GET',action:'/static/logo.svg'});
 assert.equal(e.sends.length,1);
 assert.equal(await e.finish(read),true);
});
