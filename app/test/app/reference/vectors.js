// Computes the parity vectors the light and motion tests read, by running the
// reference engine's own functions (docs/design/reference/app-logic.js) on
// fixed scenes, with the browser's parts (elements, WebGL) stood in for:
//   TZ=UTC node vectors.js > vectors.json
const Component = require('./load.js');

// The owner's tuned values (conventions: Light and material).
const props = { liveClock: false, hour: 5.25, cycleDay: false, latitude: 1, towerHeight: 76, sunDistance: 850, lampSize: 50, glassOpacity: 0, shadowColor: 40, transition: 0.45, curl: 120, density: 100, shadowPixel: 2 };

// A fixed instant: 2026-11-30 12:00 UTC.
const NOW = Date.UTC(2026, 10, 30, 12);
const RealDate = Date;
global.Date = class extends RealDate {
  constructor(...a) { super(...(a.length ? a : [NOW])); }
  static now() { return NOW; }
};
global.performance = { now: () => 0 };
global.getComputedStyle = (el) => el.__cs || {};

// Twelve significant figures: past what the tests ask, short enough to read.
const r6 = (v) => Number(v.toPrecision(12));
const round = (x) => (Array.isArray(x) ? x.map(round) : typeof x === 'number' ? r6(x) : x);

function engine() {
  const c = new Component();
  c.props = props;
  c.state = { screen: 'chat' };
  c._vw = 390;
  c._vh = 844;
  c._top = 0;
  c._clock = 0;
  c._gust = 0;
  c._bodies = new Map();
  c.mainRef = { current: { scrollTop: 0, clientHeight: 844, style: {} } };
  c.showLayers = () => {};
  return c;
}

// An element stand-in: records the styles the engine sets.
function el(bg) {
  return { style: {}, __st: null, __cs: { backgroundColor: bg }, closest: () => null };
}

// Parses 'linear-gradient(to left, rgba(r,g,b,a) 12.0px, ...)' into a direction and stops.
function parseLayers(css) {
  if (!css || css === 'none') return [];
  const out = [];
  const re = /linear-gradient\(([^,]+), ((?:[^()]|\([^()]*\))*)\)/g;
  let m;
  while ((m = re.exec(css))) {
    const dir = m[1].trim();
    const stops = [];
    const sr = /(rgba?)\(([^)]*)\) ([-\d.]+)(px|%)/g;
    let s;
    while ((s = sr.exec(m[2]))) {
      const v = s[2].split(',').map(Number);
      stops.push({ rgba: [v[0], v[1], v[2], s[1] === 'rgba' ? v[3] : 1], at: Number(s[3]), unit: s[4] });
    }
    out.push({ dir, stops });
  }
  return out;
}

const out = {};

// --- Shader: the reference's own source, slots left open.
out.shader = new Component().shaderFS();

// --- Light.
{
  const c = engine();
  const Lp = c.lightParams();
  out.light = round({ S: Lp.S, H: Lp.H, Rh: Lp.Rh, opq: Lp.opq, chroma: Lp.chroma, lamp: Lp.lamp, sc: Lp.sc, sk: Lp.sk, illum: Lp.illum, beta: Lp.beta, Kd: Lp.Kd, Lzc: Lp.Lzc });
  out.kindAbs = {};
  for (const k of ['clear', 'blue', 'green', 'yellow', 'red', 'orange']) out.kindAbs[k] = round(c.kindAbs(k, 76));
}

// --- A scene: towers on the chat page, a nested box, a float and slabs. Rects
// are [left, top, width, height] on the screen (scroll 0); kinds as the app's.
const scene = {
  towers: [
    { k: 'clear', r: [14, 68, 362, 48], rad: 6 },
    { k: 'orange', r: [92, 122, 284, 46], rad: 6 },
    { k: 'yellow', r: [14, 174, 311, 120], rad: 16 },
    { k: 'green', r: [14, 300, 362, 140], rad: 16 },
    { k: 'blue', r: [40, 446, 300, 60], rad: 16, a: 0.3 },
    { k: 'red', r: [14, 512, 200, 40], rad: 6 },
  ],
  nested: [{ k: 'yellow', r: [20, 330, 350, 60], rad: 16, host: 3 }],
  lit: [{ k: 'orange', r: [14, 782, 362, 48], rad: 16, bg: [255, 102, 0] }],
  slabs: [[328, 794, 36, 36], [14, 14, 112, 40], [298, 232, 36, 36]],
};
const pal = { clear: [245, 245, 245], blue: [204, 227, 241], green: [204, 244, 221], yellow: [254, 255, 200], red: [255, 192, 180], orange: [255, 207, 184] };
out.scene = scene;

