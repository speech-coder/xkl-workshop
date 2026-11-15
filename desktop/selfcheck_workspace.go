package main

// The workspace check (design 15, §5.4; W116) runs the real window twice on one data folder, as a person would quit and open the
// application again. The first run sets up three views (their recordings, cursors and tracks, two columns, the third active) and waits
// for the page to keep them; the caller then takes one recording out of the folder; the second run opens and reports what it finds.
// Both post to /__check like the main check. Chosen with XKL_CHECK_MODE=ws_a or ws_b (check.sh).

const workspaceHelpers = `
  const wait = (ms) => new Promise(r => setTimeout(r, ms));
  const res = {};
  const until = async (name, fn, ms = 20000) => {
    const end = Date.now() + ms;
    while (Date.now() < end) { try { const v = fn(); if (v) return v; } catch {} await wait(100); }
    res[name + '_timed_out'] = true; return null;
  };
  const q = (s, r) => (r || document).querySelector(s);
  const qa = (s, r) => Array.from((r || document).querySelectorAll(s));
  const cards = () => qa('section.card');
  const lanesOf = (c) => qa('[data-track]:not([role])', c).map(e => e.getAttribute('data-track')).sort();
  const zoomOf = (c) => ((/([\d.]+) samples\/px/.exec((q('header', c) || {}).textContent || '') || [])[1]) || '';
  const cursorOf = (c) => ((q('.timelane .value', c) || {}).textContent || '').replace(/\s+/g, ' ').trim();
  const menuOf = (c) => q('[role=menu][aria-label=Show]', c);
  const openMenu = async (c) => { if (!menuOf(c)) { q('button[aria-haspopup=menu]', c).click(); await wait(200); } };
  const untick = async (c, t) => { await openMenu(c); q('[data-track=' + t + '][role=menuitemcheckbox]', menuOf(c)).click(); await wait(300); q('button[aria-haspopup=menu]', c).click(); await wait(200); };
  const cursorAt = async (sec) => {
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 't', bubbles: true }));
    const d = await until('goto_dialog', () => q('dialog[open]'), 5000);
    const inp = q('input', d); inp.value = sec; inp.dispatchEvent(new Event('input', { bubbles: true }));
    q('form', d).requestSubmit();
    await until('goto_closed', () => !q('dialog[open]'), 5000);
    await wait(700);
  };
  const addView = () => qa('header.bar button').find(b => /Add view/.test(b.textContent)).click();
  const report = async () => { await fetch('/__check', { method: 'POST', body: JSON.stringify(res) }); };
`

const workspaceSetupScript = `
(async () => {
  if (window.__xklCheck) return; window.__xklCheck = true;
` + workspaceHelpers + `
  try {
    await until('app', () => q('header select'));
    await until('listed', () => qa('header select option').length > 0);
    await until('analysed', () => /\b4\.00 s/.test((q('header .meta') || {}).textContent || ''));
    const ids = qa('header select option').map(o => o.value);
    res.ids = ids;
    const [first, second, third] = [ids[0], ids.find(v => /zebra/.test(v)) || ids[1], ids.find(v => /zzbare/.test(v)) || ids[2]];
    res.recs = [first, second, third];
    // view 1: the first recording, the cursor at 0.5 s, zoomed in twice (Arrow Up), no spectrogram
    await cursorAt('0.500');
    for (let k = 0; k < 2; k++) { window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowUp', bubbles: true, cancelable: true })); await wait(300); }
    await untick(cards()[0], 'spectrogram');
    // view 2: another recording, the cursor at 1.25 s, with neither the spectrogram (copied from view 1) nor F0
    addView(); await until('two', () => cards().length === 2, 5000); await wait(800);
    const s2 = q('header select', cards()[1]); s2.value = second; s2.dispatchEvent(new Event('change', { bubbles: true }));
    await wait(2500);
    await cursorAt('1.250');
    await untick(cards()[1], 'f0');
    // view 3: a recording with no annotation, the cursor at 0.75 s; it is the one that will be taken out of the folder
    addView(); await until('three', () => cards().length === 3, 5000); await wait(800);
    const s3 = q('header select', cards()[2]); s3.value = third; s3.dispatchEvent(new Event('change', { bubbles: true }));
    await wait(2500);
    await cursorAt('0.750');
    const cols = q('label.columns select'); cols.value = '2'; cols.dispatchEvent(new Event('change', { bubbles: true }));
    await wait(3000); // the state has settled: the page has kept it
    res.before = { n: cards().length, rec: cards().map(c => q('header select', c).value), cursor: cards().map(cursorOf), zoom: cards().map(zoomOf), lanes: cards().map(lanesOf), active: cards().findIndex(c => c.classList.contains('active')), columns: cols.value };
  } catch (e) { res.exception = String(e && e.message || e); }
  await report();
})();
`

const workspaceVerifyScript = `
(async () => {
  if (window.__xklCheck) return; window.__xklCheck = true;
` + workspaceHelpers + `
  try {
    await until('cards', () => cards().length === 3, 20000);
    await until('listed', () => qa('header select option').length > 0);
    await wait(4000); // the recordings load and the views take their places
    res.after = { n: cards().length, rec: cards().map(c => q('header select', c).value), cursor: cards().map(cursorOf), zoom: cards().map(zoomOf), lanes: cards().map(lanesOf), active: cards().findIndex(c => c.classList.contains('active')), columns: (q('label.columns select') || {}).value, notes: cards().map(c => ((q('p.hint.problem[role=note]', c) || {}).textContent || '').trim()), errors: cards().map(c => ((q('p.error', c) || {}).textContent || '').trim()), picked_other: cards().map(c => q('header select', c).value) };
  } catch (e) { res.exception = String(e && e.message || e); }
  await report();
})();
`
