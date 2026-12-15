/* showif-multivalue.test.cjs — 条件显示的「多值匹配」契约（node:test，读构建产物）。
 *
 * 为什么读产物而不是跑 DOM：showif 的求值依赖一个真实表单树（querySelectorAll /
 * closest / 祖先链），在 node 里造那棵树得到的是「我造的树」而不是浏览器的树；
 * 而这里要守的判据很窄 —— 期望值能不能写逗号列表，以及单值语义有没有被顺手放宽。
 * 因此断言产物里的三个事实：含逗号才走列表、切分后 trim 比较、单值时仍是严格相等。
 */
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const UI_SRC = path.join(__dirname, '../../../../..', 'pkg/view/ui/assets/js/ui');
const SRC = fs.readFileSync(path.join(UI_SRC, 'showif.js'), 'utf8');

test('期望值支持逗号分隔的多值', () => {
  // 产物经过标识符压缩，按语义片段（正则）断言而不是依赖局部变量名。
  assert.match(SRC, /\.indexOf\(","\)<0\)return [A-Za-z_$][\w$]*===[A-Za-z_$][\w$]*/, '应保留「不含逗号走严格相等」的分支');
  assert.match(SRC, /\w+\.split\(","\)/, '多值应按逗号切分');
  assert.match(SRC, /[A-Za-z_$][\w$]*\[[A-Za-z_$][\w$]*\]\.trim\(\)\)return!0/, '切分后的每一项要去空白再比较');
});

test('单值仍是严格相等，不做空即全部的放宽', () => {
  assert.ok(!SRC.includes('===""||'), '不该出现「期望为空即全部通过」的特殊放宽');
  assert.ok(!SRC.includes('.length===0&&'), '空值不应走「全部通过」分支');
});
