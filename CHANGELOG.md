# Changelog

All notable changes are listed here. Versions follow [Semantic Versioning](https://semver.org/).

## Unreleased

- **Listen keeps the screen on**: while an article is read aloud the screen no longer turns off by itself, which
  stopped the voice on the iPhone and iPad. Paused or closed, the screen turns off as usual. On the iPhone and iPad it
  needs iOS 18.4 or later. Locking the device with its button still stops the voice: iOS does not allow otherwise.

## 1.27.0

- **Reorder the feeds**: "Reorder feeds" in the menu of a folder, or of a feed, shows handles to drag them (or move
  them with the arrow keys), one folder at a time. The order is kept on every device.
- Until you reorder them the feeds stay in alphabetical order, and "Back to alphabetical order" returns to it. New
  feeds go after the ones you have put in order.
- **Encrypted copies on WebDAV**: Settings → Administration → Data and backups → "Encrypt the copies…". A secret
  phrase, suggested by the app or your own, is then needed to open them. The copies already in the folder are replaced
  with encrypted ones. Keep the phrase outside the server: without it nobody can open the copies.
- "Restore from a file…" opens encrypted copies with their phrase. They are standard age files, so the `age` command
  opens them too.
- If you restore a backup from before the encryption was turned on, the copies stop and ask for the phrase instead of
  going out readable.
- **Know when somebody tries to get in**: a dot on the Settings button and a card tell you when an address is stopped
  after too many wrong passwords, when somebody has your password but not the two-step code, and when a new device
  signs in. The devices you already use don't count when you mistype.
- **Settings → Account → Sign-in attempts** lists the last 30 days: how many attempts, from which address, when.
- The two serious cases, your password known to others and a new device, also send a notification to the devices where
  notifications are on.
- **Releases are signed**. Before updating by itself, a Linux service checks that the new version was signed by the
  release process and is not an older one; otherwise it installs nothing and the app says so. This stops whoever
  replaces the published files, not whoever takes over the GitHub account.

Nothing to do. The encrypted copies are optional, and the backups on the server itself stay as they are. This version
arrives as usual: the signature is checked from the next one on. With Docker nothing changes there.

## 1.26.0

- **Stronger protection against password guessing**. Attempts were already limited, but many requests sent at the
  same moment got past the limit. Now they are counted one by one, and an address that insists is kept out for the
  whole day (50 failures) instead of 15 minutes.
- **Nobody can lock you out**: the devices you already use have a count of their own, so whoever tries passwords from
  elsewhere cannot block your sign-in. Before, 20 wrong passwords on your username did.
- Reeder and other apps with an old password no longer use up the attempts of the sign-in.
- Failed attempts are written in the server log, with the address they come from.

Nothing to set up. Behind Cloudflare Tunnel, `TRUST_CF_HEADER=true` is still what tells one address from another.

## 1.25.0

- **Update from the app, without Docker**: where Ebi Furai runs as a Linux service, administrators install a new
  version with "Update now". The program and the database are set aside first: if the new version does not start,
  both come back by themselves.
- **Automatic updates**, if you want them: Settings → Administration → Updates. New versions are installed at night.
  Off until you turn it on.
- The install command does the same when it updates: a version that does not start is taken away.

If you installed the service before this version, run the install command one last time to get all this. With Docker
nothing changes.

## 1.24.1

- **No more garbled accents in the full text**: on pages with only a few accented letters or curly quotes, "café"
  could turn into "cafÃ©". The encoding was guessed a second time after the page had already been converted.

## 1.24.0

- **Filters look in the full text too**: with "Search the text too", a filter now also checks the full text of the
  article as soon as it is downloaded, in the feeds that always download it. Until now it only saw the title and the
  text sent by the feed, often just a summary. New filters find the full texts already downloaded.
- The filter page says that whole phrases work, not only single words ("deal of the day").
- The libraries are up to date (Lenis 1.3.32, golang.org/x/crypto and x/net among them).

## 1.23.5

- **iPhone, the icons of the feeds line up with those of the collections** in the home: folders and feeds start a
  little further to the right.

## 1.23.4

- **No more tags in the text of HDblog articles**: feeds that escape their HTML twice showed `<strong>` and the like
  in the open article, and lost its headings, links and pictures. Articles already downloaded are fixed too.
- **Full text on HDmotori**: "no readable content found" on articles that were perfectly readable. The site declares
  the summary as the text of the article, and the summary took its place.

## 1.23.3

- **iPhone and iPad, the jump at the end of a list, found**: with "Mark as read while scrolling", a moment after the
  list stopped at its end it dropped by the height of its title. The count under the title is now updated in place,
  so the list stays where it is.

## 1.23.2

- **The update notice now works with Docker**: the published images carried their version as "v1.23.1" instead of
  "1.23.1", so the server never found anything newer. No dot, card or notification ever came. Update to this version
  by hand once: `docker compose pull && docker compose up -d`.
- **New versions show up sooner**: the dot on the Settings button could take an hour or more to appear after a
  release. The server now looks again after 5 minutes when an administrator opens the app, and the app also checks
  while it stays open.

## 1.23.1

- **iPhone and iPad, no more jump at the end of a list**: a quick flick past the last article no longer makes the list
  drop back abruptly, and no longer marks everything as read by accident. Pull up to mark all as read needs a pull that
  is held for a moment; the list then comes back softly.
- A picture that cannot be loaded leaves an empty square in the row instead of making it shorter, which moved the
  articles on screen.
- The next articles of a long list are loaded much earlier, so a fast swipe on a slow connection does not stop at an
  end that is not the real one.

## 1.23.0

- **A dot until you update**: when a new version is out, administrators see a dot on the Settings button and an Update
  row at the top of Settings, with what changed and the command to update. Both stay until the server runs the new
  version. The card at the bottom now tells about each version once instead of coming back every three days.
- The server also looks for a new version when an administrator opens the app, at most once an hour, instead of only
  every 12 hours (`UPDATE_CHECK=false` still turns it all off).
- On the iPhone the back button of Settings no longer cuts its label by a hair ("‹ Setti…").

## 1.22.2

- **Full text, no more false "You're offline"**: when a site's full text could not be extracted, behind Cloudflare the
  app said that you were offline. Now it says what went wrong, and "offline" only when the server really cannot be
  reached. The same for the ad filter lists.
- Full text of short news: when the footer of the page was taken for the article, the text is now found through the
  one that the site declares in its structured data.

## 1.22.1

- Updated libraries: golang.org/x/crypto 0.61.0, golang.org/x/net 0.64.0 (HTTP/2 and Punycode fixes) and
  golang.org/x/text 0.45.0.

## 1.22.0

- **A lighter bar under the article**: Read now sits in a round button on the left and Share in one on the right,
  like the bar of the list. Star, Full text, Remind me later, Aa and Listen share the capsule in the middle, which is
  only as wide as its buttons, so on the iPad they are as close together as on the iPhone. "Open on the site" left
  the bar: the article's title opens it, and now ends with a small arrow that says so (V on the keyboard still works).

## 1.21.1

- **Back where you left off**: on the iPhone the bar that shows how much of an article was read no longer vanishes a
  few seconds after going back to the list. Leaving the article right after it moved (also right after it reopened
  at the kept place) made the hidden reader measure nothing and forget the place.

## 1.21.0

- **Mark all as read, undone from the same button**: the ✓ at the bottom of the list no longer asks first and no
  longer shows a message with Undo. It turns into the undo arrow while a ring around it empties for 5 seconds:
  pressing it then brings back as unread exactly the articles that were marked (on the keyboard ⇧A again, or Esc).
  After pulling up at the end of the list, undoing also goes back to the list that was marked.
- Updated libraries: gofeed 1.7.0 (images from `media:thumbnail` and `media:content` in more feeds, clearer error
  when a site answers with a web page instead of a feed) and golang.org/x/crypto 0.60.0.

## 1.20.0

- **Back where you left off**: a long article (3 minutes or more) left halfway opens again at the same paragraph,
  on the iPhone, the iPad or the computer alike, with "Back to the top" in the message that says so. In the lists a
  thin bar at the bottom of its card shows how much of it was read; reading it to the end forgets the place.
- **Podcasts**: the episodes of a podcast feed play in the article. A card at the top (picture, length) starts
  them, and a small player floats over the article: speed, back 15 seconds, play and pause, forward 30 seconds, the
  time and a bar to move in the episode; the lock screen and Control Center have the controls too. The time where an
  episode stops is kept for every device (the list shows how much was heard), and with Continuous listening the next
  episode of the list follows. The list marks episodes with headphones and their length. The audio comes straight
  from the podcast's site. Episodes downloaded before this version stay plain articles: the new ones play.
- **Remind me later**: put an article off until this evening, tomorrow morning, Saturday morning, next Monday or a
  date and time of your choice, from its menu (long press or right click) or with the clock button of the reader.
  Meanwhile it is out of the lists and the counts (Reeder and other Google Reader apps see it as read) and waits in
  a **Snoozed** collection on the home, shown while something is there, where "Bring back now" ends it early. At its
  time it comes back unread at the top of the lists, with one notification for the articles back together (not in
  the quiet hours). The cleanup of old articles leaves snoozed ones alone.

## 1.19.2

- **iPad and iPhone, app on the Home Screen**: since iOS and iPadOS 26.1 the system draws a blurred band over the
  top of the screen, taller than the status bar, and the buttons and titles at the top ended up half washed out in
  it. They now start below it.
- **iPad**: the name "ebi · furai" that appears in the bar of the first column when it scrolls up is no longer cut
  under the buttons: it sits on the left, beside them.

## 1.19.1

- **Errors in plain words**: when the full text of an article, a feed or the ad filter lists cannot be downloaded,
  the message now says what happened ("the site's name was not found", "the site refused the connection", "the
  site's security certificate is not valid"…) instead of the server's technical text, and starts with a capital.
- **Dark theme**: the Done button that ends the reordering of folders has white text, readable on the blue.
- **Settings on the iPhone**: the way back shows only the arrow when the name of the page below does not fit,
  instead of a cut word such as "‹ Settin…".
- **Notifications**: the page no longer stays on "Loading…" when the app's service worker is not there; turning
  them on says so after a while instead of waiting forever.
- **Search in a list**: the line under the title names the search ("Results for “…”") instead of the unread count of
  the whole collection.

## 1.19.0

- **Sounds no longer go silent for good**: on the iPhone and the iPad they could stop after the app had been in the
  background, after a call or after Listen, until the app was closed and opened again. The audio is now set up
  afresh at the first tap after any of these.
- **Clicks for gestures**, in place of the vibration that a web app cannot make: a tick when pulling down to refresh
  or pulling up to mark everything as read reaches the point where letting go acts, and a click when a long press
  opens a menu. A row swiped far enough to star it or mark it as read ticks too, and so does a folder dragged into
  a new place. They follow the Sound effects switch and volume.
- **A sound for things added**: two short notes going up when a feed is added or a page is saved in Read later.

## 1.18.0

- **Sites without a feed**: their address can be added anyway.
  - The feed is looked for more widely: the feed links in the body of the page (an RSS icon in the footer), the
    usual paths of the page's section (`/blog/feed`) as well as of the site, WordPress without pretty links
    (`/?feed=rss2`) and Blogger. The addresses are tried a few at a time.
  - When there is no feed at all, Ebi Furai builds one: the articles listed in the page's structured data
    (JSON-LD) or, if they are too few, the dated pages of the site's sitemap under the page's section. The title,
    picture and date of a new article come from its page, and its full text is downloaded like for "always
    download the full text". Such a feed keeps the page's address with `#ebi-furai-generated` added.
  - After the first fetch, an old page that the sitemap marks as changed arrives already read.

## 1.17.3

- **iPad**: the arrow that opens a folder no longer covers its count.
- **Dependencies**: SQLite driver (`modernc.org/sqlite`) updated to 1.64.0.

## 1.17.2

- **Back to the look of 1.17.0**: the Liquid Glass changes of 1.17.1 are withdrawn, all of them.

## 1.17.1

- **Closer to Liquid Glass (iOS, iPadOS and macOS 26)**:
  - on iPad the sidebar floats as a glass panel, away from the edges of the screen, as on the Mac;
  - glass only for the controls that float above the content: the search field of the home, which scrolls with the
    page, is now a solid field, and the buttons on the glass sidebar (iPad and Mac) are plain icons, no longer glass
    on glass;
  - the content fades and blurs under the bottom controls too, as it already did under the top ones; on iPhone,
    scrolling down the list shrinks the dock to the chosen filter, and scrolling up (or a tap on it) brings it back;
  - the sheets of the iPhone follow the curve of the corners of the screen;
  - on iPhone and iPad the menus of the bar buttons (···, order, a feed's options) grow out of the button, as menus,
    instead of rising from the bottom as sheets.
- **iPad**: the arrow that opens a folder no longer covers its count.

## 1.17.0

- **How long articles are kept, from the app**: Settings → Administration → **Data and backups** (the Backup page,
  renamed) lets an administrator choose 30, 60, 90 or 180 days, a year or forever, and shows how big the database is
  and how many articles it holds. A shorter time asks first, then deletes the older articles at once. Starred
  articles and those saved for later stay as before. `RETENTION_DAYS` in `.env` is now only the starting value:
  nothing to change when updating.
- **Accessibility**: the switches in Settings now say what they turn on to screen readers (they had no name); the
  chevron that opens a folder is no longer inside the folder's row, where screen readers could not reach it; the
  cards of the home read their name first, then the number; the "back" button of Settings is named after the page it
  goes back to, as on screen.
- **README**: "Coming from another reader" (what an OPML import brings and what it does not) and a short, honest
  comparison with FreshRSS and Miniflux. The minimum for a Raspberry is now a Pi 5.

## 1.16.3

- **Pull up to mark all as read, like Reeder**: the list now follows the finger past its end, with resistance,
  while the ring fills around the ✓ button; let go past the threshold to mark all as read. It also works in one
  movement: scroll up to the end and keep pulling without lifting the finger (iOS stretches the list and the ring
  follows). A list that only glides to its end after the finger has left never fires.

## 1.16.2

- **Pull up to mark all as read, reliable on iPhone/iPad**: the gesture now takes the touch from its very first
  upward move, so the list stays still while the ring fills (before, the list could bounce and the ring fill at the
  same time, or the ring stay empty). When the list is still gliding or bouncing, the gesture leaves it alone; a
  sideways swipe on a row is never taken for a pull.

## 1.16.1

- **Pull up to mark all as read**: the ✓ button of the dock no longer moves up while the ring fills; it stays in
  place, so the ring stays centred on it.
- **Previews**: feeds that escape their HTML twice (HDblog, for example) showed tags like `<strong>` in the
  preview under the title. They are removed, also from the articles already downloaded.

## 1.16.0

- **Messages in glass**: the messages above the dock are made of the same glass as the dock and the bar buttons,
  instead of a dark capsule. An icon says what kind of message it is (a tick for done, a red warning for errors) and
  "Annulla" is a small blue button.
- **Undo in the same message**: after "Annulla" the button turns into a spinner and the same message changes into
  the answer, for example "12 articoli di nuovo non letti", instead of a second "Annullato" popping up. If the undo
  fails, the message turns into the error.
- **Pull up to mark all as read, quieter**: the floating pill is gone. While you pull, the ✓ button of the dock
  charges: a blue ring fills around it and it rises a little; past the threshold it turns blue, and on release it
  asks as before.

## 1.15.0

- **Pull up to mark all as read**: at the end of a list, with every article loaded, pulling up past the last one
  shows "Pull up to mark all as read"; past the threshold the pill turns blue and says to let go. Released there, it
  asks the same question as the ✓ button of the dock; once confirmed, the list is marked as read and the app goes
  to Unread. The toast offers Undo for a few seconds. On a list shorter than the screen, pulling down still
  refreshes and pulling up marks as read.
- **Fixed**: the "Mark all as read" button (and ⇧A) stayed active on a list with nothing unread; it is now greyed
  out until there is something to mark.

## 1.14.1

- **Mark as read while scrolling, steadier**: a row now keeps exactly its size when it becomes read. The title only
  turns grey (it no longer gets lighter, which could make it one line shorter) and the blue dot becomes an empty
  grey ring in the same place. Rows marked above the screen no longer change height, so the list no longer jumps
  up. The browser's own scroll anchoring is turned off in the panes, so it can never correct the position a second
  time (Safari is starting to support it).

## 1.14.0

- **Seasonal effects**: from 1 December to 6 January light snow falls behind the title and the search field of the
  home, faint enough to blend with the background (a few dozen flakes of different sizes, white and see-through in
  the dark theme). It runs only while the home is on screen, stops when the app is in the background and stays off
  with "Reduce motion". On by default; it can be turned off in Settings › Appearance › Seasonal effects (per
  device). Other holidays can be added later.

## 1.13.1

- **Listen**: on the iPhone and iPad the list of voices could stay empty in the settings ("no voice found"): Safari
  gives it late and without telling. Now the app keeps checking for a few seconds and again when it comes back to
  the screen. The settings also say that Safari offers only some voices (the downloaded ones usually do not show up).

## 1.13.0

- **Listen, better**: choose the voice for each language in Settings › Reading › Listen, with a button to try it
  (the automatic choice now skips Apple's joke voices and prefers the Premium and Enhanced ones). A short pause
  between paragraphs, a little longer after the title and headings. Speed from 0.75× to 2×.
- **Continuous listening** (on by default): at the end of an article the player shows the title of the next one of
  the list and goes on with it after a couple of seconds; the articles you listen to become read.

## 1.12.1

- **Refresh button on the desktop**: a ↻ button in the home's bar, next to + and settings, fetches all feeds (the
  R key and the pull on touch screens did it already). It spins while the feeds are fetched, whatever started it.

## 1.12.0

- **Alert when new articles pile up**: in Settings › Notifications, a notification when a chosen number of articles
  (10 to 200) arrived since you last opened the app, at most once every 1 to 24 hours (3 by default). It keeps quiet
  in the quiet hours and when a summary is due within half an hour, and a summary starts the count again. Off by
  default.
- **Quiet hours** have a box of their own and apply to the summary and the new alert alike.
- **Sound effects are louder**: at "High" they now play near full level (they were about 14 dB lower, the
  "everything read" swoosh about 24 dB), with a limiter so that two sounds together do not distort. The error thumps
  are a little higher, so that the phone's speaker plays them.

## 1.11.2

- **Everything in Settings opens as a page**: Connected devices, Two-step verification, Feed health, Keyword
  filters, Reeder and other apps, Save for later, Update, About (and the license texts) and Keyboard shortcuts now
  open inside the settings, one level down, like Statistics, with "‹" back to where they came from (Esc goes back
  too). Confirmations, menus and short forms stay small windows. Opened from elsewhere (the update card, the feed
  health notice on the home) they are windows as before.

## 1.11.1

- **Settings on the iPad take the whole screen**, like the iPadOS Settings app: held sideways, the list of sections
  is a sidebar as tall as the screen and every section fits in it.
- **Fewer sections in Settings**: Sounds is now part of Appearance, Statistics opens from Feeds, and Users, Backup,
  Ad filter and Real time are grouped under Administration. Pages one level down have a way back to their parent.
- **Settings read better in the dark theme**: the sidebar, the boxes and the background each have their own shade,
  boxes have a thin edge, and the chosen option of a segmented control is lighter than its track, not darker.
- **The list follows the open article** (desktop and iPad with columns): with J and K the ring and the keyboard
  focus move to the open article (the focus ring no longer stays on the first one), its ring is visible again, and
  the list scrolls just enough to keep it in view.

## 1.11.0

- **Feed statistics** (Settings › Statistics): articles opened day by day over 30 or 90 days, the feeds read most
  (opened out of what arrived), the ones that publish but are never opened and the ones with nothing new for two
  months, with a button to unsubscribe. Opens are counted since 1.9.0: until the data covers the period the
  suggestions wait.
- **Reorder the folders**: "Reorder folders" in a folder's menu shows handles to drag them (or move them with the
  arrow keys), the order is kept on every device.
- **Opening a folder keeps your place**: the home no longer jumps to the top when a folder opens or closes.

## 1.10.1

- **YouTube: one tap to play**: the article shows YouTube's own player straight away, so its play button starts the
  video (before, the thumbnail had to be tapped first, and on the iPhone the player asked for a second tap).
  Offline the thumbnail stays, with a note.
- **The video stops when you leave it**: going back to the list, swiping back, rotating the iPad so the article
  hides, or sending the app to the background pauses it (it no longer keeps playing unseen).

## 1.10.0

- **YouTube channels as feeds**: the address of a channel (`/channel/UC…`, `@name`, `/c/…`, `/user/…`), of a
  playlist or of a video becomes the channel's (or playlist's) feed, without the cookie page YouTube shows from
  the EU. New videos arrive within seconds (YouTube's feeds use a WebSub hub).
- **Videos read well**: the thumbnail, large in the list with a play sign ("Shorts" on the short ones), and the
  description with its links as the article, in Reeder too. In the app the video plays inside the article, from
  youtube-nocookie.com. "Watch on YouTube" opens it in the YouTube app.
- **Hide Shorts** (feed settings of a YouTube channel): the Shorts no longer show in the lists, in the counters or in
  Reeder, the ones already there too; turned off, they come back as read.

## 1.9.0

- **Real time page for administrators** (Settings › Administration): whether instant updates work, the public
  address the hubs call and where it comes from (learned from the app or `PUBLIC_URL`), how many feeds get instant
  updates, wait for their hub or have errors, the hubs in use, the last notification received, and what a hub
  answered when it refused or never confirmed a subscription, in plain words, with a button to ask the hubs again
  now. Feeds of other users are not named.
- **Opened articles are counted per feed** (from this version on, nothing to do): the groundwork for the feed
  statistics, which will tell the feeds you read from those you only mark as read. Marking all as read does not
  count; articles opened offline count when they are sent to the server.

## 1.8.0

- **Settings in pages**: on the iPhone (and an iPad held upright or in Split View) the settings open on a list of
  sections, like the Settings app of iOS; a section slides in from the right, and "‹ Settings" or a swipe from the
  left edge goes back. An iPad held sideways shows the list on the left and one section on the right, like the
  computer.
- **Sections regrouped**: the account on top (password, two-step verification, devices, sign out); Appearance,
  Sounds (now on their own), Reading (with offline reading) and Notifications; Feeds and Apps and integrations
  (Reeder, Save for later, Add to Home Screen); for administrators, Administration with Users, Backup and the ad
  filter; About.
- **iPad**: the settings window no longer reaches up under the status bar; it keeps a margin at the top and bottom.

## 1.7.3

- **"You've read everything" shows the cards of the login page**, floating the same way, in place of the koi:
  as big as the round picture of the reader column next to it, and centred on the same line.

## 1.7.2

- **No more "Add as a preferred source on Google" badges** at the end of articles (9to5Mac and other news sites),
  also in articles already downloaded, with or without the ad filter.

## 1.7.1

- **Search finds words of the full text**: when an article's full text is downloaded (by hand or by the feed's
  option), the search looks into it, not only into the feed's summary.
- **"Read later" is safe from Reeder**: unsubscribing from it in a Google Reader app no longer deletes every saved
  page; it stays where it is.
- **Feeds that need a password**: a feed answering HTTP 401 now says to set the username and password in the feed
  menu (Sign-in with password…), or that the ones set were not accepted.
- **Articles without a title** are called "(senza titolo)" for people using the app in Italian, also the ones
  already downloaded.

## 1.7.0

- **Instant updates (WebSub)**: feeds whose site uses a WebSub hub get new articles within seconds of their
  publication instead of at the next refresh. Nothing to set up: the server learns its public address when an
  administrator uses the app from an `https://` address on the internet (`PUBLIC_URL` sets it by hand,
  `PUBLIC_URL=off` turns the feature off). The feed settings say where it is on. One subscription per feed address, however many people follow
  it, renewed before it ends and cancelled when nobody follows the feed any more; feeds with a password are left
  out. Notifications must be signed with the subscription's own secret, and only make the server download the
  feed as usual; those feeds are still checked every three hours as a safety net.

## 1.6.1

A general review of the code, server and app.

- Counters no longer flash back to old figures for a moment after "mark all as read" (an answer already on its
  way was applied after the change).
- Signing in as another person after a session expired starts the app afresh.
- The server stops its background work (backups, notifications, the ad lists, the update check) before closing
  the database, at shutdown and after a restore.
- Read later: the address is found anywhere in what the share sheet sends; apps syncing through the Google Reader
  API see a real address for the Read later feed.
- Messages that were only in Italian in the code are now in English and translated (8 notification times at most,
  a response too large).
- The example in the filters' word field is in the language of the app.
- Tests: the race detector and a check for known vulnerabilities run on every change; unused styles removed.
- The settings code is split into a file per section (no visible change).

## 1.6.0

- **Listen to the article**: the speaker button in the reader (or `L`) reads it aloud with the voice of the device,
  in the language of the article. A small player floats over it: back and forward by a paragraph, play and pause,
  the speed (0.8× to 1.5×, kept on the device). The paragraph being read is highlighted and kept in view; at the
  end the player closes. On the iPhone the voice stops when the screen locks, as in Safari.
- **Read later**: save any page to read it in Ebi Furai, in its own **Read later** collection (shown once
  something is saved), with the text extracted, offline too. From the app (+ → Save a page for later), from the
  browser with a bookmarklet, or from the iPhone's share button with a Shortcut that uses an app password (Settings
  → Save for later explains both). Saved pages stay out of Unread, Today, All and the badge; unread ones are never
  cleaned up; a page saved again comes back to the top. They show the site they come from, and can be removed from
  the list's menu.
