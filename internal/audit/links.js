() => {
  const seen = new Set();
  const out = [];
  for (const a of document.querySelectorAll('a[href]')) {
    if (a === window.__sidedoor || a.target === '_blank' || a.hasAttribute('download')) continue;
    if (!/^https?:$/.test(a.protocol) || a.origin !== location.origin) continue;
    if (/\.(pdf|docx?|zip|jpe?g|png|mp4)$/i.test(a.pathname)) continue;
    if (/log-?out|sign-?out|delete|remove/i.test(a.pathname)) continue;
    const url = a.origin + a.pathname + a.search;
    const r = a.getBoundingClientRect();
    if (seen.has(url) || r.width < 2 || r.height < 2) continue;
    seen.add(url);
    out.push(url);
  }
  return out;
}
