# Contributing

Bug reports, corrections to the wording and new checks are all welcome.

```bash
git clone https://github.com/navingamage/sidedoor && cd sidedoor
make test    # needs Chrome, Chromium, Edge or Brave
make demo
sidedoor demo --serve    # leaves the four demo sites running to poke at
```

There are no dependencies beyond Go's standard library, and it should stay that
way.

## Where things are

| | |
|---|---|
| `internal/chrome` | drives the browser over a pipe |
| `internal/audit` | the visit, the probes and the site scan |
| `internal/button` | the button that `sidedoor button` prints |
| `internal/demo` | four built-in sites, from leaky to safe |
| `internal/report` | text, HTML and GitHub output |

## Adding a check

1. Measure it in the browser. A finding should describe something that happened,
   not something guessed from the page's source.
2. Give one of the demo sites the fault, and add the expected result to
   `internal/audit/audit_test.go`. The `safe` site has to keep passing.
3. Add its name to `audit.Checks`, and say in `docs/checks.md` how it is
   measured and what can fool it.

## Teaching it a language

The words that mark an exit button are in `internal/audit/find.js`, and the
words for clearing history are the `advice` pattern in
`internal/audit/audit.go`. Say where you have seen the wording used.

## Testing against real sites

Use a site you are responsible for. Please do not put the names of other
people's support sites in issues: a public list of weak exit buttons helps the
wrong person.
