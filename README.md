# sidedoor

[![CI](https://github.com/navingamage/sidedoor/actions/workflows/ci.yml/badge.svg)](https://github.com/navingamage/sidedoor/actions/workflows/ci.yml)

Checks whether a website's quick exit button really hides the visit.

Sites for people living with abuse often carry a red button that says "Exit
this site". Someone walks into the room, you press it, and the screen shows the
weather. The button is there for one bad moment, and most teams have no way to
test whether it works in that moment.

`sidedoor` opens the site in a real browser, reads a few pages, presses the
button, and then looks at the browser the way the next person to pick up the
device would.

```
leaky: a script that sets location.href, the way most of these buttons are written

  ✗ Pressing Back brings the site straight back.
      Back x1: Finding somewhere safe to stay
      Back x2: Making a plan to leave
      Back x3: Help with an abusive partner
    → Leave with location.replace(), which overwrites the current entry.
      Earlier pages stay in the list unless links between your own pages
      replace too. `sidedoor button` prints a script that does both.

  ✗ On a slow connection the page stays on screen until the next site answers.
    → Blank the page and change the title first, then navigate.

  ! The browser still holds data that names this site.
      cookie visitor (stays after the browser closes)
      local storage: last-guide
      session storage: step

  This exit does not hide the visit: 3 failures, 4 warnings.
```

That is one of the four sites built into the tool. `sidedoor demo` runs them
all, offline, in a few seconds.

`--html report.html` writes the same findings with pictures, for people who will
never open a terminal:

![Report with four screenshots: the page before leaving, still visible while the next site loads, back again after pressing Back, and on a phone](docs/report.png)

## Install

```bash
go install github.com/navingamage/sidedoor/cmd/sidedoor@latest
```

Or take a ready-made program for macOS, Linux or Windows from
[Releases](https://github.com/navingamage/sidedoor/releases).

It needs Chrome, Chromium, Edge or Brave to be installed, and nothing else.

## Use

```bash
sidedoor demo                                   # four built-in sites, leaky to safe
sidedoor check https://staging.example.org      # check yours
sidedoor check localhost:3000 --selector '#leave' --pages 5
sidedoor check https://staging.example.org --show    # watch it happen
sidedoor check https://staging.example.org --cookie session=abc123
sidedoor scan https://staging.example.org       # is the button on every page?
```

`scan` follows links and the site map, and lists the pages with no button. The
page somebody forgot is as likely as any other to be the one on the screen.

It finds the button from its wording (in English, French, Spanish, Portuguese,
German, Italian and Dutch) or its class name. Use `--selector` if it guesses
wrong.

It presses the button and follows links. It types one letter into one box, to see
whether the page then refuses to close, and never submits anything.
Point it at a site you are responsible for: a visit shows up in that site's
analytics like any other.

## In CI

```yaml
- uses: navingamage/sidedoor@v0.1.1
  with:
    url: http://localhost:3000
    args: --strict --allow keyboard
```

The findings appear on the run and in its summary. Start your site in an earlier
step. Use `command: scan` to look for the button on every page.

Anywhere else, `sidedoor check` exits 1 when the exit fails. `--strict` counts
warnings too, `--allow` accepts the checks you name, and `--json` prints the
report for another program.

## A button that passes

```bash
sidedoor button https://www.example.com/weather
```

Add `--text "Leave this page"` to change the words. This prints a link, its styling and a short script to paste into a shared
layout. It is the button on the `safe` demo site, so the test suite audits it
on every run. The link works before the script loads and with no script at all.

It makes one trade you should know about. To keep earlier pages out of the Back
list, links between your own pages replace each other, so Back leaves your site
and does not step through it. Give visitors clear navigation of their own.

## What it checks

| Check | Fails when |
|---|---|
| button | a page has no exit button |
| leaves | pressing it does nothing, leaves the old tab open, or lands on an error |
| back | the Back button returns to the site |
| asks | with something typed on the page, the browser asks "Leave site?" and waits |
| slow | the page stays visible while the next site is still loading |
| reach | on a phone the button is off screen, covered, or scrolls away |
| size | on a phone the button is under 44 pixels either way (warning) |
| storage | cookies, storage, databases, caches or service workers remain (warning) |
| referrer | the destination is told where the visitor came from, or its address says so (warning) |
| trackers | advertising or analytics companies saw the visit (warning) |
| script | the button is dead until scripts load (warning) |
| focus | the Tab key never reaches the button (warning) |
| keyboard | there is no shortcut (note) |
| history | the site never tells visitors that browser history remains (warning) |

[docs/checks.md](docs/checks.md) explains how each one is measured and what can
fool it.

## What no exit button can do

**It cannot clear browser history.** The visit stays in the browser's history
list whatever the site does. `sidedoor` confirms this by reading the history
file Chrome wrote, and warns if the site never says so to visitors.

**It cannot defeat monitoring software**, a shared account that syncs history to
another device, or a router that logs addresses.

A pass here means the button does what a website is able to do. It does not
mean the visit is safe. People who may be monitored are better served by a
device the other person has never touched, and your site should say that.

## How it works

```
main visit     ordinary profile   read pages ─▶ press exit ─▶ Back list, storage, cookies
five probes    separate contexts  phone, slow connection, no script, keyboard, typing
afterwards     browser closed     read the History file from disk
```

Chrome is driven over `--remote-debugging-pipe`, which needs only the standard
library and opens no port. Every run uses a new profile and deletes it.

## Development

```bash
make test    # everything, against real Chrome
make lint    # gofmt and go vet
make demo    # build, then audit the four built-in sites
```

[CONTRIBUTING.md](CONTRIBUTING.md) shows where things are and how to add a check
or a language.

## Licence

MIT.
