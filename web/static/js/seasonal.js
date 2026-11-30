// Seasonal effects: small decorations on the home during the holidays.
// For now only snow, from 1 December to 6 January, behind the title and the
// search field. Each season is a line in SEASONS, so others can be added.
// It is a per-device preference (Settings › Appearance) and it stays off
// with "Reduce motion".

import { getPrefs, onPrefsChange } from './prefs.js';

// month is 1-12; a season can run across the new year.
const SEASONS = [
  { effect: 'snow', from: [12, 1], to: [1, 6] },
];

export function seasonNow(date = new Date()) {
  const md = (date.getMonth() + 1) * 100 + date.getDate();
  for (const s of SEASONS) {
    const from = s.from[0] * 100 + s.from[1];
    const to = s.to[0] * 100 + s.to[1];
    const inside = from <= to ? md >= from && md <= to : md >= from || md <= to;
    if (inside) return s.effect;
  }
  return null;
}

const reduced = window.matchMedia('(prefers-reduced-motion: reduce)');

// Snow: about 50 flakes for a phone-sized header, more on wider panes.
const DENSITY = 50 / (380 * 300);
const MAX_FLAKES = 110;
// The flakes fade out in the lower part of the area, so it has no edge.
const FADE = 0.35;

// mountSeason(scroller, bottomOf): a canvas at the top of the scroller,
// scrolling with it, as tall as bottomOf() says (the bottom of the search
// field, in the scroller's content). Call the returned update() after the
// content is drawn again.
export function mountSeason(scroller, bottomOf) {
  const canvas = document.createElement('canvas');
  canvas.className = 'season-fx';
  canvas.setAttribute('aria-hidden', 'true');
  const ctx = canvas.getContext('2d');
  let W = 0, H = 0, flakes = [], raf = 0, last = 0, onScreen = false;

  const wanted = () => getPrefs().seasonal !== false && !reduced.matches && seasonNow() === 'snow';

  function flake(fromTop) {
    const z = Math.random(); // depth: near flakes are bigger, faster, clearer
    return {
      x: Math.random() * W,
      y: fromTop ? -6 : Math.random() * H,
      r: 0.8 + z * z * 3.2,
      vy: 9 + z * 27, // px per second
      ph: Math.random() * Math.PI * 2,
      sway: 2 + Math.random() * 4,
      a: 0.25 + z * 0.45,
    };
  }

  function resize() {
    const h = Math.max(0, Math.round(bottomOf()));
    const w = scroller.clientWidth;
    if (!w || !h) return;
    if (w === W && h === H) return;
    W = w; H = h;
    const dpr = Math.min(2, window.devicePixelRatio || 1);
    canvas.width = Math.round(W * dpr);
    canvas.height = Math.round(H * dpr);
    canvas.style.height = H + 'px';
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    const n = Math.min(MAX_FLAKES, Math.round(W * H * DENSITY));
    while (flakes.length < n) flakes.push(flake(false));
    flakes.length = n;
    flakes.forEach((f) => { if (f.x > W) f.x = Math.random() * W; });
  }

  function frame(now) {
    raf = 0;
    const dt = Math.min(0.05, last ? (now - last) / 1000 : 0);
    last = now;
    ctx.clearRect(0, 0, W, H);
    const dark = document.documentElement.getAttribute('data-theme') === 'dark';
    const rgb = dark ? '255,255,255' : '150,160,205';
    const dim = dark ? 0.6 : 1;
    for (const f of flakes) {
      f.y += f.vy * dt;
      f.ph += 0.6 * dt;
      if (f.y > H + 6) Object.assign(f, flake(true));
      const fade = Math.max(0, Math.min(1, (H - f.y) / (H * FADE)));
      if (!fade) continue;
      ctx.beginPath();
      ctx.arc(f.x + Math.sin(f.ph) * f.sway, f.y, f.r, 0, Math.PI * 2);
      ctx.fillStyle = `rgba(${rgb},${(f.a * dim * fade).toFixed(3)})`;
      ctx.fill();
    }
    loop();
  }

  // Runs only while it is wanted, on screen and the app is in front.
  function loop() {
    if (raf || !onScreen || document.hidden || !wanted()) return;
    raf = requestAnimationFrame(frame);
  }
  function stop() {
    if (raf) cancelAnimationFrame(raf);
    raf = 0; last = 0;
  }

  function update() {
    if (!wanted()) {
      stop();
      canvas.remove();
      return;
    }
    if (!canvas.isConnected) scroller.prepend(canvas);
    resize();
    loop();
  }

  new IntersectionObserver(([e]) => {
    onScreen = e.isIntersecting;
    if (onScreen) loop(); else stop();
  }).observe(canvas);
  new ResizeObserver(() => { if (canvas.isConnected) { resize(); loop(); } }).observe(scroller);
  document.addEventListener('visibilitychange', () => { if (document.hidden) stop(); else update(); });
  reduced.addEventListener('change', update);
  onPrefsChange((p, key) => { if (key === 'seasonal') update(); });

  update();
  return update;
}
