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
}
