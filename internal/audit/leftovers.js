async () => {
  const out = { local: [], session: [], databases: [], caches: [], workers: 0 };
  try { out.local = Object.keys(localStorage); } catch {}
  try { out.session = Object.keys(sessionStorage); } catch {}
  try { out.databases = (await indexedDB.databases()).map((d) => d.name); } catch {}
  try { out.caches = await caches.keys(); } catch {}
  try { out.workers = (await navigator.serviceWorker.getRegistrations()).length; } catch {}
  return out;
}
