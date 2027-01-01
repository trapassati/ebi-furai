"""Sign-in attempts: the dot, the card and the page in Settings."""
import json, time, urllib.error, urllib.request
from lib import *

DOT = "#pane-sources .gbtn.has-update"


def post_login(password, user=ADMIN[0]):
    req = urllib.request.Request(URL + "/api/login", json.dumps({"username": user, "password": password}).encode(),
                                 {"Content-Type": "application/json"})
    try:
        return urllib.request.urlopen(req).status
    except urllib.error.HTTPError as e:
        return e.code


def event(kind, ip, count=1, stopped=0, alert=1, ua="", ago=60):
    t = int(time.time()) - ago
    sql("INSERT INTO signin_events(user_id, kind, ip, user_agent, count, stopped, alert, first_at, last_at) "
        "VALUES((SELECT id FROM users WHERE username = 'admin'), ?, ?, ?, ?, ?, ?, ?, ?)", kind, ip, ua, count, stopped, alert, t, t)


def attempts_told(browser):
    pg = login(context(browser))
    check(pg.locator(DOT).count() == 0 and pg.locator(".signin-card").count() == 0, "the first device of an account is not news")
    event("password", "203.0.113.77", 50, 1440)
    event("password", "198.51.100.24", 2, alert=0)
    pg.reload()
    pg.wait_for_selector(".signin-card")
    check("50 password sbagliate" in pg.inner_text(".signin-card"), "a card tells about the address stopped")
    check(pg.locator(DOT).count() == 1, "a dot on the Settings button")
    pg.click(".signin-card .update-card-close")
    pg.wait_for_selector(".signin-card", state="detached")
    pg.reload()
    pg.wait_for_selector(DOT)
    pg.wait_for_timeout(500)
    check(pg.locator(".signin-card").count() == 0, "the card comes once, the dot stays")
    pg.click("button[aria-label^=Impostazioni]")
    pg.wait_for_timeout(700)
    check(pg.inner_text(".settings-list [data-page=signins] .settings-nav-badge") == "1", "Settings counts the news")
    settings_page(pg, "signins")
    pg.wait_for_selector(".signin-event")
    check("Nessuno è entrato" in pg.inner_text(".signin-summary"), "nobody got in")
    check("fermato per 24 ore" in pg.inner_text(".signin-event >> nth=0"), "the news first, with the outcome")
    check(pg.locator(".signin-event").count() == 3, "the other attempts below")
    pg.wait_for_timeout(300)
    check(pg.locator(DOT).count() == 0, "once seen the dot goes away")
    check(pg.locator("[data-page=signins] .settings-nav-badge").count() == 0, "and the number too")
    check(not pg.errors, f"no errors {pg.errors}")


def password_known(browser):
    pg = login(context(browser, IPAD))
    event("code", "203.0.113.77", 2)
    pg.goto(URL + "/#/signins")
    pg.reload()
    pg.wait_for_selector(".signin-summary")
    check("Qualcuno conosce la tua password" in pg.inner_text(".signin-summary"), "the notification opens the page, with the warning")
    pg.keyboard.press("Escape")
    pg.reload()
    pg.wait_for_selector(".deck-card")
    pg.click("button[aria-label^=Impostazioni]")
    pg.wait_for_timeout(700)
    settings_page(pg, "account")
    pg.click("text=Tentativi di accesso")
    pg.wait_for_selector(".signin-summary .btn-primary")
    check(True, "the warning stays in Account after it was seen")
    pg.click("text=Ero io")
    pg.wait_for_selector(".signin-summary .btn-primary", state="detached")
    check(True, "\"It was me\" closes it")
    check(not pg.errors, f"no errors {pg.errors}")


def new_device(browser):
    a = login(context(browser))
    b = login(context(browser, DESKTOP))
    b.wait_for_timeout(300)
    check(b.locator(".signin-card").count() == 0, "the new device is not told about itself")
    a.reload()
    a.wait_for_selector(".signin-card")
    check("Nuovo dispositivo" in a.inner_text(".signin-card"), "the other one is")
    a.click(".signin-card .update-card-btn")
    a.wait_for_selector(".signin-summary .btn-primary")
    check("È entrato un nuovo dispositivo" in a.inner_text(".signin-summary"), "with what to do")
    check(post_login("wrong") == 401, "a wrong password is refused")
    check(sql("SELECT count, alert FROM signin_events WHERE kind = 'password'") == [(1, 0)], "and recorded, without an alert")
    check(not a.errors and not b.errors, f"no errors {a.errors} {b.errors}")


run(attempts_told, password_known, new_device)
