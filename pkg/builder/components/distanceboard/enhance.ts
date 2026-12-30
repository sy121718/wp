function initDistanceBoard(): void {
    document.querySelectorAll<HTMLElement>('[data-distanceboard]').forEach(root => {
        const map = root.querySelector<HTMLElement>('.sky-db-map')
        const points = Array.from(root.querySelectorAll<HTMLButtonElement>('.sky-db-point'))
        const polygon = root.querySelector('polygon')
        const result = root.querySelector('.sky-db-dist')
        const hint = root.querySelector('small')
        const reset = root.querySelector('button')
        if (root.dataset.bound || !map || !polygon || !result || !reset || points.length !== 2) return
        root.dataset.bound = '1'
        const scale = Number(root.dataset.distanceboard) / 240
        const unit = root.dataset.unit || ''
        const initial = () => [[60,28], [180,28]]
        let positions = initial()
        const draw = () => {
            const distances = positions.map(([x,y], i) => {
                const point = points[i]
                point.style.left = x / 2.4 + '%'
                point.style.top = y / 1.6 + '%'
                point.style.setProperty('--aim', Math.atan2(x - 120, 132 - y) + 'rad')
                return Math.round(Math.hypot(x - 120, 132 - y) * scale)
            })
            polygon.setAttribute('points', positions.join(' ') + ' 120,132')
            const diff = Math.abs(distances[0] - distances[1])
            const status = diff ? [root.dataset.difference,diff,unit].join(' ') : root.dataset.equal || ''
            result.textContent = distances.map((d,i) => [points[i].textContent,d,unit].join(' ')).join('　 /　 ') + '　 ·　' + status
        }
        reset.disabled = false
        if (hint) hint.hidden = false
        reset.addEventListener('click', () => {positions = initial(); draw()})
        points.forEach((point, i) => {
            point.disabled = false
            const move = (x: number, y: number) => {
                positions[i] = [Math.min(i ? 219 : 97, Math.max(i ? 143 : 21, Math.round(x))), Math.min(118, Math.max(21, Math.round(y)))]
                draw()
            }
            point.addEventListener('pointerdown', e => {
                if (e.button === 0) point.setPointerCapture(e.pointerId)
            })
            point.addEventListener('pointermove', e => {
                if (!point.hasPointerCapture(e.pointerId)) return
                const r = map.getBoundingClientRect()
                if (r.width && r.height) move((e.clientX-r.left)*240/r.width, (e.clientY-r.top)*160/r.height)
            })
            point.addEventListener('keydown', e => {
                const steps: Record<string,number[]> = {ArrowLeft:[-2,0], ArrowRight:[2,0], ArrowUp:[0,-2], ArrowDown:[0,2]}
                const step = steps[e.key]
                if (!step) return
                e.preventDefault()
                move(positions[i][0] + step[0], positions[i][1] + step[1])
            })
        })
        draw()
    })
}
