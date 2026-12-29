// 各实例共享观察器和帧调度。无输入时停在已绘制的曲面，静态 SVG 在 WebGL 不可用时保留。
let scanWaveglass: (() => void) | undefined;
// 同页移除后再挂载也复用查询，避免快速切换系统偏好时漏掉变更。
let waveMotion: MediaQueryList | null | undefined;
function initWaveglass(): void {
    if (scanWaveglass) return scanWaveglass();
    document.documentElement.dataset.skyWaveglassBound = '1';
    if (!window.IntersectionObserver || !window.ResizeObserver || !window.MutationObserver || !window.AbortController) return;

    type Surface = ReturnType<typeof createWaveSurface>;
    const hosts = new Map<HTMLButtonElement, { visible: boolean; surface?: Surface }>();
    const motion = waveMotion ??= skyReducedMotion();
    const active: NonNullable<Surface>[] = [];
    let pending = 0;
    let previous = 0;

    function enqueue() {
        if (!pending && !document.hidden && !motion?.matches) pending = requestAnimationFrame(draw);
    }
    function draw() {
        // 与输入的截止时间使用同一时钟，避免合成器时间戳滞后时延长绘制。
        const now = performance.now();
        pending = 0;
        if (document.hidden || motion?.matches) return reconcile();
        if (now - previous < 1000 / 32) return enqueue();
        previous = now;
        for (const surface of active) {
            if (surface.draw(now)) enqueue();
        }
    }
    function reconcile() {
        active.length = 0;
        const allowed = !document.hidden && !motion?.matches;
        for (const [button, entry] of hosts) {
            const attached = button.isConnected;
            // 限制同屏 GPU 上下文数量，其余实例保持静态图。
            if (attached && allowed && entry.visible && active.length < 3) {
                if (entry.surface === undefined) entry.surface = createWaveSurface(button, enqueue);
                if (entry.surface) active.push(entry.surface);
            } else {
                entry.surface?.dispose();
                entry.surface = undefined;
            }
            if (!attached) {
                io.unobserve(button);
                resize.unobserve(button);
                hosts.delete(button);
            }
        }
        if (!active.length && pending) {
            cancelAnimationFrame(pending);
            pending = 0;
        }
        if (!hosts.size) {
            io.disconnect();
            resize.disconnect();
            removals.disconnect();
            motion?.removeEventListener?.('change', reconcile);
            document.removeEventListener('visibilitychange', reconcile);
            scanWaveglass = undefined;
        }
    }
    const io = new IntersectionObserver((records) => {
        for (const record of records) {
            const entry = hosts.get(record.target as HTMLButtonElement);
            if (entry) entry.visible = record.isIntersecting && record.intersectionRatio > 0;
        }
        reconcile();
    }, { threshold: [0, 0.001] });
    const resize = new ResizeObserver((records) => {
        for (const record of records) hosts.get(record.target as HTMLButtonElement)?.surface?.resize();
    });
    const removals = new MutationObserver((records) => {
        if (!records.some(record => record.removedNodes.length)) return;
        for (const button of hosts.keys()) {
            if (!button.isConnected) return reconcile();
        }
    });
    scanWaveglass = () => {
        for (const button of document.querySelectorAll<HTMLButtonElement>('button[data-ip-waveglass]')) {
            if (hosts.has(button)) continue;
            hosts.set(button, { visible: false });
            io.observe(button);
            resize.observe(button);
        }
        reconcile();
    };
    motion?.addEventListener?.('change', reconcile);
    document.addEventListener('visibilitychange', reconcile);
    removals.observe(document.documentElement, { childList: true, subtree: true });
    scanWaveglass();
}

