"""The end of a list on touch screens: a flick is not a pull, the list comes
back softly, and a missing picture never moves the rows."""
import time
from lib import *

LIST = "document.querySelector('#pane-list .pane-scroll')"
LAST = "[...document.querySelectorAll('#pane-list .arow')].at(-1).getBoundingClientRect().bottom"


def to_end(pg):
    # Every page loaded, then the very end.
    for _ in range(40):
        n = pg.locator("#pane-list .arow").count()
        pg.evaluate(f"{LIST}.scrollTop = {LIST}.scrollHeight")
        pg.wait_for_timeout(200)
        if n == 120 and pg.locator("#pane-list .arow").count() == n:
            return
    raise AssertionError("the list never got to its end")


def finger(ctx, pg):
    cdp = ctx.new_cdp_session(pg)
    x = pg.evaluate("(r => r.left + r.width / 2)(document.querySelector('#pane-list').getBoundingClientRect())")
    def touch(kind, y=None):
        cdp.send("Input.dispatchTouchEvent", {"type": kind, "touchPoints": [] if y is None else [{"x": x, "y": y}]})
    return touch


def flick_and_pull(browser):
    for name, device in (("iPhone", IPHONE), ("iPad", IPAD)):
        reset()
        ctx = context(browser, device)
        pg = login(ctx)
        open_collection(pg, 0)
        to_end(pg)
        touch = finger(ctx, pg)
        rest = pg.evaluate(LAST)
        # A flick: far (200 px) but quick.
        touch("touchStart", 600)
        for y in (550, 500, 450, 400):
            touch("touchMove", y)
        lifted = rest - pg.evaluate(LAST)
        touch("touchEnd")
        steps = pg.evaluate("""() => new Promise((done) => {
          const row = [...document.querySelectorAll('#pane-list .arow')].at(-1), out = [], t0 = performance.now();
          const f = () => { out.push([performance.now() - t0, row.getBoundingClientRect().bottom]); if (performance.now() - t0 < 700) requestAnimationFrame(f); else done(out); };
          f(); })""")
        check(lifted > 40, f"{name}: the list follows the finger ({lifted:.0f} px)")
        check(max(y for _, y in steps) <= rest + 1 and abs(steps[-1][1] - rest) < 1, f"{name}: and comes back without bouncing past its place")
        early = [y for t, y in steps if t < 80]
        check(early[-1] - early[0] < lifted * 0.35, f"{name}: softly ({early[-1] - early[0]:.0f} of {lifted:.0f} px in the first 80 ms)")
        check(unread() == 120, f"{name}: a flick marks nothing")
        # Caught while it comes back: it goes on from there.
        touch("touchStart", 600)
        for y in (550, 500, 450):
            touch("touchMove", y)
        touch("touchEnd")
        pg.wait_for_timeout(120)
        # Measured around the very same event: the list is moving by itself.
        pg.evaluate(f"""() => {{
          const last = () => {LAST};
          window.addEventListener('touchmove', () => {{ window.before = last(); }}, {{ capture: true, once: true }});
          document.addEventListener('touchmove', () => {{ window.after = last(); }}, {{ once: true }});
        }}""")
        touch("touchStart", 600)
        touch("touchMove", 580)
        pg.wait_for_function("window.after !== undefined")
        a, b = pg.evaluate("[window.before, window.after]")
        check(a < rest - 5, f"{name}: caught on its way back ({rest - a:.0f} px up)")
        check(b <= a, f"{name}: a second touch does not drop the list ({b - a:.0f} px)")
        touch("touchEnd")
        pg.wait_for_timeout(600)
        # A pull held for a moment, the finger still at the end of it.
        touch("touchStart", 600)
        for y in (550, 500, 450, 400):
            touch("touchMove", y)
        pg.wait_for_selector("#pane-list .pte-armed", timeout=2000)
        touch("touchEnd")
        pg.wait_for_timeout(900)
        check(unread() == 0, f"{name}: a held pull marks all as read")
        check(not pg.errors, "no page errors")
        ctx.close()


