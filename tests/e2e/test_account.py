"""Account: two-step verification, connected devices, backups."""
import base64, gzip, hashlib, hmac, http.server, os, sqlite3, struct, tempfile, threading, time, urllib.parse
from lib import *


def totp(secret, step):
    s = secret.replace(" ", "")
    key = base64.b32decode(s + "=" * ((8 - len(s) % 8) % 8))
    d = hmac.new(key, struct.pack(">Q", step), hashlib.sha1).digest()
    o = d[-1] & 15
    return "%06d" % ((struct.unpack(">I", d[o:o + 4])[0] & 0x7FFFFFFF) % 1_000_000)


def two_step_verification(browser):
    pg = login(context(browser))
    pg.click("button[aria-label=Impostazioni]")
    pg.wait_for_timeout(700)
    settings_page(pg, "account")
    pg.click("text=Verifica in due passaggi")
    pg.fill(".sheet form input[type=password]", ADMIN[1])
    pg.click(".sheet button:has-text('Continua')")
    pg.wait_for_selector(".qr path")
    secret = pg.inner_text(".secret-key").strip()
    step = int(time.time()) // 30
    pg.fill(".sheet input[inputmode=numeric]", totp(secret, step))
    pg.click(".sheet button:has-text('Attiva')")
    pg.wait_for_selector(".recovery-codes code")
    codes = [e.inner_text() for e in pg.query_selector_all(".recovery-codes code")]
    check(len(codes) == 10, "10 recovery codes")
    raw = sql("SELECT totp_secret FROM users WHERE username = 'admin'")[0][0]
    check(secret.replace(" ", "").encode() not in raw, "the secret is not stored in clear")

    b = login(context(browser, DESKTOP), wait_home=False)
    b.wait_for_selector("input[name=code]:visible")
    check(True, "the password alone asks for the code")
    b.fill("input[name=code]", "000000")
    b.click("#login button[type=submit]")
    b.wait_for_timeout(700)
    check(b.locator(".deck-card").count() == 0, "a wrong code is refused")
    b.fill("input[name=code]", totp(secret, step))
    b.click("#login button[type=submit]")
    b.wait_for_timeout(700)
    check(b.locator(".deck-card").count() == 0, "the code used to enable cannot be used again")
    b.fill("input[name=code]", totp(secret, step + 1))
    b.click("#login button[type=submit]")
    b.wait_for_selector(".deck-card")
    check(True, "the next code signs in")

    c = login(context(browser, IPAD), wait_home=False)
    c.wait_for_selector("input[name=code]:visible")
    c.fill("input[name=code]", codes[0].upper().replace("-", " "))
    c.click("#login button[type=submit]")
    c.wait_for_selector(".deck-card")
    check(sql("SELECT COUNT(*) FROM recovery_codes")[0][0] == 9, "a recovery code signs in once")

    pg.click("text=Li ho salvati")
    pg.wait_for_timeout(500)
    pg.click("text=Dispositivi collegati")
    pg.wait_for_selector("text=Questo dispositivo")
    check(pg.locator(".sheet .row-btn").count() >= 3, "three devices listed")
    pg.click(".sheet button:has-text('Scollega tutti gli altri')")
    pg.click(".confirm button:has-text('Scollega')")
    pg.wait_for_timeout(1000)
    check(b.evaluate("fetch('/api/me').then(r=>r.status)") == 401, "the other devices are signed out")
    check(pg.evaluate("fetch('/api/me').then(r=>r.status)") == 200, "this one stays")


def backups(browser):
    pg = login(context(browser, accept_downloads=True))
    pg.click("button[aria-label=Impostazioni]")
    pg.wait_for_timeout(700)
    settings_page(pg, "backup")
    pg.click("text=Crea un backup ora")
    link = pg.locator("a[href^='/api/admin/backups/']").first
    link.wait_for()
    with pg.expect_download() as dl:
        link.click()
    path = os.path.join(tempfile.mkdtemp(), "b.db")
    with gzip.open(dl.value.path()) as src, open(path, "wb") as out:
        out.write(src.read())
    con = sqlite3.connect(path)
    check(con.execute("PRAGMA integrity_check").fetchone()[0] == "ok", "the downloaded backup is a sound database")
    check(con.execute("SELECT COUNT(*) FROM articles").fetchone()[0] == sql("SELECT COUNT(*) FROM articles")[0][0], "with all the articles")
    check(pg.evaluate("fetch('/api/admin/backups/..%2Freader.db').then(r=>r.status)") == 404, "no path tricks")