// 固定边界的阻尼波动方程。高度、速度及空间差分均由独立实例维护。
function createWaveSurface(button: HTMLButtonElement, enqueue: () => void) {
    const canvas = document.createElement('canvas');
    canvas.setAttribute('aria-hidden', 'true');
    let gl: WebGLRenderingContext | null;
    try {
        gl = canvas.getContext('webgl', {
            alpha: true,
            antialias: false,
            powerPreference: 'low-power',
            preserveDrawingBuffer: false,
        });
    } catch {
        return null;
    }
    if (!gl) return null;

    const vertex = `
        attribute vec2 plane;
        attribute vec3 surface;
        varying vec3 normal;
        varying vec2 uv;
        varying float height;
        void main() {
            height = surface.x;
            normal = normalize(vec3(-surface.y, 1., -surface.z));
            uv = plane;
            float z = plane.y;
            gl_Position = vec4(1.5*plane.x, 1.25*height-.73*z, -.6*z-.18*height, 1.-.20*z);
        }`;
    const fragment = `
        precision mediump float;
        varying vec3 normal;
        varying vec2 uv;
        varying float height;
        uniform vec3 accent;
        void main() {
            vec3 n = normalize(normal);
            vec3 eye = normalize(vec3(-uv.x*.23,.73,1.));
            float rim = pow(1.-max(0.,dot(n,eye)),3.);
            float glint = pow(max(dot(reflect(normalize(vec3(.55,-.88,.65)),n),eye),0.),22.);
            float band = smoothstep(.92,1.,cos(88.*height+uv.x*6.));
            vec3 light = mix(vec3(.22,.96,.85),vec3(.94,.76,1.), smoothstep(-.55,.6,uv.x));
            vec3 color = mix(.45*accent,light,.18+rim*.67+.24*height);
            color += glint*.85 + band*.13;
            float edge = (1.-smoothstep(.68,1.,abs(uv.y)))*.98;
            gl_FragColor = vec4(color*edge,edge);
        }`;
    const controller = new AbortController();
    const { signal } = controller;
    const side = 65;
    const half = (side - 1) / 2;
    const size = side * side;
    const plane = new Float32Array(size * 2);
    const baseHeight = new Float32Array(size);
    const height = new Float32Array(size);
    const speeds = new Float32Array(size);
    const surface = new Float32Array(size * 3);
    const indices = new Uint16Array((side - 1) * (side - 1) * 6);
    let end = 0;
    let framesLeft = 0;
    let last = 0;
    let offset = 0;
    for (let i = 0; i < size; i++) {
        const x = i % side,
            z = Math.floor(i / side);
        plane[i * 2] = x / half - 1;
        plane[i * 2 + 1] = z / half - 1;
        const px = plane[i * 2], pz = plane[i * 2 + 1];
        baseHeight[i] = 0.11 * Math.sin(4 * px + 3 * pz) + 0.06 * Math.cos(7 * pz - 2 * px);
        if (x + 1 === side || z + 1 === side) continue;
        indices.set([i, i + 1, i + side, i + side, i + 1, i + side + 1], offset);
        offset += 6;
    }
    function step() {
        for (let i = side + 1; i < size - side - 1; i++) {
            if (i % side === 0 || i % side === side - 1) continue;
            const lap = height[i - 1] + height[i + 1] + height[i - side] + height[i + side] - 4 * height[i];
            speeds[i] = (speeds[i] + 0.32 * lap - 0.002 * height[i]) * 0.965;
        }
        for (let i = 0; i < size; i++) height[i] = Math.max(-0.36, Math.min(0.36, height[i] + speeds[i]));
    }
    function ripple(x: number, y: number, strength: number) {
        if (button.disabled) return;
        // 波源仅影响半径 0.2 的邻域，跳过其余顶点。
        const left = Math.max(1, Math.ceil((x + 0.8) * half));
        const right = Math.min(side - 2, Math.floor((x + 1.2) * half));
        const bottom = Math.min(side - 2, Math.floor((y + 1.2) * half));
        for (let row = Math.max(1, Math.ceil((y + 0.8) * half)); row <= bottom; row++) {
            for (let i = row * side + left; i <= row * side + right; i++) {
                const d = (plane[i * 2] - x) ** 2 + (plane[i * 2 + 1] - y) ** 2;
                if (d < 0.04) speeds[i] = Math.max(-0.09, speeds[i] - strength * Math.exp(-155 * d));
            }
        }
        last ||= performance.now();
        end = performance.now() + 4500;
        framesLeft = 144; // 每次输入最多绘制 4.5 秒 × 32 帧，最后一帧还原静态曲面。
        enqueue();
    }
    let pointer = -1;
    let move: PointerEvent | undefined;
    function stroke(event: PointerEvent) {
        const box = button.getBoundingClientRect();
        if (!box.width || !box.height) return;
        // 反解透视投影在静止平面上的交点，避开固定边界。
        const y = ((event.clientY - box.top) / box.height) * 2 - 1;
        const z = Math.max(-0.85, Math.min(0.85, y / (0.73 + 0.2 * y)));
        ripple(
            ((((event.clientX - box.left) / box.width) * 2 - 1) * (1 - 0.2 * z)) / 1.5,
            z,
            event.type === 'pointerdown' ? 0.074 : 0.01,
        );
    }
    button.addEventListener(
        'pointerdown',
        (e) => {
            if (!e.isPrimary || e.button !== 0) return;
            pointer = e.pointerId;
            move = undefined;
            button.setPointerCapture(pointer);
            stroke(e);
        },
        { signal },
    );
    button.addEventListener(
        'pointermove',
        (e) => {
            // 高频拖动只在下一次实际绘制时取最后一个采样点。
            if (pointer !== e.pointerId || !e.isPrimary || !(e.buttons & 1)) return;
            move = e;
            enqueue();
        },
        { signal },
    );
    function release(event: PointerEvent) {
        if (pointer !== event.pointerId) return;
        if (event.type === 'pointercancel') move = undefined;
        pointer = -1;
    }
    button.addEventListener('pointerup', release, {signal});
    button.addEventListener('pointercancel', release, {signal});
    button.addEventListener('lostpointercapture', release, {signal});
    button.addEventListener(
        'click',
        (e) => {
            if (!e.detail) ripple(0, 0, 0.074);
        },
        { signal },
    );

    let dirty = true;
    const buffers: WebGLBuffer[] = [];
    let current: WebGLProgram | null = null;
    function prepare() {
        if (!gl || gl.isContextLost()) return false;
        const program = gl.createProgram();
        if (!program) return false;
        for (const [type, source] of [
            [gl.VERTEX_SHADER, vertex],
            [gl.FRAGMENT_SHADER, fragment],
        ] as const) {
            const shader = gl.createShader(type);
            if (!shader) {
                gl.deleteProgram(program);
                return false;
            }
            gl.shaderSource(shader, source);
            gl.compileShader(shader);
            gl.attachShader(program, shader);
            gl.deleteShader(shader);
        }
        gl.linkProgram(program);
        if (!gl.getProgramParameter(program, gl.LINK_STATUS)) {
            console.warn('Waveglass', gl.getProgramInfoLog(program));
            gl.deleteProgram(program);
            return false;
        }
        gl.useProgram(program);
        current = program;
        const rgb = getComputedStyle(button).color.match(/^rgb[a]?\((\d+),\s*(\d+),\s*(\d+)/);
        const color = rgb ? [+rgb[1], +rgb[2], +rgb[3]] : [37, 99, 235];
        gl.uniform3f(gl.getUniformLocation(program, 'accent'), color[0] / 255, color[1] / 255, color[2] / 255);
        for (const [attr, length, data] of [
            ['plane', 2, plane],
            ['surface', 3, surface],
        ] as const) {
            const buffer = gl.createBuffer();
            if (!buffer) return false;
            gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
            gl.bufferData(gl.ARRAY_BUFFER, data, attr === 'plane' ? gl.STATIC_DRAW : gl.DYNAMIC_DRAW);
            const loc = gl.getAttribLocation(program, attr);
            gl.enableVertexAttribArray(loc);
            gl.vertexAttribPointer(loc, length, gl.FLOAT, false, 0, 0);
            buffers.push(buffer);
        }
        const faces = gl.createBuffer();
        if (!faces) return false;
        buffers.push(faces);
        gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER, faces);
        gl.bufferData(gl.ELEMENT_ARRAY_BUFFER, indices, gl.STATIC_DRAW);
        gl.enable(gl.DEPTH_TEST);
        resize();
        return true;
    }
    function resize() {
        const factor = Math.min(
            1.5,
            window.devicePixelRatio || 1,
            840 / Math.max(button.clientWidth, 1),
            420 / Math.max(button.clientHeight, 1),
        );
        const width = Math.max(1, Math.round(button.clientWidth * factor));
        const height = Math.max(1, Math.round(button.clientHeight * factor));
        if (!dirty && canvas.width === width && canvas.height === height) return;
        if (canvas.width !== width) canvas.width = width;
        if (canvas.height !== height) canvas.height = height;
        dirty = true;
        enqueue();
    }
    function dispose() {
        controller.abort();
        button.disabled = true;
        canvas.remove();
        if (gl && !gl.isContextLost()) {
            for (const buffer of buffers) gl.deleteBuffer(buffer);
            gl.useProgram(null);
            gl.deleteProgram(current);
            gl.getExtension('WEBGL_lose_context')?.loseContext();
        }
    }
    canvas.addEventListener(
        'webglcontextlost',
        (e) => {
            e.preventDefault();
            move = undefined;
            pointer = -1;
            dirty = true;
            buffers.length = 0;
            current = null;
            button.disabled = true;
            canvas.hidden = true;
        },
        { signal },
    );
    canvas.addEventListener(
        'webglcontextrestored',
        () => {
            if (!prepare()) dispose();
        },
        { signal },
    );
    if (!prepare()) {
        dispose();
        return null;
    }
    button.append(canvas);
    return {
        resize,
        dispose,
        draw(now: number) {
            if (signal.aborted || !gl || gl.isContextLost()) return false;
            if (move) {
                stroke(move);
                move = undefined;
            }
            if (!dirty && !end) return false;
            if (end && (now >= end || --framesLeft <= 0)) {
                height.fill(0);
                speeds.fill(0);
                end = last = 0;
            }
            if (end) {
                last = Math.max(now - 66, last);
                while (now - last >= 1000 / 60) {
                    step();
                    last += 1000 / 60;
                }
            }
            for (let i = 0; i < size; i++) surface[i * 3] = height[i] + baseHeight[i];
            for (let i = 0; i < size; i++) {
                surface[i * 3 + 1] =
                    i % side === 0 || i % side === side - 1 ? 0 : ((surface[i * 3 + 3] - surface[i * 3 - 3]) * half) / 2;
                surface[i * 3 + 2] =
                    i < side || i >= size - side ? 0 : ((surface[(i + side) * 3] - surface[(i - side) * 3]) * half) / 2;
            }
            gl.viewport(0, 0, canvas.width, canvas.height);
            gl.clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT);
            gl.bufferSubData(gl.ARRAY_BUFFER, 0, surface);
            gl.drawElements(gl.TRIANGLES, indices.length, gl.UNSIGNED_SHORT, 0);
            if (canvas.hidden) canvas.hidden = false;
            if (button.disabled) button.disabled = false;
            dirty = false;
            return end > 0;
        },
    };
}
