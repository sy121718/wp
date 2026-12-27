// 仅复用工作台中成对保存的模型选择。隐私模式或偏好不完整时交给服务端选择默认模型。
export function readModelChoice(): { providerKey: string; model: string } {
    try {
        const raw: unknown = JSON.parse(localStorage.getItem('gowp.ai.wb.prefs.v1') || 'null');
        if (raw && typeof raw === 'object' && 'providerKey' in raw && 'model' in raw
            && typeof raw.providerKey === 'string' && typeof raw.model === 'string') {
            const providerKey = raw.providerKey.trim(), model = raw.model.trim();
            if (providerKey && model) return { providerKey, model };
        }
    } catch { /* 存储不可用。 */ }
    return { providerKey: '', model: '' };
}
