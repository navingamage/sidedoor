# How each check is measured

Every finding is something the browser did, not something inferred from the
page's source. This page records how, and where a check can be wrong.

## back

After leaving, the tab's Back list is read from the browser. If any entry
belongs to the site, the nearest one is opened, and the finding is only a
failure if the site actually comes back.

Chrome skips some entries when the Back button is pressed if the visitor never
interacted with that page. They still appear in the list shown by holding the
button down, so they count.

## slow

Requests for the destination are held, the button is pressed, and the screen is
photographed while the browser waits. The measure is how much of the picture
differs from its most common colour. A page of text has plenty and a blank cover
has none, whatever colour the cover is. The page counts as hidden when less than
a fifth of the original remains.

A cover that is itself busy, such as a full screen photograph, would be reported
as a failure. Use a plain one.

## storage

Cookies are read from the browser. Local storage, databases, caches and service
workers can only be read from a page on the same origin, so a blank page is
served from memory for that address. The site is never contacted, and none of
its scripts run and put things back. Session storage belongs to a tab, so it is
read in the tab that was left.

Only the site's own cookies are listed. Cookies set by other companies are
covered by the trackers check.

## reach

The first page is opened at 375 by 667 with touch, then scrolled to the end. The
button has to be on screen both times with nothing on top of its centre when the
page opens. Cookie notices are the usual culprit.

## trackers

Any request to a host outside the site's own domain is recorded until the button
is pressed. A short built-in list decides which are advertising or analytics
companies. Hosts missing from the list are reported as a note. A company that is
served from the site's own domain will not be noticed.

## referrer

`document.referrer` is read on the destination. By default browsers send only
the site's address and not the page's, which is enough to say where someone was.
The destination's own address is read too, since some buttons add `?from=` and
the site's name.

## script

The first page is opened with scripts disabled. This stands in for the seconds
before scripts arrive on a slow connection, when the button is already visible.

## history

The visit runs in an ordinary profile, because private windows do not write
history. When the browser has closed, its History file is searched for the
site's host. The finding is a warning when no page visited mentions private
windows or clearing history, and a note when one does. The wording is matched in English,
French, Spanish, Portuguese, German, Italian and Dutch, so on a site in another
language read this one with care. The titles listed are the ones the browser
shows in its history.

## asks

The first page with a text box gets one letter typed into it, and then the
button is pressed. Forms often ask "Leave site?" once something is half written.
The question is answered yes so that the visit can finish, and it is reported as
a failure, because the page stays on screen until somebody answers.

Only the pages that were visited are tried. If the form is deeper in the site,
start the check there.

## size

The button is measured on the phone-sized screen. The limit is 44 by 44 CSS
pixels, from the Web Content Accessibility Guidelines.

## focus

Tab is pressed up to 60 times from the top of the first page. Reaching the
button within five is a pass, later is a note, and never is a warning.

## scan

`sidedoor scan` starts from one page and follows links on the same site, along
with every address in `/sitemap.xml`. The same page under two addresses is
counted twice if the address differs by more than its fragment. A page counts as
covered when a button is found on it. Whether that button works is a question
for `sidedoor check`.
