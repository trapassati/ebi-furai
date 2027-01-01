"""Reading: mark all as read and undo, counters, empty states, preferences."""
import time
from lib import *


def mark_all_and_undo(browser):
    sql("UPDATE articles SET read = 1 WHERE id IN (SELECT id FROM articles ORDER BY id LIMIT 5)")
    before = unread()
    opens = sql("SELECT COALESCE(SUM(opens), 0) FROM feed_opens")[0][0]
    pg = login(context(browser))
    open_collection(pg, 0)
    pg.click("#pane-list button[aria-label='Segna tutto come letto']")
    # The counter rolls down to zero (0.9 s), long before the server answers.
    for _ in range(12):
        pg.wait_for_timeout(100)
        if home_counts(pg)["unread"] == 0:
            break
    check(home_counts(pg)["unread"] == 0, "home counters at zero at once")
    pg.wait_for_selector("#pane-list .empty-papers", state="visible", timeout=8000)
    check(unread() == 0, "server: everything read")
    check(sql("SELECT COALESCE(SUM(opens), 0) FROM feed_opens")[0][0] == opens, "marking all as read is not opening")
    check(pg.locator(".confirm").count() == 0, "no question first: the countdown is the way back")
    check(pg.locator(".toast").count() == 0, "no pill with Annulla any more")
    btn = "#pane-list .dock button.mark-countdown"
    check(pg.locator(btn).get_attribute("aria-label") == "Annulla", "the ✓ turns into Annulla while it counts down")
    check(pg.locator(f"{btn} use").first.get_attribute("href") == "#o-arrow-uturn-left", "with the undo arrow")
    pg.click(btn)
    pg.wait_for_timeout(2500)
    check(unread() == before, f"undo brings back exactly {before} articles (the 5 read before stay read)")
    check(pg.locator("#pane-list .arow:not(.read)").count() > 0, "the list shows them again")
    check(pg.locator("#pane-list button[aria-label='Segna tutto come letto']:not(.mark-countdown)").count() == 1, "and the ✓ is back")
    # Left alone, the countdown ends by itself after 5 seconds and the marking stays.
    pg.click("#pane-list button[aria-label='Segna tutto come letto']")
    pg.wait_for_timeout(1000)
    offset = pg.evaluate("parseFloat(getComputedStyle(document.querySelector('#pane-list .mark-timer circle')).strokeDashoffset)")
    check(10 < offset < 40, f"the ring empties as the seconds go ({offset})")
    pg.wait_for_timeout(4600)
    check(pg.locator("#pane-list .dock button.mark-countdown").count() == 0, "after 5 s the countdown is over")
    check(unread() == 0, "and everything stays read")
    pg.keyboard.press("Escape")  # nothing to undo any more: Esc only goes back
    pg.wait_for_timeout(1500)
    check(unread() == 0, "Esc after the countdown undoes nothing")
    check(not pg.errors, "no page errors")


def mark_all_undo_keyboard(browser):
    pg = login(context(browser, IPAD))
    open_collection(pg, 0)
    before = unread()
    pg.keyboard.press("Shift+A")
    pg.wait_for_selector("#pane-list .dock button.mark-countdown")
    pg.wait_for_timeout(1500)
    check(unread() == 0, "⇧A marks everything")
    pg.keyboard.press("Escape")
    pg.wait_for_timeout(2500)
    check(unread() == before, "Esc during the countdown undoes it")
    check(pg.locator("#pane-list .dock button.mark-countdown").count() == 0, "and the countdown stops")
    check(not pg.errors, "no page errors")


def counters_follow_server(browser):
    pg = login(context(browser))
    open_collection(pg, 3)
    pg.wait_for_timeout(16000)  # the home counters are re-read when older than 15 s
    fid, uid = sql("SELECT id, user_id FROM feeds LIMIT 1")[0]
    now = int(time.time())
    with db() as c:
        for i in range(3):
            c.execute("""INSERT INTO articles(feed_id, user_id, guid_hash, url, title, author, content, preview, thumbnail, published_at, fetched_at)
                         VALUES(?, ?, ?, '', ?, '', '', '', '', ?, ?)""", (fid, uid, f"extra-{now}-{i}", f"Nuovo {i}", now, now))
    before = unread()
    pg.click("#pane-list button[aria-label=Indietro]")
    pg.wait_for_timeout(1800)
    check(home_counts(pg)["unread"] == before, "articles fetched meanwhile show up back on the home")


