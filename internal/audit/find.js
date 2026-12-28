(selector) => {
  const TEXT = [
    /\b(quick|safe|safety|emergency|rapid|fast)[\s-]*(exit|escape|leave|hide)\b/i,
    /\b(exit|leave|escape|hide)\s+(this\s+|the\s+)?(page|site|website|now|quickly|fast)\b/i,
    /^\W*(exit|escape|leave|get out)\W*$/i,
    /\bsortie rapide\b|\bquitter (rapidement|ce site|cette page|le site|la page)\b/i,
    /\bsalida r[aá]pida\b|\bsalir (r[aá]pid[oa]|ya|de (este sitio|esta p[aá]gina))/i,
    /\bsa[ií]da r[aá]pida\b|\bsair (r[aá]pido|deste site|agora)\b/i,
    /\b(seite|website) (schnell |sofort )?verlassen\b|\bschnell verlassen\b|\bnotausgang\b/i,
    /\buscita rapida\b|\besci (rapidamente|subito)\b/i,
    /\bverlaat (deze )?(site|website|pagina)\b|\bsnel (weg|sluiten|verlaten)\b/i,
  ];
  const NAME = /(quick|safe|safety|fast|emergency)[-_]?(exit|escape|hide|leave)|exit[-_]?this[-_]?page|(panic|escape)[-_]?(button|btn)/i;

  const all = [];
  const walk = (root) => {
    for (const el of root.querySelectorAll('*')) {
      all.push(el);
      if (el.shadowRoot) walk(el.shadowRoot);
    }
  };
  walk(document);

  const label = (el) =>
    (el.innerText || el.value || el.getAttribute('aria-label') || el.title || '').replace(/\s+/g, ' ').trim();
  const shown = (el) => {
    const r = el.getBoundingClientRect();
    const s = getComputedStyle(el);
    return r.width > 4 && r.height > 4 && s.visibility !== 'hidden' && s.display !== 'none' && s.opacity !== '0';
  };

  let best = null;
  let bestScore = 0;
  if (selector) {
    best = document.querySelector(selector) || all.find((el) => el.matches(selector)) || null;
  } else {
    for (const el of all) {
      const clickable = el.matches('a,button,input[type=button],input[type=submit],[role=button],[role=link],[onclick]');
      const name = `${el.id} ${el.getAttribute('class') || ''}`;
      if (!clickable && !NAME.test(name)) continue;
      const text = label(el);
      if (text.length > 60 || !shown(el)) continue;
      let score = 0;
      if (TEXT.some((re) => re.test(text) || re.test(el.getAttribute('aria-label') || ''))) score += 10;
      if (NAME.test(name)) score += 6;
      if (!score) continue;
      if (clickable) score += 3;
      if (el.host || el.tagName === 'A' && el.hostname && el.hostname !== location.hostname) score += 2;
      if (score > bestScore) { best = el; bestScore = score; }
    }
  }
  window.__sidedoor = best;
  if (!best) return null;

  const r = best.getBoundingClientRect();
  const x = r.left + r.width / 2;
  const y = r.top + r.height / 2;
  const inView = x >= 0 && y >= 0 && x < innerWidth && y < innerHeight;
  let covered = '';
  if (inView) {
    let top = document.elementFromPoint(x, y);
    while (top && top.shadowRoot && top.shadowRoot.elementFromPoint(x, y) && top.shadowRoot.elementFromPoint(x, y) !== top) {
      top = top.shadowRoot.elementFromPoint(x, y);
    }
    if (top && top !== best && !best.contains(top) && !top.contains(best)) {
      covered = top.id ? `#${top.id}` : top.tagName.toLowerCase() + (top.classList[0] ? `.${top.classList[0]}` : '');
    }
  }
  return { text: label(best), tag: best.tagName.toLowerCase(), href: best.href || '', x, y, w: r.width, h: r.height, inView, covered };
}
