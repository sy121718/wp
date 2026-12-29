// GoogleChrome/web-vitals 6.2.2，Copyright 2020 Google LLC，Apache-2.0（见 LICENSE）。
// 同目录 JS 原样取自 https://registry.npmjs.org/web-vitals/-/web-vitals-6.2.2.tgz 的 dist/web-vitals.js。
// npm integrity: sha512-oto5x6dLEgrRqfcWed+pZEUb2q6ikbFmqF54CRDhI/QGbn+qxC49b4C4OkbH+kb9C3a8shpFD3SgR9kRcs80ZQ==
// 只声明采集脚本使用的标准版字段，不引入归因数据或全局浏览器类型扩展。
export interface Metric {
  name: 'LCP' | 'CLS' | 'INP';
  value: number;
  navigationStartTime?: number;
}

type Observe = (report: (metric: Metric) => void, options: { reportAllChanges: boolean }) => void;
export const onLCP: Observe;
export const onCLS: Observe;
export const onINP: Observe;
