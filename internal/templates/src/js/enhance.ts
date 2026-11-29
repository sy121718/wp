/* 构建期按页面标记选择增强，启动入口与选中的函数一起内联到独立作用域。 */
function runSiteEnhancements(initializers: Array<() => void>): void {
    function run(): void {
        for (const initialize of initializers) {
            try {
                initialize();
            } catch (_) {
                // 单个增强失败不影响同页其余交互。
            }
        }
    }
    if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', run, { once: true });
    else run();
    // 编辑器画布的局部刷新只替换节点 HTML，不会执行新脚本：把初始化入口留给
    // 桥接在 wb-patch 之后重跑一遍。各增强函数都带 data-*-bound 幂等守卫。
    // 发布页没有桥接、没人调用它，留一个全局函数不影响任何行为。
    if (typeof window !== 'undefined') {
        (window as unknown as { __WB_REINIT_ENHANCE__?: () => void }).__WB_REINIT_ENHANCE__ = run;
    }
}
