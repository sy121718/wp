function initTabDial(): void {
    document.querySelectorAll<HTMLElement>('[data-tabdial]').forEach(root => {
        const wheel = root.querySelector<HTMLElement>('.sky-dial-wheel')
        const counter = root.querySelector('b')
        const detail = root.querySelector('a span')
        const hint = root.querySelector<HTMLElement>('[hidden]')
        const picks = Array.from(root.querySelectorAll('button'))
        if (root.dataset.bound || !wheel || !counter || !detail || picks.length < 2) return
        root.dataset.bound = '1'
        const target = document.getElementById(root.dataset.tabdial || '')
        const nav = target?.querySelector('.sky-tabs-nav')
        const tabs = Array.from(nav?.querySelectorAll<HTMLInputElement>(':scope > .sky-tabs-radio') || [])
        const linked = tabs.length === picks.length
        const last = picks.length - 1
        const step = 210 / last
        let current = 0
        let drag: {id: number; x: number; y: number; start: number; moved: boolean} | null = null
        wheel.tabIndex = 0
        wheel.removeAttribute('aria-disabled')
        if (hint) hint.hidden = false

        function choose(value: number, angle?: number): void {
            current = Math.min(last, Math.max(0, value))
            wheel!.style.setProperty('--angle', (angle ?? current * step - 105) + 'deg')
            wheel!.setAttribute('aria-valuenow', String(current + 1))
            wheel!.setAttribute('aria-valuetext', picks[current].textContent || '')
            picks.forEach((pick, i) => pick.setAttribute('aria-pressed', String(i === current)))
            counter!.textContent = String(current + 1).padStart(2, '0')
            detail!.textContent = picks[current].dataset.detail || ''
            if (linked && !tabs[current].checked) tabs[current].click()
        }
        if (linked) tabs.forEach((tab, i) => tab.addEventListener('change', () => {
            if (tab.checked && current !== i) choose(i)
        }))
        picks.forEach((pick, i) => {
            pick.disabled = false
            pick.addEventListener('click', () => choose(i))
        })
        choose(linked ? tabs.findIndex(tab => tab.checked) : 0)
        wheel.addEventListener('keydown', e => {
            const keys: Record<string,number> = {ArrowLeft:current-1, ArrowDown:current-1, ArrowRight:current+1, ArrowUp:current+1, Home:0, End:last}
            if (typeof keys[e.key] !== 'number') return
            e.preventDefault()
            choose(keys[e.key])
        })
        wheel.addEventListener('pointerdown', e => {
            if (e.button !== 0 || drag) return
            wheel.setPointerCapture(e.pointerId)
            drag = {id:e.pointerId, x:e.clientX, y:e.clientY, start:current, moved:false}
            wheel.classList.add('is-dragging')
        })
        wheel.addEventListener('pointermove', e => {
            if (!drag || drag.id !== e.pointerId) return
            const dx = e.clientX - drag.x, dy = drag.y - e.clientY
            if (!drag.moved && Math.hypot(dx, dy) < 4) return
            drag.moved = true
            const angle = Math.min(105, Math.max(-105, drag.start * step - 105 + (dx + dy) * (e.shiftKey ? 0.55 : 1.9)))
            choose(Math.round((angle + 105) / step), angle)
        })
        wheel.addEventListener('pointerup', e => {
            if (drag?.id === e.pointerId && !drag.moved) choose((current + 1) % picks.length)
        })
        wheel.addEventListener('pointercancel', e => {
            if (drag?.id === e.pointerId) choose(drag.start)
        })
        wheel.addEventListener('lostpointercapture', e => {
            if (drag?.id !== e.pointerId) return
            wheel.classList.remove('is-dragging')
            drag = null
            choose(current)
        })
    })
}