- **Desktop: scrollbars only while scrolling**, fading out after a moment as on macOS.
- **Fixed: the Aa window in the reader** no longer fits only half on an iPhone: it holds what changes the article
  (theme, font, size, line spacing), with Done at the top. Language, list text, sounds and the rest are in
  Settings → Appearance.
- **Fixed: on the iPad in landscape** the button to hide the first column works again (broken in 1.4.1).

## 1.5.0

- **Sound effects**, off by default: Settings → Appearance → Sound effects, with a volume (low, medium, high).
  A soft bell when a refresh brings new articles, a crystal when you star one, a drop when you mark one as read,
  a swoosh for "mark all as read" and two low thumps when something fails. They are made in the app (no audio
  files), they belong to the device, and they never play for articles marked as read while scrolling or when
  opened. On the iPhone the silent switch mutes them and music from other apps keeps playing.
- **Backup copies on a WebDAV server** (Nextcloud, ownCloud, a NAS, Koofr…): Settings → Backup → Copy to a WebDAV
  server. The address, username and password are checked before saving (the folder is created if missing); the
  password is stored sealed like the feed passwords and never shown again. Every backup is copied there, with
  the same rotation as on the server; a failed copy is retried every hour and shown in the settings, and
  "Copy now" copies at once. Files in that folder that are not Ebi Furai backups are never touched.