def empty_states_aligned(browser):
    pg = login(context(browser, IPAD))
    open_collection(pg, 0)
    pg.click("#pane-list .arow >> nth=0")
    pg.wait_for_selector("#pane-reader .article-body")
    pg.click("#pane-list button[aria-label='Segna tutto come letto']")
    pg.wait_for_selector("#pane-list .empty-papers", state="visible", timeout=8000)
    pg.wait_for_timeout(1000)
    tops = pg.evaluate("[...document.querySelectorAll('.empty-title')].filter(e=>e.offsetParent).map(e=>Math.round(e.getBoundingClientRect().top))")
    check(len(tops) == 2, "list and reader both empty when everything is read")
    check(abs(tops[0] - tops[1]) <= 1, f"'Hai letto tutto' and 'Nessun articolo aperto' on the same line {tops}")
    pics = pg.evaluate("[...document.querySelectorAll('.empty-figure')].filter(e=>e.offsetParent).map(f=>{const r=f.firstElementChild.getBoundingClientRect();return [Math.round(r.height),Math.round(r.top+r.height/2)]})")
    check(abs(pics[0][0] - pics[1][0]) <= 1 and abs(pics[0][1] - pics[1][1]) <= 1, f"the floating cards as big as the reader's picture, on the same line {pics}")


def preferences_per_device(browser):
    style = "(()=>{const s=getComputedStyle(document.documentElement);return [s.getPropertyValue('--reader-line').trim(), s.getPropertyValue('--list-scale').trim()]})()"
    a = login(context(browser))
    b = login(context(browser))
    a.click("button[aria-label=Impostazioni]")
    a.wait_for_timeout(700)
    settings_page(a, "appearance")
    a.click("button[data-v='1.85']")
    a.click("button[data-v='1.25']")
    a.wait_for_timeout(300)
    check(a.evaluate(style) == ["1.85", "1.25"], "device A: line spacing and list text changed")
    b.reload()
    b.wait_for_selector(".deck-card")
    check(b.evaluate(style) == ["1.65", "1"], "device B keeps its own settings")


def image_viewer(browser):
    pg = login(context(browser))
    check(pg.evaluate("getComputedStyle(document.documentElement).touchAction") == "manipulation", "no double-tap zoom on the page")
    prevented = "(() => { const e = new Event('gesturestart', { cancelable: true, bubbles: true }); document.body.dispatchEvent(e); return e.defaultPrevented; })()"
    check(pg.evaluate(prevented), "the page's pinch zoom is stopped")
    open_collection(pg, 0)
    pg.locator("#pane-list .arow").first.click()
    pg.wait_for_selector("#pane-reader .article-body")
    # Article images come through the image proxy, which cannot reach this
    # test server: a same-origin picture is put in the article instead.
    pg.evaluate("""(() => { const b = document.querySelector('#pane-reader .article-body');
      const p = document.createElement('p'); const i = document.createElement('img');
      i.src = '/static/icons/icon-512.png'; i.alt = 'Un gambero'; p.append(i); b.prepend(p); })()""")
    img = pg.locator("#pane-reader .article-body img[alt='Un gambero']").first
    for _ in range(50):
        if img.evaluate("(i) => i.naturalWidth") > 0:
            break
        pg.wait_for_timeout(100)
    img.click()
    pg.wait_for_selector(".iv[role=dialog] .iv-img")
    check(pg.inner_text(".iv-caption") == "Un gambero", "the image opens full screen, with its caption")
    pg.wait_for_timeout(600)
    check(pg.evaluate("(() => { const e = new Event('gesturestart', { cancelable: true, bubbles: true }); document.querySelector('.iv-img').dispatchEvent(e); return !e.defaultPrevented; })()"),
          "zooming is allowed in the viewer")
    box = pg.locator(".iv-img").bounding_box()
    pg.mouse.move(box["x"] + box["width"] / 2, box["y"] + box["height"] / 2)
    pg.keyboard.down("Control")
    pg.mouse.wheel(0, -300)
    pg.keyboard.up("Control")
    pg.wait_for_timeout(300)
    scale = pg.evaluate("gsap.getProperty(document.querySelector('.iv-img'), 'scale')")
    check(scale > 2, f"it zooms in ({scale:.1f}x)")
    pg.keyboard.press("Escape")
    pg.wait_for_selector(".iv", state="detached")
    check(pg.locator("#pane-reader .article-body").count() >= 1, "Esc closes it, the article stays open")
    img.click()
    pg.wait_for_selector(".iv .iv-close")
    pg.wait_for_timeout(500)
    pg.click(".iv .iv-close")
    pg.wait_for_selector(".iv", state="detached")
    check(True, "the close button closes it")
    check(not pg.errors, "no page errors")

