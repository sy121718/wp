// 由 go run ./cmd/assetbuild 从同名 .ts 源转译生成；请修改 .ts，不要手改本文件。
const epochs = /* @__PURE__ */ new WeakMap();
function geometryEpoch(self) {
  return epochs.get(self) || 0;
}
function invalidateGeometry(self) {
  const n = geometryEpoch(self) + 1;
  epochs.set(self, n);
  return n;
}
export {
  geometryEpoch,
  invalidateGeometry
};
