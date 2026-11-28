// 浏览器夹具的统一入口：Puppeteer 模块与 Chrome 可执行路径只在这里解析一次。
//
// 以前 39 个夹具各写一份 `require(process.env.GOWP_PUPPETEER_MODULE || '/home/sky/...')`
// 与 `executablePath: process.env.GOWP_CHROME || '/usr/bin/google-chrome'`：
// 既把某台机器的家目录写进了仓库，也让「换一台机器怎么跑」变成每个文件各自的答案。
// 现在夹具只写 `const { launch } = require('./puppeteer.cjs')`。
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

// 仓库根与常见的全局安装位：本仓不装 puppeteer，它通常在这两处之一。
const REPO_ROOT = path.resolve(__dirname, '../../../../..');
const SEARCH_PATHS = [REPO_ROOT, path.join(os.homedir(), '.dsh', 'profiles', 'desktop')];

function loadPuppeteer() {
  const specs = [
    process.env.GOWP_PUPPETEER_MODULE,
    'puppeteer-core',
    'puppeteer',
  ].filter(Boolean);
  const errors = [];
  for (const spec of specs) {
    try {
      return require(spec);
    } catch (e) {
      errors.push(spec + ': ' + (e && e.message ? e.message.split('\n')[0] : e));
    }
    try {
      return require(require.resolve(spec, {paths: SEARCH_PATHS}));
    } catch (e) {
      errors.push(spec + ' (搜索路径): ' + (e && e.message ? e.message.split('\n')[0] : e));
    }
  }
  throw new Error('没有可用的 Puppeteer 模块，可用 GOWP_PUPPETEER_MODULE 指定：\n' + errors.join('\n'));
}

function chromePath() {
  const candidates = [
    process.env.GOWP_CHROME,
    '/usr/bin/google-chrome',
    '/usr/bin/google-chrome-stable',
    '/usr/bin/chromium',
    '/usr/bin/chromium-browser',
  ].filter(Boolean);
  for (const p of candidates) if (fs.existsSync(p)) return p;
  throw new Error('没有可用的 Chrome/Chromium，可用 GOWP_CHROME 指定');
}

const puppeteer = loadPuppeteer();

/** 统一的 launch：默认 headless + 容器内必需的沙箱开关，调用方只覆盖自己要改的字段。 */
async function launch(overrides) {
  const opts = Object.assign({headless: true, args: ['--no-sandbox', '--disable-gpu']}, overrides || {});
  opts.executablePath = chromePath();
  return puppeteer.launch(opts);
}

module.exports = {puppeteer, launch, chromePath};
