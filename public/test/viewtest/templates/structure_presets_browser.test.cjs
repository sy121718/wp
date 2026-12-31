const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');
(async()=>{
 const browser=await puppeteer.launch({executablePath:process.env.GOWP_CHROME||'/usr/bin/google-chrome',headless:true,args:['--no-sandbox']});
 try {
  const facts=[];
  for(const width of [390,1440]) {
   const page=await browser.newPage();await page.setViewport({width,height:950});
   const errors=[];page.on('pageerror',e=>errors.push(e.message));
   await page.goto(process.argv[2],{waitUntil:'networkidle0'});
   await page.waitForFunction(()=>window.WBUI&&document.querySelector('#ct-header-preset')&&!document.querySelector('#ct-header-preset').disabled);
   assert.equal(await page.$eval('#ct-template-type',e=>e.value),'header');
   const first=await page.$eval('#ct-header-preset',e=>e.options[1].value);assert.ok(first.startsWith('wd.header-'));
   await page.select('#ct-header-preset',first);
   const header=await page.$eval('#ct-template-create-form',e=>Object.fromEntries(new FormData(e)));
   assert.equal(header.headerPreset,first);assert.ok(!('footerPreset' in header));assert.ok(!('draftDocument' in header));
   await page.select('#ct-template-type','footer');
   await page.waitForFunction(()=>!document.querySelector('#ct-footer-preset').disabled&&document.querySelector('#ct-header-preset').disabled);
   const footer=await page.$eval('#ct-footer-preset',e=>e.options[1].value);await page.select('#ct-footer-preset',footer);
   const body=await page.$eval('#ct-template-create-form',e=>Object.fromEntries(new FormData(e)));
   assert.equal(body.footerPreset,footer);assert.ok(!('headerPreset' in body));
   const overflow=await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth);assert.equal(overflow,false);
   if(process.env.GOWP_PRESET_EVIDENCE){fs.mkdirSync(process.env.GOWP_PRESET_EVIDENCE,{recursive:true});await page.screenshot({path:path.join(process.env.GOWP_PRESET_EVIDENCE,`preset-form-${width}.jpg`),fullPage:true});}
   await page.select('#ct-template-type','article');
   await page.waitForFunction(()=>document.querySelector('#ct-footer-preset').disabled&&document.querySelector('#ct-header-preset').disabled);
   assert.deepEqual(errors,[]);
   facts.push({width,headerChoice:true,footerChoice:true,inactiveFieldsExcluded:true,targetEntitySwitch:true,overflow:false,javascriptErrors:errors});
   await page.close();
  }
  if(process.env.GOWP_PRESET_EVIDENCE)fs.writeFileSync(path.join(process.env.GOWP_PRESET_EVIDENCE,'browser.json'),JSON.stringify(facts,null,2));
  console.log(JSON.stringify(facts));
 }finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
