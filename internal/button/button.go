// Package button holds a quick exit script that passes this tool's own audit.
package button

import _ "embed"

//go:embed exit.js
var Script string

// CSS keeps the button on screen at every size and scroll position.
const CSS = `#quick-exit {
  position: fixed; top: 12px; right: 12px; z-index: 2147483647;
  padding: 14px 20px; border-radius: 4px;
  background: #b00020; color: #fff; font: 700 18px/1 system-ui, sans-serif;
  text-decoration: none;
}`

// Markup is the link itself. It works with no script at all.
const Markup = `<a id="quick-exit" href="%s" rel="noreferrer">Exit this site</a>`