- **Delete a backup** from the list (trash button). Its copy on WebDAV, if any, stays until the rotation removes
  it there.
- **Notification of a new version** to the administrators, on the devices where they turned notifications on:
  once per version, without touching the unread badge. Tapping it opens the release notes and the update
  command.

## 1.4.1

- **iPad: a narrower first column** (272 points instead of 320, in both orientations), as on the computer: the
  collections and the feeds are single rows with their count, 44 points tall for the finger, without the
  progress bar and the line under the name. The iPhone keeps its tiles.

## 1.4.0

- **Desktop in the style of the latest macOS** (Liquid Glass), in Ebi Furai's colors: the sidebar floats as a
  glass panel, toolbar buttons sit in glass capsules over the content, which scrolls softly under them;
  rounder buttons, fields and selections; menus, tooltips and windows of glass, very round.
- **The article list is made of cards again** on the desktop too, sized for a computer, with a highlight under
  the mouse; the compact rows of 1.3 are gone.

## 1.3.2

- Windows no longer open with their first button ("Done", "Back") outlined: the focus goes to the window itself,
  which draws no ring (Tab still starts from its top). Closing a menu after a click leaves no outlined button
  either; after the keyboard, the focus goes back where it was.

## 1.3.1

- Desktop: a window opened from the settings (About, keyboard shortcuts, connected devices…) was drawn under
  the header of the settings, which covered its "Done" and "Back" buttons. It now takes the place of the
  settings window, at the same size, and "Back" returns to it.