def missing_pictures(browser):
    with db() as c:
        c.execute("UPDATE articles SET thumbnail = 'https://img.example.com/nope.jpg' WHERE title IN ('Articolo numero 117', 'Articolo numero 118', 'Articolo numero 119')")
        c.execute("UPDATE articles SET thumbnail = 'https://img.example.com/nope.jpg', url = 'https://www.youtube.com/watch?v=abcdefghijk' WHERE title = 'Articolo numero 120'")
    try:
        ctx = context(browser)
        pg = login(ctx)
        held = []
        pg.route(lambda u: "nope.jpg" in u, lambda r: held.append(r))
        open_collection(pg, 0)
        to_end(pg)
        tops = "[...document.querySelectorAll('#pane-list .arow')].map((r) => Math.round(r.getBoundingClientRect().top))"
        before = pg.evaluate(tops)
        check(len(held) > 0, "the pictures are being loaded")
        for r in held:
            r.fulfill(status=404, body="")
        pg.wait_for_timeout(400)
        check(pg.locator("#pane-list .arow img[src*=nope]").count() == 0, "the missing pictures are gone")
        check(pg.evaluate(tops) == before, "and no row moved")
        check(not pg.errors, "no page errors")
    finally:
        with db() as c:
            c.execute("UPDATE articles SET thumbnail = '', url = 'https://example.com/a/120' WHERE title = 'Articolo numero 120'")
            c.execute("UPDATE articles SET thumbnail = ''")


def next_page_in_time(browser):
    # A fast swipe (4000 px/s) while the server takes 0.6 s to answer.
    ctx = context(browser)
    pg = login(ctx)
    pg.route("**/api/articles?*", lambda r: (time.sleep(0.6), r.continue_()))
    open_collection(pg, 3)  # Tutti: not loaded in advance
    pg.wait_for_selector("#pane-list .arow")
    pg.wait_for_timeout(500)
    stuck, rows = pg.evaluate("""() => new Promise((done) => {
      const s = document.querySelector('#pane-list .pane-scroll'), t0 = performance.now();
      let last = t0, stuck = 0;
      const f = () => {
        const now = performance.now(), dt = now - last, n = s.querySelectorAll('.arow').length;
        const end = s.scrollTop >= s.scrollHeight - s.clientHeight - 1;
        last = now;
        if (end && n < 120) stuck += dt;
        if ((end && n >= 120) || now - t0 > 9000) { done([Math.round(stuck), n]); return; }
        s.scrollTop += 4 * dt;
        requestAnimationFrame(f);
      };
      f();
    })""")
    check(rows == 120 and stuck == 0, f"a fast swipe never waits at a temporary end ({stuck} ms, {rows} rows)")
    check(not pg.errors, "no page errors")


def new_articles_do_not_move_rows(browser):
    pg = login(context(browser))
    open_collection(pg, 0)
    to_end(pg)
    tops = "[...document.querySelectorAll('#pane-list .arow')].map((r) => r.getBoundingClientRect().top)"
    before = pg.evaluate(tops)
    with db() as c:
        feed, user = c.execute("SELECT feed_id, user_id FROM articles LIMIT 1").fetchone()
        now = int(time.time())
        for i in range(5):
            c.execute("""INSERT INTO articles(feed_id, user_id, guid_hash, url, title, author, content, preview, thumbnail, published_at, fetched_at)
                         VALUES(?, ?, ?, ?, 'Appena arrivato', '', '', '', '', ?, ?)""", (feed, user, f"extra-new-{i}", f"https://example.com/new/{i}", now, now))
    pg.evaluate("document.dispatchEvent(new Event('visibilitychange'))")
    pg.wait_for_timeout(700)
    check(home_counts(pg)["unread"] == 125, "the counters know about the new articles")
    check(pg.evaluate(tops) == before, "and the list on screen does not move")


def header_updated_in_place(browser):
    # Emptying the title and the count, even for an instant, makes Safari
    # drop the list when it is at its end (Chromium does not: here we check
    # that they are never emptied).
    pg = login(context(browser))
    pg.evaluate("localStorage.setItem('prefs', JSON.stringify({...JSON.parse(localStorage.getItem('prefs')||'{}'), mark_on_scroll: true}))")
    pg.reload()
    pg.wait_for_selector(".deck-card")
    open_collection(pg, 0)
    pg.wait_for_timeout(500)
    count = pg.inner_text("#pane-list .page-sub")
    pg.evaluate("""() => {
      window.emptied = 0;
      new MutationObserver((list) => { window.emptied += list.length; })
        .observe(document.querySelector('#pane-list .list-head'), { subtree: true, childList: true });
    }""")
    to_end(pg)
    pg.wait_for_timeout(900)
    after = pg.inner_text("#pane-list .page-sub")
    check(unread() < 120 and after != count, f"the articles scrolled past are read, the count follows ({count} -> {after})")
    check(pg.evaluate("window.emptied") == 0, "the title and the count change in place")
    check(pg.evaluate(f"{LIST}.scrollTop >= {LIST}.scrollHeight - {LIST}.clientHeight - 1"), "the list stays at its end")
    check(not pg.errors, "no page errors")


if __name__ == "__main__":
    run(flick_and_pull, missing_pictures, next_page_in_time, new_articles_do_not_move_rows, header_updated_in_place)