# Counts the sounds started (each tone or noise is one source).
COUNT_SOUNDS = """(() => {
  window.__snd = 0;
  for (const C of [window.OscillatorNode, window.AudioBufferSourceNode]) {
    const start = C.prototype.start;
    C.prototype.start = function (...a) { window.__snd++; return start.apply(this, a); };
  }
})()"""


def sound_effects(browser):
    ctx = context(browser, DESKTOP)
    ctx.add_init_script(COUNT_SOUNDS)
    pg = login(ctx)
    sounds = lambda: pg.evaluate("window.__snd")
    open_collection(pg, 0)
    pg.click("#pane-list .arow >> nth=0")
    pg.wait_for_selector("#pane-reader .article-body")
    pg.keyboard.press("s")
    pg.wait_for_timeout(300)
    check(sounds() == 0, "sounds are off by default")

    pg.click("button[aria-label=Impostazioni]")
    pg.wait_for_timeout(700)
    settings_page(pg, "sounds")
    pg.click(".switch-row:has-text('Effetti sonori') [role=switch]")
    pg.wait_for_timeout(300)
    check(sounds() == 3, "turning them on plays a preview")
    check(pg.locator(".sound-volume button[data-v='60'].on").count() == 1, "medium volume by default")
    pg.keyboard.press("Escape")
    pg.wait_for_timeout(800)
    pg.click("#pane-reader .article-body")

    pg.evaluate("window.__snd = 0")
    pg.keyboard.press("s")  # unstar: silent
    pg.wait_for_timeout(300)
    check(sounds() == 0, "removing a star is silent")
    pg.keyboard.press("s")
    pg.wait_for_timeout(300)
    check(sounds() == 3, "starring plays the crystal")
    pg.evaluate("window.__snd = 0")
    pg.keyboard.press("m")  # the open article is read: back to unread, silent
    pg.wait_for_timeout(300)
    check(sounds() == 0, "marking as unread is silent")
    pg.keyboard.press("m")
    pg.wait_for_timeout(300)
    check(sounds() == 1, "marking as read plays the drop")
    pg.evaluate("window.__snd = 0")
    pg.click("#pane-list button[aria-label='Segna tutto come letto']")
    pg.wait_for_timeout(500)
    check(sounds() == 1, "mark all as read plays the swoosh")
    check(not pg.errors, "no page errors")


