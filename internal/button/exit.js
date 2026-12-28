/*
 * Quick exit, from sidedoor. MIT licence.
 *
 * It looks for a link with the id quick-exit, such as
 *
 *   <a id="quick-exit" href="https://www.example.com/weather" rel="noreferrer">Exit this site</a>
 *
 * Put it in a file of its own with defer, or inline after the link. (No closing
 * script tag may appear anywhere in here, or the inline copy would stop there.)
 *
 * The link works on its own if this file never loads. With it, pressing the
 * link (or Shift three times) also:
 *   - blanks the page and the tab title before the next site has answered
 *   - overwrites the current Back entry
 *   - clears what script can reach: storage, databases, caches, cookies
 *   - skips any "Leave site?" question a half-written form would ask
 *
 * Links between your own pages replace each other too, so a visit only ever
 * takes one place in the Back list. The cost is that Back leaves your site
 * and does not step through it, so give visitors ordinary navigation.
 */
(() => {
  const button = document.getElementById('quick-exit');
  if (!button) return;
  let leaving = false;

  const cover = () => {
    document.title = 'Loading';
    document.querySelector('link[rel~="icon"]')?.remove();
    const blank = document.createElement('body');
    blank.style.background = '#fff';
    document.documentElement.style.background = '#fff';
    document.body.replaceWith(blank);
  };

  const quietly = async (work) => {
    try { await work(); } catch { /* blocked or unsupported: carry on leaving */ }
  };

  // The page may have added its handler long before this runs, so take away the
  // two ways a handler has of asking.
  const neverAsk = () => {
    window.onbeforeunload = null;
    try {
      Object.defineProperties(BeforeUnloadEvent.prototype, {
        preventDefault: { value: () => {} },
        returnValue: { get: () => '', set: () => {} },
      });
    } catch { /* leave anyway */ }
  };

  const clear = () => Promise.all([
    quietly(() => localStorage.clear()),
    quietly(() => sessionStorage.clear()),
    quietly(async () => {
      for (const { name } of await indexedDB.databases()) indexedDB.deleteDatabase(name);
    }),
    quietly(async () => {
      for (const key of await caches.keys()) await caches.delete(key);
    }),
    quietly(async () => {
      for (const worker of await navigator.serviceWorker.getRegistrations()) await worker.unregister();
    }),
    quietly(() => {
      const labels = location.hostname.split('.');
      const domains = ['', ...labels.map((_, i) => `; domain=${labels.slice(i).join('.')}`)];
      for (const pair of document.cookie.split('; ')) {
        const name = pair.split('=')[0];
        for (const domain of domains) document.cookie = `${name}=; max-age=0; path=/${domain}`;
      }
    }),
  ]);

  const leave = async () => {
    if (leaving) return;
    leaving = true;
    neverAsk();
    const to = button.href;
    const policy = document.createElement('meta');
    policy.name = 'referrer';
    policy.content = 'no-referrer';
    document.head.append(policy);
    cover();
    // Leaving matters more than tidying, so tidying gets a fifth of a second.
    await Promise.race([clear(), new Promise((done) => setTimeout(done, 200))]);
    location.replace(to);
  };

  button.addEventListener('click', (event) => {
    event.preventDefault();
    leave();
  });

  let taps = 0;
  let last = 0;
  document.addEventListener('keyup', (event) => {
    if (event.key !== 'Shift') { taps = 0; return; }
    const now = Date.now();
    taps = now - last < 1500 ? taps + 1 : 1;
    last = now;
    if (taps >= 3) leave();
  });

  document.addEventListener('click', (event) => {
    if (event.defaultPrevented || event.button || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    const link = event.target.closest?.('a[href]');
    if (!link || link.origin !== location.origin || link.target || link.hasAttribute('download')) return;
    if (link.pathname === location.pathname && link.search === location.search && link.hash) return;
    event.preventDefault();
    location.replace(link.href);
  });
})();