- Desktop: "You've read everything" sits on the same line as "No article open" again, and its hint says the
  list filter is at the top, to click.

## 1.3.0

- **A desktop interface on computers.** With a mouse or trackpad the app no longer looks like a phone app made
  bigger: commands sit in a thin bar at the top of each column instead of floating at the bottom; the article
  list is compact, with rows instead of cards; the sidebar lists the collections and feeds as in a mail app;
  menus (right click, "Add", order, pickers) open where you click and work with the arrow keys; dialogs have a
  measured size and a lighter shade behind; buttons are small and show what they do, with their shortcut,
  when hovered. The settings become a window with the sections on the left.
- **Resizable columns**: drag the edge of the sidebar or of the list; double click to go back to the standard
  width. Remembered on each computer.
- iPhone and iPad (touch) keep their interface as it was.

## 1.2.0

- **Reeder, NetNewsWire and other apps**: Ebi Furai now offers the Google Reader API (as FreshRSS does), so native
  apps can show your feeds and sync read and starred articles, folders and subscriptions. Apps sign in with
  **app passwords** (Settings → Reeder and other apps): one per app, shown once, working with two-step
  verification on, revocable one by one, with when and from where each was last used.
- **Update notice**: the server looks for a new release on GitHub twice a day; administrators see it when they
  open the app, with the release notes and the command for their installation (Docker or Linux service).
  `UPDATE_CHECK=false` turns it off.
