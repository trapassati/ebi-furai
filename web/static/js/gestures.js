// Touch gestures written by hand: pull-to-refresh, swipe on list rows and
// swipe from the left edge to go back.

import { h, icon } from './ui.js';
import * as motion from './motion.js';
import * as sounds from './sounds.js';

// Pull-to-refresh on a scroll container. onRefresh must return a promise.
export function pullToRefresh(scroller, onRefresh) {
  const spinner = h('div', { class: 'ptr-spinner' }, icon('o-arrow-path'));
  const holder = h('div', { class: 'ptr' }, spinner);
  scroller.parentElement.insertBefore(holder, scroller);
  holder.style.top = (scroller.offsetTop + (parseFloat(getComputedStyle(scroller).paddingTop) || 0)) + 'px';

  const THRESHOLD = 70;
  let startY = 0;
  let pulling = false;
  let tracking = false;
  let dist = 0;
  let busy = false;
  let armed = false;

  const render = (d, animate) => {
    spinner.style.transition = animate ? 'transform 200ms, opacity 200ms' : 'none';
    spinner.style.transform = `translateY(${Math.min(d, 90) - 40}px) rotate(${d * 3}deg)`;
    spinner.style.opacity = String(Math.min(d / THRESHOLD, 1));
  };

  scroller.addEventListener('touchstart', (e) => {
    if (busy || e.touches.length !== 1) return;
    holder.style.top = (scroller.offsetTop + (parseFloat(getComputedStyle(scroller).paddingTop) || 0)) + 'px';
    tracking = scroller.scrollTop <= 0;
    pulling = false;
    startY = e.touches[0].clientY;
    dist = 0;
    armed = false;
  }, { passive: true });

  scroller.addEventListener('touchmove', (e) => {
    if (!tracking || busy) return;
    const dy = e.touches[0].clientY - startY;
    if (!pulling) {
      if (dy > 6 && scroller.scrollTop <= 0) pulling = true;
      else if (dy < 0) { tracking = false; return; }
      else return;
    }
    if (e.cancelable) e.preventDefault();
    dist = Math.max(0, dy * 0.5);
    render(dist, false);
    // The point where letting go refreshes: a tick, in place of the
    // vibration that a web app cannot make.
    if ((dist >= THRESHOLD) !== armed) {
      armed = dist >= THRESHOLD;
      if (armed) sounds.play('tick');
    }
  }, { passive: false });

  const end = async () => {
    if (!tracking) return;
    tracking = false;
    if (!pulling) return;
    pulling = false;
    if (dist >= THRESHOLD) {
      busy = true;
      render(THRESHOLD, true);
      spinner.classList.add('loading');
      try { await onRefresh(); } catch (e) { /* caller reports errors */ }
      spinner.classList.remove('loading');
      busy = false;
    }
    render(0, true);
  };
  scroller.addEventListener('touchend', end);
  scroller.addEventListener('touchcancel', end);
}