def reading_appearance(browser):
    # The "Aa" window holds only what changes the article and always fits,
    # with Done in reach, even on a small iPhone.
    pg = login(context(browser, {"viewport": {"width": 375, "height": 667}, "has_touch": True, "is_mobile": True}))
    opens = sql("SELECT COALESCE(SUM(opens), 0) FROM feed_opens")[0][0]
    open_collection(pg, 0)
    pg.click(".arow >> nth=0")
    pg.wait_for_selector(".article-body")
    pg.wait_for_timeout(600)
    check(sql("SELECT COALESCE(SUM(opens), 0) FROM feed_opens")[0][0] == opens + 1, "opening an article counts for its feed")
    pg.click("button[aria-label=Aspetto]")
    pg.wait_for_selector(".reading-appearance")
    pg.wait_for_timeout(600)
    text = pg.inner_text(".reading-appearance")
    check("Effetti sonori" not in text and "Lingua" not in text and "Testo della lista" not in text,
          "no sounds, language or list size in the Aa window")
    check("Interlinea" in text, "the line spacing is there")
    box = pg.evaluate("(() => { const r = document.querySelector('.sheet').getBoundingClientRect(); return [r.top, r.bottom]; })()")
    check(box[0] > 40 and box[1] <= 667 + 1, f"the window fits with room above it ({box})")
    pg.click(".reading-appearance button:has-text('Fine')")
    pg.wait_for_timeout(700)
    check(pg.locator(".reading-appearance").count() == 0, "Done closes it")
    check(not pg.errors, "no page errors")


# A stand-in for the device's voice: it records what it is asked to say and
# "says" each piece in 40 ms.
FAKE_SPEECH = """(() => {
  window.__said = [];
  const pending = new Set();
  const fake = {
    speaking: false,
    getVoices: () => [
      { lang: 'it-IT', name: 'Grandma', voiceURI: 'com.apple.eloquence.it-IT.Grandma', localService: true, default: true },
      { lang: 'it-IT', name: 'Alice', voiceURI: 'com.apple.voice.compact.it-IT.Alice', localService: true, default: false },
      { lang: 'it-IT', name: 'Federica', voiceURI: 'com.apple.voice.premium.it-IT.Federica', localService: true, default: false },
      { lang: 'en-US', name: 'Samantha (Enhanced)', voiceURI: 'com.apple.voice.enhanced.en-US.Samantha', localService: true, default: false },
    ],
    speak(u) {
      window.__said.push({ text: u.text, lang: u.lang, voice: u.voice && u.voice.name, rate: u.rate });
      fake.speaking = true;
      const id = setTimeout(() => { pending.delete(id); fake.speaking = pending.size > 0; u.onend && u.onend(); }, 40);
      pending.add(id);
    },
    cancel() { pending.forEach(clearTimeout); pending.clear(); fake.speaking = false; },
    pause() {}, resume() {},
    addEventListener() {}, removeEventListener() {},
  };
  Object.defineProperty(window, 'speechSynthesis', { value: fake, configurable: true });
  window.SpeechSynthesisUtterance = class { constructor(text) { this.text = text; this.lang = ''; this.voice = null; this.rate = 1; } };
})()"""


