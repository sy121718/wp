// login-dither.ts — 后台登录页与系统设置预览共用的 Canvas 2D 背景渲染器。
// 5 套预设（回旋轨道 / 切面棱柱 / 等高线 / 悬浮区块 / 折纸飞翼），直接读取 CSS 主题令牌（--c-primary / --c-bg-soft / --c-text），
// 自动响应 data-theme、data-ui-palette、--c-custom-primary 与 data-default-preset / data-default-style 实时变化。
(function () {
    'use strict';

    var BAYER4: number[][] = [
        [0, 8, 2, 10],
        [12, 4, 14, 6],
        [3, 11, 1, 9],
        [15, 7, 13, 5]
    ].map(function (row) {
        return row.map(function (v) { return (v + 0.5) / 16; });
    });

    var ASCII_RAMP = ' .:-=+*#%@';

    interface Palette {
        bgA: string;
        bgB: string;
        ink: number[];
        dark: number[];
        light: number[];
        paper: string;
    }

    function parseCssColor(raw: string, fallback: number[]): number[] {
        var s = (raw || '').trim();
        if (!s) return fallback;
        if (s[0] === '#') {
            var h = s.slice(1);
            if (h.length === 3) h = h[0] + h[0] + h[1] + h[1] + h[2] + h[2];
            if (h.length >= 6) {
                var n = parseInt(h.slice(0, 6), 16);
                if (!isNaN(n)) return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
            }
        }
        var m = s.match(/rgba?\((\d+)[,\s]+(\d+)[,\s]+(\d+)/i);
        if (m) return [parseInt(m[1], 10), parseInt(m[2], 10), parseInt(m[3], 10)];
        return fallback;
    }

    function mixRgb(a: number[], b: number[], t: number): number[] {
        var k = Math.max(0, Math.min(1, t));
        return [
            Math.round(a[0] + (b[0] - a[0]) * k),
            Math.round(a[1] + (b[1] - a[1]) * k),
            Math.round(a[2] + (b[2] - a[2]) * k)
        ];
    }

    function rgbStr(c: number[], alpha?: number): string {
        if (alpha === undefined) return 'rgb(' + c[0] + ',' + c[1] + ',' + c[2] + ')';
        return 'rgba(' + c[0] + ',' + c[1] + ',' + c[2] + ',' + alpha.toFixed(2) + ')';
    }

    function isDarkTheme(): boolean {
        return document.documentElement.getAttribute('data-theme') === 'dark';
    }

    // 直接从当前主题 CSS 自定义属性实时派生 Canvas 抖色色盘，彻底与全局主题系统同源
    function readThemePalette(): { pal: Palette; dark: boolean } {
        var dark = isDarkTheme();
        var cs = getComputedStyle(document.documentElement);
        var primary = parseCssColor(cs.getPropertyValue('--c-primary'), dark ? [168, 194, 232] : [62, 74, 58]);
        var surface = parseCssColor(cs.getPropertyValue('--c-bg-soft'), dark ? [20, 22, 26] : [242, 241, 236]);
        var bgBase = dark ? mixRgb(surface, [8, 10, 14], 0.25) : mixRgb(surface, primary, 0.06);
        var bgAlt = dark ? mixRgb(surface, [6, 8, 12], 0.55) : mixRgb(surface, primary, 0.13);

        return {
            dark: dark,
            pal: {
                bgA: rgbStr(bgBase),
                bgB: rgbStr(bgAlt),
                ink: dark ? mixRgb(primary, [235, 240, 250], 0.18) : mixRgb(primary, [28, 32, 28], 0.12),
                dark: dark ? mixRgb(primary, [255, 255, 255], 0.48) : mixRgb(primary, [0, 0, 0], 0.35),
                light: dark ? mixRgb(bgAlt, primary, 0.32) : mixRgb(bgBase, primary, 0.28),
                paper: rgbStr(bgBase, dark ? 0.42 : 0.46)
            }
        };
    }

    function projectWingPt(wx: number, wy: number, side: number, theta: number, s: number, camPitch: number): number[] {
        var x3 = side * wx * s * Math.cos(theta);
        var z3 = wx * s * Math.sin(theta);
        var y3 = wy * s;
        var cosP = Math.cos(camPitch), sinP = Math.sin(camPitch);
        var screenY = y3 * cosP - z3 * sinP;
        var depth = y3 * sinP + z3 * cosP;
        var persp = (s * 5.0) / Math.max(s * 1.4, s * 5.0 - depth * 0.8);
        return [x3 * persp, screenY * persp];
    }

    function tracePoly(c: CanvasRenderingContext2D, pts: number[][], side: number, theta: number, s: number, camPitch: number): void {
        c.beginPath();
        for (var i = 0; i < pts.length; i++) {
            var p = projectWingPt(pts[i][0], pts[i][1], side, theta, s, camPitch);
            if (i === 0) c.moveTo(p[0], p[1]); else c.lineTo(p[0], p[1]);
        }
        c.closePath();
    }

    function wingAngleAt(t: number): number {
        var cyc = (t * 0.78) % 1;
        var wave = 0.5 - 0.5 * Math.cos(cyc * Math.PI * 2);
        return -0.28 + Math.pow(wave, 1.2) * 1.54;
    }

    // 0) 回旋轨道 + 3D 莫比乌斯环（默认）
    function drawOrbit(c: CanvasRenderingContext2D, w: number, h: number, t: number, dark: boolean): void {
        var s = Math.min(w, h) * 0.38;
        var cx = w * 0.5, cy = h * 0.47;
        var halo = c.createRadialGradient(cx, cy, s * 0.06, cx, cy, s * 1.42);
        halo.addColorStop(0, dark ? 'rgba(130,158,200,0.22)' : 'rgba(60,72,54,0.12)');
        halo.addColorStop(0.55, dark ? 'rgba(70,90,120,0.08)' : 'rgba(90,104,82,0.05)');
        halo.addColorStop(1, 'rgba(0,0,0,0)');
        c.fillStyle = halo;
        c.fillRect(0, 0, w, h);

        function drawArcRing(rx: number, ry: number, tilt: number, rot: number, segs: number, gapRatio: number, lw: number, alpha: number, tracer: boolean): void {
            c.save();
            c.translate(cx, cy);
            c.rotate(tilt);
            c.scale(1, ry / rx);
            var span = (Math.PI * 2) / segs;
            var arcLen = span * (1 - gapRatio);
            c.strokeStyle = dark ? 'rgba(218,232,252,' + alpha.toFixed(2) + ')' : 'rgba(34,42,30,' + alpha.toFixed(2) + ')';
            c.lineWidth = lw;
            c.lineCap = 'round';
            for (var i = 0; i < segs; i++) {
                var a0 = rot + i * span;
                c.beginPath(); c.arc(0, 0, rx, a0, a0 + arcLen); c.stroke();
            }
            if (tracer) {
                c.fillStyle = dark ? 'rgba(240,248,255,0.92)' : 'rgba(28,36,24,0.88)';
                c.beginPath(); c.arc(Math.cos(rot) * rx, Math.sin(rot) * rx, Math.max(2.6, lw * 1.45), 0, Math.PI * 2); c.fill();
            }
            c.restore();
        }

        drawArcRing(s * 1.12, s * 1.02, -0.14,  t * 0.16, 4, 0.24, Math.max(1.4, s * 0.016), 0.34, false);
        drawArcRing(s * 0.94, s * 0.48, -0.52, -t * 0.32, 2, 0.18, Math.max(1.8, s * 0.022), 0.46, true);
        drawArcRing(s * 0.88, s * 0.42,  0.54,  t * 0.38, 3, 0.22, Math.max(1.8, s * 0.020), 0.42, true);

        var R = 0.62, halfW = 0.22, segN = 88;
        var rotY = t * 0.34, rotX = 0.66 + Math.sin(t * 0.38) * 0.16, rotZ = -0.22;
        function rot3(p: number[]): number[] {
            var x1 = p[0] * Math.cos(rotY) - p[2] * Math.sin(rotY);
            var z1 = p[0] * Math.sin(rotY) + p[2] * Math.cos(rotY);
            var y2 = p[1] * Math.cos(rotX) - z1 * Math.sin(rotX);
            var z2 = p[1] * Math.sin(rotX) + z1 * Math.cos(rotX);
            return [x1 * Math.cos(rotZ) - y2 * Math.sin(rotZ), x1 * Math.sin(rotZ) + y2 * Math.cos(rotZ), z2];
        }
        function mobiusPt(u: number, v: number): number[] {
            var hu = u * 0.5, rr = R + v * Math.cos(hu);
            return rot3([rr * Math.cos(u), rr * Math.sin(u), v * Math.sin(hu)]);
        }
        var l = Math.hypot(0.45, -0.58, 0.68);
        var lx = 0.45 / l, ly = -0.58 / l, lz = 0.68 / l;
        var quads: { pts: number[][]; z: number; lit: number }[] = [];
        for (var q = 0; q < segN; q++) {
            var u0 = (q / segN) * Math.PI * 2, u1 = ((q + 1) / segN) * Math.PI * 2;
            var p0 = mobiusPt(u0, -halfW), p1 = mobiusPt(u0, halfW), p2 = mobiusPt(u1, halfW), p3 = mobiusPt(u1, -halfW);
            var ax = p1[0] - p0[0], ay = p1[1] - p0[1], az = p1[2] - p0[2];
            var bx = p3[0] - p0[0], by = p3[1] - p0[1], bz = p3[2] - p0[2];
            var nx = ay * bz - az * by, ny = az * bx - ax * bz, nz = ax * by - ay * bx;
            var nl = Math.hypot(nx, ny, nz) || 1;
            var dot = Math.abs((nx / nl) * lx + (ny / nl) * ly + (nz / nl) * lz);
            quads.push({ pts: [p0, p1, p2, p3], z: (p0[2] + p1[2] + p2[2] + p3[2]) * 0.25, lit: dot });
        }
        quads.sort(function (a, b) { return a.z - b.z; });
        function proj(v: number[]): number[] {
            var persp = 3.8 / (3.8 - v[2]);
            return [cx + v[0] * s * persp, cy + v[1] * s * persp];
        }
        for (var d = 0; d < quads.length; d++) {
            var qd = quads[d];
            var depthTone = Math.max(0, Math.min(1, (qd.z + 0.8) / 1.6));
            var shade = Math.max(18, Math.min(246, dark ? Math.round(52 + qd.lit * 138 + depthTone * 54) : Math.round(42 + (1 - qd.lit) * 96 + depthTone * 82)));
            c.fillStyle = 'rgb(' + shade + ',' + shade + ',' + shade + ')';
            c.strokeStyle = dark ? 'rgba(230,242,255,' + (0.14 + depthTone * 0.22).toFixed(2) + ')' : 'rgba(255,255,255,' + (0.28 + depthTone * 0.28).toFixed(2) + ')';
            c.lineWidth = Math.max(0.6, s * 0.008);
            var q0 = proj(qd.pts[0]), q1 = proj(qd.pts[1]), q2 = proj(qd.pts[2]), q3 = proj(qd.pts[3]);
            c.beginPath(); c.moveTo(q0[0], q0[1]); c.lineTo(q1[0], q1[1]); c.lineTo(q2[0], q2[1]); c.lineTo(q3[0], q3[1]); c.closePath(); c.fill(); c.stroke();
        }
        drawArcRing(s * 0.27, s * 0.27, 0, -t * 0.52, 2, 0.28, Math.max(1.8, s * 0.022), 0.72, false);
        c.fillStyle = dark ? 'rgb(232,242,255)' : 'rgb(36,44,32)';
        c.beginPath(); c.arc(cx, cy, Math.max(4, s * 0.075 * (1 + Math.sin(t * 1.45) * 0.09)), 0, Math.PI * 2); c.fill();
    }

    // 1) 切面棱柱
    function drawPrism(c: CanvasRenderingContext2D, w: number, h: number, t: number, dark: boolean): void {
        var s = Math.min(w, h) * 0.34, cx = w * 0.5, cy = h * 0.45 + Math.sin(t * 0.85) * (s * 0.05);
        var sg = c.createRadialGradient(cx, h * 0.76, s * 0.06, cx, h * 0.76, s * 0.9);
        sg.addColorStop(0, dark ? 'rgba(0,0,0,0.45)' : 'rgba(20,24,30,0.16)'); sg.addColorStop(1, 'rgba(0,0,0,0)');
        c.save(); c.translate(cx, h * 0.76); c.scale(1.1, 0.32); c.translate(-cx, -h * 0.76);
        c.fillStyle = sg; c.beginPath(); c.arc(cx, h * 0.76, s * 0.9, 0, Math.PI * 2); c.fill(); c.restore();

        var rotY = t * 0.42, rotX = 0.38, verts: number[][] = [[0, -1.25, 0]];
        for (var i = 0; i < 6; i++) { var a = (i / 6) * Math.PI * 2; verts.push([Math.cos(a) * 0.78, -0.18, Math.sin(a) * 0.78]); }
        for (var j = 0; j < 6; j++) { var a2 = (j / 6) * Math.PI * 2 + Math.PI / 6; verts.push([Math.cos(a2) * 0.62, 0.62, Math.sin(a2) * 0.62]); }
        verts.push([0, 1.18, 0]);
        var tv = verts.map(function (v) {
            var x1 = v[0] * Math.cos(rotY) - v[2] * Math.sin(rotY), z1 = v[0] * Math.sin(rotY) + v[2] * Math.cos(rotY);
            return [x1, v[1] * Math.cos(rotX) - z1 * Math.sin(rotX), v[1] * Math.sin(rotX) + z1 * Math.cos(rotX)];
        });
        var faces: number[][] = [];
        for (var k = 0; k < 6; k++) { var kn = (k + 1) % 6; faces.push([0, 1 + k, 1 + kn], [1 + k, 7 + k, 1 + kn], [1 + kn, 7 + k, 7 + kn], [13, 7 + kn, 7 + k]); }
        var l = Math.hypot(0.45, -0.58, 0.68), lx = 0.45 / l, ly = -0.58 / l, lz = 0.68 / l;
        var list = faces.map(function (f) {
            var p0 = tv[f[0]], p1 = tv[f[1]], p2 = tv[f[2]];
            var ax = p1[0] - p0[0], ay = p1[1] - p0[1], az = p1[2] - p0[2];
            var bx = p2[0] - p0[0], by = p2[1] - p0[1], bz = p2[2] - p0[2];
            var nx = ay * bz - az * by, ny = az * bx - ax * bz, nz = ax * by - ay * bx;
            var nl = Math.hypot(nx, ny, nz) || 1;
            return { f: f, z: (p0[2] + p1[2] + p2[2]) / 3, nz: nz / nl, dot: (nx / nl) * lx + (ny / nl) * ly + (nz / nl) * lz };
        }).filter(function (x) { return x.nz > -0.15; }).sort(function (a, b) { return a.z - b.z; });
        function proj(v: number[]): number[] { var p = 4.2 / (4.2 - v[2]); return [cx + v[0] * s * p, cy + v[1] * s * p]; }
        for (var d = 0; d < list.length; d++) {
            var item = list[d], lit = Math.max(0.08, Math.min(1, item.dot * 0.62 + 0.42));
            var val = Math.round(48 + lit * 168);
            c.fillStyle = 'rgb(' + val + ',' + val + ',' + val + ')';
            c.strokeStyle = dark ? 'rgba(220,234,255,0.28)' : 'rgba(255,255,255,0.45)';
            c.lineWidth = Math.max(0.8, s * 0.012);
            var q0 = proj(tv[item.f[0]]), q1 = proj(tv[item.f[1]]), q2 = proj(tv[item.f[2]]);
            c.beginPath(); c.moveTo(q0[0], q0[1]); c.lineTo(q1[0], q1[1]); c.lineTo(q2[0], q2[1]); c.closePath(); c.fill(); c.stroke();
        }
    }

    // 2) 等高线地形
    function drawContour(c: CanvasRenderingContext2D, w: number, h: number, t: number, dark: boolean): void {
        var step = 6, cw = Math.ceil(w / step), ch = Math.ceil(h / step);
        var img = c.createImageData(w, h), buf = img.data;
        for (var sy = 0; sy < ch; sy++) {
            var v = sy / ch;
            for (var sx = 0; sx < cw; sx++) {
                var u = sx / cw;
                var elev = (Math.sin(u * 4.2 + t * 0.35 + Math.cos(v * 3.4 - t * 0.25)) * 0.45 + Math.cos(u * 2.8 - v * 4.6 + t * 0.22) * 0.35 + Math.sin((u + v) * 5.2 - t * 0.3) * 0.2 + 1) * 0.5;
                var band = (elev * 6.5) % 1, line = Math.exp(-Math.pow((band - 0.5) * 14, 2));
                var lum = dark ? Math.min(1, 0.14 + elev * 0.42 + line * 0.48) : Math.max(0, 0.92 - elev * 0.46 - line * 0.34);
                var g = Math.round(lum * 255);
                for (var oy = 0; oy < step && sy * step + oy < h; oy++) {
                    for (var ox = 0; ox < step && sx * step + ox < w; ox++) {
                        var idx = ((sy * step + oy) * w + (sx * step + ox)) * 4;
                        buf[idx] = g; buf[idx + 1] = g; buf[idx + 2] = g; buf[idx + 3] = 255;
                    }
                }
            }
        }
        c.putImageData(img, 0, 0);
    }

    // 3) 悬浮区块
    function drawBlocks(c: CanvasRenderingContext2D, w: number, h: number, t: number, dark: boolean): void {
        var unit = Math.min(w, h), cx = w * 0.5, cy = h * 0.45, sweep = ((t * 0.32) % 1.8) - 0.4;
        c.strokeStyle = dark ? 'rgba(255,255,255,0.08)' : 'rgba(20,24,30,0.08)'; c.lineWidth = 1;
        var gs = Math.max(18, Math.round(unit * 0.085));
        for (var gx = 0; gx < w; gx += gs) { c.beginPath(); c.moveTo(gx, 0); c.lineTo(gx, h); c.stroke(); }
        for (var gy = 0; gy < h; gy += gs) { c.beginPath(); c.moveTo(0, gy); c.lineTo(w, gy); c.stroke(); }
        var cards = [
            { x: -0.34, y: -0.30, bw: 0.68, bh: 0.11, p: 0.0, tone: 0.34 },
            { x: -0.34, y: -0.15, bw: 0.21, bh: 0.38, p: 0.8, tone: 0.52 },
            { x: -0.09, y: -0.15, bw: 0.43, bh: 0.21, p: 1.6, tone: 0.26 },
            { x: -0.09, y:  0.10, bw: 0.20, bh: 0.13, p: 2.3, tone: 0.44 },
            { x:  0.14, y:  0.10, bw: 0.20, bh: 0.13, p: 3.0, tone: 0.60 },
            { x: -0.34, y:  0.27, bw: 0.68, bh: 0.08, p: 3.8, tone: 0.42 }
        ];
        for (var i = 0; i < cards.length; i++) {
            var card = cards[i], dy = Math.sin(t * 1.15 + card.p) * (unit * 0.018);
            var rx = cx + card.x * unit, ry = cy + card.y * unit + dy, rw = card.bw * unit, rh = card.bh * unit, r = Math.max(5, unit * 0.025);
            c.fillStyle = dark ? 'rgba(0,0,0,0.42)' : 'rgba(20,24,30,0.12)';
            c.beginPath(); c.roundRect(rx + 4, ry + 7, rw, rh, r); c.fill();
            var flash = Math.exp(-Math.pow(((card.x + card.bw * 0.5 + 0.5) - sweep) * 4.5, 2)) * 0.28;
            var g = dark ? Math.round(Math.min(255, card.tone * 180 + flash * 170)) : Math.round(Math.max(24, (1 - card.tone) * 195 + flash * 50));
            c.fillStyle = 'rgb(' + g + ',' + g + ',' + g + ')';
            c.strokeStyle = dark ? 'rgba(235,245,255,0.22)' : 'rgba(30,36,42,0.18)'; c.lineWidth = 1.2;
            c.beginPath(); c.roundRect(rx, ry, rw, rh, r); c.fill(); c.stroke();
            c.fillStyle = dark ? 'rgba(255,255,255,0.28)' : 'rgba(255,255,255,0.42)';
            c.fillRect(rx + rw * 0.1, ry + rh * 0.36, rw * 0.48, Math.max(2, rh * 0.12));
        }
    }

    // 4) 折纸飞翼
    function drawWings(c: CanvasRenderingContext2D, w: number, h: number, t: number, dark: boolean): void {
        var camPitch = 0.78, tF = wingAngleAt(t), tH = wingAngleAt(t - 0.085);
        var cx = w * 0.5, cy = h * (0.43 + Math.sin(tF) * 0.05), s = Math.min(w, h) * 0.34;
        c.save(); c.translate(w * 0.5, h * 0.61); c.scale((0.42 + 0.58 * Math.cos(tF)) * 1.05, 0.42);
        var sg = c.createRadialGradient(0, 0, s * 0.06, 0, 0, s * 1.1);
        sg.addColorStop(0, dark ? 'rgba(0,0,0,0.44)' : 'rgba(40,46,38,0.16)'); sg.addColorStop(1, 'rgba(0,0,0,0)');
        c.fillStyle = sg; c.beginPath(); c.arc(0, 0, s * 1.1, 0, Math.PI * 2); c.fill(); c.restore();
        var fA = [[0.03, -0.10], [0.46, -0.84], [1.18, -0.52], [0.58, -0.10]];
        var fB = [[0.03, -0.10], [0.58, -0.10], [1.18, -0.52], [0.76, 0.16], [0.03, 0.06]];
        var hA = [[0.03, 0.06], [0.80, 0.24], [0.54, 0.90], [0.34, 1.08], [0.12, 0.62]];
        var boost = 0.86 + 0.14 * Math.cos(tF);
        c.save(); c.translate(cx, cy);
        [-1, 1].forEach(function (side) {
            c.strokeStyle = dark ? 'rgba(235,245,255,0.4)' : 'rgba(255,255,255,0.55)'; c.lineWidth = Math.max(0.8, s * 0.015);
            tracePoly(c, hA, side, tH, s, camPitch); var hv = Math.round((dark ? 138 : 126) * boost); c.fillStyle = 'rgb(' + hv + ',' + hv + ',' + hv + ')'; c.fill(); c.stroke();
            tracePoly(c, fA, side, tF, s, camPitch); var av = Math.round((dark ? 208 : 78) * boost);  c.fillStyle = 'rgb(' + av + ',' + av + ',' + av + ')'; c.fill(); c.stroke();
            tracePoly(c, fB, side, tF, s, camPitch); var bv = Math.round((dark ? 162 : 150) * boost); c.fillStyle = 'rgb(' + bv + ',' + bv + ',' + bv + ')'; c.fill(); c.stroke();
        });
        var cosP = Math.cos(camPitch);
        c.fillStyle = dark ? 'rgb(230,238,248)' : 'rgb(44,48,40)'; c.strokeStyle = c.fillStyle; c.lineWidth = Math.max(1, s * 0.018);
        c.beginPath(); c.ellipse(0, s * 0.08 * cosP, s * 0.044, s * 0.34 * cosP, 0, 0, Math.PI * 2); c.fill();
        c.beginPath(); c.moveTo(-s * 0.02, -s * 0.22 * cosP); c.lineTo(-s * 0.20, -s * 0.56 * cosP); c.moveTo(s * 0.02, -s * 0.22 * cosP); c.lineTo(s * 0.20, -s * 0.56 * cosP); c.stroke();
        c.restore();
    }

    function mountOne(root: HTMLElement, signal?: AbortSignal): void {
        var canvas = root.querySelector<HTMLCanvasElement>('.login-visual-canvas');
        if (!canvas) return;
        var ctx = canvas.getContext('2d');
        if (!ctx) return;

        var baseCanvas = document.createElement('canvas');
        var bctx = baseCanvas.getContext('2d');
        var sampleCanvas = document.createElement('canvas');
        var sctx = sampleCanvas.getContext('2d', { willReadFrequently: true });
        if (!bctx || !sctx) return;

        const motion = matchMedia('(prefers-reduced-motion: reduce)');
        let visible = false;
        let theme = readThemePalette();
        var width = 0, height = 0, time = 0.45, lastTs = 0, rafId = 0;

        function draw(): void {
            if (!width || !height) return;
            var preset = root.dataset.defaultPreset || 'orbit';
            var isAscii = (root.dataset.defaultStyle || 'dither') === 'ascii';

            var pal = theme.pal, dark = theme.dark;

            if (baseCanvas.width !== width || baseCanvas.height !== height) {
                baseCanvas.width = width;
                baseCanvas.height = height;
            }
            var bg = bctx!.createLinearGradient(0, 0, width, height);
            bg.addColorStop(0, pal.bgA);
            bg.addColorStop(1, pal.bgB);
            bctx!.fillStyle = bg;
            bctx!.fillRect(0, 0, width, height);

            if (preset === 'contour') drawContour(bctx!, width, height, time, dark);
            else if (preset === 'blocks') drawBlocks(bctx!, width, height, time, dark);
            else if (preset === 'wings') drawWings(bctx!, width, height, time, dark);
            else if (preset === 'prism') drawPrism(bctx!, width, height, time, dark);
            else drawOrbit(bctx!, width, height, time, dark);

            ctx!.clearRect(0, 0, width, height);
            ctx!.drawImage(baseCanvas, 0, 0, width, height);

            var cell = isAscii ? 10 : 5;
            var stepX = isAscii ? Math.max(5, Math.round(cell * 0.78)) : cell;
            var stepY = cell;
            var cols = Math.max(8, Math.ceil(width / stepX));
            var rows = Math.max(8, Math.ceil(height / stepY));
            if (sampleCanvas.width !== cols || sampleCanvas.height !== rows) {
                sampleCanvas.width = cols;
                sampleCanvas.height = rows;
            }
            sctx!.drawImage(baseCanvas, 0, 0, cols, rows);
            var data = sctx!.getImageData(0, 0, cols, rows).data;

            ctx!.save();
            ctx!.fillStyle = pal.paper;
            ctx!.fillRect(0, 0, width, height);

            if (isAscii) {
                ctx!.font = '600 ' + Math.max(6, Math.round(stepY * 0.94)) + 'px ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace';
                ctx!.textAlign = 'center';
                ctx!.textBaseline = 'middle';
                var maxIdx = ASCII_RAMP.length - 1;
                var buckets: (string | number)[][] = [[], [], []];
                for (var y = 0; y < rows; y++) {
                    var cy = y * stepY + stepY * 0.5;
                    for (var x = 0; x < cols; x++) {
                        var k = (y * cols + x) * 4;
                        var lum = (0.299 * data[k] + 0.587 * data[k + 1] + 0.114 * data[k + 2]) / 255;
                        var d = Math.max(0, Math.min(1, ((dark ? lum : 1 - lum) - 0.14) * 1.65));
                        if (d < 0.08) continue;
                        var ch = ASCII_RAMP[Math.min(maxIdx, Math.max(1, Math.round(d * maxIdx)))];
                        buckets[d > 0.66 ? 0 : d > 0.34 ? 1 : 2].push(ch, x * stepX + stepX * 0.5, cy);
                    }
                }
                var shades = [pal.dark, pal.ink, pal.light];
                for (var b = 0; b < 3; b++) {
                    var arr = buckets[b];
                    if (!arr.length) continue;
                    ctx!.fillStyle = rgbStr(shades[b]);
                    for (var i = 0; i < arr.length; i += 3) {
                        ctx!.fillText(arr[i] as string, arr[i + 1] as number, arr[i + 2] as number);
                    }
                }
            } else {
                var darkPath = new Path2D(), midPath = new Path2D();
                for (var dy = 0; dy < rows; dy++) {
                    var my = dy & 3, py = dy * stepY;
                    for (var dx = 0; dx < cols; dx++) {
                        var dk = (dy * cols + dx) * 4;
                        var dlum = (0.299 * data[dk] + 0.587 * data[dk + 1] + 0.114 * data[dk + 2]) / 255;
                        var st = dark ? Math.max(0, Math.min(1, (dlum - 0.08) * 1.5)) : Math.max(0, Math.min(1, (0.90 - dlum) * 1.55));
                        if (st < 0.05) continue;
                        var th = BAYER4[my][dx & 3];
                        if (st > th + 0.24) darkPath.rect(dx * stepX, py, stepX, stepY);
                        else if (st > th - 0.04) midPath.rect(dx * stepX, py, stepX, stepY);
                    }
                }
                ctx!.fillStyle = rgbStr(pal.light); ctx!.fill(midPath);
                ctx!.fillStyle = rgbStr(pal.ink); ctx!.fill(darkPath);
            }
            ctx!.restore();
        }

        function loop(ts: number): void {
            rafId = 0;
            if (!visible || motion.matches || document.hidden || !root.isConnected) return;
            const dt = lastTs ? Math.min(0.05, (ts - lastTs) / 1000) : 0.016;
            lastTs = ts;
            time += dt * 0.55;
            draw();
            rafId = requestAnimationFrame(loop);
        }

        function refresh(): void {
            cancelAnimationFrame(rafId);
            rafId = lastTs = 0;
            if (!visible || document.hidden || !root.isConnected) return;
            const rect = canvas!.parentElement!.getBoundingClientRect();
            if (!rect.width || !rect.height) return;
            const dpr = Math.min(window.devicePixelRatio || 1, 2);
            width = Math.max(120, Math.floor(rect.width));
            height = Math.max(100, Math.floor(rect.height));
            if (canvas!.width !== Math.floor(width * dpr)) canvas!.width = Math.floor(width * dpr);
            if (canvas!.height !== Math.floor(height * dpr)) canvas!.height = Math.floor(height * dpr);
            ctx!.setTransform(dpr, 0, 0, dpr, 0, 0);
            theme = readThemePalette();
            if (motion.matches) draw();
            else rafId = requestAnimationFrame(loop);
        }

        const viewport = new IntersectionObserver(entries => {
            visible = entries[entries.length - 1].isIntersecting;
            refresh();
        });
        viewport.observe(canvas);
        const size = new ResizeObserver(refresh);
        size.observe(canvas.parentElement!);
        const changes = new MutationObserver(refresh);
        changes.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'data-ui-palette', 'style'] });
        changes.observe(root, { attributes: true, attributeFilter: ['data-default-preset', 'data-default-style'] });
        document.addEventListener('visibilitychange', refresh, { signal });
        window.addEventListener('wb:theme-change', refresh, { signal });
        motion.addEventListener('change', refresh, { signal });
        signal?.addEventListener('abort', () => {
            visible = false;
            cancelAnimationFrame(rafId);
            viewport.disconnect();
            size.disconnect();
            changes.disconnect();
        }, { once: true });
    }

    // 登录页只有首屏主题脚本，设置页由后台控件生命周期管理。
    const ui = window.WBUI as WBUIRuntime | undefined;
    if (ui?.registerControl) ui.registerControl('[data-login-visual]', 'LoginVisual', mountOne);
    else document.querySelectorAll<HTMLElement>('[data-login-visual]').forEach(root => mountOne(root));
})();