// Pull up at the end of a scroll container (Reeder's "mark all as read").
// The list follows the finger past its end and, as it goes, a ring fills
// around the dock button that does the same thing; past the threshold the
// button turns accent-coloured. Let go there: onTrigger(). It works in two
// ways, since iOS lets a page stop a scroll only on the first touchmove:
// - the touch starts with the list already at its end: the gesture takes
//   it from the first upward move and moves the list itself (with
//   resistance), so nothing else moves it;
// - the list reaches its end during the touch (scrolled up to it, finger
//   still down): iOS stretches the list beyond its end by itself, and the
//   ring follows that stretch, read from scrollTop. A list that only glides
//   to its end after the finger has left never fires.
// Only a pull that is held for a moment counts: a quick flick at the end
// (the finger still scrolling out of habit) just lifts the list a little.
// On a list shorter than the screen top and bottom coincide: pulling down
// is still pull-to-refresh, pulling up is this.
const SVG_NS = 'http://www.w3.org/2000/svg';
export function pullAtEnd(scroller, { canStart, onTrigger, button }) {
  const svg = document.createElementNS(SVG_NS, 'svg');
  svg.setAttribute('class', 'pte-ring');
  svg.setAttribute('viewBox', '0 0 48 48');
  svg.setAttribute('aria-hidden', 'true');
  const ring = document.createElementNS(SVG_NS, 'circle');
  ring.setAttribute('cx', '24'); ring.setAttribute('cy', '24'); ring.setAttribute('r', '22.5');
  ring.setAttribute('pathLength', '100');
  svg.appendChild(ring);
  button.appendChild(svg);

  const THRESHOLD = 64; // how far the list has to go past its end, in px
  const HOLD = 300;     // how long the pull has to last, in ms (a flick is shorter)
  const content = () => scroller.firstElementChild;
  const maxScroll = () => scroller.scrollHeight - scroller.clientHeight;
  const atEnd = () => scroller.scrollTop >= maxScroll() - 4;

  let touching = false;
  let mode = ''; // '' | 'own' (we move the list) | 'native' (iOS stretches it)
  let startX = 0, startY = 0;
  let over = 0;  // how far past the end, in px
  let base = 0;  // where the list was when the finger caught it still coming back
  let since = 0; // when this pull began
  let holdTimer = 0;
  let armed = false;

  const showRing = (d, animate) => {
    const p = Math.min(d / THRESHOLD, 1);
    button.classList.toggle('pte-pulling', d > 0);
    button.style.transition = animate ? '' : 'background-color 150ms, color 150ms';
    ring.style.transition = animate ? 'stroke-dashoffset 220ms, opacity 220ms' : 'none';
    ring.style.strokeDashoffset = String(100 - p * 100);
    const held = performance.now() - since;
    const on = d >= THRESHOLD && held >= HOLD;
    // Far enough but too early: look again when the time has passed, since a
    // finger that stands still sends no more moves.
    clearTimeout(holdTimer);
    if (d >= THRESHOLD && !on) holdTimer = setTimeout(() => showRing(over, false), HOLD - held + 5);
    if (on !== armed) {
      armed = on;
      button.classList.toggle('pte-armed', on);
      if (on && !animate) sounds.play('tick');
    }
    button.style.transform = armed ? 'scale(1.08)' : '';
  };
  const moveList = (d, animate) => {
    const el = content();
    if (!el) return;
    el.style.transition = animate ? 'transform 450ms cubic-bezier(0.4, 0, 0.2, 1)' : 'none';
    el.style.transform = d ? `translateY(${-d}px)` : '';
  };
  // Where the list is on screen now, also halfway through its way back.
  const lifted = () => {
    const el = content();
    return el ? Math.max(0, -new DOMMatrixReadOnly(getComputedStyle(el).transform).m42) : 0;
  };
  const reset = (animate) => {
    over = 0;
    if (mode === 'own') moveList(0, animate);
    showRing(0, animate);
    mode = '';
  };

  scroller.addEventListener('touchstart', (e) => {
    touching = e.touches.length === 1;
    mode = '';
    over = 0;
    startX = e.touches[0].clientX;
    startY = e.touches[0].clientY;
  }, { passive: true });

  scroller.addEventListener('touchmove', (e) => {
    if (!touching || mode === 'native') return;
    const dx = e.touches[0].clientX - startX;
    const dy = startY - e.touches[0].clientY; // upwards is positive
    if (mode === '') {
      if (dy <= 0 && dx === 0) return;
      // Ours only from the very first move, upwards, at the end, with
      // something to mark; otherwise the scroll (or a row swipe) goes on,
      // and the native way may still take over at the end.
      if (dy <= 0 || Math.abs(dx) > dy || !e.cancelable || !atEnd() || !canStart()) {
        if (Math.abs(dx) > Math.abs(dy)) touching = false; // a row swipe: not a pull at all
        mode = 'skip';
        return;
      }
      mode = 'own';
      since = performance.now();
      base = lifted();
    }
    if (mode !== 'own') return;
    e.preventDefault();
    if (Math.abs(dx) > Math.abs(dy) + 8) { reset(true); touching = false; return; }
    // Resistance, like the iOS stretch: the further, the harder.
    const d = Math.max(0, dy);
    over = d * 0.55 / (1 + d / 600);
    moveList(Math.max(0, base + (dy > 0 ? over : dy)), false);
    showRing(over, false);
  }, { passive: false });

  // The native way: while the finger is down, iOS reports the stretch past
  // the end as a scrollTop beyond the maximum.
  scroller.addEventListener('scroll', () => {
    if (!touching || mode === 'own') return;
    const past = scroller.scrollTop - maxScroll();
    if (past > 0 && (mode === 'native' || canStart())) {
      if (mode !== 'native' || !over) since = performance.now();
      mode = 'native';
      over = past;
      showRing(over, false);
    } else if (mode === 'native') {
      over = 0;
      showRing(0, false);
    }
  }, { passive: true });

  const end = () => {
    const fire = touching && armed && (mode === 'own' || mode === 'native');
    touching = false;
    if (mode === 'own' || mode === 'native') reset(true);
    mode = '';
    if (fire) onTrigger();
  };
  scroller.addEventListener('touchend', end);
  scroller.addEventListener('touchcancel', () => { touching = false; reset(true); });
}

