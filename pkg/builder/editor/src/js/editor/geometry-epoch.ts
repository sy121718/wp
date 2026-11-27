const epochs = new WeakMap<object, number>();
export function geometryEpoch(self: object): number {
  return epochs.get(self) || 0;
}
export function invalidateGeometry(self: object): number {
  const n = geometryEpoch(self) + 1;
  epochs.set(self, n);
  return n;
}
