// Captures what the design artifact's own WebGL draws for its shadow canvas:
// the App page (docs/design/reference/App.dc.html) runs on its artifact
// runtime in headless Chromium, its day cycle off, at fixed hours, and the
// uniforms its draw() sets and the pixels its canvas holds after its last draw
// are written to test/app/reference/webgl/. The runtime is the artifact type's
// own script (React and the Design Component runtime), never kept here:
//   node test/app/reference/webgl.js <runtime.js>
// Needs Node's playwright package and its Chromium; makes no request off the box.
const { chromium } = require('playwright');
const crypto = require('crypto');
const fs = require('fs');
const http = require('http');
const os = require('os');
const path = require('path');

const repo = path.join(__dirname, '../../../..');
const page = path.join(repo, 'docs/design/reference/App.dc.html');
const font = path.join(repo, 'docs/design/fonts/PlebianDialWide-Regular.ttf');
const out = path.join(__dirname, 'webgl');

// One hour inside each regime of the reference's light() (its refracted solar
// altitude h on 2026-11-30 at latitude 1, longitude 0): h < -18 moonlight only,
// -18 <= h < -6 and -6 <= h < 0 the two twilight fits, 0 <= h < 6 the low sun,
// h >= 6 daylight. The hours are on the artifact's own 0.25 step.
const hours = [
  { hour: 0, regime: 'h < -18: moonlight only (h -69.2)' },
  { hour: 5.25, regime: '-18 <= h < -6: twilight 10^(0.06 + 0.28(h + 6)) (h -8.2)' },
  { hour: 5.5, regime: '-6 <= h < 0: twilight 10^(2.7 + 0.44h) (h -4.7)' },
  { hour: 6, regime: '0 <= h < 6: low sun, twilight 500(1 - h/6) (h 2.6)' },
  { hour: 12, regime: 'h >= 6: daylight (h 67.2)' },
];
const NOW = Date.UTC(2026, 10, 30, 12);

// Wraps the page's WebGL: names each uniform location, records every value set,
// and after each draw reads the canvas back with the uniforms it was drawn with.
const hook = () => {
  for (const P of [window.WebGLRenderingContext, window.WebGL2RenderingContext]) {
    if (!P) continue;
    const proto = P.prototype, names = new WeakMap(), set = new WeakMap();
    const getLoc = proto.getUniformLocation;
    proto.getUniformLocation = function (pr, name) { const l = getLoc.call(this, pr, name); if (l) names.set(l, name.replace('[0]', '')); return l; };
    for (const f of ['uniform1f', 'uniform1i', 'uniform2f', 'uniform3f', 'uniform4fv', 'uniform3fv']) {
      const orig = proto[f];
      proto[f] = function (loc, ...v) {
        const u = set.get(this) || {};
        set.set(this, u);
        if (loc && names.has(loc)) u[names.get(loc)] = v.length === 1 && v[0] && v[0].length !== undefined ? Array.from(v[0]) : v;
        return orig.call(this, loc, ...v);
      };
    }
    const draw = proto.drawArrays;
    proto.drawArrays = function (...a) {
      const r = draw.apply(this, a);
      const w = this.drawingBufferWidth, h = this.drawingBufferHeight, px = new Uint8Array(4 * w * h);
      this.readPixels(0, 0, w, h, this.RGBA, this.UNSIGNED_BYTE, px);
      window.__draws = (window.__draws || 0) + 1;
      window.__shadow = { w: w, h: h, px: px, u: JSON.parse(JSON.stringify(set.get(this) || {})) };
      return r;
    };
  }
};