// Horizontal swipe on article rows (event delegation on the list).
// Swipe right -> onRight(row) (star), swipe left -> onLeft(row) (read).
export function rowSwipe(list, { onLeft, onRight }) {
  const TRIGGER = 72;
  let row = null, main = null, bg = null;
  let x0 = 0, y0 = 0, dx = 0;
  let mode = ''; // '', 'h', 'v'
  let armed = false;

  list.addEventListener('touchstart', (e) => {
    const r = e.target.closest('.arow');
    if (!r || e.touches.length !== 1) { row = null; return; }
    row = r;
    main = r.querySelector('.arow-main');
    bg = r.querySelector('.arow-bg');
    x0 = e.touches[0].clientX;
    y0 = e.touches[0].clientY;
    dx = 0;
    mode = '';
    armed = false;
    main.classList.remove('animate');
  }, { passive: true });

  list.addEventListener('touchmove', (e) => {
    if (!row) return;
    const t = e.touches[0];
    const mx = t.clientX - x0;
    const my = t.clientY - y0;
    if (!mode) {
      if (Math.abs(mx) < 8 && Math.abs(my) < 8) return;
      mode = Math.abs(mx) > Math.abs(my) * 1.2 ? 'h' : 'v';
      if (mode === 'h' && x0 < 24) mode = 'v'; // leave the left edge to the back gesture
    }
    if (mode !== 'h') return;
    if (e.cancelable) e.preventDefault();
    dx = mx;
    const limit = 130;
    const shown = Math.abs(dx) > limit ? Math.sign(dx) * (limit + (Math.abs(dx) - limit) * 0.25) : dx;
    main.style.transform = `translateX(${shown}px)`;
    bg.classList.toggle('show-left', dx > 0);
    bg.classList.toggle('show-right', dx < 0);
    bg.style.opacity = String(Math.min(Math.abs(dx) / TRIGGER, 1));
    // Far enough to star or mark as read: a tick.
    if ((Math.abs(dx) >= TRIGGER) !== armed) {
      armed = Math.abs(dx) >= TRIGGER;
      if (armed) sounds.play('tick');
    }
  }, { passive: false });

  const end = () => {
    if (!row) return;
    const r = row;
    const m = main;
    const b = bg;
    row = null;
    if (mode !== 'h') return;
    r.dataset.swiped = '1';
    setTimeout(() => { delete r.dataset.swiped; }, 350);
    m.classList.add('animate');
    m.style.transform = '';
    setTimeout(() => { b.classList.remove('show-left', 'show-right'); b.style.opacity = ''; }, 200);
    if (dx >= TRIGGER) onRight(r);
    else if (dx <= -TRIGGER) onLeft(r);
  };
  list.addEventListener('touchend', end);
  list.addEventListener('touchcancel', end);
}

// Swipe from the left edge to go back (single-column layout). The page
// follows the finger and the previous one shows underneath; on release it
// completes if dragged past a third of the width or flicked.
export function edgeBack(pane, enabled, getUnder, onBack) {
  let x0 = 0, y0 = 0, active = false, started = false, dx = 0, under = null;
  let lastX = 0, lastT = 0, vel = 0;
  pane.addEventListener('touchstart', (e) => {
    active = enabled() && e.touches.length === 1 && e.touches[0].clientX < 28;
    started = false;
    if (!active) return;
    x0 = lastX = e.touches[0].clientX;
    y0 = e.touches[0].clientY;
    lastT = e.timeStamp;
    dx = 0; vel = 0;
  }, { passive: true });
  pane.addEventListener('touchmove', (e) => {
    if (!active) return;
    const t = e.touches[0];
    dx = t.clientX - x0;
    if (!started) {
      if (Math.abs(t.clientY - y0) > 12 && Math.abs(t.clientY - y0) > dx) { active = false; return; }
      if (dx < 8) return;
      started = true;
      under = getUnder();
      motion.dragStart(pane, under);
    }
    if (e.cancelable) e.preventDefault();
    const dt = e.timeStamp - lastT;
    if (dt > 0) vel = 0.8 * ((t.clientX - lastX) / dt) + 0.2 * vel;
    lastX = t.clientX; lastT = e.timeStamp;
    motion.dragTo(pane, under, dx / window.innerWidth);
  }, { passive: false });
  const end = async () => {
    if (!active) return;
    active = false;
    if (!started) return;
    started = false;
    const p = Math.max(0, dx) / window.innerWidth;
    const commit = p > 0.33 || (vel > 0.45 && dx > 30);
    if (commit) onBack();
    await motion.dragEnd(pane, under, p, commit);
  };
  pane.addEventListener('touchend', end);
  pane.addEventListener('touchcancel', () => { if (started) { dx = 0; vel = 0; } end(); });
}

// Long press (for context menus on touch).
export function longPress(el, cb, ms = 500) {
  let timer = null, x = 0, y = 0, fired = false;
  el.addEventListener('touchstart', (e) => {
    x = e.touches[0].clientX; y = e.touches[0].clientY;
    fired = false;
    timer = setTimeout(() => {
      timer = null;
      fired = true;
      el.dataset.longpress = '1';
      setTimeout(() => { delete el.dataset.longpress; }, 600);
      sounds.play('press');
      cb(e);
    }, ms);
  }, { passive: true });
  el.addEventListener('touchmove', (e) => {
    if (timer && (Math.abs(e.touches[0].clientX - x) > 8 || Math.abs(e.touches[0].clientY - y) > 8)) {
      clearTimeout(timer); timer = null;
    }
  }, { passive: true });
  const cancel = () => { if (timer) { clearTimeout(timer); timer = null; } };
  // After a long press, the finger lifts on the menu that just opened:
  // cancel the synthetic click so it does not pick the first item.
  el.addEventListener('touchend', (e) => {
    cancel();
    if (fired) { fired = false; if (e.cancelable) e.preventDefault(); }
  });
  el.addEventListener('touchcancel', cancel);
  el.addEventListener('contextmenu', (e) => { e.preventDefault(); if (!el.dataset.longpress) cb(e); });
}