def listen_to_article(browser):
    ctx = context(browser)
    ctx.add_init_script(FAKE_SPEECH)
    pg = login(ctx)
    said = lambda: pg.evaluate("window.__said.length")
    open_collection(pg, 3)
    pg.click(".arow >> nth=0")
    pg.wait_for_selector(".article-body")
    pg.wait_for_timeout(600)
    pg.click("#pane-reader button[aria-label=Ascolta]")
    pg.wait_for_selector(".listen-bar")
    pg.wait_for_timeout(100)
    check(said() >= 1, "it starts reading")
    first = pg.evaluate("window.__said[0]")
    check(first["rate"] == 1, f"at normal speed ({first})")
    check(first["voice"] == "Federica", f"the best Italian voice, not a joke one ({first})")
    check(pg.locator(".reader-title.speaking, .article-body .speaking").count() == 1, "one paragraph is highlighted")

    # Pause: nothing more is said.
    pg.click(".listen-play")
    n = said()
    pg.wait_for_timeout(300)
    check(said() == n, "pause stops the voice")
    check(pg.locator(".listen-play[aria-label=Riproduci]").count() == 1, "the button turns into play")
    where = pg.inner_text(".listen-where")
    pg.click(".listen-bar button[aria-label='Paragrafo successivo']")
    check(pg.inner_text(".listen-where") != where, f"next paragraph ({where} -> {pg.inner_text('.listen-where')})")

    # Speed: 1.25 from the next piece, remembered on the device.
    pg.click(".listen-rate")
    check(pg.inner_text(".listen-rate") == "1,25×", f"speed shown ({pg.inner_text('.listen-rate')})")
    pg.click(".listen-play")
    pg.wait_for_timeout(100)
    check(pg.evaluate("window.__said[window.__said.length - 1].rate") == 1.25, "read at the new speed")

    # Closing stops and clears the highlight.
    pg.click(".listen-bar button[aria-label='Smetti di ascoltare']")
    pg.wait_for_timeout(500)
    check(pg.locator(".listen-bar").count() == 0 and pg.locator(".speaking").count() == 0, "closed, nothing highlighted")

    # To the end, continuous listening on (the default): "Next: <title>",
    # then the next article of the list opens and is read from its title.
    title = pg.inner_text(".reader-title")
    pg.click("#pane-reader button[aria-label=Ascolta]")
    pg.wait_for_selector(".listen-next:not([hidden])", timeout=30000)
    upcoming = pg.inner_text(".listen-next-title")
    check(upcoming and upcoming != title, f"the next title is shown ({upcoming})")
    pg.wait_for_function("t => document.querySelector('.reader-title') && document.querySelector('.reader-title').innerText !== t", arg=title, timeout=10000)
    pg.wait_for_selector(".reader-title.speaking", timeout=5000)
    check(pg.inner_text(".reader-title") == upcoming, "the next article is read")
    check(pg.locator(".listen-next:not([hidden])").count() == 0, "the next title goes away")

    # Continuous listening off: at the end the player closes by itself.
    pg.click(".listen-bar button[aria-label='Smetti di ascoltare']")
    pg.wait_for_timeout(500)
    pg.evaluate("(() => { const p = JSON.parse(localStorage.getItem('prefs')); p.listen_continue = false; localStorage.setItem('prefs', JSON.stringify(p)); })()")
    pg.reload()
    pg.wait_for_selector(".article-body")
    pg.wait_for_timeout(600)
    pg.click("#pane-reader button[aria-label=Ascolta]")
    pg.wait_for_selector(".listen-bar")
    pg.wait_for_selector(".listen-bar", state="detached", timeout=30000)
    check(pg.locator(".speaking").count() == 0, "at the end the player closes")

    # Another article stops it.
    pg.click("#pane-reader button[aria-label=Ascolta]")
    pg.wait_for_selector(".listen-bar")
    pg.evaluate("document.querySelector('#pane-reader button[aria-label=\\'Articolo successivo\\']').click()")
    pg.wait_for_selector(".listen-bar", state="detached", timeout=3000)
    check(pg.locator(".listen-bar").count() == 0, "opening another article stops it")
    guess = pg.evaluate("""import('/static/js/views/listen.js').then(m => [
      m.guessLang('The new version of the library is out and it works with the older one for you', 'it'),
      m.guessLang('La nuova versione della libreria è uscita e non funziona con quella che hai per il momento', 'en'),
      m.guessLang('ok', 'it')])""")
    check(guess == ["en", "it", "it"], f"the language of the article is guessed ({guess})")
    pg.evaluate("localStorage.removeItem('prefs')")
    check(not pg.errors, "no page errors")