{
  const c = engine();
  const els = [];
  scene.towers.forEach((t, i) => {
    const e = el('rgb(' + pal[t.k].join(',') + ')');
    const b = { key: 'b' + i, el: e, alive: true, layer: 'chat', space: 'c', glass: t.k, mode: 0, x: t.r[0] + t.r[2] / 2, y: t.r[1] + t.r[3] / 2, a: t.a || 0, hw: t.r[2] / 2, hh: t.r[3] / 2, lhw: t.r[2] / 2, lhh: t.r[3] / 2, rad: t.rad };
    b.hx0 = b.x; b.hy0 = b.y;
    e.__shg = c.cushion(t.r[2], t.r[3], t.rad, c.bulgeOf(t.rad));
    c._bodies.set(b.key, b);
    els.push({ el: e, base: pal[t.k].map((v) => v / 255), r: [t.r[0], t.r[1], t.r[0] + t.r[2], t.r[1] + t.r[3]], a: c.kindAbs(t.k, 76) });
  });
  c._els = els;
  c._lit = scene.lit.map((t) => ({ el: el(''), base: t.bg.map((v) => v / 255), rel: [t.r[0], t.r[1], t.r[0] + t.r[2], t.r[1] + t.r[3]], a: c.kindAbs(t.k, 76) }));
  c._inner = scene.nested.map((t) => ({ el: el(''), c: true, rel: [t.r[0], t.r[1], t.r[0] + t.r[2], t.r[1] + t.r[3]], base: pal[t.k].map((v) => v / 255), a: c.kindAbs(t.k, 76), self: t.host }));
  c._slabs = scene.slabs.map((s) => ({ x0: s[0], y0: s[1], w: s[2], h: s[3], css: '', c: true }));
  c._cells = c._slabs.map((sl) => ({ el: el(''), sl: sl, dx: 0, dy: 0 }));
  // A WebGL stand-in that records the uniforms.
  const u = {};
  const gl = new Proxy({}, { get: (t, name) => (...a) => { if (String(name).startsWith('uniform')) u[a[0]] = a.slice(1).map((x) => (x instanceof Float32Array ? Array.from(x) : x)); } });
  c._gl = { gl: gl, N: 24, ready: true, u: Object.fromEntries(['uRes', 'uPx', 'uCount', 'uH', 'uSun', 'uSunCol', 'uSkyCol', 'uIOR', 'uBlue', 'uLamp', 'uOpq', 'uChroma', 'uC', 'uQ', 'uAl'].map((n) => [n, n])), C: new Float32Array(96), Q: new Float32Array(96), AL: new Float32Array(72) };
  c.canvasRef = { current: { style: {} } };
  c.sizeGL = Component.prototype.sizeGL;
  c.canvasRef.current.__k = '';
  c.sizeGL();
  c.draw(true);
  out.shadow = round({ ctop: Math.floor((0 - c._M) / c._px) * c._px, px: c._px, count: u.uCount[0], C: u.uC[0], Q: u.uQ[0], AL: u.uAl[0], H: u.uH[0], sun: u.uSun, sunCol: u.uSunCol, skyCol: u.uSkyCol, ior: u.uIOR, blue: u.uBlue[0], lamp: u.uLamp[0], opq: u.uOpq[0], chroma: u.uChroma[0] });
  out.glow = {
    towers: els.map((e) => parseLayers(e.el.style.backgroundImage)),
    lit: c._lit.map((e) => parseLayers(e.el.style.backgroundImage)),
    nested: c._inner.map((e) => parseLayers(e.el.style.backgroundImage)),
    slabs: c._cells.map((e) => parseLayers(e.el.style.backgroundImage)),
  };
}