def delete_backup_and_webdav(browser):
    pg = login(context(browser))
    pg.click("button[aria-label=Impostazioni]")
    pg.wait_for_timeout(700)
    settings_page(pg, "backup")
    pg.click("text=Crea un backup ora")
    pg.wait_for_timeout(900)
    st = pg.evaluate("fetch('/api/admin/backups').then(r=>r.json())")
    before, name = len(st["items"]), st["items"][0]["name"]
    pg.locator("button[aria-label^='Elimina il backup del']").first.click()
    pg.click(".confirm-actions button:has-text('Elimina')")
    pg.wait_for_timeout(900)
    st = pg.evaluate("fetch('/api/admin/backups').then(r=>r.json())")
    check(len(st["items"]) == before - 1 and name not in [b["name"] for b in st["items"]], "a backup can be deleted from the list")
    check(not os.path.exists(os.path.join(st["dir"], name)), "and its file is gone from the server")
    check(pg.evaluate("fetch('/api/admin/backups/..%2Freader.db', {method: 'DELETE', headers: {'X-CSRF-Token': 'x'}}).then(r=>r.status)") in (403, 404),
          "no path tricks when deleting")

    # WebDAV: a server that cannot be reached is refused before saving.
    pg.click("text=Copia su un server WebDAV…")
    pg.fill(".sheet form input[name=url]", "http://127.0.0.1:1/Backup")
    pg.fill(".sheet form input[name=user]", "ebi")
    pg.fill(".sheet form input[name=password]", "secret")
    pg.fill(".sheet form input[name=current]", ADMIN[1])
    pg.click(".sheet form button[type=submit]")
    pg.wait_for_selector(".sheet form .text-danger:has-text('impossibile raggiungere il server')")
    check(sql("SELECT COUNT(*) FROM settings WHERE key LIKE 'webdav%'")[0][0] == 0, "an unreachable WebDAV folder is not saved")
    pg.click(".sheet form button:has-text('Annulla')")
    pg.wait_for_timeout(500)
    check(not pg.errors, "no page errors")


class Dav(http.server.BaseHTTPRequestHandler):
    """A WebDAV folder in memory, enough for the copies."""
    files = {}

    def log_message(self, *a):
        pass

    def answer(self, code, body=b""):
        self.send_response(code)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def name(self, path=None):
        return urllib.parse.urlparse(path or self.path).path.rsplit("/", 1)[-1]

    def do_PROPFIND(self):
        self.rfile.read(int(self.headers.get("Content-Length") or 0))
        rows = "".join(f"<d:response><d:href>/bk/{n}</d:href><d:propstat><d:prop><d:resourcetype/></d:prop></d:propstat></d:response>" for n in self.files)
        self.answer(207, f'<?xml version="1.0"?><d:multistatus xmlns:d="DAV:">{rows}</d:multistatus>'.encode())

    def do_PUT(self):
        self.files[self.name()] = self.rfile.read(int(self.headers["Content-Length"]))
        self.answer(201)

    def do_MOVE(self):
        self.files[self.name(self.headers["Destination"])] = self.files.pop(self.name())
        self.answer(201)

    def do_GET(self):
        body = self.files.get(self.name())
        self.answer(200 if body is not None else 404, body or b"")

    def do_DELETE(self):
        self.answer(204 if self.files.pop(self.name(), None) is not None else 404)


def wait_files(pg, test, what):
    for _ in range(60):
        if Dav.files and test(list(Dav.files)):
            return check(True, what)
        pg.wait_for_timeout(250)
    check(False, f"{what}: {list(Dav.files)}")


