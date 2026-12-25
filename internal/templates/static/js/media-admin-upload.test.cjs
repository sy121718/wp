const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const os = require('node:os');
const path = require('node:path');
const { execFileSync } = require('node:child_process');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || path.join(os.homedir(), '.dsh/profiles/desktop/node_modules/puppeteer-core'));

test('媒体上传页：真实资产加载、分类快照、串行 multipart、回执、大小与失败不重试', async t => {
    const repo = path.resolve(__dirname, '../../../..');
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'media-queue-'));
    t.after(() => fs.rmSync(dir, {recursive:true, force:true}));
    const file = path.join(dir, 'page.html');
    execFileSync('go', ['test', '-count=1', './public/test/viewtest/templates', '-run', '^TestMediaUploadQueuePage$'],
        {cwd:repo, env:{...process.env, GOWP_MEDIA_UPLOAD_FIXTURE:file}});
    const scripts = {
        '/static/js/media-lib.js': path.join(__dirname, 'media-lib.js'),
        '/static/js/ui/admin-ui.bundle.min.js': path.join(__dirname, 'ui/admin-ui.bundle.min.js'),
        '/static/js/ui/theme-boot.js': path.join(__dirname, 'ui/theme-boot.js'),
        '/static/js/ui/upload_queue.js': path.join(repo, 'pkg/view/ui/assets/js/ui/upload_queue.js'),
    };
    const posted = [];
    let active = 0, peak = 0;
    const server = http.createServer(async (req,res) => {
        const url = new URL(req.url, 'http://localhost');
        if (url.pathname === '/') {
            res.writeHead(200, {'Content-Type':'text/html; charset=utf-8'});
            return res.end(fs.readFileSync(file));
        }
        if (Object.hasOwn(scripts, url.pathname)) {
            res.writeHead(200, {'Content-Type':'text/javascript'});
            return res.end(fs.readFileSync(scripts[url.pathname]));
        }
        function json(status, body) {
            res.writeHead(status, {'Content-Type':'application/json'});
            res.end(JSON.stringify(body));
        }
        if (url.pathname === '/api/media/category/tree') {
            return json(200, {code:200,message:'ok',data:[{id:7,category_name:'分类七'}]});
        }
        if (url.pathname !== '/api/media/upload') { res.writeHead(204); return res.end(); }
        peak = Math.max(peak, ++active);
        const chunks = [];
        for await (const chunk of req) chunks.push(chunk);
        const form = await new Response(Buffer.concat(chunks), {headers:{'Content-Type':req.headers['content-type']}}).formData();
        const name = form.get('file').name;
        posted.push({name,category:form.get('category_id'),method:req.method,csrf:req.headers['x-csrf-token']});
        await new Promise(resolve => setTimeout(resolve, 60));
        active--;
        if (name === 'missing.png') return json(200,{code:200,message:'ok',data:{}});
        if (name === 'bad.png') return json(200,{code:500,message:'操作成功',data:{id:88}});
        if (name === 'deny.png') return json(413,{code:413,message:'上传超过限制'});
        json(200,{code:200,message:'ok',data:{id:88}});
    });
    await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
    t.after(() => server.close());
    const browser = await puppeteer.launch({executablePath:process.env.GOWP_CHROME || '/usr/bin/google-chrome',args:['--no-sandbox'],headless:true});
    t.after(() => browser.close());
    const page = await browser.newPage();
    page.setDefaultTimeout(5000);
    await page.goto('http://127.0.0.1:'+server.address().port);
    await page.waitForSelector('[data-uq-enhanced] #ml-upload-category option[value="7"]');
    await page.select('#ml-upload-category','7');
    await page.evaluate(() => {
        window.results = [];
        document.addEventListener('wb:upload:settled', e => window.results.push(e.detail.data?.id || null));
        const input = document.querySelector('[data-uq-input]');
        const dt = new DataTransfer();
        for (const name of ['ok.png','missing.png','bad.png','deny.png','large.png']) {
            dt.items.add(new File([name === 'large.png' ? '123456789' : '12345678'], name, {type:'image/png'}));
        }
        input.files = dt.files;
        input.dispatchEvent(new Event('change', {bubbles:true}));
        document.querySelector('#ml-upload-category').value = '';
        const drop = new DataTransfer();
        drop.items.add(new File(['x'], 'drop.png'));
        document.querySelector('[data-uq-drop]').dispatchEvent(new DragEvent('drop', {dataTransfer:drop}));
    });
    await page.waitForFunction(() => window.results.length === 5);
    assert.equal(peak,1);
    assert.deepEqual(posted, ['ok.png','missing.png','bad.png','deny.png','drop.png'].map(name =>
        ({name,category:name === 'drop.png' ? null : '7',method:'POST',csrf:'review-csrf-tok'})));
    assert.deepEqual(await page.evaluate(() => window.results), [88,null,null,null,88]);
    assert.deepEqual(await page.$$eval('[data-uq-status]', rows => rows.map(r => r.dataset.uqStatus)),
        ['success','error','error','error','error','success']);
    assert.match(await page.$eval('[data-uq-list]', el => el.textContent), /上传超过限制/);
    assert.equal(await page.$('[data-uq-retry]'), null);
});
