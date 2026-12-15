"""Podcasts: episodes play in the reader with a small player, the time is
kept on the server for any device, and the next episode follows."""
import io, struct, wave
from lib import *

AUDIO = "https://cdn.podcast.test/"


def silence(secs=120, rate=8000):
    """A WAV of silence: plays in Chromium without codecs or network."""
    buf = io.BytesIO()
    with wave.open(buf, "wb") as w:
        w.setnchannels(1)
        w.setsampwidth(1)
        w.setframerate(rate)
        w.writeframes(b"\x80" * (secs * rate))
    return buf.getvalue()


WAV = silence()


def episodes(n=2):
    """The first n articles of "All" become episodes of two minutes."""
    ids = [r[0] for r in sql("SELECT id FROM articles ORDER BY published_at DESC, id DESC LIMIT ?", n)]
    for i, aid in enumerate(ids):
        sql("UPDATE articles SET audio_url = ?, audio_type = 'audio/wav', audio_duration = 120 WHERE id = ?", f"{AUDIO}ep{i}.wav", aid)
    return ids


def serve_audio(ctx):
    """The podcast's server, with byte ranges as real ones have (seeking
    needs them)."""
    def handle(route):
        rng = route.request.headers.get("range", "")
        if rng.startswith("bytes="):
            a, _, b = rng[6:].partition("-")
            start = int(a or 0)
            end = min(int(b) if b else len(WAV) - 1, len(WAV) - 1)
            route.fulfill(status=206, body=WAV[start:end + 1], headers={
                "Content-Type": "audio/wav", "Accept-Ranges": "bytes", "Content-Range": f"bytes {start}-{end}/{len(WAV)}"})
        else:
            route.fulfill(status=200, body=WAV, headers={"Content-Type": "audio/wav", "Accept-Ranges": "bytes"})
    ctx.route(AUDIO + "**", handle)


def place(aid):
    return sql("SELECT progress, position FROM articles WHERE id = ?", aid)[0]


def where(pg):
    return pg.inner_text(".episode-bar .listen-where")


def seconds(text):
    t = 0
    for part in text.split(" / ")[0].split(":"):
        t = t * 60 + int(part)
    return t


def player(browser):
    first, second = episodes()
    sql("UPDATE articles SET audio_url = '' WHERE id = ?", second)  # one episode only
    ctx = context(browser)
    serve_audio(ctx)
    pg = login(ctx)
    open_collection(pg, 3)
    row = f".arow[data-id='{first}']"
    check(pg.locator(f"{row} use[href='#x-headphones']").count() == 1, "the list marks the episode")
    check("2 min" in pg.inner_text(row), "with its length")
    pg.click(row)
    pg.wait_for_selector(".episode-card")
    check("Ascolta l'episodio" in pg.inner_text(".episode-card"), "the card plays it")
    pg.click(".episode-play")
    pg.wait_for_selector(".episode-bar")
    pg.wait_for_timeout(1600)
    check(seconds(where(pg)) >= 1 and "2:00" in where(pg), f"it plays ({where(pg)})")
    pg.click(".episode-bar button[aria-label='Avanti di 30 secondi']")
    pg.wait_for_timeout(300)
    check(seconds(where(pg)) >= 31, f"forward 30 s ({where(pg)})")
    pg.click(".episode-bar .listen-play")  # pause: the time is saved
    pg.wait_for_timeout(800)
    progress, pos = place(first)
    check(20 <= progress <= 35 and '"t":3' in pos, f"the time is kept ({progress}, {pos})")
    pg.click(".episode-bar button[aria-label='Indietro di 15 secondi']")
    pg.wait_for_timeout(300)
    check(16 <= seconds(where(pg)) <= 22, f"back 15 s ({where(pg)})")
    pg.click(".episode-bar .listen-rate")
    check(pg.inner_text(".episode-bar .listen-rate") == "1,25×", "speed")
    pg.click(".episode-bar button[aria-label=\"Ferma l'episodio\"]")
    pg.wait_for_timeout(600)
    check(pg.locator(".episode-bar").count() == 0, "the player closes")
    t = int(place(first)[1].split('"t":')[1].split("}")[0].split(",")[0])
    check(16 <= t <= 22, f"where it stopped ({t})")

    # On the iPad: the list shows how much was heard, the card resumes.
    ctx2 = context(browser, IPAD)
    serve_audio(ctx2)
    b = login(ctx2)
    open_collection(b, 3)
    check(b.locator(f"{row} .a-progress").count() == 1, "the list shows how much was heard")
    b.click(row)
    b.wait_for_selector(".episode-card")
    check(f"Riprendi da 0:{t:02d}" in b.inner_text(".episode-card"), f"the card resumes ({b.inner_text('.episode-card')})")
    b.click(".episode-play")
    b.wait_for_selector(".episode-bar")
    b.wait_for_timeout(1200)
    check(seconds(where(b)) >= t, f"from the same time ({where(b)})")
    # To the end: forgotten, and with only one episode the player closes.
    b.evaluate("(()=>{const s=document.querySelector('.episode-seek');s.value='995';s.dispatchEvent(new Event('input'));s.dispatchEvent(new Event('change'))})()")
    b.wait_for_selector(".episode-bar", state="detached", timeout=8000)
    check(place(first) == (0, ""), f"heard to the end: forgotten ({place(first)})")
    check(not pg.errors and not b.errors, "no page errors")


def next_episode(browser):
    first, second = episodes()
    ctx = context(browser)
    serve_audio(ctx)
    pg = login(ctx)
    open_collection(pg, 3)
    pg.click(f".arow[data-id='{first}']")
    pg.wait_for_selector(".episode-card")
    pg.click(".episode-play")
    pg.wait_for_selector(".episode-bar")
    pg.wait_for_timeout(500)
    pg.evaluate("(()=>{const s=document.querySelector('.episode-seek');s.value='998';s.dispatchEvent(new Event('input'))})()")
    title = sql("SELECT title FROM articles WHERE id = ?", second)[0][0]
    for _ in range(40):
        pg.wait_for_timeout(250)
        if pg.locator(f".reader-title:has-text('{title}')").count():
            break
    check(pg.locator(f".reader-title:has-text('{title}')").count() == 1, "the next episode opens at the end")
    pg.wait_for_selector(".episode-bar", timeout=5000)
    pg.wait_for_timeout(1500)
    check(seconds(where(pg)) >= 1, f"the next episode plays by itself ({where(pg)})")
    check(not pg.errors, "no page errors")


if __name__ == "__main__":
    run(player, next_episode)