(async () => {
  const runtime = process.argv[2];
  if (!runtime || !fs.existsSync(runtime)) throw new Error('usage: node webgl.js <runtime.js>');
  const site = fs.mkdtempSync(path.join(os.tmpdir(), 'artifact-'));
  const html = fs.readFileSync(page, 'utf8');
  const blob = (html.match(/_blob\/([0-9a-f]{32})/) || [])[1];
  fs.mkdirSync(path.join(site, '_blob'));
  if (blob) fs.copyFileSync(font, path.join(site, '_blob', blob));
  fs.copyFileSync(runtime, path.join(site, 'support.js'));
  const types = { '.html': 'text/html', '.js': 'text/javascript' };
  const srv = http.createServer((q, r) => {
    const p = path.join(site, decodeURIComponent(q.url.split('?')[0]));
    if (!p.startsWith(site) || !fs.existsSync(p) || fs.statSync(p).isDirectory()) { r.writeHead(404); return r.end(); }
    r.writeHead(200, { 'content-type': types[path.extname(p)] || 'application/octet-stream' });
    fs.createReadStream(p).pipe(r);
  }).listen(0, '127.0.0.1');
  await new Promise((ok) => srv.on('listening', ok));
  const base = 'http://127.0.0.1:' + srv.address().port;
  const browser = await chromium.launch();
  fs.mkdirSync(out, { recursive: true });
  const meta = {
    made_by: 'app/test/app/reference/webgl.js',
    page: 'docs/design/reference/App.dc.html sha256 ' + crypto.createHash('sha256').update(html).digest('hex'),
    runtime: 'the artifact type\'s runtime, sha256 ' + crypto.createHash('sha256').update(fs.readFileSync(runtime)).digest('hex'),
    chromium: browser.version(),
    instant: new Date(NOW).toISOString() + ', time zone UTC, viewport 390 x 844 at device scale 1',
    props: 'the page\'s data-props defaults with cycleDay false and hour as below',
    shots: [],
  };
  for (const { hour, regime } of hours) {
    // The page's own defaults, but for the day cycle and the hour.
    const props = html.replace(/(&quot;cycleDay&quot;:\{[^}]*&quot;default&quot;:)true/, '$1false').replace(/(&quot;hour&quot;:\{[^}]*&quot;default&quot;:)[\d.]+/, '$1' + hour);
    if (props === html) throw new Error('the page\'s props were not found');
    fs.writeFileSync(path.join(site, 'App.dc.html'), props);
    const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 1, timezoneId: 'UTC' });
    const pg = await ctx.newPage();
    await pg.clock.setFixedTime(NOW);
    await pg.addInitScript(hook);
    await pg.route('**/*', (rt) => (rt.request().url().startsWith(base) ? rt.continue() : rt.abort()));
    pg.on('pageerror', (e) => console.error('pageerror', String(e).slice(0, 300)));
    await pg.goto(base + '/App.dc.html');
    await pg.waitForFunction(() => window.__draws > 0, null, { timeout: 60000 });
    // The fonts load and the page lays out again: wait until no draw comes for 2 s.
    let n = -1;
    for (;;) {
      await pg.waitForTimeout(2000);
      const m = await pg.evaluate(() => window.__draws);
      if (m === n) break;
      n = m;
    }
    const shot = await pg.evaluate(() => {
      const s = window.__shadow, c = document.createElement('canvas');
      c.width = s.w;
      c.height = s.h;
      const g = c.getContext('2d'), im = g.createImageData(s.w, s.h);
      // GL rows run bottom up; the image's top down.
      for (let y = 0; y < s.h; y++) im.data.set(s.px.subarray(4 * s.w * (s.h - 1 - y), 4 * s.w * (s.h - y)), 4 * s.w * y);
      g.putImageData(im, 0, 0);
      const gl = document.createElement('canvas').getContext('webgl'), dbg = gl && gl.getExtension('WEBGL_debug_renderer_info');
      // Where the canvas stands: its offset from the page's top (ctop) and the
      // page's scroll (the scrolled element's scrollTop), as draw() read them.
      const cv = [...document.querySelectorAll('canvas')].find((e) => e.width === s.w && e.height === s.h);
      const ctop = Number((/translate3d\(0(?:px)?,\s*(-?[\d.]+)px/.exec(cv.style.transform) || [0, 0])[1]);
      const scroll = Math.max(0, ...[...document.querySelectorAll('*')].map((e) => e.scrollTop));
      return { w: s.w, h: s.h, u: s.u, ctop: ctop, scroll: scroll, png: c.toDataURL('image/png'), renderer: gl && dbg ? gl.getParameter(dbg.UNMASKED_RENDERER_WEBGL) : null };
    });
    const file = 'h' + hour + '.png';
    fs.writeFileSync(path.join(out, file), Buffer.from(shot.png.split(',')[1], 'base64'));
    meta.renderer = shot.renderer;
    meta.shots.push({ hour: hour, regime: regime, file: file, w: shot.w, h: shot.h, ctop: shot.ctop, scroll: shot.scroll, uniforms: shot.u });
    await ctx.close();
    console.error('hour', hour, shot.w + 'x' + shot.h, 'draws', n);
  }
  await browser.close();
  srv.close();
  fs.rmSync(site, { recursive: true, force: true });
  // One line per shot keeps the record short and its diff readable.
  const shots = meta.shots.map((s) => '  ' + JSON.stringify(s)).join(',\n');
  fs.writeFileSync(path.join(out, 'webgl.json'), JSON.stringify({ ...meta, shots: 0 }, null, 1).replace('"shots": 0', '"shots": [\n' + shots + '\n ]') + '\n');
})().catch((e) => { console.error('FAIL', e); process.exit(1); });
