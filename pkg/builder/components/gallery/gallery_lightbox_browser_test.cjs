const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const puppeteer = require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/.dsh/profiles/desktop/node_modules/puppeteer-core');

const siteEnhance = fs.readFileSync(path.join(__dirname, '../../../../internal/templates/static/js/enhance.js'), 'utf8');
const asset = siteEnhance + '\n' + fs.readFileSync(path.join(__dirname, 'assets/enhance-lightbox.js'), 'utf8');

test('gallery lightbox keeps an accessible modal focus loop and restores page state', async (t) => {
  const browser = await puppeteer.launch({
    executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome',
    headless: true,
    args: ['--no-sandbox', '--disable-gpu'],
  });
  t.after(() => browser.close());
  const page = await browser.newPage();
  await page.setContent('<!doctype html><button id="before">Before</button><div data-gallery-lightbox><a id="photo" href="/large.jpg" data-lightbox><img src="/thumb.jpg" alt="image"></a><template data-gallery-preview><dialog><button data-lightbox-close>×</button><img data-lightbox-image tabindex="0" alt=""></dialog></template></div><button id="after">After</button><script>' + asset + '<\/script>');
  await page.evaluate(() => window.initLightboxes());

  await page.focus('#photo');
  await page.click('#photo');
  const opened = await page.evaluate(() => ({
    role: document.querySelector('[data-lightbox-dialog]')?.getAttribute('role'),
    modal: document.querySelector('[data-lightbox-dialog]')?.getAttribute('aria-modal'),
    closeFocusable: document.querySelector('[data-lightbox-close]')?.matches('button'),
    active: document.activeElement?.getAttribute('data-lightbox-close') !== null,
    overflow: document.body.style.overflow,
  }));
  assert.deepEqual(opened, { role: 'dialog', modal: 'true', closeFocusable: true, active: true, overflow: 'hidden' });

  await page.keyboard.press('Tab');
  assert.equal(await page.$eval(':focus', (el) => el.getAttribute('data-lightbox-close') || el.tagName), 'IMG');
  await page.keyboard.press('Tab');
  assert.equal(await page.$eval(':focus', (el) => el.getAttribute('data-lightbox-close') || el.tagName), 'BUTTON');
  await page.keyboard.press('Tab');
  assert.equal(await page.$eval(':focus', (el) => el.getAttribute('data-lightbox-close') || el.tagName), 'IMG');
  await page.keyboard.down('Shift');
  await page.keyboard.press('Tab');
  await page.keyboard.up('Shift');
  assert.equal(await page.$eval(':focus', (el) => el.getAttribute('data-lightbox-close') || el.tagName), 'BUTTON');

  await page.keyboard.press('Escape');
  assert.equal(await page.$('[data-lightbox-dialog]') !== null, false);
  assert.deepEqual(await page.evaluate(() => ({ active: document.activeElement.id, overflow: document.body.style.overflow })), { active: 'photo', overflow: '' });

  await page.click('#photo');
  await page.$eval('[data-lightbox-dialog]', (el) => el.dispatchEvent(new MouseEvent('click', { bubbles: true })));
  assert.equal(await page.$('[data-lightbox-dialog]') !== null, false);
  await page.click('#photo');
  await page.click('[data-lightbox-close]');
  assert.equal(await page.$('[data-lightbox-dialog]') !== null, false);
});
