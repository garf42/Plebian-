class Component extends DCLogic {
componentDidMount() {
this._bodies = new Map();
this._scroll = {};
this._spawn = {};
this._onGone = {};
this._deltas = [];
this._gust = 0;
this._clock = 0;
this._t0 = performance.now();
this._atBottom = true;
this.initGL();
this.layout({});
if (document.fonts && document.fonts.ready) document.fonts.ready.then(() => { this.fitPill(); this.layout({}); });
if (window.ResizeObserver) {
this._ro = new ResizeObserver(() => { if (!this._inLayout) this.layout({}); });
const root = this.rootRef.current;
if (root) root.querySelectorAll('[data-screen]').forEach((e) => this._ro.observe(e));
[this.mainRef, this.pillRef].forEach((r) => { if (r && r.current) this._ro.observe(r.current); });
}
this._tick = setInterval(() => { this._dirty = true; this.kick(); }, 30000);
this.fitPill();
this.tones();
}
componentDidUpdate(prev) {
if (this._consClear) { this._consClear.forEach((e) => { e.style.transform = ''; e.style.opacity = ''; e.__tone = null; }); this._consClear = null; }
const snap = this._snap;
this._snap = null;
if (prev && prev.cycleDay !== this.props.cycleDay) this._t0 = performance.now();
this.fitPill();
this.layout({ snap: snap });
this.tones();
}
tones() {
const root = this.rootRef && this.rootRef.current;
if (!root) return;
const T = 1000 * this.phys().T;
root.querySelectorAll('[data-tone]').forEach((el) => {
const c = el.getAttribute('data-tone');
if (el.__tone == null || el.__tone === c) { el.__tone = c; return; }
const ov = Array.prototype.find.call(el.children || [], (k) => k.hasAttribute && k.hasAttribute('data-sweep'));
const from = el.__tone;
el.__tone = c;
if (!ov) return;
let b = null;
if (this._bodies) this._bodies.forEach((o) => { if (o.el === el) b = o; });
ov.style.backgroundColor = from;
ov.style.clipPath = 'inset(0 0 0 0)';
this._sweeps = (this._sweeps || []).filter((s) => s.ov !== ov).concat([{ el: el, ov: ov, b: b, t0: performance.now(), T: T }]);
});
if (this._sweeps && this._sweeps.length && !this._swRaf) this._swRaf = requestAnimationFrame((ts) => this.sweepStep(ts));
}
sweepStep(ts) {
this._swRaf = 0;
const live = [];
(this._sweeps || []).forEach((s) => {
const u = Math.min(1, Math.max(0, (ts - s.t0) / s.T)), e = u * u * (3 - 2 * u);
if (u >= 1) { s.ov.style.clipPath = ''; s.ov.style.backgroundColor = ''; if (s.el.getAttribute('data-archive') === '1') this.consume(s.el); }
else { s.ov.style.clipPath = 'inset(0 0 0 ' + (100 * e).toFixed(2) + '%)'; live.push(s); }
const rr = parseFloat(getComputedStyle(s.el).borderTopLeftRadius) || 0;
if (s.b) { s.b.rad = Math.min(rr, s.b.hw, s.b.hh); this.clipShape(s.el, 2 * s.b.lhw, 2 * s.b.hh, s.b.rad); }
else this.clipShape(s.el, s.el.offsetWidth, s.el.offsetHeight, rr);
});
this._sweeps = live;
this.draw(true);
if (live.length) this._swRaf = requestAnimationFrame((t) => this.sweepStep(t));
}
setStyle(el, prop, val) {
const c = el.__st || (el.__st = {}), k = c[prop];
if (k && k.v === val && el.style[prop] === k.n) return;
el.style[prop] = val;
c[prop] = { v: val, n: el.style[prop] };
}
bulgeOf(r) {
// Option A: squares r6 bulge 1.5, bubbles r16 bulge 2.5; a box morphing between them follows the line joining the two
if (r <= 0) return 0;
if (r <= 6) return 1.5 * r / 6;
return Math.min(2.5, 1.5 + (r - 6) * (2.5 - 1.5) / (16 - 6));
}
cushion(w, h, r0, s) {
r0 = Math.max(0, Math.min(r0, Math.min(w, h) / 2 - s - 0.01));
const f = (p) => p[0].toFixed(2) + ' ' + p[1].toFixed(2), r = r0, out = { d: '', req: r };
if (w <= 0 || h <= 0) return out;
if (s < 0.01) {
out.d = r > 0.01 ? 'M ' + f([r, 0]) + ' L ' + f([w - r, 0]) + ' A ' + r + ' ' + r + ' 0 0 1 ' + f([w, r]) + ' L ' + f([w, h - r]) + ' A ' + r + ' ' + r + ' 0 0 1 ' + f([w - r, h]) + ' L ' + f([r, h]) + ' A ' + r + ' ' + r + ' 0 0 1 ' + f([0, h - r]) + ' L ' + f([0, r]) + ' A ' + r + ' ' + r + ' 0 0 1 ' + f([r, 0]) + ' Z' : '';
return out;
}
const Rt = (w * w / 4 + s * s) / (2 * s), Rs = (h * h / 4 + s * s) / (2 * s);
const corner = (sx, sy) => {
const ct = [w / 2, h / 2 + sy * (h / 2 - Rt)], cs = [w / 2 + sx * (w / 2 - Rs), h / 2];
const d1 = Rt - r, d2 = Rs - r, dx = cs[0] - ct[0], dy = cs[1] - ct[1], D = Math.hypot(dx, dy);
const a = (d1 * d1 - d2 * d2 + D * D) / (2 * D), hh = Math.sqrt(Math.max(0, d1 * d1 - a * a));
const mx = ct[0] + a * dx / D, my = ct[1] + a * dy / D;
const c1 = [mx + hh * dy / D, my - hh * dx / D], c2 = [mx - hh * dy / D, my + hh * dx / D];
const c = (sx * c1[0] + sy * c1[1]) > (sx * c2[0] + sy * c2[1]) ? c1 : c2;
return { c: c, pt: [ct[0] + (c[0] - ct[0]) * Rt / d1, ct[1] + (c[1] - ct[1]) * Rt / d1], ps: [cs[0] + (c[0] - cs[0]) * Rs / d2, cs[1] + (c[1] - cs[1]) * Rs / d2] };
};
const tl = corner(-1, -1), tr = corner(1, -1), br = corner(1, 1), bl = corner(-1, 1);
const side = (R, p) => 'A ' + R.toFixed(2) + ' ' + R.toFixed(2) + ' 0 0 1 ' + f(p);
const cr = (p) => (r > 0.01 ? 'A ' + r.toFixed(2) + ' ' + r.toFixed(2) + ' 0 0 1 ' : 'L ') + f(p);
out.d = ['M', f(tl.pt), side(Rt, tr.pt), cr(tr.ps), side(Rs, br.ps), cr(br.pt), side(Rt, bl.pt), cr(bl.ps), side(Rs, tl.ps), cr(tl.pt), 'Z'].join(' ');
// the rounded corner the shader uses for shadows: same 45-degree reach as the cushion's corner
out.req = Math.max(0, (Math.hypot(tl.c[0], tl.c[1]) - r) / (Math.SQRT2 - 1));
return out;
}
clipShape(el, w, h, r) {
const key = w.toFixed(1) + ',' + h.toFixed(1) + ',' + r.toFixed(2);
if (el.__shk !== key) {
el.__shk = key;
el.__shg = this.cushion(w, h, r, this.bulgeOf(r));
el.__shcp = el.__shg.d ? "path('" + el.__shg.d + "')" : '';
}
this.setStyle(el, 'clipPath', el.__shcp);
return el.__shg;
}
shapeInner() {
const root = this.rootRef && this.rootRef.current;
if (!root) return;
root.querySelectorAll('[data-shape]').forEach((el) => this.clipShape(el, el.offsetWidth, el.offsetHeight, parseFloat(getComputedStyle(el).borderTopLeftRadius) || 0));
const pill = this.pillRef && this.pillRef.current;
if (pill) this.clipShape(pill, pill.offsetWidth, pill.offsetHeight, parseFloat(getComputedStyle(pill).borderTopLeftRadius) || 0);
}
componentWillUnmount() {
if (this._swRaf) cancelAnimationFrame(this._swRaf);
clearInterval(this._tick);
if (this._raf) cancelAnimationFrame(this._raf);
if (this._ro) this._ro.disconnect();
}
fitPill() {
const pill = this.pillRef && this.pillRef.current, row = this.rowRef && this.rowRef.current, head = this.headRef && this.headRef.current, root = this.rootRef && this.rootRef.current;
if (!pill || !row || !head) return;
const avail = root ? root.offsetWidth - 2 * pill.offsetLeft : row.scrollWidth;
const open = !!(this.state && this.state.nav);
const rw = open ? avail + 'px' : 'max-content';
if (row.style.width !== rw) row.style.width = rw;
pill.style.maxWidth = (open ? avail : head.offsetWidth) + 'px';
const t0 = performance.now(), r = parseFloat(getComputedStyle(pill).borderTopLeftRadius) || 0;
let last = -1;
const follow = (ts) => {
const w = pill.offsetWidth;
this.clipShape(pill, w, pill.offsetHeight, r);
if (w !== last || ts - t0 < 1000 * this.phys().T) { last = w; this._pillRaf = requestAnimationFrame(follow); } else this._pillRaf = 0;
};
if (this._pillRaf) cancelAnimationFrame(this._pillRaf);
this._pillRaf = requestAnimationFrame(follow);
}
num(v, d) { return v != null && v !== '' && !isNaN(Number(v)) ? Number(v) : d; }
phys() {
const p = this.props, H = this.num(p.towerHeight, 64);
return { H: H, T: Math.max(0.2, this.num(p.transition, 0.8)), curl: this.num(p.curl, 40), g: 9.81 * H / 0.12, mu: 0.0168, e: 0.55, mub: 0.45, sig: 0.3, psi: 0.3 };
}
kindAbs(kind, H) {
if (kind === 'smoke') return [1 / 12, 1 / 12, 1 / 12];
const memo = this._tint || (this._tint = {}), id = kind + '|' + H;
if (memo[id]) return memo[id];
const pal = { clear: [0xF5, 0xF5, 0xF5], blue: [0xCC, 0xE3, 0xF1], green: [0xCC, 0xF4, 0xDD], yellow: [0xFE, 0xFF, 0xC8], red: [0xFF, 0xC0, 0xB4], orange: [0xFF, 0x66, 0x00] };
const glass = ['blue', 'green'];
const lin = (c) => c.map((v) => Math.pow(v / 255, 2.2));
const lab = (c) => {
const l = lin(c), m = [0.4122214708 * l[0] + 0.5363325363 * l[1] + 0.0514459929 * l[2], 0.2119034982 * l[0] + 0.6806995451 * l[1] + 0.1073969566 * l[2], 0.0883024619 * l[0] + 0.2817188376 * l[1] + 0.6299787005 * l[2]].map(Math.cbrt);
return [0.2104542553 * m[0] + 0.7936177850 * m[1] - 0.0040720468 * m[2], 1.9779984951 * m[0] - 2.4285922050 * m[1] + 0.4505937099 * m[2], 0.0259040371 * m[0] + 0.7827717662 * m[1] - 0.8086757660 * m[2]];
};
const unlab = (L, a, b) => {
const l = Math.pow(L + 0.3963377774 * a + 0.2158037573 * b, 3), m = Math.pow(L - 0.1055613458 * a - 0.0638541728 * b, 3), s = Math.pow(L - 0.0894841775 * a - 1.2914855480 * b, 3);
return [4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s, -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s, -0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s];
};
let T;
if (!pal[kind] || kind === 'clear') T = lin(pal.clear);
else {
const g = glass.map((k) => lab(pal[k])), Lg = g.reduce((t, v) => t + v[0], 0) / g.length, Cg = g.reduce((t, v) => t + Math.hypot(v[1], v[2]), 0) / g.length;
const o = lab(pal[kind]), h = Math.atan2(o[2], o[1]);
T = unlab(Lg, Cg * Math.cos(h), Cg * Math.sin(h));
}
return (memo[id] = T.map((v) => -Math.log(Math.min(1, Math.max(v, 1e-4))) / H));
}
ranks() { return { chat: 1, browser: 1.5, days: 2, taps: 2.2, day: 2.4, tasks: 3, omi: 3.5, settings: 4, archive: 4.5 }; }
go(to, extra, how) {
const st = this.state || {}, from = st.screen || 'chat';
if (to === from) return;
const R = this.ranks();
let stack = (st.stack || [from]).slice(), mem = (st.navMem || []).slice(), dir;
const patch = {};
if (how === 'push') { stack.push(to); mem.push(!!st.nav); patch.nav = false; dir = -1; }
else if (how === 'pop') { stack.pop(); patch.nav = !!mem.pop(); dir = 1; }
else { stack = [to]; mem = []; dir = (R[to] || 0) >= (R[from] || 0) ? -1 : 1; }
this.snap({ from: from, to: to, dir: dir });
this.setState(Object.assign(patch, extra || {}, { screen: to, stack: stack, navMem: mem }));
}
back() {
const st = this.state || {}, stack = st.stack || [];
if (stack.length > 1) this.go(stack[stack.length - 2], null, 'pop');
}
snap(nav) {
const main = this.mainRef.current, top = main ? main.scrollTop : 0, poses = new Map(), vis = new Set();
if (!this._bodies) return;
this._bodies.forEach((b, k) => {
if (!b.alive) return;
vis.add(b.layer);
poses.set(k, { x: b.x, y: b.space === 'c' ? b.y - top : b.y, a: b.a, vx: b.vx, vy: b.vy, va: b.va, hh: b.hh });
});
vis.add((this.state || {}).screen || 'chat');
this._snap = { top: top, poses: poses, vis: vis, nav: nav || null, bottom: this._atBottom };
}
pose(key) {
const b = this._bodies && this._bodies.get(key), main = this.mainRef.current;
if (!b || !b.alive) return null;
return { x: b.x, y: b.space === 'c' ? b.y - (main ? main.scrollTop : 0) : b.y, a: b.a };
}
dismiss(ids, patch, after, dir) {
this._blow = dir || -1;
const root = this.rootRef.current;
if (!root) return;
const lv = Object.assign({}, (this.state || {}).lv || {});
ids.forEach((id) => {
const el = root.querySelector('[data-lv="' + id + '"]');
if (el && !lv[id]) lv[id] = [el.offsetLeft, el.offsetTop, el.offsetWidth];
if (after) this._onGone[id] = after;
});
this.snap(null);
this.setState(Object.assign({ lv: lv }, patch || {}));
}
finishLeave(id) {
const st = this.state || {}, lv = Object.assign({}, st.lv || {}), fn = this._onGone[id];
delete lv[id];
delete this._onGone[id];
this.setState(Object.assign({ lv: lv }, fn ? fn(st) : {}));
}
rest(b) {
b.mode = 0; b.x = b.hx0; b.y = b.hy0; b.a = 0; b.vx = 0; b.vy = 0; b.va = 0;
if (b.sz) { b.hh = b.shf; b.sz = false; }
if (b.onRest) { const f = b.onRest; b.onRest = null; f(); }
}
iceT(d, b) {
const P = this.phys(), vw = this._vw || 390;
const s = Math.max(d, b ? Math.abs(b.a) * Math.hypot(b.hw, b.hh) : 0);
return P.T * Math.sqrt(Math.min(1, s / vw));
}
layout(opt) {
opt = opt || {};
const root = this.rootRef.current, main = this.mainRef.current, wrap = this.wrapRef.current;
if (!root || !main || !wrap || !this._bodies) return;
this._inLayout = true;
const st = this.state || {}, scr = st.screen || 'chat';
const vw = wrap.clientWidth || 390, vh = main.clientHeight || 844;
this._vw = vw;
this._vh = vh;
this.sizeGL();
const snap = opt.snap || null, nav = snap && snap.nav;
const Ls = {}, Fs = {};
root.querySelectorAll('[data-screen]').forEach((e) => { Ls[e.getAttribute('data-screen')] = e; });
root.querySelectorAll('[data-floats]').forEach((e) => { Fs[e.getAttribute('data-floats')] = e; });
this._Ls = Ls;
this._Fs = Fs;
const act = Ls[scr];
const lh = act ? Math.max(act.offsetHeight, vh) : vh;
this.setStyle(wrap, 'height', lh + 'px');
if (nav) {
this._scroll[nav.from] = { top: snap.top, bottom: snap.bottom };
const sv = this._scroll[scr];
const bottom = sv ? sv.bottom : scr === 'chat';
main.scrollTop = bottom ? lh - vh : (sv ? sv.top : 0);
} else if (scr === 'chat' && this._atBottom) main.scrollTop = lh - vh;
const top = main.scrollTop;
this._top = top;
this._atBottom = top + vh >= lh - 2;
const vis = new Set([scr]);
if (snap) snap.vis.forEach((v) => vis.add(v));
this._bodies.forEach((b) => { if (b.alive) vis.add(b.layer); });
const rel = (e, to) => { let x = 0, y = 0, q = e; while (q && q !== to) { x += q.offsetLeft; y += q.offsetTop; q = q.offsetParent; } return [x, y]; };
const seen = new Set();
const grab = (cont, id, space) => {
if (!cont) return;
const es = cont.querySelectorAll('[data-glass],[data-body]');
for (let i = 0; i < es.length; i++) {
const el = es[i], key = el.getAttribute('data-key');
if (!key) continue;
let b = this._bodies.get(key);
if (!b) { b = { key: key, mode: 0, alive: false, x: 0, y: 0, a: 0, vx: 0, vy: 0, va: 0 }; this._bodies.set(key, b); }
const p = rel(el, space === 'c' ? wrap : root), w = el.offsetWidth, h = el.offsetHeight;
b.el = el;
b.layer = id;
b.space = space;
b.glass = space === 'c' ? el.getAttribute('data-glass') : null;
b.lit = el.getAttribute('data-lit');
b.leaving = el.getAttribute('data-leaving') === '1';
b.lx = p[0] + w / 2;
b.ly = p[1] + h / 2;
b.lhw = Math.max(1, w / 2);
b.lhh = Math.max(1, h / 2);
b.grow = el.hasAttribute('data-grow');
if (!b.sz) { b.hw = b.lhw; b.hh = b.lhh; }
b.rad = Math.min(parseFloat(getComputedStyle(el).borderTopLeftRadius) || 0, b.hw, b.hh);
b.m = 4 * b.hw * b.hh;
b.I = b.m * (b.hw * b.hw + b.hh * b.hh) / 3;
seen.add(key);
}
};
Object.keys(Ls).forEach((id) => { if (vis.has(id)) { grab(Ls[id], id, 'c'); grab(Fs[id], id, 'v'); } });
this._bodies.forEach((b, k) => {
if (seen.has(k)) return;
if (!b.el || !b.el.isConnected) this._bodies.delete(k);
else { b.alive = false; b.mode = 0; }
});
const stones = [], inserts = [], winds = [], reflows = [];
if (this._clearVT || nav) { this._bodies.forEach((b) => { b.vt = false; if (nav) b.onRest = null; }); this._clearVT = false; }
seen.forEach((k) => {
const b = this._bodies.get(k);
const inAct = b.layer === scr && !b.leaving;
const sp = snap ? snap.poses.get(k) : null;
const moved = b.phx != null && Math.hypot(b.lx - b.phx, b.ly - b.phy) > 0.5;
if (!b.vt) { b.hx0 = b.lx; b.hy0 = b.ly; }
b.phx = b.lx;
b.phy = b.ly;
if (sp) { b.x = sp.x; b.y = b.space === 'c' ? sp.y + top : sp.y; b.a = sp.a; b.vx = sp.vx; b.vy = sp.vy; b.va = sp.va; }
if (inAct && b.el.__hid) { b.el.style.visibility = ''; b.el.__hid = false; }
if (inAct) {
if (sp) {
b.alive = true;
if (b.grow && sp.hh != null && b.lhh - sp.hh > 0.5 && !opt.instant) {
const G = 2 * (b.lhh - sp.hh);
b.sz = true; b.sh0 = sp.hh; b.shf = b.lhh; b.hh = sp.hh;
this.curlFrom(b, [b.x, b.y, 0], null, this.iceT(G));
reflows.push(b);
return;
}
if (b.mode === 2 && !moved && Math.abs(top - snap.top) < 0.5) return;
const d = Math.hypot(b.x - b.hx0, b.y - b.hy0);
if (d > 0.5 || Math.abs(b.a) > 1e-3 || b.mode === 1) { this.curlFrom(b, null, null, this.iceT(d, b)); reflows.push(b); }
else this.rest(b);
} else if (snap) {
b.alive = true;
if (nav) stones.push(b); else inserts.push(b);
} else if (!b.alive) {
b.alive = true;
this.rest(b);
} else if (b.mode === 0) this.rest(b);
} else if (sp) {
b.alive = true;
if (b.mode !== 1) winds.push(b);
} else if (snap || !b.alive) {
b.alive = false;
b.mode = 0;
}
});
if (nav && stones.length && winds.length) {
const sig = (b) => b.el.getAttribute('data-same') || [b.glass || 'f', Math.round(b.hw * 2), Math.round(b.hh * 2), (b.el.textContent || '').replace(/\s+/g, ' ').trim()].join('|');
const b2k = (b) => b.space + '|' + sig(b), outBy = new Map();
winds.forEach((w) => { const k = b2k(w); if (!outBy.has(k)) outBy.set(k, w); });
for (let i = stones.length - 1; i >= 0; i--) {
const b = stones[i], w = outBy.get(b2k(b));
if (!w) continue;
outBy.delete(b2k(b));
stones.splice(i, 1);
winds.splice(winds.indexOf(w), 1);
w.alive = false;
w.mode = 0;
w.el.style.visibility = 'hidden';
w.el.__hid = true;
const d = Math.hypot(w.x - b.hx0, w.y - b.hy0);
if (d > 0.5 || Math.abs(w.a) > 1e-3) { this.curlFrom(b, [w.x, w.y, w.a], null, this.iceT(d, w)); } else this.rest(b);
}
}
if (stones.length) this.startStones(stones, nav.dir, null);
if (inserts.length) {
const lane = [];
inserts.forEach((b) => {
const sp = this._spawn[b.key];
if (!sp) { lane.push(b); return; }
delete this._spawn[b.key];
const y = b.space === 'c' && sp.space !== 'c' ? sp.y + top : sp.y;
this.curlFrom(b, [sp.x, y, sp.a || 0], null, this.iceT(Math.hypot(sp.x - b.hx0, y - b.hy0)));
});
if (lane.length) {
this.startStones(lane, -1, 'ice');
const rc = reflows.filter((r) => r.space === 'c');
if (rc.length) lane.forEach((m) => { m.mode = 3; m.keep = true; m.wait = rc; m.wgrp = lane; m.vx = 0; m.vy = 0; m.va = 0; });
}
}
if (winds.length) {
this.startWind(winds, nav ? nav.dir : (this._blow || -1));
this._blow = -1;
const wc = winds.filter((w) => w.space === 'c'), grp = reflows.filter((b) => b.space === 'c');
if (!nav) grp.forEach((b) => { { b.mode = 3; b.wait = wc; b.wgrp = grp; b.vx = 0; b.vy = 0; b.va = 0; b.x = b.hx0 + b.cax * b.cA + b.cbx * b.cB; b.y = b.hy0 + b.cay * b.cA + b.cby * b.cB; b.a = b.ca0; } });
}
this.lists(scr, root, main);
this.writeTransforms();
this.shapeInner();
this.showLayers();
const Lp = this.lightParams();
if (Lp) { this._lp = Lp; this.glow(Lp); this.barLight(Lp); }
this._dirty = true;
this._inLayout = false;
this.kick();
}
lists(scr, root, main) {
const P = this.phys(), H = P.H, els = [], lit = [], slabs = [], cells = [];
const baseOf = (el) => { const m = (getComputedStyle(el).backgroundColor || '').match(/[\d.]+/g) || [255, 255, 255]; return [0, 1, 2].map((k) => Number(m[k]) / 255); };
this._bodies.forEach((b) => {
if (!b.alive || b.layer !== scr || b.leaving) return;
if (b.glass) els.push({ el: b.el, base: baseOf(b.el), r: [b.hx0 - b.hw, b.hy0 - b.hh, b.hx0 + b.hw, b.hy0 + b.hh], a: this.kindAbs(b.glass, H) });
else if (b.lit) lit.push({ el: b.el, base: baseOf(b.el), rel: [b.hx0 - b.hw, b.hy0 - b.hh, b.hx0 + b.hw, b.hy0 + b.hh], a: this.kindAbs(b.lit, H) });
});
const rel = (e) => { let x = 0, y = 0, q = e; while (q && q !== root) { x += q.offsetLeft; y += q.offsetTop; q = q.offsetParent; } return [x, y]; };
const ss = root.querySelectorAll('[data-slab]');
for (let i = 0; i < ss.length; i++) {
const fl = ss[i].closest('[data-floats]'), ly = ss[i].closest('[data-screen]');
if (fl && fl.getAttribute('data-floats') !== scr) continue;
if (ly && ly.getAttribute('data-screen') !== scr) continue;
const p0 = rel(ss[i]);
const sl = { x0: p0[0], y0: p0[1], w: ss[i].offsetWidth, h: ss[i].offsetHeight, css: '', c: !!ly };
slabs.push(sl);
const cs = [ss[i]].concat(Array.prototype.slice.call(ss[i].querySelectorAll('[data-bar]'))).filter((e) => e.hasAttribute('data-bar'));
for (let j = 0; j < cs.length; j++) { const cb = rel(cs[j]); cells.push({ el: cs[j], sl: sl, dx: cb[0] - p0[0], dy: cb[1] - p0[1] }); }
}
const pal = { clear: [0xF5, 0xF5, 0xF5], blue: [0xCC, 0xE3, 0xF1], green: [0xCC, 0xF4, 0xDD], yellow: [0xFE, 0xFF, 0xC8], red: [0xFF, 0xC0, 0xB4], orange: [0xFF, 0x66, 0x00], peach: [0xFF, 0xCF, 0xB8] };
const kindOf = (c) => { let best = 'clear', bd = 1e9; Object.keys(pal).forEach((k) => { const d = pal[k].reduce((t, v, m) => t + Math.pow(v / 255 - c[m], 2), 0); if (d < bd) { bd = d; best = k; } }); return best === 'peach' ? 'orange' : best; };
const inner = [], sh = root.querySelectorAll('[data-shape]');
for (let i = 0; i < sh.length; i++) {
const fl = sh[i].closest('[data-floats]'), ly = sh[i].closest('[data-screen]');
if (fl && fl.getAttribute('data-floats') !== scr) continue;
if (ly && ly.getAttribute('data-screen') !== scr) continue;
const hostEl = sh[i].parentElement && sh[i].parentElement.closest('[data-glass],[data-body]');
const p0 = rel(sh[i]), base = baseOf(sh[i]);
inner.push({ el: sh[i], c: !!ly, rel: [p0[0], p0[1], p0[0] + sh[i].offsetWidth, p0[1] + sh[i].offsetHeight], base: base, a: this.kindAbs(kindOf(base), H), self: els.findIndex((e) => e.el === hostEl) });
}
this._inner = inner;
this._els = els;
this._lit = lit;
this._slabs = slabs;
this._cells = cells;
}
showLayers() {
const scr = (this.state || {}).screen || 'chat', live = new Set([scr]);
this._bodies.forEach((b) => { if (b.alive) live.add(b.layer); });
const set = (e, on) => { if (!e) return; const v = on ? 'visible' : 'hidden'; if (e.style.visibility !== v) e.style.visibility = v; };
Object.keys(this._Ls || {}).forEach((id) => {
const on = live.has(id);
set(this._Ls[id], on);
set(this._Fs[id], on);
if (!on) this._bodies.forEach((b) => {
if (b.layer !== id || !b.el) return;
this.setStyle(b.el, 'transform', ''); this.setStyle(b.el, 'willChange', '');
if (b.el.__hid) { b.el.style.visibility = ''; b.el.__hid = false; }
});
});
}
curlFrom(b, start, along, T) {
const x = start ? start[0] : b.x, y = start ? start[1] : b.y, a = start ? start[2] : b.a;
const dx = x - b.hx0, dy = y - b.hy0;
let ax = 1, ay = 0;
if (along) { ax = along[0]; ay = along[1]; }
else { const d = Math.hypot(dx, dy); if (d > 1e-6) { ax = dx / d; ay = dy / d; } }
const bx = -ay, by = ax;
let a0 = a % (2 * Math.PI);
if (a0 > Math.PI) a0 -= 2 * Math.PI;
if (a0 < -Math.PI) a0 += 2 * Math.PI;
b.cA = dx * ax + dy * ay;
b.cB = dx * bx + dy * by;
b.cax = ax;
b.cay = ay;
b.cbx = bx;
b.cby = by;
b.ca0 = a0;
b.cT = Math.max(T || 0, 1e-3);
b.ct = 0;
b.mode = 2;
this.curlPose(b);
}
curlPose(b) {
const u = Math.min(1, b.ct / b.cT), r = 1 - u, q = r * r, h = 1 - u * u * u * (4 - 3 * u);
const dq = -2 * r / b.cT, dh = -12 * u * u * r / b.cT;
b.x = b.hx0 + b.cax * b.cA * q + b.cbx * b.cB * h;
b.y = b.hy0 + b.cay * b.cA * q + b.cby * b.cB * h;
b.a = b.ca0 * q;
if (b.sz) b.hh = b.shf + (b.sh0 - b.shf) * q;
b.vx = b.cax * b.cA * dq + b.cbx * b.cB * dh;
b.vy = b.cay * b.cA * dq + b.cby * b.cB * dh;
b.va = b.ca0 * dq;
if (u >= 1) this.rest(b);
}
startStones(list, s, timing) {
const P = this.phys(), vw = this._vw || 390, B = P.curl;
['c', 'v'].forEach((space) => {
const g = list.filter((b) => b.space === space);
if (!g.length) return;
const place = (th) => {
const c = Math.abs(Math.cos(th)), sn = Math.abs(Math.sin(th));
const ord = g.slice().sort((p, q) => (s < 0 ? p.hx0 - q.hx0 : q.hx0 - p.hx0));
const done = [];
ord.forEach((b) => {
const ex = b.hw * c + b.hh * sn;
let xs = s < 0 ? vw + ex : -ex;
done.forEach((p) => {
if (b.hy0 - b.hh < p.hy0 + p.hh && b.hy0 + b.hh > p.hy0 - p.hh) xs = s < 0 ? Math.max(xs, p._xs + p._ex + ex) : Math.min(xs, p._xs - p._ex - ex);
});
b._xs = xs;
b._ex = ex;
done.push(b);
});
};
const clear = (cap) => {
let th = cap;
for (let i = 0; i < g.length; i++) for (let j = i + 1; j < g.length; j++) {
const p = g[i], q = g[j], S = p.hh + q.hh, gap = Math.abs(q.hy0 - p.hy0) - S;
if (gap < 0) continue;
for (let k = 1; k <= 10; k++) {
const f = k / 10, dx = (q.hx0 - p.hx0) + ((q._xs - q.hx0) - (p._xs - p.hx0)) * f;
const R = Math.hypot(S + gap, dx), tm = Math.acos(Math.min(1, S / R)) - Math.atan2(Math.abs(dx), S + gap);
th = Math.min(th, Math.max(0, tm) / f);
}
}
return th;
};
place(0);
const Am = Math.max.apply(null, g.map((b) => Math.abs(b._xs - b.hx0)));
const T = timing === 'ice' ? P.T * Math.sqrt(Math.min(1, Am / vw)) : P.T;
let Bl = timing === 'ice' ? B * Math.min(1, Am / vw) : B, gb = Infinity, ga = Infinity, hwm = 1;
const obst = [];
this._bodies.forEach((o) => { if (o.alive && o.space === space && o.mode !== 1 && o.layer === g[0].layer && g.indexOf(o) < 0) obst.push(o); });
g.forEach((b) => {
hwm = Math.max(hwm, b.hw);
obst.forEach((o) => {
if (s < 0 ? o.hx0 + o.hw <= b.hx0 - b.hw : o.hx0 - o.hw >= b.hx0 + b.hw) return;
const below = (o.hy0 - o.hh) - (b.hy0 + b.hh), above = (b.hy0 - b.hh) - (o.hy0 + o.hh);
if (below >= 0) gb = Math.min(gb, below); else if (above >= 0) ga = Math.min(ga, above);
});
});
if (gb < Infinity) Bl = Math.min(Bl, gb / 2);
let th = clear(Math.atan2(6 * Bl, Math.max(Am, 1)));
if (gb < Infinity) th = Math.min(th, Math.max(0, gb - Bl) / hwm);
if (ga < Infinity) th = Math.min(th, ga / hwm);
place(th);
th = clear(th);
g.forEach((b) => { this.curlFrom(b, [b._xs, b.hy0 + Bl, s * th], [-s, 0], T); });
});
}
startWind(list, s) {
const P = this.phys(), T = P.T, tau = T / 6, vw = this._vw || 390, seed = ++this._gust;
let A = 0;
list.forEach((b) => {
const c = Math.abs(Math.cos(b.a)), sn = Math.abs(Math.sin(b.a));
const ex = b.hw * c + b.hh * sn, ey = b.hw * sn + b.hh * c;
const d = Math.max(0, s < 0 ? b.x + ex : vw - (b.x - ex));
const k = 2 * ey / b.m;
const need = 2 * (d - b.vx * s * T + 0.5 * P.mu * P.g * T * T) / ((T - tau) * (T - tau) * k);
A = Math.max(A, need);
});
list.forEach((b) => { b.mode = 1; b.wA = A; b.ws = s; b.wt = 0; b.wseed = seed; b.alive = true; b.ghost = false; b.vt = false; b.onRest = null; if (b.sz) { b.hh = b.shf; b.sz = false; } });
}
windStep(b, h, P) {
const tau = P.T / 6, ramp = 1 - Math.exp(-b.wt / tau), vw = this._vw || 390, U = vw / P.T, tt = this._clock;
const c = Math.cos(b.a), sn = Math.sin(b.a), ph = b.wseed * 1.7;
const k1 = 2 * Math.PI / (0.8 * vw), k2 = 2 * Math.PI / (0.37 * vw);
const faces = [[c, sn, b.hh, b.hw], [-c, -sn, b.hh, b.hw], [-sn, c, b.hw, b.hh], [sn, -c, b.hw, b.hh]];
let Fx = 0, Fy = 0, Tq = 0;
for (let i = 0; i < 4; i++) {
const nx = faces[i][0], ny = faces[i][1], hl = faces[i][2], hd = faces[i][3];
const fx0 = b.x + nx * hd, fy0 = b.y + ny * hd, tx = -ny, ty = nx;
for (let j = -1; j <= 1; j += 2) {
const px = fx0 + tx * hl * 0.5 * j, py = fy0 + ty * hl * 0.5 * j;
const n1 = Math.sin(px * k1 - b.ws * U * k1 * tt + ph) * Math.cos(py * k1 * 0.7 + tt * 1.3 + ph * 0.5);
const n2 = Math.sin(py * k2 + tt * 2.1 + ph * 1.3) * Math.cos(px * k2 - b.ws * U * k2 * tt);
const turb = Math.max(0, 1 + P.sig * (0.65 * n1 + 0.35 * n2));
const psi = P.psi * (0.6 * n2 - 0.4 * n1);
const wx = b.ws * Math.cos(psi), wy = b.ws * Math.sin(psi);
const e = -(nx * wx + ny * wy);
if (e <= 0) continue;
const f = b.wA * ramp * turb * e * e * hl;
Fx -= nx * f;
Fy -= ny * f;
Tq += (px - b.x) * (-ny * f) - (py - b.y) * (-nx * f);
}
}
const gq = 1 / Math.sqrt(3), mg = P.mu * P.g, reg = mg * h;
for (let i = 0; i < 4; i++) {
const lx = (i & 1 ? 1 : -1) * b.hw * gq, ly = (i & 2 ? 1 : -1) * b.hh * gq;
const rx = c * lx - sn * ly, ry = sn * lx + c * ly;
const vix = b.vx - b.va * ry, viy = b.vy + b.va * rx;
const f = mg * (b.m / 4) / Math.max(Math.hypot(vix, viy), reg);
Fx -= f * vix;
Fy -= f * viy;
Tq += rx * (-f * viy) - ry * (-f * vix);
}
b.vx += Fx / b.m * h;
b.vy += Fy / b.m * h;
b.va += Tq / b.I * h;
}
obb(p, q) {
const pc = Math.cos(p.a), ps = Math.sin(p.a), qc = Math.cos(q.a), qs = Math.sin(q.a);
const ax = [[pc, ps], [-ps, pc], [qc, qs], [-qs, qc]];
const dx = q.x - p.x, dy = q.y - p.y;
let best = 1e9, nx = 0, ny = 0, bi = 0;
for (let i = 0; i < 4; i++) {
const ux = ax[i][0], uy = ax[i][1];
const rp = p.hw * Math.abs(pc * ux + ps * uy) + p.hh * Math.abs(-ps * ux + pc * uy);
const rq = q.hw * Math.abs(qc * ux + qs * uy) + q.hh * Math.abs(-qs * ux + qc * uy);
const d = dx * ux + dy * uy, o = rp + rq - Math.abs(d);
if (o <= 0) return null;
if (o < best) { best = o; nx = d < 0 ? -ux : ux; ny = d < 0 ? -uy : uy; bi = i; }
}
const verts = (b, c, s) => [[1, 1], [1, -1], [-1, 1], [-1, -1]].map((v) => [b.x + c * b.hw * v[0] - s * b.hh * v[1], b.y + s * b.hw * v[0] + c * b.hh * v[1]]);
const vs = bi < 2 ? verts(q, qc, qs).map((v) => [v, v[0] * nx + v[1] * ny]) : verts(p, pc, ps).map((v) => [v, -(v[0] * nx + v[1] * ny)]);
vs.sort((m, n) => m[1] - n[1]);
let cx = vs[0][0][0], cy = vs[0][0][1];
if (vs[1][1] - vs[0][1] < best) { cx = (cx + vs[1][0][0]) / 2; cy = (cy + vs[1][0][1]) / 2; }
return { nx: nx, ny: ny, d: best, x: cx, y: cy };
}
resolve(p, q, c, P) {
const ip = p.mode === 1 ? 1 / p.m : 0, iq = q.mode === 1 ? 1 / q.m : 0;
const Ip = p.mode === 1 ? 1 / p.I : 0, Iq = q.mode === 1 ? 1 / q.I : 0;
if (ip + iq === 0) return;
const corr = 0.8 * c.d / (ip + iq);
p.x -= c.nx * corr * ip;
p.y -= c.ny * corr * ip;
q.x += c.nx * corr * iq;
q.y += c.ny * corr * iq;
const rpx = c.x - p.x, rpy = c.y - p.y, rqx = c.x - q.x, rqy = c.y - q.y;
const rvx = (q.vx - q.va * rqy) - (p.vx - p.va * rpy), rvy = (q.vy + q.va * rqx) - (p.vy + p.va * rpx);
const vn = rvx * c.nx + rvy * c.ny;
if (vn >= 0) return;
const app = (Jx, Jy) => {
p.vx -= Jx * ip; p.vy -= Jy * ip; p.va -= (rpx * Jy - rpy * Jx) * Ip;
q.vx += Jx * iq; q.vy += Jy * iq; q.va += (rqx * Jy - rqy * Jx) * Iq;
};
const rpn = rpx * c.ny - rpy * c.nx, rqn = rqx * c.ny - rqy * c.nx;
const j = -(1 + P.e) * vn / (ip + iq + rpn * rpn * Ip + rqn * rqn * Iq);
app(j * c.nx, j * c.ny);
const tx = -c.ny, ty = c.nx, vt = rvx * tx + rvy * ty;
const rpt = rpx * ty - rpy * tx, rqt = rqx * ty - rqy * tx;
let jt = -vt / (ip + iq + rpt * rpt * Ip + rqt * rqt * Iq);
const lim = P.mub * j;
jt = Math.max(-lim, Math.min(lim, jt));
app(jt * tx, jt * ty);
}
segHits(x0, y0, x1, y1, r) {
let t0 = 0, t1 = 1;
const d = [x1 - x0, y1 - y0], o = [x0, y0];
for (let k = 0; k < 2; k++) {
if (Math.abs(d[k]) < 1e-9) { if (o[k] < r[k] || o[k] > r[k + 2]) return false; continue; }
let a = (r[k] - o[k]) / d[k], b = (r[k + 2] - o[k]) / d[k];
if (a > b) { const x = a; a = b; b = x; }
t0 = Math.max(t0, a);
t1 = Math.min(t1, b);
if (t0 > t1) return false;
}
return true;
}
offstage(b) {
const vw = this._vw || 390, vh = this._vh || 844, top = b.space === 'c' ? (this._top || 0) : 0, r = Math.hypot(b.hw, b.hh);
if (b.x + r > 0 && b.x - r < vw && b.y + r > top && b.y - r < top + vh) return false;
if (!b.glass) return true;
const Lp = this._lp;
if (!Lp) return true;
const S = Lp.S, H = Lp.H, Hl = S[2];
if (Math.hypot(b.x - vw / 2, b.y - top - vh / 2) > 2 * (Lp.Rh + Math.hypot(vw, vh))) return true;
const f = Hl > H ? H / (Hl - H) : 1e3, pad = r + Lp.lamp * H / Hl;
return !this.segHits(b.x, b.y, b.x + (b.x - S[0]) * f, b.y + (b.y - S[1]) * f, [-pad, top - pad, vw + pad, top + vh + pad]);
}
leftGroup(b) {
const g = b.el && b.el.closest ? b.el.closest('[data-lv]') : null;
if (!g) return;
let any = false;
this._bodies.forEach((o) => { if (o.alive && o.el && o.el.closest && o.el.closest('[data-lv]') === g) any = true; });
if (!any) this.finishLeave(g.getAttribute('data-lv'));
}
release(m) {
if (m.mode !== 3) return;
m.wait = null;
m.wgrp = null;
if (m.keep) { m.keep = false; m.mode = 2; m.ct = 0; this.curlPose(m); }
else this.curlFrom(m, null, null, this.iceT(Math.hypot(m.x - m.hx0, m.y - m.hy0), m));
}
clearOf(b) {
const ca = Math.abs(Math.cos(b.a)), sa = Math.abs(Math.sin(b.a)), bx = b.hw * ca + b.hh * sa, by = b.hw * sa + b.hh * ca;
const x0 = Math.min(b.x, b.hx0) - bx, x1 = Math.max(b.x, b.hx0) + bx, y0 = Math.min(b.y, b.hy0) - by, y1 = Math.max(b.y, b.hy0) + by;
return (b.wait || []).every((w) => {
if (!w.alive || w === b || w.mode === 0) return true;
const c = Math.abs(Math.cos(w.a)), s = Math.abs(Math.sin(w.a)), ex = w.hw * c + w.hh * s, ey = w.hw * s + w.hh * c;
return w.x + ex <= x0 || w.x - ex >= x1 || w.y + ey <= y0 || w.y - ey >= y1;
});
}
shrink(key, after) {
const b = this._bodies && this._bodies.get(key);
if (!b || !b.alive || !b.el) { after(); return; }
const hd = b.el.firstElementChild, cs = getComputedStyle(b.el);
this.shrinkBy(key, 2 * b.lhh - ((hd ? hd.offsetHeight : 0) + (parseFloat(cs.paddingTop) || 0) + (parseFloat(cs.paddingBottom) || 0)), after);
}
shrinkBy(key, Dl, after, onP) {
const b = this._bodies && this._bodies.get(key);
if (!b || !b.alive || !b.el) { after(); return; }
const collH = 2 * b.lhh - Dl;
const top = b.y - b.hh, D = 2 * b.hh - collH;
if (D <= 0.5) { after(); return; }
const T = this.iceT(D);
const bottom = b.ly + b.lhh;
this._bodies.forEach((o) => {
if (o === b || !o.alive || o.layer !== b.layer || o.space !== b.space || o.mode === 1) return;
if (o.ly - o.lhh < bottom - 0.5) return;
o.hy0 = o.ly - (2 * b.lhh - collH);
o.vt = true;
this.curlFrom(o, null, null, T);
});
b.sz = true; b.sh0 = b.hh; b.shf = collH / 2;
b.hy0 = top + collH / 2;
b.vt = true;
this.curlFrom(b, null, null, T);
b.onP = onP || null;
b.onRest = () => { if (b.onP) { b.onP(1); b.onP = null; } this._clearVT = true; after(); };
this.kick();
}
consume(el) {
// a decided proposal slides down into the archive row while the rows below close the gap and the bubble shrinks around them
const host = el.closest('[data-grow]'), key = host && host.getAttribute('data-key'), b = key && this._bodies && this._bodies.get(key), id = el.getAttribute('data-pid');
const done = () => { if (this.archiveProp) this.archiveProp(id); };
if (!b || !b.alive || !el.isConnected) { done(); return; }
if (b.sz || b.mode) { requestAnimationFrame(() => this.consume(el)); return; }
const gap = parseFloat(getComputedStyle(el.parentElement).rowGap) || 0, D = el.offsetHeight + gap, y0 = el.getBoundingClientRect().top;
const rows = Array.prototype.filter.call(host.querySelectorAll('[data-row]'), (r) => r !== el && r.getBoundingClientRect().top > y0 + 0.5);
const ar = host.querySelector('[data-archive-row]'), travel = ar ? ar.getBoundingClientRect().top - y0 - D : 0;
this.shrinkBy(key, D, () => { this._consClear = rows.concat([el]); done(); }, (p) => {
el.style.transform = 'translateY(' + (travel * p).toFixed(2) + 'px)';
el.style.opacity = (1 - p).toFixed(3);
rows.forEach((r) => { r.style.transform = 'translateY(' + (-D * p).toFixed(2) + 'px)'; });
});
}
moving() {
let m = false;
this._bodies.forEach((b) => { if (b.alive && b.mode) m = true; });
return m;
}
step(dt) {
const P = this.phys(), all = [];
this._bodies.forEach((b) => { if (b.alive) all.push(b); });
let vmax = 0, hmin = 1e9;
all.forEach((b) => { if (b.mode) { vmax = Math.max(vmax, Math.hypot(b.vx, b.vy) + Math.abs(b.va) * Math.hypot(b.hw, b.hh)); hmin = Math.min(hmin, b.hw, b.hh); } });
const n = Math.max(1, Math.min(8, Math.ceil(vmax * dt / Math.max(1, 0.5 * hmin)))), h = dt / n;
const col = all.filter((b) => b.space === 'c' && b.glass);
for (let k = 0; k < n; k++) {
this._clock += h;
for (let i = 0; i < all.length; i++) {
const b = all[i];
if (b.mode === 2) { b.ct += h; this.curlPose(b); }
else if (b.mode === 1) { b.wt += h; this.windStep(b, h, P); }
else if (b.mode === 3) { const g = b.wgrp || [b]; if (g.every((m) => m.mode !== 3 || this.clearOf(m))) g.forEach((m) => this.release(m)); }
}
const kin = new Map();
for (let i = 0; i < col.length; i++) for (let j = i + 1; j < col.length; j++) {
const p = col[i], q = col[j];
if (p.mode !== 1 && q.mode !== 1) continue;
const rr = Math.hypot(p.hw, p.hh) + Math.hypot(q.hw, q.hh);
if (Math.abs(q.x - p.x) > rr || Math.abs(q.y - p.y) > rr) continue;
const c = this.obb(p, q);
if (!c) continue;
if (p.mode !== 1 || q.mode !== 1) {
const dyn = p.mode === 1 ? p : q;
if (dyn.ghost) continue;
const nx = dyn === p ? c.nx : -c.nx, ny = dyn === p ? c.ny : -c.ny, pv = kin.get(dyn);
if (pv && pv[0] * nx + pv[1] * ny < 0) { dyn.ghost = true; continue; }
kin.set(dyn, [nx, ny]);
}
this.resolve(p, q, c, P);
}
for (let i = 0; i < all.length; i++) {
const b = all[i];
if (b.mode === 1) { b.x += b.vx * h; b.y += b.vy * h; b.a += b.va * h; }
}
}
const gone = [];
all.forEach((b) => { if (b.mode === 1 && this.offstage(b)) { b.alive = false; b.mode = 0; gone.push(b); } });
gone.forEach((b) => this.leftGroup(b));
if (gone.length) this.showLayers();
}
writeTransforms() {
this._bodies.forEach((b) => {
if (!b.alive || !b.el) return;
const dx = (b.x - b.hw) - (b.lx - b.lhw), dy = (b.y - b.hh) - (b.ly - b.lhh);
const tf = b.mode || Math.abs(dx) > 0.01 || Math.abs(dy) > 0.01 || Math.abs(b.a) > 1e-4 ? 'translate3d(' + dx.toFixed(2) + 'px,' + dy.toFixed(2) + 'px,0) rotate(' + b.a.toFixed(4) + 'rad)' : '';
this.setStyle(b.el, 'transform', tf);
this.clipShape(b.el, 2 * b.lhw, 2 * b.hh, b.rad);
if (b.onP && b.sz) b.onP(Math.min(1, Math.max(0, (b.sh0 - b.hh) / Math.max(1e-6, b.sh0 - b.shf))));
const wc = b.mode ? 'transform' : '';
this.setStyle(b.el, 'willChange', wc);
});
}
kick() {
if (this._raf) return;
this._raf = requestAnimationFrame((ts) => { this._raf = 0; this.frame(ts); });
}
frame(ts) {
const cont = this._cont;
let dt = this._last ? (ts - this._last) / 1000 : 0;
this._last = ts;
if (cont && dt > 0) { this._deltas.push(dt); if (this._deltas.length > 30) this._deltas.shift(); }
const per = this._deltas.length ? Math.min.apply(null, this._deltas) : 1 / 60;
if (!cont || dt <= 0) dt = per;
dt = Math.min(dt, 2 * per);
const main = this.mainRef.current;
if (main) this._top = main.scrollTop;
const mv = this._bodies && this.moving();
const cyc = !!this.props.cycleDay, scrolled = !!this._scrolled;
this._scrolled = false;
const active = !!(mv || cyc || scrolled);
if (mv) { this.step(dt); this.writeTransforms(); }
const still = !this.moving();
if (active || this._dirty) { this.draw(still); this._dirty = false; }
this._cont = active;
if (active || this._dirty || this._pendGL) this.kick();
}
shaderFS() {
return [
'precision highp float;',
'#define N __N__',
'uniform vec2 uRes;uniform float uPx;uniform int uCount;',
'uniform vec4 uC[N];uniform vec4 uQ[N];uniform vec3 uAl[N];',
'uniform float uH;uniform vec3 uSun;uniform vec3 uSunCol;uniform vec3 uSkyCol;',
'uniform vec3 uIOR;uniform float uBlue;uniform float uLamp;uniform float uOpq;uniform float uChroma;',
'float hash(vec2 q){return fract(sin(dot(q,vec2(12.9898,78.233)))*43758.5453);}',
'vec2 toL(vec2 p,vec4 c,vec4 q){vec2 d=p-c.xy;return vec2(q.x*d.x+q.y*d.y,q.x*d.y-q.y*d.x);}',
'vec2 rotL(vec2 v,vec4 q){return vec2(q.x*v.x+q.y*v.y,q.x*v.y-q.y*v.x);}',
'vec2 rotW(vec2 v,vec4 q){return vec2(q.x*v.x-q.y*v.y,q.y*v.x+q.x*v.y);}',
'bool segRect(vec2 a,vec2 b,vec4 r){',
' vec2 d=b-a;d=vec2(abs(d.x)<1e-5?1e-5:d.x,abs(d.y)<1e-5?1e-5:d.y);',
' vec2 t0=(r.xy-a)/d;vec2 t1=(r.zw-a)/d;vec2 tn=min(t0,t1);vec2 tf=max(t0,t1);',
' return max(max(tn.x,tn.y),0.0)<=min(min(tf.x,tf.y),1.0);}',
'bool segCirc(vec2 a,vec2 b,vec2 c,float rr){',
' vec2 d=b-a;vec2 f=a-c;float C=dot(f,f)-rr*rr;if(C<=0.0)return true;',
' float A=max(dot(d,d),1e-6);float B=dot(f,d);float disc=B*B-A*C;if(disc<0.0)return false;',
' float t=(-B-sqrt(disc))/A;return t>=0.0&&t<=1.0;}',
'bool rounded(vec2 a,vec2 b,vec4 r,float q){',
' if(segRect(a,b,vec4(r.x,r.y+q,r.z,r.w-q))||segRect(a,b,vec4(r.x+q,r.y,r.z-q,r.w)))return true;',
' return segCirc(a,b,vec2(r.x+q,r.y+q),q)||segCirc(a,b,vec2(r.z-q,r.y+q),q)||segCirc(a,b,vec2(r.x+q,r.w-q),q)||segCirc(a,b,vec2(r.z-q,r.w-q),q);}',
'bool slabL(vec3 o,vec3 d,vec4 r,float q,out float tE,out float tX,out float ax){',
' float dx=abs(d.x)<1e-5?1e-5:d.x;float dy=abs(d.y)<1e-5?1e-5:d.y;float dz=max(d.z,1e-5);',
' float tx0=(r.x-o.x)/dx;float tx1=(r.z-o.x)/dx;float ty0=(r.y-o.y)/dy;float ty1=(r.w-o.y)/dy;',
' float txn=min(tx0,tx1);float txf=max(tx0,tx1);float tyn=min(ty0,ty1);float tyf=max(ty0,ty1);',
' tE=max(txn,tyn);tX=min(min(txf,tyf),(uH-o.z)/dz);ax=txn>tyn?0.0:1.0;',
' if(tX<=1e-3||tE>=tX)return false;',
' if(tE<=1e-3){',
'  if(q<0.5)return false;',
'  vec2 h=abs(o.xy-0.5*(r.xy+r.zw))-0.5*(r.zw-r.xy)+q;',
'  if(length(max(h,0.0))+min(max(h.x,h.y),0.0)-q<=0.0)return false;',
'  tE=1e-3;',
' }',
' if(q<0.5)return true;',
' return rounded((o+d*tE).xy,(o+d*tX).xy,r,q);}',
'bool slabT(vec3 o,vec3 d,vec4 c,vec4 q,out float tE,out float tX,out float ax){',
' return slabL(vec3(toL(o.xy,c,q),o.z),vec3(rotL(d.xy,q),d.z),vec4(-c.zw,c.zw),q.z,tE,tX,ax);}',
'vec2 fres(float ci,float n){',
' float ct=sqrt(max(1.0-(1.0-ci*ci)/(n*n),0.0));',
' float rs=(ci-n*ct)/(ci+n*ct);float rp=(n*ci-ct)/(n*ci+ct);',
' return vec2(rs*rs,rp*rp);}',
'float fresT2(float ci,float n){vec2 R=fres(ci,n);vec2 T=1.0-R;return 0.5*(T.x*T.x+T.y*T.y);}',
'float fresR(float ci,float n){vec2 R=fres(ci,n);return 0.5*(R.x+R.y);}',
'float guideL(vec3 D,vec3 E,vec4 r,float ax,float n,float alpha,out float k,out vec3 X){',
' float Da=ax<0.5?D.x:D.y;float Db=ax<0.5?D.y:D.x;',
' float wa=ax<0.5?(r.z-r.x):(r.w-r.y);float wb=max(ax<0.5?(r.w-r.y):(r.z-r.x),1.0);',
' float b0=ax<0.5?r.y:r.x;float Eb=ax<0.5?E.y:E.x;',
' float db=Db/n;float dz=D.z/n;float da=sqrt(max(1.0-db*db-dz*dz,1e-6));',
' float s=wa/da;',
' float u=Eb-b0+db*s;',
' k=mod(abs(floor(u/wb)),2.0);',
' float f=mod(u,2.0*wb);f=f>wb?2.0*wb-f:f;',
' float xa=(ax<0.5?E.x:E.y)+sign(Da)*wa;float ze=E.z+dz*s;',
' X=ax<0.5?vec3(xa,b0+f,ze):vec3(b0+f,xa,ze);',
' if(ze>uH)return 0.0;',
' return fresT2(abs(Da),n)*exp(-alpha*s);}',
'float guideT(vec3 D,vec3 E,vec4 c,vec4 q,float ax,float n,float alpha,out float k,out vec3 X){',
' vec3 Xl;float t=guideL(vec3(rotL(D.xy,q),D.z),vec3(toL(E.xy,c,q),E.z),vec4(-c.zw,c.zw),ax,n,alpha,k,Xl);',
' X=vec3(rotW(Xl.xy,q)+c.xy,Xl.z);return t;}',
'vec3 thru(vec3 X,vec3 L,float skip){',
' vec3 T=vec3(1.0);',
' for(int j=0;j<N;j++){',
'  if(j>=uCount)break;',
'  if(abs(float(j)-skip)<0.5)continue;',
'  float tE2;float tX2;float ax2;',
'  if(slabT(X,L,uC[j],uQ[j],tE2,tX2,ax2)){T*=0.84*exp(-uAl[j]*(tX2-tE2));}',
' }',
' return T;}',
'bool hit(vec3 O,vec3 D,float skip,out float tE,out float tX,out float ax,out vec4 c,out vec4 q,out vec3 al,out float id){',
' tE=1e9;tX=0.0;ax=0.0;c=vec4(0.0,0.0,1.0,1.0);q=vec4(1.0,0.0,0.0,0.0);al=vec3(0.0);id=-1.0;',
' for(int i=0;i<N;i++){',
'  if(i>=uCount)break;',
'  if(abs(float(i)-skip)<0.5)continue;',
'  float a;float b;float e;',
'  if(slabT(O,D,uC[i],uQ[i],a,b,e)&&a<tE){tE=a;tX=b;ax=e;c=uC[i];q=uQ[i];al=uAl[i];id=float(i);}',
' }',
' return id>-0.5;}',
'vec3 flipd(vec3 L,float fx,float fy){return vec3(fx>0.5?-L.x:L.x,fy>0.5?-L.y:L.y,L.z);}',
'vec3 leg2(vec3 O,vec3 L,float fx,float fy,float skip){',
' vec3 D=flipd(L,fx,fy);',
' float tE;float tX;float ax;vec4 c;vec4 q;vec3 al;float id;',
' if(!hit(O,D,skip,tE,tX,ax,c,q,al,id))return (fx+fy)<0.5?vec3(1.0):vec3(0.0);',
' float fa=ax<0.5?fx:fy;float fb=ax<0.5?fy:fx;',
' if(fa>0.5)return vec3(0.0);',
' vec3 E=O+D*tE;',
' vec3 T;float k;vec3 X;',
' T.r=guideT(D,E,c,q,ax,uIOR.r,al.r,k,X);if(abs(k-fb)>0.5)T.r=0.0;',
' T.b=guideT(D,E,c,q,ax,uIOR.b,al.b,k,X);if(abs(k-fb)>0.5)T.b=0.0;',
' T.g=guideT(D,E,c,q,ax,uIOR.g,al.g,k,X);if(abs(k-fb)>0.5)T.g=0.0;',
' return T*thru(X,L,id);}',
'vec3 direct(vec3 P3,vec3 S){',
' vec3 L=normalize(S-P3);',
' if(L.z<=0.0)return vec3(0.0);',
' vec3 sum=vec3(0.0);',
' for(int qi=0;qi<4;qi++){',
'  float fx=mod(float(qi),2.0);float fy=float(qi/2);',
'  vec3 D=flipd(L,fx,fy);',
'  float tE;float tX;float ax;vec4 bc;vec4 bq;vec3 al;float bi;',
'  if(!hit(P3,D,-1.0,tE,tX,ax,bc,bq,al,bi)){if(qi==0)sum+=vec3(1.0);continue;}',
'  vec3 E=P3+D*tE;',
'  float fa=ax<0.5?fx:fy;float fb=ax<0.5?fy:fx;',
'  vec2 Dl=rotL(D.xy,bq);',
'  float ci=abs(ax<0.5?Dl.x:Dl.y);',
'  vec3 Rf=vec3(fresR(ci,uIOR.r),fresR(ci,uIOR.g),fresR(ci,uIOR.b));',
'  float wa=ax<0.5?2.0*bc.z:2.0*bc.w;',
'  float ct=sqrt(max(1.0-(1.0-ci*ci)/(uIOR.g*uIOR.g),1e-6));',
'  float s2=2.0*wa/ct;',
'  float bb=E.z+s2*L.z/uIOR.g<uH?1.0:0.0;',
'  vec3 Tf=1.0-Rf;',
'  sum+=(Rf+Tf*Tf*Rf*exp(-al*s2)*bb)*leg2(E,L,ax<0.5?1.0-fx:fx,ax<0.5?fy:1.0-fy,bi);',
'  if(fa>0.5)continue;',
'  vec3 T;float k;vec3 X;vec3 m;',
'  T.r=guideT(D,E,bc,bq,ax,uIOR.r,al.r,k,X);m.r=abs(k-fb);',
'  T.b=guideT(D,E,bc,bq,ax,uIOR.b,al.b,k,X);m.b=abs(k-fb);',
'  T.g=guideT(D,E,bc,bq,ax,uIOR.g,al.g,k,X);m.g=abs(k-fb);',
'  vec3 onT=thru(X,L,bi);',
'  vec3 offT=vec3(0.0);',
'  if(m.r+m.g+m.b>0.5)offT=leg2(X,L,ax<0.5?0.0:1.0,ax<0.5?1.0:0.0,bi);',
'  sum+=T*mix(onT,offT,m);',
' }',
' return sum*L.z;}',
'void main(){',
' vec2 P=vec2(gl_FragCoord.x,uRes.y-gl_FragCoord.y)*uPx;',
' for(int i=0;i<N;i++){',
'  if(i>=uCount)break;',
'  vec4 c=uC[i];vec4 q=uQ[i];vec2 Pl=toL(P,c,q);vec2 hs=c.zw;float rq=min(q.z,min(hs.x,hs.y));',
'  vec2 qd=abs(Pl)-hs+rq;float sd=length(max(qd,0.0))+min(max(qd.x,qd.y),0.0)-rq;',
'  if(sd<0.0){',
'   vec2 g=(qd.x>0.0&&qd.y>0.0)?normalize(qd):(qd.x>qd.y?vec2(1.0,0.0):vec2(0.0,1.0));',
'   vec2 sg=vec2(Pl.x>=0.0?1.0:-1.0,Pl.y>=0.0?1.0:-1.0);',
'   P=rotW(Pl+sg*g*(0.5*uPx-sd),q)+c.xy;',
'   break;',
'  }',
' }',
' vec3 P3=vec3(P,0.0);',
' vec3 light=vec3(0.0);float clear=0.0;',
' {',
'  vec3 toS=normalize(uSun-P3);',
'  vec3 t1=normalize(cross(toS,vec3(0.0,0.0,1.0))+vec3(1e-4,0.0,0.0));',
'  vec3 t2=cross(toS,t1);',
'  float a=hash(gl_FragCoord.xy)*6.2831853;float ca=cos(a);float sa=sin(a);',
'  for(int k=0;k<4;k++){',
'   float fk=float(k)*1.5707963;',
'   vec2 o=vec2(cos(fk),sin(fk))*0.5;',
'   o=vec2(o.x*ca-o.y*sa,o.x*sa+o.y*ca);',
'   vec3 Sk=uSun+(t1*o.x+t2*o.y)*uLamp;',
'   light+=direct(P3,Sk);',
'   clear+=max(normalize(Sk-P3).z,0.0);',
'  }',
'  light*=0.25;clear*=0.25;',
' }',
' vec3 V=vec3(1.0);',
' for(int i=0;i<N;i++){',
'  if(i>=uCount)break;',
'  vec4 c=uC[i];vec4 q=uQ[i];vec2 Pl=toL(P,c,q);vec2 hs=c.zw;float rq=q.z;',
'  vec2 qd=abs(Pl)-hs+rq;float d=max(length(max(qd,0.0))+min(max(qd.x,qd.y),0.0)-rq,0.0);',
'  vec2 to=-Pl;float dc=max(length(to),1.0);vec2 u=to/dc;',
'  float rp=abs(hs.x*u.y)+abs(hs.y*u.x);float ra=abs(hs.x*u.x)+abs(hs.y*u.y);',
'  float dphi=2.0*atan(rp,max(dc-ra,1.0));',
'  float F=dphi/6.2831853*(1.0-d/sqrt(d*d+uH*uH));',
'  vec3 Ts=0.88*exp(-uAl[i]*min(2.0*hs.x,2.0*hs.y));',
'  V-=F*(1.0-Ts);',
' }',
' V=max(V,0.0);',
' vec3 full=0.838*(uSunCol*light+uSkyCol*V);',
' vec3 open=0.838*(uSunCol*clear+uSkyCol);',
' vec3 r=full/max(open,vec3(1e-5));',
' float yr=dot(r,vec3(0.2126,0.7152,0.0722));',
' vec3 lin=open*max(vec3(mix(1.0,yr,uOpq))+(r-yr)*uChroma,0.0);',
' float ys=max(dot(lin,vec3(-0.0715,0.6447,0.4267)),0.0);',
' lin=mix(lin,ys*vec3(0.7062,0.9899,1.9656),uBlue);',
' vec3 col=pow(clamp(lin,0.0,1.0),vec3(1.0/2.2));',
' col+=(hash(gl_FragCoord.xy+17.0)-0.5)/255.0;',
' gl_FragColor=vec4(col,1.0);',
'}'
].join('\n');
}
initGL() {
const c = this.canvasRef && this.canvasRef.current;
if (!c) return;
const gl = c.getContext('webgl', { antialias: false, alpha: false, depth: false, stencil: false, preserveDrawingBuffer: false });
if (!gl) return;
const maxU = gl.getParameter(gl.MAX_FRAGMENT_UNIFORM_VECTORS) || 64;
const N = Math.max(4, Math.min(24, Math.floor((maxU - 12) / 3)));
const ext = gl.getExtension('KHR_parallel_shader_compile');
const VS = 'attribute vec2 p;void main(){gl_Position=vec4(p,0.0,1.0);}';
const prog = (fsrc) => {
const vs = gl.createShader(gl.VERTEX_SHADER), fs = gl.createShader(gl.FRAGMENT_SHADER), pr = gl.createProgram();
gl.shaderSource(vs, VS);
gl.compileShader(vs);
gl.shaderSource(fs, fsrc);
gl.compileShader(fs);
gl.attachShader(pr, vs);
gl.attachShader(pr, fs);
gl.bindAttribLocation(pr, 0, 'p');
gl.linkProgram(pr);
return { pr: pr, vs: vs, fs: fs };
};
const sp = prog(this.shaderFS().replace('__N__', String(N)));
const buf = gl.createBuffer();
gl.bindBuffer(gl.ARRAY_BUFFER, buf);
gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]), gl.STATIC_DRAW);
gl.enableVertexAttribArray(0);
gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0);
this._gl = { gl: gl, N: N, ext: ext, sp: sp, ready: false, C: new Float32Array(4 * N), Q: new Float32Array(4 * N), AL: new Float32Array(3 * N) };
}
glReady() {
const G = this._gl;
if (!G || G.dead) return false;
if (G.ready) return true;
const gl = G.gl;
if (G.ext && !gl.getProgramParameter(G.sp.pr, G.ext.COMPLETION_STATUS_KHR)) { this._pendGL = true; return false; }
this._pendGL = false;
if (!gl.getProgramParameter(G.sp.pr, gl.LINK_STATUS)) { console.warn('glass shader', gl.getShaderInfoLog(G.sp.fs) || '', gl.getProgramInfoLog(G.sp.pr) || ''); G.dead = true; return false; }
const u = {};
['uRes', 'uPx', 'uCount', 'uH', 'uSun', 'uSunCol', 'uSkyCol', 'uIOR', 'uBlue', 'uLamp', 'uOpq', 'uChroma'].forEach((n) => { u[n] = gl.getUniformLocation(G.sp.pr, n); });
u.uC = gl.getUniformLocation(G.sp.pr, 'uC[0]');
u.uQ = gl.getUniformLocation(G.sp.pr, 'uQ[0]');
u.uAl = gl.getUniformLocation(G.sp.pr, 'uAl[0]');
G.u = u;
G.ready = true;
gl.useProgram(G.sp.pr);
return true;
}
sizeGL() {
const c = this.canvasRef && this.canvasRef.current;
if (!c) return;
const vw = this._vw || 390, vh = this._vh || 844, px = Math.max(1, Math.round(this.num(this.props.shadowPixel, 3)));
const rw = Math.ceil(vw / px), rh = Math.ceil(vh * 1.5 / px), M = Math.floor((rh * px - vh) / 2 / px) * px;
this._px = px;
this._M = M;
this._rw = rw;
this._rh = rh;
const key = rw + 'x' + rh + 'x' + px;
if (c.__k === key) return;
c.__k = key;
c.width = rw;
c.height = rh;
c.style.width = rw * px + 'px';
c.style.height = rh * px + 'px';
}
astro(ms, lat, lon) {
const rad = Math.PI / 180;
const d = ms / 86400000 + 2440587.5 - 2451545.0;
const eps = (23.439 - 0.0000004 * d) * rad;
const gmst = (((18.697374558 + 24.06570982441908 * d) % 24) + 24) % 24;
const lst = gmst * 15 + lon;
const phi = lat * rad;
const altaz = (ra, dec) => {
const H = (lst * rad) - ra;
const alt = Math.asin(Math.sin(phi) * Math.sin(dec) + Math.cos(phi) * Math.cos(dec) * Math.cos(H));
const az = Math.atan2(-Math.cos(dec) * Math.sin(H), Math.sin(dec) * Math.cos(phi) - Math.cos(dec) * Math.cos(H) * Math.sin(phi));
return { alt: alt, az: (az + 2 * Math.PI) % (2 * Math.PI) };
};
const g = (357.529 + 0.98560028 * d) * rad;
const Ls = (280.459 + 0.98564736 * d + 1.915 * Math.sin(g) + 0.020 * Math.sin(2 * g)) * rad;
return altaz(Math.atan2(Math.cos(eps) * Math.sin(Ls), Math.cos(Ls)), Math.asin(Math.sin(eps) * Math.sin(Ls)));
}
lightParams() {
const main = this.mainRef && this.mainRef.current;
if (!main || !this._vw) return null;
const p = this.props, num = (v, d) => this.num(v, d);
const now = new Date();
let ms = now.getTime();
const live = p.liveClock == null ? true : !!p.liveClock;
const midnight = new Date(now.getTime());
midnight.setHours(0, 0, 0, 0);
if (p.cycleDay) ms = midnight.getTime() + (((performance.now() - this._t0) * 1800 + 5 * 3600000) % 86400000);
else if (!live) ms = midnight.getTime() + num(p.hour, 8) * 3600000;
const A = this.astro(ms, num(p.latitude, 45), -now.getTimezoneOffset() / 4);
const deg = 180 / Math.PI;
const refr = (h) => (h > -1 ? h + 1.02 / Math.tan((h + 10.3 / (h + 5.11)) / deg) / 60 : h);
const am = (h) => 1 / (Math.sin(Math.max(h, 0) / deg) + 0.50572 * Math.pow(Math.max(h, 0) + 6.07995, -1.6364));
const lum = (v) => 0.2126 * v[0] + 0.7152 * v[1] + 0.0722 * v[2];
const ss = (a, b, x) => { const t = Math.min(1, Math.max(0, (x - a) / (b - a))); return t * t * (3 - 2 * t); };
const tR = [0.040, 0.097, 0.243], tA = [0.076, 0.100, 0.134], E0 = 128000;
const ext = (hh) => { const m = am(hh); return [0, 1, 2].map((k) => Math.exp(-(tR[k] + tA[k]) * m)); };
const share = (hh) => { const m = am(hh), sn = Math.sin(hh / deg), e = ext(hh); const D = lum(e.map((v) => E0 * v * sn)); const Sy = lum(tR.map((t) => 0.4 * E0 * sn * (1 - Math.exp(-t * m)))); return D / (D + Sy); };
const H = num(p.towerHeight, 64), Rh = num(p.sunDistance, 900);
const vw = this._vw, vh = this._vh || main.clientHeight;
const Hl = H * (0.5 + Rh / Math.hypot(vw, vh));
const thL = Math.atan2(Hl, Rh) * deg, Lzc = Hl / Math.hypot(Rh, Hl);
const h = refr(A.alt * deg), m = am(h), sh = Math.sin(Math.max(h, 0) / deg), e = ext(h);
const Ds = e.map((v) => (h > 0 ? E0 * v * sh : 0));
const Sk = tR.map((t) => (h > 0 ? 0.4 * E0 * sh * (1 - Math.exp(-t * m)) : 0));
let tw = 0;
if (h >= 6) tw = 0;
else if (h >= 0) tw = 500 * (1 - h / 6);
else if (h >= -6) tw = Math.pow(10, 2.7 + 0.44 * h);
else if (h >= -18) tw = Math.pow(10, 0.06 + 0.28 * (h + 6));
const twc = [0.55, 0.70, 1.0], twY = lum(twc);
const moon = 0.27, mc = [1.0, 0.96, 0.88];
const eL = ext(thL), cL = eL.map((v) => v / lum(eL));
const Ac = [0, 1, 2].map((k) => Sk[k] + tw * twc[k] / twY + 0.0005);
const Kc = [0, 1, 2].map((k) => Ds[k] + tw * cL[k] + moon * mc[k]);
const I = [0, 1, 2].map((k) => Ds[k] + Ac[k] + moon * mc[k]);
const Y = Math.max(lum(I), 1e-6);
const wb = I.map((v) => Math.min(2.5, Math.max(0.4, Math.pow(Y / Math.max(v, 1e-9), 0.7))));
const Yt = 0.03 + 0.808 * Math.pow(ss(-1.5, 3.0, Math.log10(Y)), 1.6);
const Lst = (y) => (y > 0.008856 ? 116 * Math.cbrt(y) - 16 : 903.3 * y);
const Linv = (l) => (l > 8 ? Math.pow((l + 16) / 116, 3) : l / 903.3);
const gap = Lst(0.838) - Lst((1 - share(thL)) * 0.838);
const kap = Math.max(share(Math.max(h, thL)), 1 - Linv(Math.max(0, Lst(Yt) - gap)) / Yt);
const nrm = (v) => { const w = v.map((x, k) => x * wb[k]); const l = Math.max(lum(w), 1e-12); return w.map((x) => x / l); };
const ck = nrm(Kc), ca = nrm(Ac);
const sc = ck.map((v) => v * kap * Yt / (0.838 * Lzc));
const sk = ca.map((v) => v * (1 - kap) * Yt / 0.838);
const illum = [0, 1, 2].map((k) => Yt * (kap * ck[k] + (1 - kap) * ca[k]) / 0.838);
const beta = 1 - ss(-2, 0.6, Math.log10(0.838 * Y / Math.PI));
const st = main.scrollTop;
const S = [vw / 2 + Rh * Math.sin(A.az), st + vh / 2 - Rh * Math.cos(A.az), Hl];
return { S: S, H: H, Rh: Rh, opq: Math.min(1, Math.max(0, num(p.glassOpacity, 60) / 100)), chroma: Math.max(0, num(p.shadowColor, 100) / 100), lamp: num(p.lampSize, 160), sc: sc, sk: sk, illum: illum, beta: beta, Kd: sc.map((v) => 0.838 * v), st: st, Lzc: Lzc };
}
occ(P, L, self, H) {
const T = [1, 1, 1], els = this._els || [];
for (let k = 0; k < els.length; k++) {
if (k === self) continue;
const r = els[k].r;
let t0 = 1e-3, t1 = (H - P[2]) / L[2];
for (let d = 0; d < 2 && t1 > t0; d++) {
const o = P[d], v = L[d];
if (Math.abs(v) < 1e-9) { if (o < r[d] || o > r[d + 2]) t1 = -1; continue; }
let a = (r[d] - o) / v, b = (r[d + 2] - o) / v;
if (a > b) { const x = a; a = b; b = x; }
t0 = Math.max(t0, a);
t1 = Math.min(t1, b);
}
if (t1 > t0) for (let c = 0; c < 3; c++) T[c] *= 1 - this._opq * (1 - 0.84 * Math.exp(-els[k].a[c] * (t1 - t0)));
}
return T;
}
wallLight(r, ax, S, H, self) {
const n = 1.5168, N = 12;
const lo = r[ax], hi = r[ax + 2], blo = r[1 - ax], bhi = r[3 - ax];
const near = S[ax] > (lo + hi) / 2, wpos = near ? hi : lo, sg = near ? 1 : -1;
const acc = [0, 0, 0];
let da = 0, dn = 0;
for (let j = 0; j < N; j++) {
const b = blo + (j + 0.5) / N * (bhi - blo);
const P = ax ? [b, wpos, H / 2] : [wpos, b, H / 2];
const v = [S[0] - P[0], S[1] - P[1], S[2] - P[2]];
const len = Math.hypot(v[0], v[1], v[2]);
const L = [v[0] / len, v[1] / len, v[2] / len];
const ci = sg * L[ax];
if (ci <= 0 || L[2] <= 0) continue;
const ct = Math.sqrt(Math.max(1e-6, 1 - (1 - ci * ci) / (n * n)));
const rs = (ci - n * ct) / (ci + n * ct), rp = (n * ci - ct) / (n * ci + ct);
const w = ci * (1 - 0.5 * (rs * rs + rp * rp)) * L[2] / (n * ct);
const tr = this.occ(P, L, self, H);
for (let c = 0; c < 3; c++) acc[c] += w * tr[c] / N;
da += ct;
dn++;
}
return dn ? { acc: acc, da: da / dn, near: near, span: hi - lo } : null;
}
inkFns(beta) {
const bt = [0.7062, 0.9899, 1.9656];
const pk = (c) => { const ys = Math.max(0, -0.0715 * c[0] + 0.6447 * c[1] + 0.4267 * c[2]); return c.map((v, k) => v + (ys * bt[k] - v) * beta); };
const enc = (v) => Math.round(255 * Math.pow(Math.min(1, Math.max(0, v)), 1 / 2.2));
const rgb = (c) => 'rgb(' + enc(c[0]) + ',' + enc(c[1]) + ',' + enc(c[2]) + ')';
const s01 = (c) => c.map((v) => Math.pow(Math.min(1, Math.max(0, v)), 1 / 2.2));
const over = (a, g) => {
const al = Math.max(g[0], g[1], g[2]);
if (al <= 0.5 / 255) return 'rgba(0,0,0,0)';
return 'rgba(' + a.map((ak, k) => Math.round(255 * Math.min(1, ak + g[k] * (1 - ak) / al))).join(',') + ',' + al.toFixed(3) + ')';
};
return { pk: pk, rgb: rgb, s01: s01, over: over };
}
glow(Lp) {
this._opq = Lp.opq;
const S = Lp.S, H = Lp.H, Kd = Lp.Kd, f = this.inkFns(Lp.beta), st = Lp.st;
const items = (this._els || []).map((e, i) => ({ e: e, r: e.r, self: i })).concat((this._lit || []).map((e) => ({ e: e, r: [e.rel[0], e.rel[1] + st, e.rel[2], e.rel[3] + st], self: -1 }))).concat((this._inner || []).map((e) => ({ e: e, r: e.c ? e.rel : [e.rel[0], e.rel[1] + st, e.rel[2], e.rel[3] + st], self: e.self })));
for (let i = 0; i < items.length; i++) {
const e = items[i].e, r = items[i].r, al = e.a;
const dep = al.map((a) => (1 - Math.exp(-a * H)) / (a * H));
const layers = [];
for (let ax = 0; ax < 2; ax++) {
const wl = this.wallLight(r, ax, S, H, items[i].self);
if (!wl) continue;
const stops = [];
for (let q = 0; q <= 5; q++) {
const s = wl.span * q / 5;
stops.push(f.over(e.base || [1, 1, 1], f.s01(f.pk([0, 1, 2].map((c) => Kd[c] * wl.acc[c] * dep[c] * Math.exp(-al[c] * s / wl.da))))) + ' ' + s.toFixed(1) + 'px');
}
layers.push('linear-gradient(' + (ax ? (wl.near ? 'to top' : 'to bottom') : (wl.near ? 'to left' : 'to right')) + ', ' + stops.join(', ') + ')');
}
const css = layers.length ? layers.join(', ') : 'none';
this.setStyle(e.el, 'backgroundImage', css);
}
}
barLight(Lp) {
this._opq = Lp.opq;
const S = Lp.S, H = Lp.H, Kd = Lp.Kd, G = Lp.illum, f = this.inkFns(Lp.beta), st = Lp.st;
const stops = [[0x84, 0x8D, 0xB3, 0], [0x5D, 0x73, 0x9B, 0.30], [0x49, 0x63, 0x7C, 0.55], [0x3B, 0x55, 0x5A, 0.78], [0x2D, 0x48, 0x39, 1]];
const lin = (s) => [0, 1, 2].map((k) => Math.pow(s[k] / 255, 2.2));
const ang = 125 * Math.PI / 180, dx = Math.sin(ang), dy = -Math.cos(ang);
const body = (sl, x, y) => {
const len = Math.abs(sl.w * dx) + Math.abs(sl.h * dy);
const t = Math.min(1, Math.max(0, ((x - sl.w / 2) * dx + (y - sl.h / 2) * dy) / len + 0.5));
let i = 0;
while (i < stops.length - 2 && t > stops[i + 1][3]) i++;
const a = stops[i], b = stops[i + 1], u = (t - a[3]) / (b[3] - a[3]);
return lin([0, 1, 2].map((k) => a[k] + (b[k] - a[k]) * u));
};
const base = 'linear-gradient(125deg, ' + stops.map((s) => f.rgb(f.pk(lin(s).map((v, k) => v * G[k]))) + ' ' + Math.round(s[3] * 100) + '%').join(', ') + ')';
const M = 8;
const slabs = this._slabs || [];
for (let j = 0; j < slabs.length; j++) {
const sl = slabs[j], o = sl.c ? 0 : st, r = [sl.x0, sl.y0 + o, sl.x0 + sl.w, sl.y0 + sl.h + o];
const layers = [];
for (let ax = 0; ax < 2; ax++) {
const wl = this.wallLight(r, ax, S, H, -1);
if (!wl) continue;
const A = [0, 0, 0], pts = [];
let prev = null;
for (let q = 0; q <= M; q++) {
const s = wl.span * q / M, pos = wl.near ? wl.span - s : s;
const al = body(sl, ax ? sl.w / 2 : pos, ax ? pos : sl.h / 2).map((v) => -Math.log(Math.max(v, 1e-3)) / H);
if (prev) for (let k = 0; k < 3; k++) A[k] += 0.5 * (al[k] + prev[k]) * wl.span / M;
prev = al;
const col = [0, 1, 2].map((k) => Kd[k] * wl.acc[k] * (1 - Math.exp(-al[k] * H)) / (al[k] * H) * Math.exp(-A[k] / wl.da));
const bs = f.s01(f.pk(body(sl, ax ? sl.w / 2 : pos, ax ? pos : sl.h / 2).map((v, k) => v * G[k])));
pts.push(f.over(bs, f.s01(f.pk(col))) + ' ' + s.toFixed(1) + 'px');
}
layers.push('linear-gradient(' + (ax ? (wl.near ? 'to top' : 'to bottom') : (wl.near ? 'to left' : 'to right')) + ', ' + pts.join(', ') + ')');
}
sl.css = layers.concat([base]).join(', ');
}
const cells = this._cells || [];
for (let i = 0; i < cells.length; i++) {
const c = cells[i], el = c.el, bs = c.sl.w + 'px ' + c.sl.h + 'px', bp = (-c.dx) + 'px ' + (-c.dy) + 'px';
this.setStyle(el, 'backgroundImage', c.sl.css);
this.setStyle(el, 'backgroundSize', bs);
this.setStyle(el, 'backgroundPosition', bp);
}
}
draw(withGlow) {
const main = this.mainRef.current, c = this.canvasRef.current;
if (!main || !c || !this._bodies) return;
const Lp = this.lightParams();
if (!Lp) return;
this._lp = Lp;
if (withGlow) { this.glow(Lp); this.barLight(Lp); }
const gc = this.inkFns(Lp.beta), cz = Lp.Lzc;
const floor = gc.rgb(gc.pk([0, 1, 2].map((k) => 0.838 * (Lp.sc[k] * cz + Lp.sk[k]))));
this.setStyle(main, 'backgroundColor', floor);
if (!this.glReady()) return;
const G = this._gl, gl = G.gl, u = G.u, vw = this._vw, px = this._px, rw = this._rw, rh = this._rh, chc = rh * px;
const ctop = Math.floor((Lp.st - this._M) / px) * px;
if (this._ctop !== ctop) { c.style.transform = 'translate3d(0,' + ctop + 'px,0)'; this._ctop = ctop; }
const tw = [];
this._bodies.forEach((b) => {
if (!b.alive || !b.glass || b.space !== 'c') return;
const r = Math.hypot(b.hw, b.hh);
const dx = Math.max(0, Math.abs(b.x - vw / 2) - vw / 2 - r), dy = Math.max(0, Math.abs(b.y - ctop - chc / 2) - chc / 2 - r);
b._d = dx * dx + dy * dy;
tw.push(b);
});
tw.sort((p, q) => p._d - q._d);
const n = Math.min(tw.length, G.N), ab = {};
for (let i = 0; i < n; i++) {
const b = tw[i];
G.C[4 * i] = b.x; G.C[4 * i + 1] = b.y - ctop; G.C[4 * i + 2] = b.hw; G.C[4 * i + 3] = b.hh;
G.Q[4 * i] = Math.cos(b.a); G.Q[4 * i + 1] = Math.sin(b.a); G.Q[4 * i + 2] = b.el.__shg ? b.el.__shg.req : b.rad; G.Q[4 * i + 3] = 0;
const al = ab[b.glass] || (ab[b.glass] = this.kindAbs(b.glass, Lp.H));
G.AL[3 * i] = al[0]; G.AL[3 * i + 1] = al[1]; G.AL[3 * i + 2] = al[2];
}
gl.viewport(0, 0, rw, rh);
gl.uniform2f(u.uRes, rw, rh);
gl.uniform1f(u.uPx, px);
gl.uniform1i(u.uCount, n);
gl.uniform4fv(u.uC, G.C);
gl.uniform4fv(u.uQ, G.Q);
gl.uniform3fv(u.uAl, G.AL);
gl.uniform1f(u.uH, Lp.H);
gl.uniform3f(u.uSun, Lp.S[0], Lp.S[1] - ctop, Lp.S[2]);
gl.uniform3f(u.uSunCol, Lp.sc[0], Lp.sc[1], Lp.sc[2]);
gl.uniform3f(u.uSkyCol, Lp.sk[0], Lp.sk[1], Lp.sk[2]);
gl.uniform3f(u.uIOR, 1.5143, 1.5168, 1.5224);
gl.uniform1f(u.uBlue, Lp.beta);
gl.uniform1f(u.uLamp, Lp.lamp);
gl.uniform1f(u.uOpq, Lp.opq);
gl.uniform1f(u.uChroma, Lp.chroma);
gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
}
data() {
if (this._D) return this._D;
const sun = [0, 0, .28, .55, .62, .45, .72, .5, .66, .38, .9, .52, .6, .48, .78, .55, .2, 0, 0, 0, 0, 0, 0, 0];
const sat = [0, 0, .2, .5, .7, .85, .6, .4, .5, .3, .45, .55, .35, .3, .62, .5, .4, .25, .1, 0, 0, 0, 0, 0];
const D = {
days: [
{ id: 'sun', name: 'SUNDAY', ab: 'SUN', date: 'NOV 15', taps: 2 },
{ id: 'sat', name: 'SATURDAY', ab: 'SAT', date: 'NOV 14', taps: 1 },
{ id: 'fri', name: 'FRIDAY', ab: 'FRI', date: 'NOV 13', taps: 0 },
{ id: 'thu', name: 'THURSDAY', ab: 'THU', date: 'NOV 12', taps: 1 },
{ id: 'wed', name: 'WEDNESDAY', ab: 'WED', date: 'NOV 11', taps: 0 },
{ id: 'tue', name: 'TUESDAY', ab: 'TUE', date: 'NOV 10', taps: 0 },
{ id: 'mon', name: 'MONDAY', ab: 'MON', date: 'NOV 9', taps: 1 }
],
pages: {
sun: {
shares: sun, taps: [609, 877],
entry: ['Dale quoted the culvert pipe: $340 for 20 ft, $490 for 30 ft.', 'Propane, locked rate or month to month, is still open.'],
claims: [
{ who: 'HEARD · DALE', text: 'Dale brings the gravel Wednesday and dumps it by the culvert, not at the top of the drive.' },
{ who: 'HEARD · YOU, DALE', text: 'You said fifty yards of gravel and Dale said fifty it is. You typed 15 yards on Nov 2.' }
],
items: [
['a', '07:02', 'Morning. Friday’s 28 orders are still waiting on your go-ahead, $760 in all.'],
['u', '07:10', 'hold them till monday'],
['h', '09:14', 'MARCUS', 'the culvert’s half full of leaves again'],
['h', '14:08', 'DALE', 'How much you want?'],
['h', '14:08', 'YOU', 'fifty should do it.'],
['h', '14:09', 'DALE', 'The twenty foot culvert pipe three forty, the thirty foot is four ninety.'],
['t', 'sun1409'],
['h', '14:09', 'YOU', 'Have them dump the gravel down by the culvert, not at the top of the drive.'],
['h', '14:10', 'DALE', 'So about that gravel delivery, I can bring it Wednesday.'],
['u', '16:02', 'get two boxes of the 3-inch deck screws for pickup monday'],
['t', 'sun1837'],
['u', '20:15', 'what did dale quote for the culvert pipe'],
['a', '20:15', '$340 for the 20 ft and $490 for the 30 ft. Dale said it at 2:09pm today.']
]
},
sat: {
shares: sat, taps: [331],
entry: ['Marcus borrows the flatbed this weekend to haul the joists.', 'Get the 3-inch deck screws; the 2½ won’t bite through the joist.', 'You told Ana you’d bring the canning jars Sunday.'],
claims: [],
items: [
['h', '07:20', 'ANA', 'Tell your mom I’ll bring the canning jars Sunday.'],
['h', '07:21', 'YOU', 'Sunday, okay.'],
['h', '09:31', 'MARCUS', 'Get the three inch deck screws, the two and a half won’t bite through the joist.'],
['t', 'sat0931'],
['h', '09:31', 'YOU', 'Three inch deck screws, okay.'],
['h', '09:32', 'MARCUS', 'Can I borrow the flatbed this weekend to haul the joists?'],
['h', '09:32', 'YOU', 'Sure.'],
['u', '09:40', 'remind me about screws at the store'],
['a', '09:40', 'I will, next time you’re there.']
]
},
thu: { items: [['t', 'thu0829']] },
mon: { items: [['t', 'mon1712']] }
},
taps: {
sun1837: { day: 'sun', time: '18:37', text: 'Propane: locked rate or month to month, still undecided.', heard: [] },
sun1409: { day: 'sun', time: '14:09', text: 'Dale quoted the culvert pipe: $340 for 20 ft, $490 for 30 ft.', heard: [['14:08', 'DALE', 'How much you want?'], ['14:08', 'YOU', 'fifty should do it.'], ['14:09', 'DALE', 'The twenty foot culvert pipe three forty, the thirty foot is four ninety.'], ['14:09', 'YOU', 'Have them dump the gravel down by the culvert, not at the top of the drive.'], ['14:10', 'DALE', 'So about that gravel delivery, I can bring it Wednesday.']] },
sat0931: { day: 'sat', time: '09:31', text: 'Marcus: get the 3-inch deck screws; the 2½ won’t bite through the joist.', heard: [['09:31', 'MARCUS', 'Get the three inch deck screws, the two and a half won’t bite through the joist.'], ['09:31', 'YOU', 'Three inch deck screws, okay.'], ['09:32', 'MARCUS', 'Can I borrow the flatbed this weekend to haul the joists?'], ['09:32', 'YOU', 'Sure.']] },
thu0829: { day: 'thu', time: '08:29', text: 'Marcus: the lumber lands Monday morning, by the garage.', heard: [] },
mon1712: { day: 'mon', time: '17:12', text: 'Ana wants the canning jars back by Sunday.', heard: [] }
},
tapOrder: ['sun1837', 'sun1409', 'sat0931', 'thu0829', 'mon1712'],
tasks: [
{ k: 'q1', label: 'QUESTION', time: '18:40', text: 'Propane: locked rate or month to month?' },
{ k: 'q2', label: 'QUESTION', time: '14:31', text: 'Who is the second voice at 2:09pm?' },
{ k: 'd1', label: 'DRAFT', time: '16:02', text: 'Send the 28 Friday orders', meta: '28 invoices · $760' },
{ k: 'd2', label: 'DRAFT', time: '16:05', text: 'Order from the lumberyard', meta: '2 × 3-inch deck screws, 5 lb box · $58.40' },
{ k: 'k1', label: 'KEPT', time: '09:00', text: 'When Dale brings up the gravel delivery, ask about the culvert pipe.', user: true },
{ k: 'k2', label: 'KEPT', time: '08:12', text: 'When the well pump comes up, the warranty is in the blue folder.', user: true }
],
props: [
{ id: 'p1', tag: 'BREAKAGE', text: 'The transcriber’s new release labels speakers differently.', meta: 'REPLAY · 3 PAGES CHANGE', acts: ['approve'] },
{ id: 'p2', tag: 'SECURITY', text: 'Tailscale has a security patch out.', meta: 'REPLAY · NO CHANGES', acts: ['approve', 'deploy'] },
{ id: 'p3', tag: 'SECURITY', text: 'An Omi firmware update is out.', meta: 'REPLAY · NO CHANGES', acts: ['approve'] },
{ id: 'p4', tag: 'IDEA', text: 'Search could suggest the taps near a day you open.', meta: 'REPLAY · NO CHANGES', acts: ['approve'] },
{ id: 'p5', tag: 'STANDING', text: 'The Thursday pickup list to Priya: 14 of 14 sent as drafted.', acts: ['grant'] }
],
feeds: [['MAIL', 'CONNECTED', '22:52 · NOV 15'], ['CALENDAR', 'CONNECTED', '22:40 · NOV 15'], ['TEXTS', 'NOT CONNECTED', '']],
system: [['SERVER', 'v0.0.1 · 6dc422c'], ['STORAGE', 'THIS DISK · 51.2 GB FREE · 2900 DAYS'], ['BACKUP', 'NIGHTLY', '03:00 · NOV 15'], ['RESTORE', 'OK · 41 TURNS · 230 HEARD', '03:20'], ['UPDATES', 'NOT SET', ''], ['MODEL', 'ANSWERED', '20:15']],
spend: [['NOV 15', '120.3K', '22.1K', '80K'], ['NOV 14', '98.2K', '18.4K', '64K'], ['NOV 13', '143.9K', '25.3K', '91K']],
sections: [['proposals', 'PROPOSALS'], ['model', 'MODEL'], ['pair', 'PAIR'], ['feeds', 'FEEDS'], ['system', 'SYSTEM'], ['spend', 'SPEND']],
roles: [['main', 'MAIN'], ['sub', 'SUB'], ['standin', 'STAND-IN'], ['fallback', 'FALLBACK']],
models: ['claude-opus-5-5', 'claude-sonnet-5-5', 'claude-haiku-5-5', 'claude-fable-5-2']
};
this._D = D;
return D;
}
corpus() {
const D = this.data(), st = this.state || {}, out = { said: [], heard: [], taps: [] };
const ab = {};
D.days.forEach((d) => { ab[d.id] = d.ab; });
Object.keys(D.pages).forEach((id) => {
(D.pages[id].items || []).forEach((it) => {
let open = () => this.go('day', { day: id }, 'push');
if (it[0] === 'h') {
const items = D.pages[id].items;
items.forEach((t2, ti) => { if (t2[0] === 't' && D.taps[t2[1]].heard.some((h) => h[0] === it[1] && h[2] === it[3])) { const key = 'day:' + id + ':' + ti; open = () => this.go('day', { day: id, tapOpen: Object.assign({}, (this.state || {}).tapOpen || {}, { [key]: true }) }, 'push'); } });
}
if (it[0] === 'u') out.said.push({ label: 'YOU', when: it[1] + ' · ' + ab[id], text: it[2], sans: true, wt: 500, open: open });
else if (it[0] === 'a') out.said.push({ label: 'PLEBIAN', when: it[1] + ' · ' + ab[id], text: it[2], sans: false, open: open });
else if (it[0] === 'h') out.heard.push({ label: 'HEARD · ' + it[2], when: it[1] + ' · ' + ab[id], text: it[3], sans: true, wt: 400, open: open });
});
});
(st.sent || []).forEach((m) => out.said.push({ label: 'YOU', when: m.time, text: m.text, sans: true, wt: 500, open: () => this.go('chat') }));
D.tapOrder.forEach((id) => { const t = D.taps[id]; out.taps.push({ label: '', when: t.time + ' · ' + ab[t.day], text: t.text, tap: true, sans: false, open: () => this.go('taps', { jtab: 'taps', tapOpen: Object.assign({}, (this.state || {}).tapOpen || {}, { ['taps:' + id]: true }) }) }); });
return out.said.concat(out.heard, out.taps);
}
send() {
const inp = this.msgRef.current, text = inp ? inp.value.trim() : '';
if (!text) return;
const st = this.state || {}, sent = st.sent || [], k = 'chat:s' + sent.length, qk = k + 'q';
const comp = this.pose('chat:comp');
if (comp) this._spawn[k] = Object.assign({ space: 'v' }, comp);
const now = new Date(), pad = (v) => (v < 10 ? '0' : '') + v;
inp.value = '';
this._atBottom = true;
this.snap(null);
this.setState({ sent: sent.concat([{ k: k, qk: qk, text: text, time: pad(now.getHours()) + ':' + pad(now.getMinutes()) + ' · ' + ['SUN', 'MON', 'TUE', 'WED', 'THU', 'FRI', 'SAT'][now.getDay()] + ' ' + ['JAN', 'FEB', 'MAR', 'APR', 'MAY', 'JUN', 'JUL', 'AUG', 'SEP', 'OCT', 'NOV', 'DEC'][now.getMonth()] + ' ' + now.getDate(), q: st.quote || null }]), quote: null });
}
saveNote(tid, inp) {
const text = inp ? inp.value.trim() : '';
if (!text) return;
const st = this.state || {}, notes = Object.assign({}, st.notes || {}), list = (notes[tid] || []).slice();
const now = new Date(), pad = (v) => (v < 10 ? '0' : '') + v;
list.push({ text: text, time: pad(now.getHours()) + ':' + pad(now.getMinutes()) });
notes[tid] = list;
inp.value = '';
this.snap(null);
this.setState({ notes: notes });
}
archiveProp(id) {
const s = this.state || {};
this.setState({ arch: Object.assign({}, s.arch || {}, { [id]: Date.now() }) });
}
toggleSec(id) {
const st = this.state || {}, so = Object.assign({}, st.sec || {});
if (so[id]) { this.shrink('set:h:' + id, () => { const s2 = Object.assign({}, (this.state || {}).sec || {}); delete s2[id]; this.setState({ sec: s2, psel: id === 'proposals' ? null : (this.state || {}).psel }); }); return; }
so[id] = true;
this.snap(null);
this.setState({ sec: so });
}
toggleTap(k) {
const st = this.state || {}, to = Object.assign({}, st.tapOpen || {});
if (to[k]) { this.shrink(k, () => { const t2 = Object.assign({}, (this.state || {}).tapOpen || {}); delete t2[k]; this.setState({ tapOpen: t2 }); }); return; }
to[k] = true;
this.snap(null);
this.setState({ tapOpen: to });
}
renderVals() {
['rootRef', 'pillRef', 'rowRef', 'headRef', 'backRef', 'mainRef', 'wrapRef', 'canvasRef', 'msgRef', 'noteRef', 'keysRef'].forEach((k) => { if (!this[k]) this[k] = { current: null }; });
const st = this.state || {}, scr = st.screen || 'chat', D = this.data(), lv = st.lv || {};
const sec = { omi: 'omi', chat: 'chat', browser: 'chat', days: 'journal', taps: 'journal', day: 'journal', tasks: 'tasks', settings: 'settings', archive: 'settings' }[scr] || 'chat';
const open = !!st.nav, stack = st.stack || [scr];
const vis = {}, pe = {}, navc = {}, cur = {};
['chat', 'browser', 'omi', 'days', 'taps', 'day', 'tasks', 'settings', 'archive'].forEach((s) => { vis[s] = s === scr ? 'visible' : 'hidden'; pe[s] = s === scr ? 'auto' : 'none'; });
['omi', 'chat', 'journal', 'tasks', 'settings'].forEach((s) => { navc[s] = sec === s ? '#FFFFFF' : 'rgba(255,255,255,.62)'; cur[s] = sec === s ? 'page' : 'false'; });
const showBack = stack.length > 1 && !open;
const leave = (k) => { const v = lv[k]; return v ? { pos: 'absolute', lx: v[0] + 'px', ty: v[1] + 'px', wd: v[2] + 'px', lv: '1' } : { pos: 'relative', lx: 'auto', ty: 'auto', wd: 'auto', lv: '0' }; };
const ab = {};
D.days.forEach((d) => { ab[d.id] = d; });
const quote = st.quote || null;
const q = (st.query || '').trim().toLowerCase();
const found = q ? this.corpus().filter((r) => (r.text + ' ' + r.label).toLowerCase().indexOf(q) >= 0) : [];
const res = (pre) => found.map((r, i) => ({ k: pre + ':r' + i, label: r.label, when: r.when, text: r.text, tap: !!r.tap, sans: !!r.sans, mono: !r.sans, wt: r.wt || 400, kind: r.tap || !r.sans ? 'clear' : (r.wt === 500 ? 'orange' : 'blue'), bg: r.tap || !r.sans ? '#F5F5F5' : (r.wt === 500 ? '#FFCFB8' : '#CCE3F1'), open: r.open }));
const line = (id) => { const pg = D.pages[id] || {}; if (pg.entry && pg.entry.length) return pg.entry[0]; const t = (pg.items || []).filter((it) => it[0] === 't')[0]; return t ? D.taps[t[1]].text : ''; };
const tapOpen = st.tapOpen || {}, plays = st.play || {}, notes = st.notes || {};
const waveFor = (tid) => {
const seed = D.tapOrder.indexOf(tid) + 1, out = [];
for (let i = 0; i < 40; i++) {
const v = .18 + .78 * Math.abs(Math.sin(i * .61 + seed) * Math.cos(i * .17 + .4 + seed * .7));
const h = Math.max(2, Math.round(v * 9) * 3);
out.push({ left: (i / 40 * 100).toFixed(3), w: (100 / 40 * .55).toFixed(3), h: h, top: ((27 - h) / 2).toFixed(1) });
}
return out;
};
const tapItem = (k, tid, label) => {
const t = D.taps[tid], on = !!tapOpen[k], pl = !!plays[tid];
return { k: k, label: label, text: t.text, show: on, open: on ? 'true' : 'false', rot: on ? 180 : 0, tlabel: on ? 'Close tap' : 'Open tap', toggle: () => this.toggleTap(k),
wave: waveFor(tid), playing: pl, paused: !pl, playLabel: pl ? 'Pause' : 'Play', playPressed: pl ? 'true' : 'false',
play: () => { const p2 = Object.assign({}, (this.state || {}).play || {}); p2[tid] = !p2[tid]; this.setState({ play: p2 }); },
heard: t.heard.map((h) => ({ who: h[1], time: h[0], text: h[2] })), notes: (notes[tid] || []).map((n) => ({ text: n.text, time: n.time })),
noteKey: (e) => { if (e.key === 'Enter') { e.preventDefault(); this.saveNote(tid, e.target); } },
save: (e) => { const box = e.currentTarget && e.currentTarget.parentNode; this.saveNote(tid, box ? box.querySelector('input') : null); } };
};
const did = st.day || 'sun', pg = D.pages[did] || {}, dm = ab[did] || D.days[0];
const dayItems = (pg.items || []).map((it, i) => ({ it: it, i: i })).filter((o) => o.it[0] !== 'h').map((o) => {
const it = o.it, k = 'day:' + did + ':' + o.i, L = leave(it[0] === 'h' ? k : '');
const r = { k: k, isT: it[0] === 't', isH: it[0] === 'h', isU: it[0] === 'u', isA: it[0] === 'a', pos: L.pos, lx: L.lx, ty: L.ty, wd: L.wd, lv: L.lv, time: '', who: '', text: '', label: '' };
if (r.isT) Object.assign(r, tapItem(k, it[1], D.taps[it[1]].time));
else {
Object.assign(r, { show: false, open: 'false', rot: 0, tlabel: '', toggle: null, wave: [], playing: false, paused: true, playLabel: '', playPressed: 'false', play: null, heard: [], notes: [], noteKey: null, save: null });
if (r.isH) { r.time = it[1]; r.who = it[2]; r.text = it[3]; }
else { r.time = it[1]; r.text = it[2]; }
}
return r;
});
const done = st.done || {}, so = st.sec || {}, C = { green: '#CCF4DD', yellow: '#FEFFC8', red: '#FFC0B4' };
const role = st.role || 'main', models = Object.assign({ main: 'claude-sonnet-5-5' }, st.models || {});
const cyc = (r) => () => {
const s = this.state || {}, ms = Object.assign({ main: 'claude-sonnet-5-5' }, s.models || {});
const seq = r === 'main' ? D.models : [null].concat(D.models), i = seq.indexOf(ms[r] || null);
ms[r] = seq[(i + 1) % seq.length];
this.setState({ models: ms });
};
const secs = {};
D.sections.forEach((s) => {
const id = s[0], on = !!so[id];
secs[id] = { k: 'set:h:' + id, title: s[1], open: on ? 'true' : 'false', show: on, rot: on ? 180 : 0, label: (on ? 'Close ' : 'Open ') + s[1].toLowerCase(), toggle: () => this.toggleSec(id) };
});
const pending = D.props.filter((p) => !done[p.id]).length, psel = st.psel || null, asel = st.asel || null, arch = st.arch || {};
const stop = (e) => { if (e && e.stopPropagation) e.stopPropagation(); };
const talk = (p, bg) => this.go('chat', { quote: { who: p.tag, when: '', bg: bg, text: p.text, kind: 'proposal' } });
const propItem = (p, d, sel, bg, select) => ({ k: 'set:p:' + p.id, id: p.id, tag: p.tag, text: p.text, meta: p.meta || '', bg: bg,
status: d === 'approved' ? 'APPROVED' : d === 'denied' ? 'DENIED' : 'PENDING', cursor: d ? 'default' : 'pointer', role: d ? 'group' : 'button', tab: d ? -1 : 0,
open: sel ? 'true' : 'false', sc: sel ? 1 : 0, pe: sel ? 'auto' : 'none', ctab: sel ? 0 : -1,
select: select, key: (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); select(); } } });
const L = (k) => leave(k);
return {
rootRef: this.rootRef, pillRef: this.pillRef, rowRef: this.rowRef, headRef: this.headRef, backRef: this.backRef, mainRef: this.mainRef, wrapRef: this.wrapRef, canvasRef: this.canvasRef, msgRef: this.msgRef, noteRef: this.noteRef, keysRef: this.keysRef,
vis: vis, pe: pe, navc: navc, cur: cur,
navOpen: open ? 'true' : 'false',
navTab: open ? 0 : -1,
handFlip: open ? -1 : 1,
backX: showBack ? 0 : 54,
backTab: showBack ? 0 : -1,
backHidden: showBack ? 'false' : 'true',
headPadR: open ? 0 : 10,
toggleNav: () => this.setState({ nav: !(this.state && this.state.nav) }),
goOmi: () => this.go('omi'),
goChat: () => this.go('chat'),
goJournal: () => this.go(st.jtab || 'days'),
goTasks: () => this.go('tasks'),
goSettings: () => this.go('settings'),
goArchive: () => this.go('archive', null, 'push'),
goBack: () => this.back(),
goDays: () => this.go('days', { jtab: 'days' }),
goTaps: () => this.go('taps', { jtab: 'taps' }),
goBrowser: () => this.go('browser', null, 'push'),
onScroll: () => {
const m = this.mainRef.current, sc = (this.state || {}).screen || 'chat';
if (m && !this._inLayout && sc === 'chat') this._atBottom = m.scrollTop + m.clientHeight >= m.scrollHeight - 2;
this._scrolled = true;
this.kick();
},
sent: (st.sent || []).map((m) => ({ k: m.k, text: m.text, time: m.time, q: !!m.q, qwho: m.q ? m.q.who : '', qwhen: m.q ? m.q.when || '' : '', qtext: m.q ? m.q.text : '', qbg: m.q ? m.q.bg || '#CCE3F1' : '#CCE3F1' })),
chatPad: quote ? 150 : 76,
compH: quote ? 122 : 48,
quoteBg: quote ? quote.bg || '#CCE3F1' : '#CCE3F1',
quoting: !!quote,
quoteWho: quote ? quote.who : '', quoteWhen: quote ? quote.when || '' : '',
quoteText: quote ? quote.text : '',
unquote: () => { this.snap(null); this.setState({ quote: null }); },
send: () => this.send(),
onMsgKey: (e) => { if (e.key === 'Enter') { e.preventDefault(); this.send(); } },
query: st.query || '',
onQuery: (e) => this.setState({ query: e.target.value }),
listing: !q,
searching: !!q,
dayList: D.days.map((d) => ({ k: 'days:' + d.id, name: d.name, date: d.date, line: line(d.id), hasLine: !!line(d.id), marks: Array.from({ length: d.taps }, (x, i) => ({ i: i })), open: () => this.go('day', { day: d.id }, 'push') })),
tapList: D.tapOrder.map((id) => tapItem('taps:' + id, id, D.taps[id].time + ' · ' + ab[D.taps[id].day].ab)),
resDays: res('days'),
resTaps: res('taps'),
dayId: did,
dayName: dm.name,
dayDate: dm.date,
hasEntry: !!(pg.entry && pg.entry.length),
entryText: (pg.entry || []).join('\n'),
claims: (pg.claims || []).map((c, i) => ({ k: 'day:' + did + ':c' + i, who: c.who, text: c.text, answer: () => this.go('chat', { quote: { who: c.who, when: '', bg: C.yellow, text: c.text, kind: 'heard' } }) })),
dayItems: dayItems,
tasks: D.tasks.filter((o) => !(o.k === 'd2' && st.cart)).map((o) => ({ k: 'tasks:' + o.k, kind: o.label === 'KEPT' ? 'green' : 'yellow', bg: o.label === 'KEPT' ? C.green : C.yellow, label: o.label, time: o.time, text: o.text, user: !!o.user, agent: !o.user, meta: o.meta || '', hasMeta: !!o.meta, respond: () => this.go('chat', { quote: { who: o.label, when: o.time, bg: o.label === 'KEPT' ? C.green : C.yellow, text: o.text, kind: 'task' } }) })),
hasTasks: D.tasks.some((o) => o.label !== 'KEPT' && !(o.k === 'd2' && st.cart)),
secs: secs,
lh: (1.55 - Math.min(1, Math.max(0, this.num(this.props.density, 50) / 100)) * (1.55 - 1.30)).toFixed(3),
gap: (16 - Math.min(1, Math.max(0, this.num(this.props.density, 50) / 100)) * (16 - 6)).toFixed(1),
swT: Math.max(0.2, this.num(this.props.transition, 0.8)).toFixed(2),
pending: String(pending),
hasPending: pending > 0,
props: D.props.filter((p) => !arch[p.id]).map((p) => {
const d = done[p.id] || '', sel = !d && psel === p.id, bg = d === 'approved' ? C.green : d === 'denied' ? C.red : C.yellow;
const select = () => { if (d) return; this.setState({ psel: (this.state || {}).psel === p.id ? null : p.id }); };
return Object.assign(propItem(p, d, sel, bg, select), {
rad: d ? 6 : 16, arch: d ? '1' : '0',
acts: [['Discuss', 'reply'], ['Deny', 'denied'], ['Approve', 'approved']].map((a) => ({ label: a[0] + ': ' + p.text, isReply: a[1] === 'reply', isX: a[1] === 'denied', isCheck: a[1] === 'approved',
act: (e) => { stop(e); const s = this.state || {}; if (a[1] === 'reply') { talk(p, bg); return; } this.setState({ done: Object.assign({}, s.done || {}, { [p.id]: a[1] }), psel: null }); } })) });
}),
arch: D.props.filter((p) => arch[p.id]).sort((p, q) => arch[q.id] - arch[p.id]).map((p) => {
const d = done[p.id], sel = asel === p.id, bg = d === 'approved' ? C.green : C.red;
const select = () => this.setState({ asel: (this.state || {}).asel === p.id ? null : p.id });
return { k: 'arch:' + p.id, kind: d === 'approved' ? 'green' : 'red', bg: bg, tag: p.tag, text: p.text, meta: p.meta || '', status: d === 'approved' ? 'APPROVED' : 'DENIED',
open: sel ? 'true' : 'false', sc: sel ? 1 : 0, pe: sel ? 'auto' : 'none', ctab: sel ? 0 : -1, select: select,
key: (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); select(); } },
talk: (e) => { stop(e); talk(p, bg); }, talkLabel: 'Discuss: ' + p.text };
}),
archCount: D.props.some((p) => arch[p.id]) ? String(D.props.filter((p) => arch[p.id]).length) : '',
roles: D.roles.map((r) => ({ label: r[1], val: models[r[0]] || '—', cycle: cyc(r[0]), cycleLabel: 'Change ' + r[1].toLowerCase() + ' model' })),
feeds: D.feeds.map((h) => ({ k: h[0], v: h[1], when: h[2] || '' })),
system: D.system.map((h) => ({ k: h[0], v: h[1], when: h[2] || '' })),
spend: D.spend.map((s) => ({ d: s[0], i: s[1], o: s[2], c: s[3] })),
cartStatusUp: st.cart === 'placed' ? 'PLACED' : st.cart === 'dropped' ? 'DROPPED' : 'PENDING',
cart: { kind: st.cart === 'placed' ? 'green' : st.cart === 'dropped' ? 'red' : 'yellow', bg: st.cart === 'placed' ? C.green : st.cart === 'dropped' ? C.red : C.yellow, rad: st.cart ? 6 : 16,
status: st.cart === 'placed' ? 'PLACED' : st.cart === 'dropped' ? 'DROPPED' : 'PENDING', sc: st.cart ? 0 : 1, pe: st.cart ? 'none' : 'auto', tab: st.cart ? -1 : 0 },
placeOrder: () => { this.snap(null); this.setState({ cart: 'placed' }); },
dropOrder: () => { this.snap(null); this.setState({ cart: 'dropped' }); },
changeOrder: () => this.go('chat', { quote: { who: 'LUMBERYARD CART · PENDING', when: 'lumberyard.example/cart', bg: C.yellow, text: '2 × Deck screws, 3 in, 5 lb box · Pickup Monday, Yard B · $58.40', kind: 'task' } })
};
}
}