def encrypted_copies(browser):
    srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Dav)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    pg = login(context(browser))
    pg.click("button[aria-label=Impostazioni]")
    pg.wait_for_timeout(700)
    settings_page(pg, "backup")
    pg.click("text=Crea un backup ora")
    pg.wait_for_timeout(900)
    pg.click("text=Copia su un server WebDAV…")
    pg.fill(".sheet form input[name=url]", f"http://127.0.0.1:{srv.server_port}/bk/")
    pg.fill(".sheet form input[name=current]", ADMIN[1])
    pg.click(".sheet form button[type=submit]")
    wait_files(pg, lambda f: all(n.endswith(".db.gz") for n in f), "the copies are readable at first")
    count = len(Dav.files)

    pg.click("text=Cifra le copie…")
    form = pg.locator(".sheet form")
    phrase = form.locator("input[name=phrase]").input_value()
    check(len(phrase) == 29, "a phrase is suggested")
    form.locator("input[name=current]").fill(ADMIN[1])
    form.locator("button[type=submit]").click()
    pg.wait_for_selector(".sheet .text-danger:has-text('Prima salva la frase')")
    form.locator("[role=switch]").click()
    form.locator("button[type=submit]").click()
    wait_files(pg, lambda f: len(f) == count and all(n.endswith(".db.gz.age") for n in f), "the copies already there are encrypted")
    check(all(b.startswith(b"age-encryption.org/v1") for b in Dav.files.values()), "as age files")
    check(phrase not in str(sql("SELECT value FROM settings")), "the phrase is not in clear in the database")

    # The phrase again, with the password.
    pg.click("text=Copie cifrate")
    pg.click("text=Mostra la frase")
    pg.wait_for_timeout(500)
    pg.fill(".sheet form input[name=current]", ADMIN[1])
    pg.click(".sheet form button[type=submit]")
    pg.wait_for_selector(".sheet form input[name=phrase]")
    check(pg.input_value(".sheet form input[name=phrase]") == phrase, "the phrase can be seen again")
    pg.click(".sheet form button[type=submit]")
    pg.wait_for_timeout(500)

    # Restoring an encrypted copy asks for its phrase.
    name = max(Dav.files)
    path = os.path.join(tempfile.mkdtemp(), name)
    with open(path, "wb") as f:
        f.write(Dav.files[name])
    with pg.expect_file_chooser() as fc:
        pg.click("text=Ripristina da un file…")
    fc.value.set_files(path)
    pg.fill(".sheet form input[name=phrase]", "not the right one")
    pg.fill(".sheet form input[name=password]", ADMIN[1])
    pg.click(".sheet form button[type=submit]")
    pg.wait_for_selector(".sheet .text-danger:has-text('la frase segreta non apre questo backup')")
    sql("UPDATE articles SET starred = 1")
    pg.fill(".sheet form input[name=phrase]", phrase)
    pg.click(".sheet form button[type=submit]")
    pg.wait_for_selector("#login input[name=username]:visible", timeout=30000)
    check(sql("SELECT COUNT(*) FROM articles WHERE starred = 1")[0][0] == 0, "the encrypted copy is restored")
    sql("DELETE FROM settings WHERE key LIKE 'webdav%' OR key LIKE 'copies%'")
    srv.shutdown()