def reading_position(browser):
    aid = sql("SELECT id FROM articles ORDER BY length(content) DESC LIMIT 1")[0][0]
    sql("UPDATE articles SET words = 3500 WHERE id = ?", aid)
    place = lambda: sql("SELECT progress, position FROM articles WHERE id = ?", aid)[0]
    scroll = "(y)=>{const s=document.querySelector('#pane-reader .pane-scroll');s.scrollTop=typeof y==='number'?y:s.scrollHeight;s.dispatchEvent(new Event('scroll'))}"
    # The paragraph at the top of the reader (below the bar).
    at_top = """()=>{const s=document.querySelector('#pane-reader .pane-scroll');const bar=s.parentElement.querySelector(':scope > .bar');const top=Math.max(s.getBoundingClientRect().top+parseFloat(getComputedStyle(s).paddingTop),bar?bar.getBoundingClientRect().bottom:0)+8;
      const b=[...document.querySelectorAll('#pane-reader .article-body > *')];return b.findIndex(e=>e.getBoundingClientRect().bottom>top)}"""

    # iPhone: halfway through a long article, the place is kept.
    a = login(context(browser))
    open_collection(a, 3)
    a.click(f".arow[data-id='{aid}']")
    a.wait_for_selector("#pane-reader .article-body")
    a.wait_for_timeout(700)
    a.evaluate(scroll, 3000)
    a.wait_for_timeout(2200)
    progress, pos = place()
    check(10 < progress < 90 and '"b":' in pos, f"the place is saved ({progress}, {pos})")
    left = a.evaluate(at_top)
    a.click("#pane-reader button[aria-label=Indietro]")
    a.wait_for_timeout(900)
    bar = a.locator(f".arow[data-id='{aid}'] .a-progress")
    check(bar.count() == 1, "the list shows how much was read")
    check(f"{progress}%" in (a.get_attribute(f".arow[data-id='{aid}']", "aria-label") or ""), "and says it to VoiceOver")

    # iPad: the article opens at the same paragraph, with a way back to the top.
    b = login(context(browser, IPAD))
    open_collection(b, 3)
    b.click(f".arow[data-id='{aid}']")
    b.wait_for_selector("#pane-reader .article-body")
    b.wait_for_timeout(1200)
    check(b.locator(".toast:has-text('Ripreso da dove eri')").count() == 1, "it says it went back to the place")
    check(b.evaluate(at_top) == left, f"same paragraph at the top on the other device ({b.evaluate(at_top)} vs {left})")
    check(b.locator(f".arow[data-id='{aid}'] .a-progress").count() == 1, "the bar shows in the iPad list too")
    b.click(".toast-action:has-text('Torna all')")
    b.wait_for_timeout(2600)
    top = b.evaluate("document.querySelector('#pane-reader .pane-scroll').scrollTop")
    check(top < 40, f"back to the top ({top})")
    check(place()[0] == 0, f"at the start nothing is kept ({place()})")

    # Halfway again, then to the end: read, the place is forgotten.
    b.evaluate(scroll, 3000)
    b.wait_for_timeout(2200)
    check(place()[0] > 0, "halfway again: kept")
    b.evaluate(scroll, None)
    b.wait_for_timeout(2200)
    check(place() == (0, ""), f"read to the end: forgotten ({place()})")
    check(b.locator(f".arow[data-id='{aid}'] .a-progress").count() == 0, "the bar goes away")

    check(not a.errors and not b.errors, "no page errors")


def reading_position_kept_on_back(browser):
    # iPhone: back to the list right after the reader moved (the jump to the
    # place kept, or a scroll): the hidden reader must not forget the place.
    aid = sql("SELECT id FROM articles ORDER BY length(content) DESC LIMIT 1")[0][0]
    sql("UPDATE articles SET words = 3500, read = 0 WHERE id = ?", aid)
    place = lambda: sql("SELECT progress, position FROM articles WHERE id = ?", aid)[0]
    scroll = "(y)=>{const s=document.querySelector('#pane-reader .pane-scroll');s.scrollTop=y;s.dispatchEvent(new Event('scroll'))}"
    a = login(context(browser))
    open_collection(a, 3)
    a.click(f".arow[data-id='{aid}']")
    a.wait_for_selector("#pane-reader .article-body")
    a.wait_for_timeout(700)
    a.evaluate(scroll, 3000)
    a.wait_for_timeout(300)
    a.click("#pane-reader button[aria-label=Indietro]")
    a.wait_for_timeout(3000)
    progress, pos = place()
    check(10 < progress < 90, f"going back at once keeps the place ({progress}, {pos})")
    bar = a.locator(f".arow[data-id='{aid}'] .a-progress")
    check(bar.count() == 1, "the bar stays in the list")
    # Opened again: back to the place, and back to the list at once.
    a.click(f".arow[data-id='{aid}']")
    a.wait_for_selector(".toast:has-text('Ripreso da dove eri')")
    a.click("#pane-reader button[aria-label=Indietro]")
    a.wait_for_timeout(3500)
    check(place()[0] == progress, f"reopened and left: still kept ({place()})")
    check(bar.count() == 1, "the bar is still there a few seconds later")
    check(not a.errors, "no page errors")


