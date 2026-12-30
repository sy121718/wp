function initLayerExplorer(): void {
    document.querySelectorAll<HTMLElement>('[data-layerexplorer]').forEach(root => {
        const slider = root.querySelector('input')
        if (!slider || root.dataset.bound) return
        root.dataset.bound = '1'
        const layers = root.querySelectorAll<SVGGElement>('[data-layer]')
        slider.disabled = false
        slider.addEventListener('input', () => {
            const value = slider.valueAsNumber
            layers.forEach(layer => {
                const offset = 309 + (Number(layer.dataset.layer) - 1.5) * (28 + value * 1.15)
                layer.setAttribute('transform', 'translate(' + offset + ' 0)')
                layer.querySelector('text')?.setAttribute('opacity', String(Math.min(1, Math.max(0, (value - 40) / 20))))
            })
        })
    })
}