def restore(browser):
    pg = login(context(browser))
    pg.click("button[aria-label=Impostazioni]")
    pg.wait_for_timeout(700)
    settings_page(pg, "backup")
    pg.click("text=Crea un backup ora")
    pg.wait_for_timeout(800)
    # A file that is not a backup is refused, and nothing changes.
    bad = os.path.join(tempfile.mkdtemp(), "not-a-backup.db")
    with open(bad, "wb") as f:
        f.write(b"hello" * 100)
    with pg.expect_file_chooser() as fc:
        pg.click("text=Ripristina da un file…")
    fc.value.set_files(bad)
    pg.fill(".sheet form input[type=password]", ADMIN[1])
    pg.click(".sheet form button[type=submit]")
    pg.wait_for_selector(".sheet .text-danger:has-text('non è un database di Ebi Furai')")
    check(True, "a file that is not a backup is refused")
    pg.click(".sheet form button:has-text('Annulla')")
    pg.wait_for_timeout(500)

    # Something made after the backup: the restore takes it away.
    uid = sql("SELECT id FROM users WHERE username = 'admin'")[0][0]
    sql("INSERT INTO folders(user_id, name) VALUES(?, 'Dopo il backup')", uid)
    pg.click("button[aria-label^='Ripristina il backup del']")
    pg.fill(".sheet form input[type=password]", "wrong-password")
    pg.click(".sheet form button[type=submit]")
    pg.wait_for_selector(".sheet .text-danger:not(.hidden)")
    check(sql("SELECT COUNT(*) FROM folders WHERE name = 'Dopo il backup'")[0][0] == 1, "a wrong password restores nothing")
    pg.fill(".sheet form input[type=password]", ADMIN[1])
    pg.click(".sheet form button[type=submit]")
    pg.wait_for_selector(".restore-overlay")
    check(True, "the app waits for the server to restart")
    pg.wait_for_selector("#login input[name=username]:visible", timeout=30000)
    check(True, "then it reloads and asks to sign in again")
    check(sql("SELECT COUNT(*) FROM folders WHERE name = 'Dopo il backup'")[0][0] == 0, "the database is the backup's")
    check(sql("PRAGMA integrity_check")[0][0] == "ok", "and it is sound")
    pg2 = login(context(browser))
    st = pg2.evaluate("fetch('/api/admin/backups').then(r=>r.json())")
    check(len(st["items"]) >= 2, "the state before the restore was saved as a backup")
    check(not pg.errors, "no page errors")


def keep_articles(browser):
    """Data and backups: the database size is shown; a shorter time asks
    first, then deletes the older articles at once, starred ones stay."""
    old = int(time.time()) - 200 * 86400
    feed = sql("SELECT id FROM feeds ORDER BY id LIMIT 1")[0][0]
    uid = sql("SELECT id FROM users WHERE username = 'admin'")[0][0]
    with db() as c:
        for g, star in (("extra-old-1", 0), ("extra-old-2", 1)):
            c.execute("""INSERT INTO articles(feed_id, user_id, guid_hash, url, title, author, content, preview, thumbnail,
                         published_at, fetched_at, read, starred) VALUES(?, ?, ?, ?, ?, '', '', '', '', ?, ?, 1, ?)""",
                      (feed, uid, g, "https://example.com/" + g, g, old, old, star))
    try:
        pg = login(context(browser))
        pg.click("button[aria-label=Impostazioni]")
        pg.wait_for_timeout(700)
        settings_page(pg, "backup")
        pg.wait_for_selector(".storage-size")
        check("MB" in pg.inner_text(".storage-size") or "KB" in pg.inner_text(".storage-size"), "the size of the database is shown")
        check("90 giorni" in pg.inner_text(".retention-pick"), "90 days by default (RETENTION_DAYS)")
        pg.click(".retention-pick")
        pg.locator(".sheet .row-btn:has-text('30 giorni')").last.click()
        pg.click(".confirm button:has-text('Annulla')")
        pg.wait_for_timeout(500)
        check(sql("SELECT COUNT(*) FROM articles WHERE guid_hash LIKE 'extra-old-%'")[0][0] == 2, "cancelled: nothing deleted")
        check("90 giorni" in pg.inner_text(".retention-pick"), "cancelled: the choice goes back")
        pg.click(".retention-pick")
        pg.locator(".sheet .row-btn:has-text('30 giorni')").last.click()
        pg.click(".confirm button:has-text('Elimina')")
        pg.wait_for_timeout(800)
        left = [r[0] for r in sql("SELECT guid_hash FROM articles WHERE guid_hash LIKE 'extra-old-%'")]
        check(left == ["extra-old-2"], "the old article went at once, the starred one stayed")
        check(sql("SELECT value FROM settings WHERE key = 'retention_days'") == [("30",)], "the choice is saved")
        pg.click(".retention-pick")
        pg.locator(".sheet .row-btn:has-text('Per sempre')").last.click()
        pg.wait_for_timeout(800)
        check(sql("SELECT value FROM settings WHERE key = 'retention_days'") == [("0",)], "forever needs no confirmation")
        check(not pg.errors, "no page errors")
    finally:
        sql("DELETE FROM settings WHERE key = 'retention_days'")


if __name__ == "__main__":
    run(two_step_verification, backups, keep_articles, delete_backup_and_webdav, encrypted_copies, restore)