# A screen lock that counts: held now, asked in all. With __slow the answer
# takes a moment, as on a real device.
FAKE_WAKE = """(() => {
  window.__held = 0; window.__asked = 0; window.__slow = 0;
  const locks = new Set();
  const make = () => {
    const l = { released: false, release: async () => { if (!l.released) { l.released = true; locks.delete(l); window.__held--; } } };
    window.__held++; locks.add(l);
    return l;
  };
  const wakeLock = { request: async () => { window.__asked++; if (window.__slow) await new Promise((r) => setTimeout(r, window.__slow)); return make(); } };
  Object.defineProperty(navigator, 'wakeLock', { value: wakeLock, configurable: true });
  let state = 'visible';
  Object.defineProperty(document, 'visibilityState', { get: () => state, configurable: true });
  window.__show = (on) => {
    state = on ? 'visible' : 'hidden';
    if (!on) locks.forEach((l) => l.release());
    document.dispatchEvent(new Event('visibilitychange'));
  };
})()"""


def listen_keeps_screen_on(browser):
    ctx = context(browser)
    ctx.add_init_script(FAKE_SPEECH.replace(", 40);", ", 4000);"))
    ctx.add_init_script(FAKE_WAKE)
    pg = login(ctx)

    def held(n, msg):
        pg.wait_for_timeout(150)
        got = pg.evaluate("window.__held")
        check(got == n, f"{msg} ({got})")

    open_collection(pg, 3)
    pg.click(".arow >> nth=0")
    pg.wait_for_selector(".article-body")
    pg.wait_for_timeout(600)
    held(0, "just reading, the screen turns off as usual")
    pg.click("#pane-reader button[aria-label=Ascolta]")
    pg.wait_for_selector(".listen-bar")
    held(1, "kept on while the article is read")
    pg.click(".listen-bar button[aria-label='Paragrafo successivo']")
    held(1, "once only, going on")
    check(pg.evaluate("window.__asked") == 1, "asked once")
    pg.click(".listen-play")
    held(0, "off as usual in pause")
    pg.click(".listen-play")
    held(1, "kept on again after the pause")

    # Hidden, the system lets it go; the voice went on, so it is asked again.
    pg.evaluate("window.__show(false)")
    held(0, "let go when the app is hidden")
    pg.evaluate("window.__show(true)")
    held(1, "kept on again when the app is back and still reading")
    # iOS stops the voice meanwhile: the player is in pause.
    pg.evaluate("window.__show(false); speechSynthesis.cancel(); window.__show(true)")
    held(0, "not when the voice stopped meanwhile")

    # Paused before the system answers: not left on.
    pg.evaluate("window.__slow = 400")
    pg.click(".listen-play")
    pg.click(".listen-play")
    pg.wait_for_timeout(600)
    held(0, "a late answer does not leave the screen on")
    pg.evaluate("window.__slow = 0")
    pg.click(".listen-play")
    held(1, "reading again")
    pg.click(".listen-bar button[aria-label='Smetti di ascoltare']")
    held(0, "off as usual once closed")

    # Refused (low power mode): it reads all the same.
    pg.evaluate("void (navigator.wakeLock.request = async () => { throw new DOMException('no', 'NotAllowedError'); })")
    n = pg.evaluate("window.__said.length")
    pg.click("#pane-reader button[aria-label=Ascolta]")
    pg.wait_for_timeout(200)
    check(pg.evaluate("window.__said.length") > n, "refused, it reads all the same")
    check(not pg.errors, "no page errors")


