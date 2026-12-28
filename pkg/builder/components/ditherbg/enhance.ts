// ditherbg 交互增强：4 种预设动态意象（切面棱柱 / 等高线地形 / 悬浮区块 / 折纸飞翼），
// 实时经过 Bayer 4×4 抖色或 ASCII 字符画管线渲染。以经典全局函数形式产出（禁止 export）。
function initDitherbg(): void {
    var roots = document.querySelectorAll<HTMLElement>('[data-ditherbg]');
    if (!roots.length) return;

    var BAYER4: number[][] = [
        [0, 8, 2, 10],
        [12, 4, 14, 6],
        [3, 11, 1, 9],
        [15, 7, 13, 5]
    ].map(function (row) {
        return row.map(function (v) { return (v + 0.5) / 16; });
    });

    var ASCII_RAMP = ' .:-=+*#%@';

    interface TonePalette {
        bgA: string;
        bgB: string;
        ink: number[];
        mid: number[];
        dark: number[];
        light: number[];
        paper: string;
        baseHi: string;
        baseLo: string;
        baseDark: string;
    }

    var TONES: Record<string, TonePalette> = {
        olive: {
            bgA: '#f2f1eb', bgB: '#e3e2da',
            ink: [82, 108, 56], mid: [122, 142, 98], dark: [42, 56, 28], light: [192, 206, 174],
            paper: 'rgba(238,237,231,0.48)', baseHi: '#b7bab0', baseLo: '#777c6f', baseDark: '#363b30'
        },
        cobalt: {
            bgA: '#eef2f7', bgB: '#dde5ef',
            ink: [46, 104, 178], mid: [96, 140, 198], dark: [24, 52, 96], light: [184, 210, 238],
            paper: 'rgba(235,240,247,0.48)', baseHi: '#b2c0d2', baseLo: '#657c9b', baseDark: '#263854'
        },
        amber: {
            bgA: '#f6f0e6', bgB: '#e9dfd0',
            ink: [192, 110, 48], mid: [212, 146, 92], dark: [108, 56, 18], light: [238, 204, 168],
            paper: 'rgba(244,237,226,0.48)', baseHi: '#cbbda8', baseLo: '#8c7459', baseDark: '#4a321c'
        },
        mono: {
            bgA: '#f4f4f5', bgB: '#e4e4e7',
            ink: [42, 42, 46], mid: [98, 98, 106], dark: [18, 18, 20], light: [198, 198, 204],
            paper: 'rgba(242,242,244,0.48)', baseHi: '#bcbcc4', baseLo: '#71717a', baseDark: '#27272a'
        },
        dark: {
            bgA: '#131518', bgB: '#0c0e11',
            ink: [148, 184, 236], mid: [82, 108, 148], dark: [224, 236, 255], light: [52, 68, 92],
            paper: 'rgba(18,20,24,0.42)', baseHi: '#424954', baseLo: '#22262e', baseDark: '#0d0f13'
        }
    };

    function resolvePalette(tone: string): TonePalette {
        if (tone === 'auto') {
            var isDark = document.documentElement.getAttribute('data-theme') === 'dark';
            return isDark ? TONES.dark : TONES.mono;
        }
        return TONES[tone] || TONES.olive;
    }

    function isDarkTone(tone: string): boolean {
        return tone === 'auto' && document.documentElement.getAttribute('data-theme') === 'dark';
    }

    // 3D 铰链投影（折纸飞翼专用：绕脊柱轴对称开合，避免旋转错觉）
    function projectWingPt(wx: number, wy: number, side: number, theta: number, s: number, camPitch: number): number[] {
        var x3 = side * wx * s * Math.cos(theta);
        var z3 = wx * s * Math.sin(theta);
        var y3 = wy * s;
        var cosP = Math.cos(camPitch);
        var sinP = Math.sin(camPitch);
        var screenY = y3 * cosP - z3 * sinP;
        var depth = y3 * sinP + z3 * cosP;
        var camD = s * 5.0;
        var persp = camD / Math.max(s * 1.4, camD - depth * 0.8);
        return [x3 * persp, screenY * persp];
    }

    function tracePoly(c: CanvasRenderingContext2D, pts: number[][], side: number, theta: number, s: number, camPitch: number): void {
        c.beginPath();
        for (var i = 0; i < pts.length; i++) {
            var p = projectWingPt(pts[i][0], pts[i][1], side, theta, s, camPitch);
            if (i === 0) c.moveTo(p[0], p[1]);
            else c.lineTo(p[0], p[1]);
        }
        c.closePath();
    }

    function wingAngleAt(t: number): number {
        var cyc = (t * 0.78) % 1;
        var wave = 0.5 - 0.5 * Math.cos(cyc * Math.PI * 2);
        return -0.28 + Math.pow(wave, 1.2) * 1.54;
    }

    // 0) 回旋轨道 + 3D 莫比乌斯环（呼应 go_wp 双虚线轨道核心徽标）
    function drawOrbitScene(c: CanvasRenderingContext2D, w: number, h: number, t: number, dark: boolean): void {
        var s = Math.min(w, h) * 0.38;
        var cx = w * 0.5;
        var cy = h * 0.47;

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
            c.strokeStyle = dark
                ? 'rgba(218,232,252,' + alpha.toFixed(2) + ')'
                : 'rgba(34,42,30,' + alpha.toFixed(2) + ')';
            c.lineWidth = lw;
            c.lineCap = 'round';
            for (var i = 0; i < segs; i++) {
                var a0 = rot + i * span;
                c.beginPath();
                c.arc(0, 0, rx, a0, a0 + arcLen);
                c.stroke();
            }
            if (tracer) {
                var tx = Math.cos(rot) * rx;
                var ty = Math.sin(rot) * rx;
                c.fillStyle = dark ? 'rgba(240,248,255,0.92)' : 'rgba(28,36,24,0.88)';
                c.beginPath();
                c.arc(tx, ty, Math.max(2.6, lw * 1.45), 0, Math.PI * 2);
                c.fill();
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
            var shade = dark
                ? Math.round(52 + qd.lit * 138 + depthTone * 54)
                : Math.round(42 + (1 - qd.lit) * 96 + depthTone * 82);
            shade = Math.max(18, Math.min(246, shade));
            c.fillStyle = 'rgb(' + shade + ',' + shade + ',' + shade + ')';
            c.strokeStyle = dark
                ? 'rgba(230,242,255,' + (0.14 + depthTone * 0.22).toFixed(2) + ')'
                : 'rgba(255,255,255,' + (0.28 + depthTone * 0.28).toFixed(2) + ')';
            c.lineWidth = Math.max(0.6, s * 0.008);
            var q0 = proj(qd.pts[0]), q1 = proj(qd.pts[1]), q2 = proj(qd.pts[2]), q3 = proj(qd.pts[3]);
            c.beginPath();
            c.moveTo(q0[0], q0[1]); c.lineTo(q1[0], q1[1]); c.lineTo(q2[0], q2[1]); c.lineTo(q3[0], q3[1]);
            c.closePath(); c.fill(); c.stroke();
        }

        drawArcRing(s * 0.27, s * 0.27, 0, -t * 0.52, 2, 0.28, Math.max(1.8, s * 0.022), 0.72, false);
        var coreR = Math.max(4, s * 0.075 * (1 + Math.sin(t * 1.45) * 0.09));
        c.fillStyle = dark ? 'rgb(232,242,255)' : 'rgb(36,44,32)';
        c.beginPath(); c.arc(cx, cy, coreR, 0, Math.PI * 2); c.fill();
    }

    // 1) 切面棱柱（Kilnea：窑炉/建筑晶体多面体）
    function drawPrismScene(c: CanvasRenderingContext2D, w: number, h: number, t: number, pal: TonePalette, dark: boolean): void {
        var s = Math.min(w, h) * 0.34;
        var cx = w * 0.5;
        var cy = h * 0.48 + Math.sin(t * 0.85) * (s * 0.05);

        // 底座柔影
        var sg = c.createRadialGradient(cx, h * 0.78, s * 0.06, cx, h * 0.78, s * 0.9);
        sg.addColorStop(0, dark ? 'rgba(0,0,0,0.45)' : 'rgba(20,24,30,0.16)');
        sg.addColorStop(1, 'rgba(0,0,0,0)');
        c.save();
        c.translate(cx, h * 0.78);
        c.scale(1.1, 0.32);
        c.translate(-cx, -h * 0.78);
        c.fillStyle = sg;
        c.beginPath();
        c.arc(cx, h * 0.78, s * 0.9, 0, Math.PI * 2);
        c.fill();
        c.restore();

        // 八面棱柱顶点（上顶、下底、中腰 6 边形）
        var rotY = t * 0.42;
        var rotX = 0.38;
        var verts: number[][] = [];
        verts.push([0, -1.25, 0]);
        for (var i = 0; i < 6; i++) {
            var a = (i / 6) * Math.PI * 2;
            verts.push([Math.cos(a) * 0.78, -0.18, Math.sin(a) * 0.78]);
        }
        for (var j = 0; j < 6; j++) {
            var a2 = (j / 6) * Math.PI * 2 + Math.PI / 6;
            verts.push([Math.cos(a2) * 0.62, 0.62, Math.sin(a2) * 0.62]);
        }
        verts.push([0, 1.18, 0]);

        function xform(v: number[]): number[] {
            var x1 = v[0] * Math.cos(rotY) - v[2] * Math.sin(rotY);
            var z1 = v[0] * Math.sin(rotY) + v[2] * Math.cos(rotY);
            var y2 = v[1] * Math.cos(rotX) - z1 * Math.sin(rotX);
            var z2 = v[1] * Math.sin(rotX) + z1 * Math.cos(rotX);
            return [x1, y2, z2];
        }

        var tv = verts.map(xform);
        var faces: number[][] = [];
        for (var k = 0; k < 6; k++) {
            var kn = (k + 1) % 6;
            faces.push([0, 1 + k, 1 + kn]);
            faces.push([1 + k, 7 + k, 1 + kn]);
            faces.push([1 + kn, 7 + k, 7 + kn]);
            faces.push([13, 7 + kn, 7 + k]);
        }

        // 光源方向
        var lx = 0.45, ly = -0.58, lz = 0.68;
        var llen = Math.hypot(lx, ly, lz);
        lx /= llen; ly /= llen; lz /= llen;

        var drawList = faces.map(function (f) {
            var p0 = tv[f[0]], p1 = tv[f[1]], p2 = tv[f[2]];
            var ax = p1[0] - p0[0], ay = p1[1] - p0[1], az = p1[2] - p0[2];
            var bx = p2[0] - p0[0], by = p2[1] - p0[1], bz = p2[2] - p0[2];
            var nx = ay * bz - az * by;
            var ny = az * bx - ax * bz;
            var nz = ax * by - ay * bx;
            var nlen = Math.hypot(nx, ny, nz) || 1;
            nx /= nlen; ny /= nlen; nz /= nlen;
            return {
                f: f,
                z: (p0[2] + p1[2] + p2[2]) / 3,
                nz: nz,
                dot: nx * lx + ny * ly + nz * lz
            };
        }).filter(function (item) { return item.nz > -0.15; });

        drawList.sort(function (a, b) { return a.z - b.z; });

        function proj(v: number[]): number[] {
            var p = 4.2 / (4.2 - v[2]);
            return [cx + v[0] * s * p, cy + v[1] * s * p];
        }

        for (var d = 0; d < drawList.length; d++) {
            var item = drawList[d];
            var lit = Math.max(0.08, Math.min(1, item.dot * 0.62 + 0.42));
            var toneVal = dark ? Math.round(48 + lit * 168) : Math.round(52 + lit * 164);
            c.fillStyle = 'rgb(' + toneVal + ',' + toneVal + ',' + toneVal + ')';
            c.strokeStyle = dark ? 'rgba(220,234,255,0.28)' : 'rgba(255,255,255,0.45)';
            c.lineWidth = Math.max(0.8, s * 0.012);
            c.beginPath();
            var q0 = proj(tv[item.f[0]]), q1 = proj(tv[item.f[1]]), q2 = proj(tv[item.f[2]]);
            c.moveTo(q0[0], q0[1]);
            c.lineTo(q1[0], q1[1]);
            c.lineTo(q2[0], q2[1]);
            c.closePath();
            c.fill();
            c.stroke();
        }
    }

    // 2) 等高线地形（最耐看的静谧建筑感纹理）
    function drawContourScene(c: CanvasRenderingContext2D, w: number, h: number, t: number, dark: boolean): void {
        var step = 6;
        var cw = Math.ceil(w / step);
        var ch = Math.ceil(h / step);
        var img = c.createImageData(w, h);
        var buf = img.data;
        for (var sy = 0; sy < ch; sy++) {
            var v = sy / ch;
            for (var sx = 0; sx < cw; sx++) {
                var u = sx / cw;
                var h1 = Math.sin(u * 4.2 + t * 0.35 + Math.cos(v * 3.4 - t * 0.25)) * 0.45;
                var h2 = Math.cos(u * 2.8 - v * 4.6 + t * 0.22) * 0.35;
                var h3 = Math.sin((u + v) * 5.2 - t * 0.3) * 0.2;
                var elev = (h1 + h2 + h3 + 1.0) * 0.5;
                // 等高线亮带 + 平滑高度底色
                var band = (elev * 6.5) % 1;
                var line = Math.exp(-Math.pow((band - 0.5) * 14, 2));
                var lum = dark
                    ? Math.min(1, 0.14 + elev * 0.42 + line * 0.48)
                    : Math.max(0, 0.92 - elev * 0.46 - line * 0.34);
                var g = Math.round(lum * 255);
                for (var oy = 0; oy < step && sy * step + oy < h; oy++) {
                    for (var ox = 0; ox < step && sx * step + ox < w; ox++) {
                        var idx = ((sy * step + oy) * w + (sx * step + ox)) * 4;
                        buf[idx] = g;
                        buf[idx + 1] = g;
                        buf[idx + 2] = g;
                        buf[idx + 3] = 255;
                    }
                }
            }
        }
        c.putImageData(img, 0, 0);
    }

    // 3) 悬浮页面区块（呼应 go_wp 可视化编排与静态发布）
    function drawBlocksScene(c: CanvasRenderingContext2D, w: number, h: number, t: number, dark: boolean): void {
        var unit = Math.min(w, h);
        var cx = w * 0.5;
        var cy = h * 0.48;
        var sweep = ((t * 0.32) % 1.8) - 0.4;

        var cards = [
            { x: -0.34, y: -0.30, bw: 0.68, bh: 0.11, phase: 0.0, tone: 0.34 },
            { x: -0.34, y: -0.15, bw: 0.21, bh: 0.38, phase: 0.8, tone: 0.52 },
            { x: -0.09, y: -0.15, bw: 0.43, bh: 0.21, phase: 1.6, tone: 0.26 },
            { x: -0.09, y:  0.10, bw: 0.20, bh: 0.13, phase: 2.3, tone: 0.44 },
            { x:  0.14, y:  0.10, bw: 0.20, bh: 0.13, phase: 3.0, tone: 0.60 },
            { x: -0.34, y:  0.27, bw: 0.68, bh: 0.08, phase: 3.8, tone: 0.42 }
        ];

        // 微妙底网格
        c.strokeStyle = dark ? 'rgba(255,255,255,0.08)' : 'rgba(20,24,30,0.08)';
        c.lineWidth = 1;
        var gridStep = Math.max(18, Math.round(unit * 0.085));
        for (var gx = 0; gx < w; gx += gridStep) {
            c.beginPath(); c.moveTo(gx, 0); c.lineTo(gx, h); c.stroke();
        }
        for (var gy = 0; gy < h; gy += gridStep) {
            c.beginPath(); c.moveTo(0, gy); c.lineTo(w, gy); c.stroke();
        }

        for (var i = 0; i < cards.length; i++) {
            var card = cards[i];
            var dy = Math.sin(t * 1.15 + card.phase) * (unit * 0.018);
            var rx = cx + card.x * unit;
            var ry = cy + card.y * unit + dy;
            var rw = card.bw * unit;
            var rh = card.bh * unit;
            var r = Math.max(6, unit * 0.025);

            // 投影
            c.fillStyle = dark ? 'rgba(0,0,0,0.42)' : 'rgba(20,24,30,0.12)';
            c.beginPath();
            c.roundRect(rx + 4, ry + 7, rw, rh, r);
            c.fill();

            // 卡片主体（扫光经过时微微提亮）
            var centerNorm = (card.x + card.bw * 0.5 + 0.5);
            var flash = Math.exp(-Math.pow((centerNorm - sweep) * 4.5, 2)) * 0.28;
            var g = dark
                ? Math.round(Math.min(255, (card.tone * 180 + flash * 170)))
                : Math.round(Math.max(24, (1 - card.tone) * 195 + flash * 50));

            c.fillStyle = 'rgb(' + g + ',' + g + ',' + g + ')';
            c.strokeStyle = dark ? 'rgba(235,245,255,0.22)' : 'rgba(30,36,42,0.18)';
            c.lineWidth = 1.2;
            c.beginPath();
            c.roundRect(rx, ry, rw, rh, r);
            c.fill();
            c.stroke();

            // 内部骨架线条
            c.fillStyle = dark ? 'rgba(255,255,255,0.28)' : 'rgba(255,255,255,0.42)';
            c.fillRect(rx + rw * 0.1, ry + rh * 0.36, rw * 0.48, Math.max(2, rh * 0.12));
        }
    }

    // 4) 折纸飞翼（极简几何蝴蝶，真实 3D 铰链对称拍翅）
    function drawWingsScene(c: CanvasRenderingContext2D, w: number, h: number, t: number, dark: boolean): void {
        var camPitch = 0.78;
        var thetaFore = wingAngleAt(t);
        var thetaHind = wingAngleAt(t - 0.085);
        var bob = Math.sin(thetaFore) * 0.05;
        var cx = w * 0.5;
        var cy = h * (0.45 + bob);
        var s = Math.min(w, h) * 0.34;

        // 地面投影随翅展缩放
        var shadowSpread = 0.42 + 0.58 * Math.cos(thetaFore);
        c.save();
        c.translate(w * 0.5, h * 0.62);
        c.scale(shadowSpread * 1.05, 0.42);
        var sg = c.createRadialGradient(0, 0, s * 0.06, 0, 0, s * 1.1);
        sg.addColorStop(0, dark ? 'rgba(0,0,0,0.44)' : 'rgba(40,46,38,0.16)');
        sg.addColorStop(1, 'rgba(0,0,0,0)');
        c.fillStyle = sg;
        c.beginPath();
        c.arc(0, 0, s * 1.1, 0, Math.PI * 2);
        c.fill();
        c.restore();

        var foreFacetA = [[0.03, -0.10], [0.46, -0.84], [1.18, -0.52], [0.58, -0.10]];
        var foreFacetB = [[0.03, -0.10], [0.58, -0.10], [1.18, -0.52], [0.76, 0.16], [0.03, 0.06]];
        var hindFacetA = [[0.03, 0.06], [0.80, 0.24], [0.54, 0.90], [0.34, 1.08], [0.12, 0.62]];

        var openBoost = 0.86 + 0.14 * Math.cos(thetaFore);

        function paintSide(side: number): void {
            // 后翅
            tracePoly(c, hindFacetA, side, thetaHind, s, camPitch);
            var hVal = dark ? Math.round(138 * openBoost) : Math.round(126 * openBoost);
            c.fillStyle = 'rgb(' + hVal + ',' + hVal + ',' + hVal + ')';
            c.fill();
            c.strokeStyle = dark ? 'rgba(235,245,255,0.4)' : 'rgba(255,255,255,0.55)';
            c.lineWidth = Math.max(0.8, s * 0.015);
            c.stroke();

            // 前翅上切面
            tracePoly(c, foreFacetA, side, thetaFore, s, camPitch);
            var aVal = dark ? Math.round(208 * openBoost) : Math.round(78 * openBoost);
            c.fillStyle = 'rgb(' + aVal + ',' + aVal + ',' + aVal + ')';
            c.fill();
            c.stroke();

            // 前翅下切面
            tracePoly(c, foreFacetB, side, thetaFore, s, camPitch);
            var bVal = dark ? Math.round(162 * openBoost) : Math.round(150 * openBoost);
            c.fillStyle = 'rgb(' + bVal + ',' + bVal + ',' + bVal + ')';
            c.fill();
            c.stroke();
        }

        c.save();
        c.translate(cx, cy);
        paintSide(-1);
        paintSide(1);

        var cosP = Math.cos(camPitch);
        c.fillStyle = dark ? 'rgb(230,238,248)' : 'rgb(44,48,40)';
        c.beginPath();
        c.ellipse(0, s * 0.08 * cosP, s * 0.044, s * 0.34 * cosP, 0, 0, Math.PI * 2);
        c.fill();
        c.beginPath();
        c.moveTo(-s * 0.02, -s * 0.22 * cosP);
        c.lineTo(-s * 0.20, -s * 0.56 * cosP);
        c.moveTo(s * 0.02, -s * 0.22 * cosP);
        c.lineTo(s * 0.20, -s * 0.56 * cosP);
        c.strokeStyle = dark ? 'rgb(230,238,248)' : 'rgb(44,48,40)';
        c.lineWidth = Math.max(1, s * 0.018);
        c.stroke();
        c.restore();
    }

    function mountOne(root: HTMLElement): void {
        if (root.dataset.ditherbgBound === '1') return;
        root.dataset.ditherbgBound = '1';

        var canvas = root.querySelector<HTMLCanvasElement>('.sky-dbg-canvas');
        if (!canvas) return;
        var ctx = canvas.getContext('2d');
        if (!ctx) return;

        var baseCanvas = document.createElement('canvas');
        var bctx = baseCanvas.getContext('2d');
        var sampleCanvas = document.createElement('canvas');
        var sctx = sampleCanvas.getContext('2d', { willReadFrequently: true });
        if (!bctx || !sctx) return;

        var preset = root.dataset.preset || 'prism';
        var curStyle = root.dataset.style || 'dither';
        var tone = root.dataset.tone || 'auto';
        var density = root.dataset.density || 'balanced';
        var speedName = root.dataset.speed || 'calm';

        var speedScale = speedName === 'still' ? 0 : speedName === 'normal' ? 1.0 : 0.55;
        var prefersReduced = !!(skyReducedMotion()?.matches);
        var canAnimate = speedScale > 0 && !prefersReduced;

        var width = 0, height = 0, rafId = 0, inView = true, time = 0.4, lastTs = 0;

        function resize(): void {
            var rect = root.getBoundingClientRect();
            var dpr = Math.min(window.devicePixelRatio || 1, 2);
            width = Math.max(120, Math.floor(rect.width));
            height = Math.max(120, Math.floor(rect.height));
            canvas!.width = Math.floor(width * dpr);
            canvas!.height = Math.floor(height * dpr);
            ctx!.setTransform(dpr, 0, 0, dpr, 0, 0);
            draw();
        }

        function drawStardust(c: CanvasRenderingContext2D, w: number, h: number, t: number): void {
            c.clearRect(0, 0, w, h);
            var cs = getComputedStyle(document.documentElement);
            var colors = [
                cs.getPropertyValue('--sky-c-primary').trim() || '#ff5c8a',
                cs.getPropertyValue('--sky-c-accent').trim() || '#14b5c7',
                cs.getPropertyValue('--sky-c-secondary').trim() || '#ffd05a',
                cs.getPropertyValue('--sky-c-text').trim() || '#1a1333'
            ];
            var count = density === 'fine' ? 42 : density === 'bold' ? 18 : 28;
            for (var i = 0; i < count; i++) {
                var seed = (i + 1) * 9301 + 49297;
                var rx = ((seed * 17) % 1000) / 1000;
                var ry = ((seed * 31) % 1000) / 1000;
                var sp = 0.25 + ((seed * 7) % 100) / 180;
                var x = (rx * w + Math.sin(t * sp + i) * 26 + w) % w;
                var y = (ry * h + t * (12 + sp * 20) + h) % h;
                var sz = 3 + ((seed * 11) % 5);
                var alpha = 0.28 + 0.36 * (0.5 + 0.5 * Math.sin(t * (1.2 + sp) + i * 1.9));
                c.save();
                c.translate(x, y);
                c.rotate(t * 0.5 * (i % 2 === 0 ? 1 : -1) + i);
                c.globalAlpha = alpha;
                c.fillStyle = colors[i % colors.length];
                if (i % 3 === 0) {
                    c.beginPath();
                    c.moveTo(0, -sz * 1.5);
                    c.quadraticCurveTo(0, 0, sz * 1.5, 0);
                    c.quadraticCurveTo(0, 0, 0, sz * 1.5);
                    c.quadraticCurveTo(0, 0, -sz * 1.5, 0);
                    c.quadraticCurveTo(0, 0, 0, -sz * 1.5);
                    c.fill();
                } else if (i % 3 === 1) {
                    c.beginPath();
                    c.arc(0, 0, sz * 0.65, 0, Math.PI * 2);
                    c.fill();
                } else {
                    c.fillRect(-sz * 0.7, -sz * 0.35, sz * 1.4, sz * 0.7);
                }
                c.restore();
            }
        }

        function draw(): void {
            if (!width || !height) return;
            if (preset === 'stardust') {
                drawStardust(ctx!, width, height, time);
                return;
            }
            var pal = resolvePalette(tone);
            var dark = isDarkTone(tone);

            if (baseCanvas.width !== width || baseCanvas.height !== height) {
                baseCanvas.width = width;
                baseCanvas.height = height;
            }

            // 1) 渲染底图
            var bgGrad = bctx!.createLinearGradient(0, 0, width, height);
            bgGrad.addColorStop(0, pal.bgA);
            bgGrad.addColorStop(1, pal.bgB);
            bctx!.fillStyle = bgGrad;
            bctx!.fillRect(0, 0, width, height);

            if (preset === 'contour') {
                drawContourScene(bctx!, width, height, time, dark);
            } else if (preset === 'blocks') {
                drawBlocksScene(bctx!, width, height, time, dark);
            } else if (preset === 'wings') {
                drawWingsScene(bctx!, width, height, time, dark);
            } else if (preset === 'prism') {
                drawPrismScene(bctx!, width, height, time, pal, dark);
            } else {
                drawOrbitScene(bctx!, width, height, time, dark);
            }

            ctx!.clearRect(0, 0, width, height);
            ctx!.drawImage(baseCanvas, 0, 0, width, height);

            // 2) 叠加上层纸感淡罩与参数化 Dither / ASCII
            var isAscii = curStyle === 'ascii';
            var cell = isAscii
                ? (density === 'fine' ? 8 : density === 'bold' ? 14 : 11)
                : (density === 'fine' ? 4 : density === 'bold' ? 8 : 6);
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
                        var val = dark ? lum : (1 - lum);
                        var d = Math.max(0, Math.min(1, (val - 0.14) * 1.65));
                        if (d < 0.08) continue;
                        var ch = ASCII_RAMP[Math.min(maxIdx, Math.max(1, Math.round(d * maxIdx)))];
                        var bi = d > 0.66 ? 0 : d > 0.34 ? 1 : 2;
                        buckets[bi].push(ch, x * stepX + stepX * 0.5, cy);
                    }
                }
                var shades = [pal.dark, pal.ink, pal.light];
                for (var b = 0; b < 3; b++) {
                    var arr = buckets[b];
                    if (!arr.length) continue;
                    var col = shades[b];
                    ctx!.fillStyle = 'rgb(' + col[0] + ',' + col[1] + ',' + col[2] + ')';
                    for (var i = 0; i < arr.length; i += 3) {
                        ctx!.fillText(arr[i] as string, arr[i + 1] as number, arr[i + 2] as number);
                    }
                }
            } else {
                var darkPath = new Path2D();
                var midPath = new Path2D();
                for (var dy = 0; dy < rows; dy++) {
                    var my = dy & 3;
                    var py = dy * stepY;
                    for (var dx = 0; dx < cols; dx++) {
                        var dk = (dy * cols + dx) * 4;
                        var dlum = (0.299 * data[dk] + 0.587 * data[dk + 1] + 0.114 * data[dk + 2]) / 255;
                        var strength = dark
                            ? Math.max(0, Math.min(1, (dlum - 0.08) * 1.5))
                            : Math.max(0, Math.min(1, (0.90 - dlum) * 1.55));
                        if (strength < 0.05) continue;
                        var th = BAYER4[my][dx & 3];
                        if (strength > th + 0.24) {
                            darkPath.rect(dx * stepX, py, stepX, stepY);
                        } else if (strength > th - 0.04) {
                            midPath.rect(dx * stepX, py, stepX, stepY);
                        }
                    }
                }
                ctx!.fillStyle = 'rgb(' + pal.light[0] + ',' + pal.light[1] + ',' + pal.light[2] + ')';
                ctx!.fill(midPath);
                ctx!.fillStyle = 'rgb(' + pal.ink[0] + ',' + pal.ink[1] + ',' + pal.ink[2] + ')';
                ctx!.fill(darkPath);
            }
            ctx!.restore();
        }

        function loop(ts: number): void {
            rafId = 0;
            if (!canAnimate || !inView || document.hidden) return;
            var dt = lastTs ? Math.min(0.05, (ts - lastTs) / 1000) : 0.016;
            lastTs = ts;
            time += dt * speedScale;
            draw();
            rafId = requestAnimationFrame(loop);
        }

        function startLoop(): void {
            if (canAnimate && inView && !document.hidden && !rafId) {
                lastTs = 0;
                rafId = requestAnimationFrame(loop);
            }
        }

        // 可选 Dither / ASCII 轻巧切换胶囊
        var pills = root.querySelectorAll<HTMLButtonElement>('[data-dbg-style]');
        pills.forEach(function (btn) {
            btn.addEventListener('click', function () {
                var next = btn.dataset.dbgStyle || 'dither';
                if (curStyle === next) return;
                curStyle = next;
                root.dataset.style = next;
                pills.forEach(function (p) {
                    var active = p.dataset.dbgStyle === next;
                    p.classList.toggle('is-active', active);
                    p.setAttribute('aria-pressed', active ? 'true' : 'false');
                });
                draw();
            });
        });

        // 视口与主题感知
        if ('IntersectionObserver' in window) {
            var io = new IntersectionObserver(function (entries) {
                inView = entries[0] ? entries[0].isIntersecting : true;
                if (inView) startLoop();
            });
            io.observe(root);
        }
        document.addEventListener('visibilitychange', function () {
            if (!document.hidden) startLoop();
        });
        if ('MutationObserver' in window) {
            var mo = new MutationObserver(function () {
                if (tone === 'auto') draw();
            });
            mo.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
        }
        if ('ResizeObserver' in window) {
            var ro = new ResizeObserver(resize);
            ro.observe(root);
        }

        resize();
        startLoop();
    }

    roots.forEach(mountOne);
}