- Fixed: "now" in the list of connected devices was always in Italian.

## 1.1.0

- **Restore a backup from the app**: Settings → Backup has a restore button next to every backup, and
  "Restore from a file…" for one saved elsewhere. The file is checked first (a sound Ebi Furai database, not
  from a newer version, with an administrator), the current state is saved as a backup, then the server
  restarts with the restored database and every device signs in again.
- **Image viewer**: tap a picture in an article to open it full screen; pinch or double tap to zoom, drag to
  move, swipe down to close. On the desktop: click, Ctrl + wheel or a trackpad pinch, Esc.
- The app no longer zooms like a web page: pinch and double-tap zoom are off everywhere else.
- Fixed: making a backup by hand twice in the same second wrote over the first one.

## 1.0.0

First public release.

- Feeds, folders and the four collections (unread, today, starred, all); OPML import and export.
- Reader with full text, appearance settings per device, reading time.
- Offline reading with a queue of actions; Web Push summaries and the app badge.
- Keyword filters, merged duplicates, per-feed settings (short name, always full text, always open on the site),
  "mark the ones above / below as read", undo for bulk actions.
- Feed health page, automatic daily backups, two-step verification, connected devices.
- iPhone, iPad, iPhone Duo and desktop layouts; keyboard shortcuts.
- English and Italian interface.
- Docker image for amd64 and arm64, Linux binaries with a systemd unit and an installer, first-run setup page.
