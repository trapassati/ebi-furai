"""Remind me later: an article put off leaves the lists, waits in the
Snoozed collection and can be brought back early."""
from lib import *


def snooze_from_list(browser):
    pg = login(context(browser))
    open_collection(pg, 3)
    row = pg.locator("#pane-list .arow").first
    aid = int(row.get_attribute("data-id"))
    row.click(button="right")
    pg.click(".sheet button:has-text('Ricordamelo più tardi')")
    pg.wait_for_timeout(500)
    pg.click(".sheet button:has-text('Domani mattina')")
    pg.wait_for_timeout(1200)
    until, read = sql("SELECT snoozed_until, read FROM articles WHERE id = ?", aid)[0]
    want = pg.evaluate("(()=>{const d=new Date();d.setDate(d.getDate()+1);d.setHours(8,0,0,0);return Math.floor(d/1000)})()")
    check(until == want and read == 1, f"snoozed until tomorrow at 8 and read meanwhile ({until} vs {want}, read {read})")
    check(pg.locator(f".arow[data-id='{aid}']").count() == 0, "it leaves the list")
    check(pg.locator(".toast:has-text('Rimandato a domani alle 8')").count() == 1, "the message says until when")

    pg.click("#pane-list button[aria-label=Indietro]")
    pg.wait_for_timeout(900)
    card = pg.locator(".deck-card[data-sel='snoozed']")
    check(card.count() == 1 and "1" in card.inner_text(), "the Snoozed collection shows on the home")
    card.click()
    pg.wait_for_selector(f".arow[data-id='{aid}']")
    check("domani alle 8" in pg.inner_text(f".arow[data-id='{aid}']"), "the row says when it comes back")
    pg.click(f".arow[data-id='{aid}']", button="right")
    pg.click(".sheet button:has-text('Riporta adesso')")
    pg.wait_for_timeout(1200)
    check(sql("SELECT snoozed_until, read FROM articles WHERE id = ?", aid)[0] == (0, 0), "brought back now, unread")
    check(not pg.errors, "no page errors")


def snooze_from_reader(browser):
    pg = login(context(browser))
    open_collection(pg, 3)
    row = pg.locator("#pane-list .arow").nth(1)
    aid = int(row.get_attribute("data-id"))
    row.click()
    pg.wait_for_selector(".article-body")
    pg.click("#pane-reader button[aria-label='Ricordamelo più tardi']")
    pg.click(".sheet button:has-text('Scegli data e ora')")
    pg.wait_for_selector(".sheet input[type=datetime-local]")
    pg.fill(".sheet input[type=datetime-local]", "2020-01-01T10:00")
    pg.click(".sheet button[type=submit]")
    pg.wait_for_timeout(400)
    check(pg.locator(".sheet:has-text('Scegli un momento nel futuro')").count() == 1, "a time in the past is refused")
    when = pg.evaluate("(()=>{const d=new Date();d.setDate(d.getDate()+3);d.setHours(10,30,0,0);const p=n=>String(n).padStart(2,'0');return [d.getFullYear()+'-'+p(d.getMonth()+1)+'-'+p(d.getDate())+'T10:30', Math.floor(d/1000)]})()")
    pg.fill(".sheet input[type=datetime-local]", when[0])
    pg.click(".sheet button[type=submit]")
    pg.wait_for_timeout(1500)
    check(sql("SELECT snoozed_until FROM articles WHERE id = ?", aid)[0][0] == when[1], "snoozed until the chosen time")
    check(pg.locator(".article-body").count() == 0 or not pg.locator("#pane-reader").is_visible(), "the article closes")
    check(not pg.errors, "no page errors")


if __name__ == "__main__":
    run(snooze_from_list, snooze_from_reader)