// --- Motion.
{
  const c = engine();
  const P = c.phys();
  out.phys = round({ H: P.H, T: P.T, curl: P.curl, g: P.g });
  const body = (o) => Object.assign({ alive: true, mode: 0, x: 0, y: 0, a: 0, vx: 0, vy: 0, va: 0, space: 'c', glass: 'clear', layer: 'chat', el: el('') }, o, { m: 4 * o.hw * o.hh, I: 4 * o.hw * o.hh * (o.hw * o.hw + o.hh * o.hh) / 3 });
  out.iceT = [[0], [10], [97.5], [390], [800]].map((d) => r6(c.iceT(d[0])));
  out.iceTTurned = r6(c.iceT(5, { a: 0.4, hw: 100, hh: 30 }));
  // A curl from a start pose home, sampled along its time.
  {
    const b = body({ hw: 120, hh: 24, hx0: 195, hy0: 300 });
    c.curlFrom(b, [600, 360, 0.3], null, c.iceT(405));
    const T = b.cT, poses = [];
    for (const f of [0, 0.25, 0.5, 0.75, 1]) { b.ct = f * T; b.mode = 2; c.curlPose(b); poses.push([b.x, b.y, b.a, b.vx, b.vy, b.va]); }
    out.curl = round({ T: T, cA: b.cA, cB: b.cB, ca0: 0.3, poses: poses });
  }
  // Stones: a page of three boxes arriving from the right, and the same as new items.
  for (const [name, timing] of [['stones', null], ['lane', 'ice']]) {
    const c2 = engine();
    const g = [body({ key: 's0', hw: 181, hh: 24, hx0: 195, hy0: 92 }), body({ key: 's1', hw: 142, hh: 23, hx0: 234, hy0: 145 }), body({ key: 's2', hw: 155, hh: 60, hx0: 169, hy0: 234 })];
    const stay = body({ key: 'o', hw: 181, hh: 70, hx0: 195, hy0: 400 });
    stay.x = stay.hx0; stay.y = stay.hy0;
    [...g, stay].forEach((b) => c2._bodies.set(b.key, b));
    c2.startStones(g, -1, timing);
    out[name] = round(g.map((b) => ({ x: b.x, y: b.y, a: b.a, cA: b.cA, cB: b.cB, cax: b.cax, cay: b.cay, ca0: b.ca0, cT: b.cT })));
  }
  // Wind: a page of two boxes blown leftward, stepped for a while; then the
  // first wind step of one box alone.
  {
    const c3 = engine();
    const g = [body({ key: 'w0', hw: 181, hh: 24, x: 195, y: 92 }), body({ key: 'w1', hw: 120, hh: 40, x: 250, y: 200 })];
    g.forEach((b) => c3._bodies.set(b.key, b));
    c3.startWind(g, -1);
    out.windA = r6(g[0].wA);
    const trace = [];
    for (let i = 0; i < 12; i++) {
      c3.step(1 / 60);
      trace.push(g.map((b) => [b.x, b.y, b.a, b.vx, b.vy, b.va, b.alive ? 1 : 0]));
    }
    out.wind = round(trace);
  }
  // A box in the wind thrown at one standing: twelve frames of contact.
  {
    const c4 = engine();
    const p = body({ key: 'p', hw: 60, hh: 20, x: 160, y: 110, mode: 1, vx: -600, vy: 0, va: 0.2, wA: 0, ws: -1, wt: 0, wseed: 1 });
    const q = body({ key: 'q', hw: 80, hh: 25, x: 20, y: 120, mode: 0 });
    [p, q].forEach((b) => c4._bodies.set(b.key, b));
    const trace = [];
    for (let i = 0; i < 12; i++) {
      c4.step(1 / 60);
      trace.push([p.x, p.y, p.a, p.vx, p.vy, p.va, q.x, q.y]);
    }
    out.collide = round(trace);
  }
  // A box in the wind against one standing: the contact and what it does.
  {
    const p = body({ key: 'p', hw: 60, hh: 20, x: 100, y: 100, a: 0.2, mode: 1, vx: -300, vy: 10, va: 0.5 });
    const q = body({ key: 'q', hw: 80, hh: 25, x: 20, y: 120, mode: 0 });
    const ct = c.obb(p, q);
    out.obb = round(ct);
    c.resolve(p, q, ct, c.phys());
    out.resolve = round([p.x, p.y, p.vx, p.vy, p.va, q.x, q.y, q.vx, q.vy, q.va]);
  }
}

process.stdout.write(JSON.stringify(out));
