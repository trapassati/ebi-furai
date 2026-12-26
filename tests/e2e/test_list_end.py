"""The end of a list on touch screens: a flick is not a pull, the list comes
back softly, and a missing picture never moves the rows."""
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
        a = pg.evaluate(LAST)
        touch("touchStart", 600)
        touch("touchMove", 580)
        b = pg.evaluate(LAST)
        check(b - a < 25, f"{name}: a second touch does not drop the list ({b - a:.0f} px)")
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


if __name__ == "__main__":
    run(flick_and_pull, missing_pictures)