def listen_settings(browser):
    ctx = context(browser)
    ctx.add_init_script(FAKE_SPEECH)
    pg = login(ctx)
    pg.click("button[aria-label=Impostazioni]")
    pg.wait_for_timeout(700)
    settings_page(pg, "reading")
    check(pg.locator(".settings-sheet .picker:has-text('Automatica: Federica')").count() == 1, "the automatic choice is named")
    check(pg.locator(".settings-sheet .switch-row:has-text('Lettura continua')").count() == 1, "continuous listening is there")
    # Choosing a voice says a few words with it and keeps it on the device.
    pg.locator(".settings-sheet .picker:has-text('Automatica: Federica')").click()
    pg.click(".sheet .row-btn:has-text('Alice (IT)')")
    # The sheet closes first: on a slow machine that takes a while.
    for _ in range(50):
        if pg.evaluate("window.__said.length"):
            break
        pg.wait_for_timeout(100)
    last = pg.evaluate("window.__said[window.__said.length - 1]")
    check(last["voice"] == "Alice", f"the chosen voice is tried ({last})")
    saved = pg.evaluate("JSON.parse(localStorage.getItem('prefs')).listen_voices")
    check(saved.get("it") == "com.apple.voice.compact.it-IT.Alice", f"kept on the device ({saved})")
    pg.evaluate("localStorage.removeItem('prefs')")
    check(not pg.errors, "no page errors")


def voices_arrive_late(browser):
    # iOS: the list is empty at first and no "voiceschanged" comes.
    ctx = context(browser)
    ctx.add_init_script(FAKE_SPEECH)
    ctx.add_init_script("""(() => {
      const all = speechSynthesis.getVoices();
      const t0 = Date.now();
      speechSynthesis.getVoices = () => (Date.now() - t0 > 2500 ? all : []);
      speechSynthesis.addEventListener = () => {};
    })()""")
    pg = login(ctx)
    pg.click("button[aria-label=Impostazioni]")
    pg.wait_for_timeout(700)
    settings_page(pg, "reading")
    pg.wait_for_selector(".settings-sheet .picker:has-text('Automatica: Federica')", timeout=8000)
    check(True, "the voices show up when they arrive")
    check(not pg.errors, "no page errors")


def reader_bar_groups(browser):
    """Read and share are round buttons at the two ends; the capsule between
    them is as wide as its buttons, the same on the iPhone and the iPad, and
    the title opens the article on the site."""
    widths = []
    for device in (IPHONE, IPAD):
        pg = login(context(browser, device))
        open_collection(pg, 0)
        pg.click("#pane-list .arow >> nth=0")
        pg.wait_for_selector("#pane-reader .article-body")
        pg.wait_for_timeout(500)
        dock = pg.evaluate("""[...document.querySelectorAll('#pane-reader .dock > *')].filter(e => e.offsetParent).map(e => {
          const r = e.getBoundingClientRect(); return { cls: e.className, label: e.getAttribute('aria-label'), x: r.x, w: r.width, n: e.children.length } })""")
        check([d["cls"].split()[0] for d in dock] == ["gbtn", "dock-group", "gbtn"], f"round button, capsule, round button {[d['cls'] for d in dock]}")
        check(dock[0]["label"].startswith("Segna come") and dock[2]["label"] == "Condividi", "read on the left, share on the right")
        check(pg.locator("#pane-reader .dock button[aria-label='Apri nel sito']").count() == 0, "no open-on-the-site button in the bar")
        check(pg.locator("#pane-reader .reader-title a[href] .title-link").count() == 1, "the title opens the site and shows it")
        pane = pg.evaluate("(() => { const r = document.getElementById('pane-reader').getBoundingClientRect(); return [r.x, r.width] })()")
        mid = dock[1]["x"] + dock[1]["w"] / 2
        check(abs(mid - (pane[0] + pane[1] / 2)) < 12, f"the capsule is centered ({mid:.0f})")
        widths.append(dock[1]["w"] / dock[1]["n"])
        check(not pg.errors, "no page errors")
        pg.context.close()
    check(abs(widths[0] - widths[1]) < 3, f"the capsule's buttons as far apart on the iPad as on the iPhone {widths}")


if __name__ == "__main__":
    run(mark_all_and_undo, mark_all_undo_keyboard, counters_follow_server, empty_states_aligned, preferences_per_device, image_viewer, sound_effects, reading_appearance, listen_to_article, listen_keeps_screen_on, reading_position, reading_position_kept_on_back, listen_settings, voices_arrive_late, reader_bar_groups)
