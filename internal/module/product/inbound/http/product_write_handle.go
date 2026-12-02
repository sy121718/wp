package producthttp

import pageview "go_wp/pkg/view"

// productWrite 是商品写端点的标准入口：Cache-Control、表单/JSON 绑定、
// ValidatePresence 预检、Validate 校验与失败出口统一由 pkg/view 收敛。
var productWrite = pageview.OnScene(productErrScene)
