package main

import (
	"encoding/json/v2"
	"io"
	"net/http"
	"os"
	"sync/atomic"
	"time"
)

// The self-check runs the real SPA in the real window and reports what the page saw. It
// needs a corpus with one recording (the caller puts it in -data) and xkl-ws built.
//
// The script is the window's JS option: it runs on every page load, polls the page the way a
// person would look at it, presses P (play all) as a key, and posts the findings to
// /__check, which writes them and quits the application.
const selfCheckScript = `
(async () => {
  if (window.__xklCheck) return; window.__xklCheck = true;
  const res = { href: location.href, protocol: location.protocol };
  const until = async (name, fn, ms = 20000) => {
    const end = Date.now() + ms;
    while (Date.now() < end) { try { const v = await fn(); if (v) return v; } catch {} await new Promise(r => setTimeout(r, 100)); }
    res[name + '_timed_out'] = true; res[name + '_seen'] = JSON.stringify({ dialogs: Array.from(document.querySelectorAll('dialog[open] h2')).map(h => h.textContent), popup: !!document.querySelector('.label-popup'), focus: document.activeElement && (document.activeElement.tagName + '.' + document.activeElement.className), search: !!document.querySelector('[role=search]') }); return null;
  };
  // The recording of a card is chosen in the Source dialog (design 20): these read it and choose another the way the old list did
  const recOf = (c) => { const b = (c || document).querySelector('header .source-open'); return b && /^Recording /.test(b.getAttribute('aria-label') || '') ? b.querySelector('[data-full]').getAttribute('data-full') : ''; };
  const pickRec = async (id, c) => {
    for (let i = 0; i < 50 && !(c || document).querySelector('header .source-open'); i++) await new Promise(r => setTimeout(r, 100));
    (c || document).querySelector('header .source-open').click();
    await until('src_open', () => document.querySelector('dialog[open] ul.files'), 5000);
    clearPattern();
    const want = /^@[^@]/.test(id) ? id.slice(1, id.indexOf('/')) : '';
    const menu = document.querySelector('dialog[open] select.source-menu');
    if (menu && menu.value !== want) {
      menu.value = want; menu.dispatchEvent(new Event('change', { bubbles: true }));
      await until('src_listed', () => Array.from(document.querySelectorAll('dialog[open] ul.files button')).some(x => x.textContent.trim() === id), 5000);
    }
    const b = Array.from(document.querySelectorAll('dialog[open] ul.files button')).find(x => x.textContent.trim() === id);
    if (b) { b.click(); await new Promise(r => setTimeout(r, 50)); const ob = document.querySelector('dialog[open] button.open'); if (ob && !ob.disabled) ob.click(); } else { res['src_missing_' + id] = true; const x = document.querySelector('dialog[open] button.cancel'); if (x) x.click(); }
    await until('src_closed', () => !document.querySelector('dialog[open] ul.files'), 5000);
  };
  // the dialog keeps its pattern and way to match from one opening to the next: a script that wants the whole list starts them over
  const clearPattern = () => {
    const inp = document.querySelector('dialog[open] input.pattern'), md = document.querySelector('dialog[open] select.mode');
    if (md && md.value !== 'contains') { md.value = 'contains'; md.dispatchEvent(new Event('change', { bubbles: true })); }
    if (inp && inp.value !== '') { inp.value = ''; inp.dispatchEvent(new Event('input', { bubbles: true })); }
  };
  const loadRecIds = async () => { window.__recIds = ((await (await fetch('/api/corpus')).json()).items || []).map(i => i.id); return window.__recIds; };
  const recSel = (c) => ({ get value() { return recOf(c); }, set value(id) { void pickRec(id, c); }, get options() { return (window.__recIds || []).map(v => ({ value: v, textContent: v })); }, dispatchEvent() {} });
  // what is already there is changed in the Properties dialog (F2, a double-click): its label field, OK, and Cancel
  const dlgLabel = () => document.querySelector('dialog[open] input.label');
  const dlgPause = (ms) => new Promise(r => setTimeout(r, ms));
  const dlgOk = async (to) => { const f = dlgLabel(); if (to !== undefined) { f.value = to; f.dispatchEvent(new Event('input', { bubbles: true })); } f.form.requestSubmit(); await dlgPause(400); };
  const dlgCancel = async () => { const b = document.querySelector('dialog[open] button.cancel'); if (b) b.click(); await dlgPause(300); };
  // The editing toolbar (design 16): the mode is a View | Edit switch, the tools are named by aria-label, and a tool that cannot act is aria-disabled.
  const isEditing = () => (document.querySelector('.toolbar button.mode[data-mode=edit]') || {}).getAttribute?.('aria-pressed') === 'true';
  const toggleMode = () => document.querySelector('.toolbar button.mode[aria-pressed=false]').click();
  // the Checks button counts what is wrong with the setup (the settings file, containment rules that could not be read); the panel says what
  const setupNotice = () => Number((((document.querySelector('.toolbar button.checksbtn') || {}).dataset) || {}).setup || 0) > 0;
  const isOff = (b) => !!b && b.getAttribute('aria-disabled') === 'true';
  const tbName = (b) => (b.getAttribute('aria-label') || b.textContent).replace(/\s+/g, ' ').trim();
  try {
    await until('app', () => document.querySelector('header .source-open'));
    await until('listed', async () => (await loadRecIds()).length > 0);
    await until('tiers', () => document.querySelectorAll('.interval span').length > 0);
    await document.fonts.ready; await new Promise(r => setTimeout(r, 300)); await document.fonts.ready;
    res.login_card_shown = !!document.querySelector('.tiny-auth');
    res.sign_out_shown = !!Array.from(document.querySelectorAll('button')).find(b => b.textContent.trim() === 'Sign out');
    res.recordings = window.__recIds.slice();
    // Source (design 20): the dialog lists the recordings, the pattern narrows them (contains, then starts with), Enter opens the first match; the first is opened again
    {
      const first = recOf();
      document.querySelector('header .source-open').click();
      await until('src_dlg', () => document.querySelector('dialog[open] ul.files'), 5000);
      const rows = () => Array.from(document.querySelectorAll('dialog[open] ul.files button')).map(x => x.textContent.trim());
      const inp = document.querySelector('dialog[open] input.pattern');
      res.src_all = rows(); res.src_focus = document.activeElement === inp; res.src_current = (document.querySelector('dialog[open] ul.files button[aria-current=true]') || {}).textContent;
      const type = async (t) => { inp.value = t; inp.dispatchEvent(new Event('input', { bubbles: true })); await new Promise(r => setTimeout(r, 150)); };
      await type('BRA'); res.src_contains = rows();
      const mode = document.querySelector('dialog[open] select.mode'); mode.value = 'starts'; mode.dispatchEvent(new Event('change', { bubbles: true })); await new Promise(r => setTimeout(r, 150));
      res.src_starts_none = rows(); await type('zeb'); res.src_starts = rows();
      await type('qqq'); res.src_none_text = (document.querySelector('dialog[open] .none') || {}).textContent;
      // choosing a row opens nothing; Open does; the dialog is as it was left when it is opened again
      await type('');
      res.src_open_marked = (document.querySelector('dialog[open] ul.files button[aria-pressed=true]') || {}).textContent;
      res.src_open_enabled = document.querySelector('dialog[open] button.open').disabled === false;
      Array.from(document.querySelectorAll('dialog[open] ul.files button')).find(x => x.textContent.trim() === 'zebra').click();
      await new Promise(r => setTimeout(r, 150));
      res.src_row_opened_nothing = recOf() === first && !!document.querySelector('dialog[open] ul.files');
      res.src_zebra_marked = (document.querySelector('dialog[open] ul.files button[aria-pressed=true]') || {}).textContent;
      await type('zeb');
      document.querySelector('dialog[open] button.cancel').click();
      await until('src_closed0', () => !document.querySelector('dialog[open]'), 5000);
      document.querySelector('header .source-open').click();
      await until('src_dlg2', () => document.querySelector('dialog[open] ul.files'), 5000);
      res.src_remembered = [document.querySelector('dialog[open] input.pattern').value, document.querySelector('dialog[open] select.mode').value, (document.querySelector('dialog[open] ul.files button[aria-pressed=true]') || {}).textContent];
      document.querySelector('dialog[open] button.open').click();
      await until('src_closed1', () => !document.querySelector('dialog[open]'), 5000);
      await until('src_zebra', () => recOf() === 'zebra', 10000);
      // the second folder (sources.json): the menu has both, choosing the other lists its recordings by reference, and opening one loads it
      document.querySelector('header .source-open').click();
      await until('srcf_dlg', () => document.querySelector('dialog[open] select.source-menu'), 5000);
      const menu = document.querySelector('dialog[open] select.source-menu');
      res.srcf_menu = Array.from(menu.options).filter(o => o.value !== '__add__').length; res.srcf_add_entry = Array.from(menu.options).some(o => o.value === '__add__' && /Add folder/.test(o.textContent)); res.srcf_first_selected = menu.value;
      clearPattern();
      menu.value = 'other'; menu.dispatchEvent(new Event('change', { bubbles: true }));
      await until('srcf_listed', () => document.querySelectorAll('dialog[open] ul.files button').length > 0 && /^@other\//.test(document.querySelector('dialog[open] ul.files button').textContent.trim()), 5000);
      res.srcf_list = Array.from(document.querySelectorAll('dialog[open] ul.files button')).map(x => x.textContent.trim());
      document.querySelector('dialog[open] ul.files button').click();
      await new Promise(r => setTimeout(r, 100));
      document.querySelector('dialog[open] button.open').click();
      await until('srcf_open', () => recOf() === '@other/elsewhere', 10000);
      res.srcf_opened = recOf();
      await until('srcf_tiers', () => document.querySelectorAll('.interval span').length > 0, 10000);
      res.srcf_intervals = document.querySelectorAll('.interval span').length;
      await pickRec(first);
      await until('src_back', () => recOf() === first, 10000);
      res.srcf_back = recOf();
      await until('tiers_back', () => document.querySelectorAll('.interval span').length > 0, 10000);
      // Add folder…: the shell answers the folder (XKL_CHECK_FOLDER, in place of the system's dialog); it becomes a source, the menu is on it, and it is kept
      document.querySelector('header .source-open').click();
      await until('addf_dlg', () => document.querySelector('dialog[open] select.source-menu'), 5000);
      const addMenu = document.querySelector('dialog[open] select.source-menu');
      addMenu.value = '__add__'; addMenu.dispatchEvent(new Event('change', { bubbles: true }));
      await until('addf_menu', () => document.querySelector('dialog[open] select.source-menu')?.value === 'third', 10000);
      await until('addf_listed', () => document.querySelectorAll('dialog[open] ul.files button').length > 0 && /^@third\//.test(document.querySelector('dialog[open] ul.files button').textContent.trim()), 5000);
      res.addf_list = Array.from(document.querySelectorAll('dialog[open] ul.files button')).map(x => x.textContent.trim());
      res.addf_menu = Array.from(document.querySelector('dialog[open] select.source-menu').options).map(o => o.value);
      res.addf_kept = (await (await fetch('/api/sources')).json()).sources.map(x => x.name);
      document.querySelector('dialog[open] button.cancel').click();
      await until('addf_closed', () => !document.querySelector('dialog[open]'), 5000);
      const madeBlobs = []; const realCreate = URL.createObjectURL.bind(URL);
      URL.createObjectURL = (b) => { madeBlobs.push(b); return realCreate(b); };
      try {
        // Record… (design 20, S2): the real microphone through the worklet for a moment, Stop, Play, and Save As into the check's folder
        document.querySelector('header .source-open').click();
        await until('rec_dlg', () => document.querySelector('dialog[open] button.record-open'), 5000);
        document.querySelector('dialog[open] button.record-open').click();
        await until('rec_open', () => document.querySelector('dialog[open] input.name'), 5000);
        const rb = (t) => Array.from(document.querySelectorAll('dialog[open] button')).find(b => b.textContent.trim() === t);
        const rq = (c) => document.querySelector('dialog[open] ' + c);
        res.rec_name0 = rq('input.name').value;
        res.rec_idle = rb('Stop').disabled && rb('Play').disabled && rb('Save As…').disabled;
        rb('Record').click();
        await until('rec_running', () => /Hz/.test(rq('.rate')?.textContent || ''), 15000);
        res.rec_rate_text = rq('.rate')?.textContent;
        await until('rec_time', () => /^0:0[1-9]|^[1-9]/.test(rq('.clock')?.textContent || ''), 10000);
        res.rec_level_meter = !!rq('.meter');
        rb('Stop').click();
        await until('rec_stopped', () => rb('Play') && !rb('Play').disabled, 5000);
        res.rec_clock = rq('.clock')?.textContent;
        rb('Play').click();
        await new Promise(r => setTimeout(r, 400));
        res.rec_playing = !rb('Stop').disabled;
        res.rec_play_note = rq('.note')?.textContent || null;
        rb('Stop').click();
        await new Promise(r => setTimeout(r, 100));
        const nm = rq('input.name'); nm.value = 'check-take'; nm.dispatchEvent(new Event('input', { bubbles: true }));
        await new Promise(r => setTimeout(r, 50));
        rb('Save As…').click();
        await until('rec_saved', () => /^Saved as/.test(rq('.note')?.textContent || ''), 10000);
        res.rec_note = rq('.note')?.textContent;
        // the take as the page made it for Play (an audio/wav blob): the media element takes it and plays it muted. Playing it aloud from a click
        // made by a script is refused by the web view (NotAllowedError, as for any page), so what is checked is that it decodes
        const takeBlob = madeBlobs.filter(b => b.type === 'audio/wav').pop();
        res.rec_take_decodes = await new Promise((done) => {
          if (!takeBlob) return done('no blob');
          const a = document.createElement('audio'); a.muted = true; document.body.appendChild(a); a.src = realCreate(takeBlob);
          a.onerror = () => done('error' + (a.error && a.error.code));
          a.onloadedmetadata = () => done(a.duration > 0.5 ? 'ok' : 'short ' + a.duration);
          a.play().catch(() => {}); setTimeout(() => done('timeout'), 4000);
        });
        rb('Close').click();
        await until('rec_closed', () => !document.querySelector('dialog[open]'), 5000);
      } finally { URL.createObjectURL = realCreate; }
    }
    // The recording is 4 s long; the page shows its default 1 s until the analysis has answered.
    await until('analysed', () => /\b4\.00 s/.test(document.querySelector('header .meta')?.textContent || ''));
    // The microphone (design 20, Q5): what the page can reach in this window. This machine may have none (then getUserMedia says
    // NotFoundError, which means the permission was not what stopped it: a refusal is NotAllowedError); one that has gets a stream.
    res.mic_secure = window.isSecureContext === true;
    res.mic_api = !!(navigator.mediaDevices && navigator.mediaDevices.getUserMedia);
    res.mic_recorder = typeof MediaRecorder === 'function';
    res.mic_audio_context = typeof (window.AudioContext || window.webkitAudioContext) === 'function';
    res.mic_worklet = typeof AudioWorkletNode === 'function';
    // a system prompt nobody answers (macOS, Windows) must not hold the rest of the check: it is 'timeout', a failure of its own
    let stream = null, late = false;
    const ask = navigator.mediaDevices.getUserMedia({ audio: true });
    // a request answered after the wait is over still gets a stream: it is stopped, and its refusal is not an error of the page
    ask.then(st => { if (late) st.getTracks().forEach(t => t.stop()); }, () => {});
    try {
      stream = await Promise.race([ask, new Promise((_, no) => setTimeout(() => no({ name: 'timeout' }), 8000))]);
      res.mic_result = 'stream'; res.mic_tracks = stream.getAudioTracks().length;
    } catch (e) { late = true; res.mic_result = String(e && e.name || e); }
    if (stream) {
      // the capture path as the recorder would have it: the stream into a context. The two rates are reported as they are: the track's own
      // (null where the engine does not say) and the context's, which is what the samples are at once they have been through it.
      try {
        res.mic_track_rate = stream.getAudioTracks()[0].getSettings().sampleRate ?? null;
        const ac = new (window.AudioContext || window.webkitAudioContext)();
        ac.createMediaStreamSource(stream); res.mic_source = true; res.mic_context_rate = ac.sampleRate;
        await ac.close();
      } catch (e) { res.mic_context_error = String(e && e.name || e); }
      stream.getTracks().forEach(t => t.stop());
    }
    res.page_error = document.querySelector('p.error')?.textContent || null;
    res.meta = document.querySelector('header .meta')?.textContent.replace(/\s+/g, ' ').trim();
    // Fonts: what the page asked for, what actually loaded, and whether the IPA fallback works.
    const fam = (el) => el ? getComputedStyle(el).fontFamily : null;
    res.ui_font = fam(document.querySelector('header .meta'));
    res.annotation_font = fam(document.querySelector('.interval'));
    res.interval_labels = Array.from(document.querySelectorAll('.interval span')).map(e => e.textContent);
    res.loaded_faces = Array.from(document.fonts).filter(f => f.status === 'loaded').map(f => f.family.replace(/"/g, '') + ' ' + f.weight);
    const probe = (family) => { const e = document.createElement('span'); e.style.cssText = 'position:absolute;visibility:hidden;white-space:pre;font-size:32px;font-family:' + family; e.textContent = 'ʃɛɑɒʔɹɐ'; document.body.appendChild(e); const w = e.getBoundingClientRect().width; e.remove(); return w; };
    res.probe_widths = { ui_stack: probe('var(--font-ui)'), charis_alone: probe("'Charis SIL'"), plex_alone_then_generic: probe("'IBM Plex Sans', sans-serif"), generic: probe('sans-serif') };
    const audio = document.querySelector('audio');
    res.audio_src_before = audio ? (audio.getAttribute('src') || '') : null;
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'P', bubbles: true }));
    await until('playing', () => audio && !audio.paused && audio.currentTime > 0.2, 15000);
    res.audio_src_after = audio ? audio.getAttribute('src') : null;
    res.audio = audio ? { paused: audio.paused, currentTime: audio.currentTime, duration: audio.duration, readyState: audio.readyState, error: audio.error && audio.error.code } : null;
    // Every dialog of the page is the same frame: what each looks like is collected as it opens, and the checks compare them.
    res.dialog_looks = [];
    res.dialog_corners = [];
    window.__cornerOf = (el) => { const dg = el.closest('dialog'), bs = [...dg.querySelectorAll('.actions button')], last = bs[bs.length - 1], d = dg.getBoundingClientRect(), r = last ? last.getBoundingClientRect() : null; return r ? { right: d.right - r.right, bottom: d.bottom - r.bottom, label: last.textContent.trim(), rem: parseFloat(getComputedStyle(document.documentElement).fontSize) } : null; };
    window.__lookOf = (el) => { const d = el.closest('dialog'), c = getComputedStyle(d); return [d.className.replace(/\b(sm|md|lg|xl)\b/, '').trim(), c.borderTopWidth, c.borderTopLeftRadius, c.backgroundColor, c.fontFamily, c.boxShadow].join(' | '); };
    // "New annotation" is a button of the card header, in sight without scrolling; it opens the form, and Cancel puts it away.
    {
      const nb = document.querySelector('header button.new');
      if (nb) {
        const r = nb.getBoundingClientRect();
        res.new_button = { top: r.top, bottom: r.bottom, window: window.innerHeight, label: nb.textContent.trim(), below_lanes: !!document.querySelector('.hint button.new-annotation') };
        nb.click();
        res.new_form_opened = !!(await until('new_form', () => document.querySelector('form.new-annotation'), 5000));
        {
          // a dialog over the page, in the middle of the window, whole in it
          const f = document.querySelector('form.new-annotation'), dg = f && f.closest('dialog[open]');
          if (dg) { res.dialog_looks.push(window.__lookOf(f)); res.dialog_corners.push(window.__cornerOf(f)); const fr = f.getBoundingClientRect(); res.new_form_modal = { cx: fr.left + fr.width / 2, cy: fr.top + fr.height / 2, top: fr.top, bottom: fr.bottom, left: fr.left, right: fr.right, w: window.innerWidth, h: window.innerHeight }; }
        }
        const cancel = document.querySelector('form.new-annotation button.cancel');
        if (cancel) { cancel.click(); await until('new_form_closed', () => !document.querySelector('form.new-annotation'), 3000); }
        res.new_form_closed = !document.querySelector('form.new-annotation');
        // Escape is the dialog's own cancel event: it closes the form too
        nb.click();
        const dg2 = await until('new_form2', () => document.querySelector('dialog[open] form.new-annotation'), 5000);
        if (dg2) { dg2.closest('dialog').dispatchEvent(new Event('cancel', { cancelable: true })); await until('new_form_closed2', () => !document.querySelector('form.new-annotation'), 3000); }
        res.new_form_escaped = !document.querySelector('form.new-annotation');
      }
    }
    // The keys list is a dialog that is as tall as its list, up to the window less a margin: not one line of it.
    {
      const btn = [...document.querySelectorAll('button')].find(b => /keys/.test(b.textContent));
      if (btn) {
        btn.click();
        const kd = await until('keys_dialog', () => document.querySelector('dialog[open] .groups'), 5000);
        if (kd) {
          const d = document.querySelector('dialog[open]'), sc = d.querySelector('.scroll');
          res.dialog_looks.push(window.__lookOf(sc)); res.dialog_corners.push(window.__cornerOf(sc));
          res.keys_dialog = { dialog: d.getBoundingClientRect().height, scroll: sc.getBoundingClientRect().height, content: sc.scrollHeight, window: window.innerHeight };
          window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
          d.dispatchEvent(new Event('cancel', { cancelable: true }));
          await until('keys_closed', () => !document.querySelector('dialog[open]'), 3000);
        }
      }
    }
    // "Go to time" is a dialog of the page's own with a title of its own, not the engine's prompt
    // (which this window titled "JavaScript - wails://localhost/").
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 't', bubbles: true }));
    const dlg = await until('goto_dialog', () => document.querySelector('dialog[open]'), 5000);
    if (dlg) {
      res.goto_title = (dlg.querySelector('h2') || {}).textContent;
      res.dialog_looks.push(window.__lookOf(dlg.querySelector('h2'))); res.dialog_corners.push(window.__cornerOf(dlg.querySelector('h2')));
      const inp = dlg.querySelector('input');
      res.goto_input_focused = document.activeElement === inp;
      res.goto_length = (dlg.querySelector('.length') || {}).textContent;
      inp.value = '1.500'; inp.dispatchEvent(new Event('input', { bubbles: true }));
      dlg.querySelector('form').requestSubmit();
      await until('goto_closed', () => !document.querySelector('dialog[open]'), 5000);
      await new Promise(r => setTimeout(r, 300));
      res.goto_open_after = !!document.querySelector('dialog[open]');
      res.cursor_label = (document.querySelector('.timelane .value') || {}).textContent;
    }
    // A span dragged on the waveform (design 17), in View mode: the region is set, the cursor goes to its start whichever way it was dragged, the
    // click that ends the gesture does not move the cursor, and a short press and release is a click that does.
    {
      const lane = Array.from(document.querySelectorAll('.lane')).find(l => /waveform/i.test((l.querySelector('.name') || {}).textContent || ''));
      const tr = lane && lane.querySelector('.track');
      if (tr && !isEditing()) {
        const wait = (n) => new Promise(r => setTimeout(r, n));
        const r = tr.getBoundingClientRect(), y = r.top + r.height / 2;
        const ms = () => parseFloat(((document.querySelector('.timelane .value') || {}).textContent || '').replace(/[^0-9.]/g, ' ').trim().split(/\s+/)[0]);
        const pe = (type, x, extra = {}) => tr.dispatchEvent(new PointerEvent(type, Object.assign({ bubbles: true, cancelable: true, clientX: x, clientY: y, button: 0, pointerId: 7, pointerType: 'mouse', isPrimary: true }, extra)));
        const clickAt = (x) => tr.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, clientX: x, clientY: y, button: 0 }));
        const drag = async (x0, x1) => { pe('pointerdown', x0); await wait(60); pe('pointermove', (x0 + x1) / 2); pe('pointermove', x1); await wait(60); pe('pointerup', x1); clickAt(x1); await wait(500); };
        const a = r.left + r.width * 0.25, b = r.left + r.width * 0.5, c = r.left + r.width * 0.75;
        await drag(a, b);
        const first = ms();
        res.span_view_note = /Region set/.test(document.body.innerText);
        await drag(b, a);
        const second = ms();
        pe('pointerdown', c); pe('pointerup', c); clickAt(c); await wait(500);
        const third = ms();
        res.span_view = { first, second, third };
      }
    }
    // A slice already had is not asked for again: the cursor to another place (new requests), and back and there
    // again (none). The requests are counted by wrapping fetch; the cursor moves by the arrow keys.
    {
      let count = 0;
      const realFetch = window.fetch;
      window.fetch = function (input, init) { if (String(input && input.url || input).includes('/api/spectral-slice')) count++; return realFetch.apply(this, arguments); };
      const asked = () => count;
      const key = async (k) => { window.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true })); await new Promise(r => setTimeout(r, 700)); };
      // From 1 s: two steps of 50 ms are two new places; back one and forward again are places already had.
      const goto = async (sec) => {
        window.dispatchEvent(new KeyboardEvent('keydown', { key: 't', bubbles: true }));
        const d = await until('goto_dialog2', () => document.querySelector('dialog[open]'), 5000);
        const inp = d.querySelector('input'); inp.value = sec; inp.dispatchEvent(new Event('input', { bubbles: true }));
        d.querySelector('form').requestSubmit();
        await until('goto_closed2', () => !document.querySelector('dialog[open]'), 5000);
        await new Promise(r => setTimeout(r, 700));
      };
      await goto('1.000');
      const n0 = asked();
      await key('F');
      await key('F');
      const n1 = asked();
      await key('B');
      const n2 = asked();
      await key('F');
      const n3 = asked();
      res.slice_new_place_asked = n1 - n0;
      res.slice_back_asked = n2 - n1;
      res.slice_again_asked = n3 - n2;
      // Not asserted: what one slice costs the service from the page (a round trip through the shell, the orchestrator and xkl-ws), in ms.
      const lat = [];
      for (let k = 0; k < 6; k++) {
        const t = performance.now();
        await realFetch('/api/spectral-slice', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ item: recSel().value, t0_ms: 2000 + k * 7.3, window_ms: 25.6, representation: 'smoothed' }) }).then(r => r.text());
        lat.push(Math.round((performance.now() - t) * 10) / 10);
      }
      res.slice_round_trip_ms = lat;
      window.fetch = realFetch;
    }
    // The Show menu of the tracks (design 15, WT1): a hidden track is not drawn and asks for nothing. The requests are counted
    // by what they ask for (the analyses of /api/analyze, and the slice), the lanes by their data-track.
    {
      const realFetch = window.fetch;
      const asked = [];
      window.fetch = function (input, init) {
        const url = String(input && input.url || input);
        if (url.includes('/api/spectral-slice')) asked.push('slice');
        else if (url.includes('/api/analyze')) { try { const b = JSON.parse(init.body); asked.push(b.analyses.map(a => a.type).join(',') + (b.range && b.range.t1_ms <= 10 ? '@manifest' : '')); } catch { asked.push('analyze?'); } }
        return realFetch.apply(this, arguments);
      };
      const wait = (ms) => new Promise(r => setTimeout(r, ms));
      const lanes = () => Array.from(document.querySelectorAll('[data-track]:not([role])')).map(e => e.getAttribute('data-track')).sort();
      const menu = () => document.querySelector('[role=menu][aria-label=Show]');
      const trigger = () => document.querySelector('button[aria-haspopup=menu]');
      const openMenu = async () => { if (!menu()) { trigger().click(); await wait(200); } };
      const preset = async (name) => { await openMenu(); document.querySelector('[data-preset="' + name + '"]').click(); await wait(300); };
      const tick = async (t) => { await openMenu(); document.querySelector('[data-track=' + t + '][role=menuitemcheckbox]').click(); await wait(300); };
      const cursorAt = async (sec) => {
        window.dispatchEvent(new KeyboardEvent('keydown', { key: 't', bubbles: true }));
        const d = await until('goto_dialog3', () => document.querySelector('dialog[open]'), 5000);
        const inp = d.querySelector('input'); inp.value = sec; inp.dispatchEvent(new Event('input', { bubbles: true }));
        d.querySelector('form').requestSubmit();
        await until('goto_closed3', () => !document.querySelector('dialog[open]'), 5000);
        await wait(700);
      };
      res.tracks_all_lanes = lanes();
      res.tracks_menu_opens = (await openMenu(), !!menu());
      res.tracks_menu_ticks = Array.from(document.querySelectorAll('[role=menuitemcheckbox]')).map(b => b.textContent.trim() + ':' + b.getAttribute('aria-checked'));
      // A key of the page while the menu is open is the menu's: the arrow does not move the cursor behind it.
      const cur0 = (document.querySelector('.timelane .value') || {}).textContent;
      menu().dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true })); await wait(300);
      res.tracks_menu_keeps_keys = ((document.querySelector('.timelane .value') || {}).textContent) === cur0;
      // Waveform only: no lane but the waveform's, no slice asked for at the cursor, and the column closes up.
      await preset('Waveform only');
      res.tracks_none_lanes = lanes();
      res.tracks_none_single_column = document.querySelector('.workspace').classList.contains('single') && document.querySelectorAll('.workspace > .lanes').length === 1;
      asked.length = 0;
      await cursorAt('2.000');
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'F', bubbles: true, cancelable: true })); await wait(700);
      res.tracks_none_asked = asked.slice();
      res.tracks_none_cursor_moved = /2050|2\.05/.test((document.querySelector('.timelane .value') || {}).textContent || '');
      // A key for a hidden track says so.
      const laneTop = () => document.querySelector('.workspace').getBoundingClientRect().top;
      const topBefore = laneTop();
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'u', bubbles: true, cancelable: true })); await wait(300);
      // the message floats: the lanes are where they were
      res.tracks_key_note_floats = !!document.querySelector('.notices [data-key-message]') && Math.abs(laneTop() - topBefore) < 0.5;
      res.tracks_key_note = (document.querySelector('[data-key-message]') || {}).textContent || null;
      // Another recording with every track hidden asks only for what it is (the manifest, as the 10 ms of energy), and
      // showing a track there asks for it then, once: the slice for the instant the cursor is on, the F0 contour, the energy.
      const sel = recSel();
      const home = sel.value;
      const other = Array.from(sel.options).map(o => o.value).find(v => v !== home);
      asked.length = 0;
      await pickRec(other);
      await wait(2500);
      res.tracks_switch_asked = asked.slice();
      await cursorAt('1.000');
      asked.length = 0;
      await tick('slice');
      res.tracks_slice_on_asked = asked.slice();
      asked.length = 0;
      await tick('f0');
      res.tracks_f0_on_asked = asked.slice();
      asked.length = 0;
      await tick('energy');
      res.tracks_energy_on_asked = asked.slice();
      res.tracks_some_lanes = lanes();
      // Hiding what was shown asks for nothing, and showing it again asks for nothing it already has.
      asked.length = 0;
      await tick('f0'); await tick('f0');
      res.tracks_f0_toggled_asked = asked.slice();
      // In Edit mode with nothing pending, a preset that leaves the annotations out hides them (and leaves Edit mode): it asks nothing.
      await preset('Everything'); await wait(500); // the Edit switch is in the toolbar, which is there while the annotations are
      toggleMode(); await wait(400);
      await preset('Waveform only'); await wait(500);
      res.tracks_edit_hides_annotations = !lanes().includes('annotations') && !isEditing() && !document.querySelector('dialog[open]');
      await preset('Everything');
      await wait(500);
      res.tracks_edit_left = !isEditing();
      res.tracks_back_lanes = lanes();
      await pickRec(home);
      await wait(2500);
      window.fetch = realFetch;
    }
    // A double-click on a label does what a right click does: in Edit mode it opens the label's Properties (the one editor), in a
    // dialog with the label in it. Cancel puts it away, and View mode is back for what follows.
    const sppOf = () => parseFloat((document.querySelector('header .meta').textContent.match(/([\d.]+) samples\/px/) || [])[1]);
    const lab = document.querySelectorAll('.interval')[2];
    toggleMode();
    await new Promise(r => setTimeout(r, 300));
    lab.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
    await new Promise(r => setTimeout(r, 600));
    {
      const dl = document.querySelector('dialog[open] input.label');
      res.dbl_opens_properties = !!dl && dl.value === lab.textContent.trim() && !!document.querySelector('.mode[data-mode=edit][aria-pressed=true]');
      const cancel = document.querySelector('dialog[open] button.cancel');
      if (cancel) cancel.click();
      await new Promise(r => setTimeout(r, 300));
      document.querySelector('.mode[data-mode=view]')?.click();
      await new Promise(r => setTimeout(r, 300));
      res.dbl_closed = !document.querySelector('dialog[open]');
    }
    // Zoomed in, the intervals that began before the lane are cut to it and the ones that ended before it are
    // not drawn: no two labels may share a spot, and the first box in the lane starts at its left edge.
    // Lane by lane: two lanes have boxes at the same places, one above the other.
    // The lane is measured where it is now, once the labels are laid out: the dialog above, and the mode it left, move things for a moment,
    // and the lane's rectangle taken before them is not where the boxes are (this check failed once with no box counted at all).
    {
      // every lane's track has the same left and right, so any one of them says where the lane is
      const laneNow = () => document.querySelector('.tier .track');
      const measure = () => {
        const t = (laneNow() || document.body).getBoundingClientRect(); // body: no lane at all, and no box is counted, which fails loudly below
        let boxes = 0, overlaps = 0, firstLeft = 0;
        document.querySelectorAll('.tier').forEach(tier => {
          const bs = Array.from(tier.querySelectorAll('.interval')).map(e => e.getBoundingClientRect())
            .filter(r => r.right > t.left + 0.5 && r.left < t.right - 0.5).sort((x, y) => x.left - y.left);
          boxes += bs.length;
          overlaps += bs.filter((r, i) => i > 0 && r.left < bs[i - 1].right - 0.5).length;
          if (bs.length) firstLeft = Math.max(firstLeft, Math.abs(bs[0].left - t.left));
        });
        return { boxes, overlaps, firstLeft, left: t.left, right: t.right, intervals: document.querySelectorAll('.tier .interval').length };
      };
      let m = measure();
      for (let i = 0; i < 20 && m.boxes < 3; i++) { await new Promise(r => setTimeout(r, 150)); m = measure(); }
      res.lane_boxes = m.boxes; res.lane_overlaps = m.overlaps; res.lane_first_left = m.firstLeft;
      res.lane_diag = { track: [m.left, m.right], intervals: m.intervals };
    }
    // Hovering a label shows it whole in a layer of its own, in the theme turned over; leaving removes it.
    const colour = (name) => { const e = document.createElement('span'); document.body.appendChild(e); e.style.color = getComputedStyle(document.documentElement).getPropertyValue(name).trim(); const c = getComputedStyle(e).color; e.remove(); return c; };
    // Only a label its box cuts gets one (W145): this one fits, and hovering it shows nothing; squeezed to 6 px it is cut, and shows.
    res.hover_fits_pre = lab.scrollWidth <= lab.clientWidth + 1; // the precondition: this label fits its box at the check's zoom
    lab.dispatchEvent(new MouseEvent('mouseenter'));
    await new Promise(r => setTimeout(r, 400));
    res.hover_fits_none = !document.querySelector('.hover-label');
    lab.dispatchEvent(new MouseEvent('mouseleave'));
    const labWidth = lab.style.width; // only the width is touched, and only it is put back
    lab.style.width = '6px';
    await new Promise(r => setTimeout(r, 100));
    lab.dispatchEvent(new MouseEvent('mouseenter'));
    await new Promise(r => setTimeout(r, 400));
    const tipEl = document.querySelector('.hover-label');
    if (tipEl) {
      const tr = tipEl.getBoundingClientRect(), tcs = getComputedStyle(tipEl);
      res.hover_text = tipEl.textContent.trim();
      res.hover_label = lab.textContent.trim();
      res.hover_bg_ok = tcs.backgroundColor === colour('--hover-bg') && tcs.color === colour('--hover-fg');
      // turned over: a light label on a dark page and the reverse, judged on what is actually drawn
      const lum = (c) => { const [r, g, bl] = c.match(/[\d.]+/g).slice(0, 3).map(Number).map(v => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); }); return 0.2126 * r + 0.7152 * g + 0.0722 * bl; };
      res.hover_inverted = (lum(tcs.backgroundColor) > 0.4) !== (lum(getComputedStyle(document.body).backgroundColor) > 0.4);
      res.hover_in_window = tr.left >= 0 && tr.right <= innerWidth && tr.top >= 0 && tr.bottom <= innerHeight && tr.width > 0;
      const laneR = lab.closest('.tier').getBoundingClientRect(), trkR = lab.closest('.track').getBoundingClientRect();
      res.hover_in_lane = tr.top >= laneR.top - 0.5 && tr.bottom <= laneR.bottom + 0.5 && tr.left >= trkR.left - 0.5 && tr.right <= trkR.right + 0.5;
      res.hover_visible = tcs.visibility === 'visible';
    }
    lab.dispatchEvent(new MouseEvent('mouseleave'));
    lab.style.width = labWidth;
    await new Promise(r => setTimeout(r, 300));
    res.hover_gone = !document.querySelector('.hover-label');
    // Selecting a label draws the END of its interval as a thin line in every lane on the time axis, and
    // the line goes as soon as the cursor moves. The canvases (waveform, spectrogram, F0, energy) are read
    // from their pixels: how close the nearest pixel within 2 px of the label's right edge is to the line's
    // colour. The time axis and the tier lanes draw it as an element, found at that edge.
    const endLine = () => {
      const probe = document.createElement('span'); document.body.appendChild(probe);
      probe.style.color = getComputedStyle(document.documentElement).getPropertyValue('--interval-end').trim();
      const want = getComputedStyle(probe).color.match(/[\d.]+/g).map(Number); probe.remove();
      const x = lab.getBoundingClientRect().right, canvases = [];
      [0, 1, 2, 3].forEach(i => {
        const c = document.querySelectorAll('canvas')[i], r = c.getBoundingClientRect(), k = c.width / r.width, g = c.getContext('2d');
        let best = 999;
        for (let dx = -2; dx <= 2; dx++) for (const y of [3, 5, 8]) {
          const d = g.getImageData(Math.round((x - r.left + dx) * k), Math.round(y * k), 1, 1).data;
          best = Math.min(best, Math.max(Math.abs(d[0] - want[0]), Math.abs(d[1] - want[1]), Math.abs(d[2] - want[2])));
        }
        canvases.push(best);
      });
      const at = (e) => e ? Math.abs(e.getBoundingClientRect().left - x) <= 1.5 : false;
      return { canvases, time: at(document.querySelector('.timelane .end-cursor')), tiers: Array.from(document.querySelectorAll('.tier .end-cursor')).filter(at).length };
    };
    lab.click();
    await new Promise(r => setTimeout(r, 800));
    const shown = endLine();
    [res.end_line_wave, res.end_line_gram, res.end_line_f0, res.end_line_energy] = shown.canvases;
    res.end_line_time = shown.time; res.end_line_tiers = shown.tiers;
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'f', bubbles: true }));
    await new Promise(r => setTimeout(r, 800));
    const gone = endLine();
    [res.end_gone_wave, res.end_gone_gram, res.end_gone_f0, res.end_gone_energy] = gone.canvases;
    res.end_gone_elements = document.querySelectorAll('.end-cursor').length;
    // An annotation that cannot be saved (its folder is read-only) is shown, and cannot be edited: the level says so,
    // the Edit segment is off with the reason, and nothing is written to the folder.
    {
      const sel = recSel();
      const back = sel.value;
      const ro = Array.from(sel.options).map(o => o.value).find(v => v.startsWith('zz/'));
      if (ro) {
        await pickRec(ro);
        await until('ro_loaded', () => document.querySelectorAll('.tier .interval').length > 0 && sel.value === ro, 10000);
        await new Promise(r => setTimeout(r, 600));
        const mb = document.querySelector('.toolbar button.mode[data-mode=edit]');
        res.ro_note = ((document.querySelector('.hint.readonly') || {}).textContent || '').trim();
        res.ro_import_notes = /no name/.test(((document.querySelector('details.import-notes') || {}).textContent || ''));
        res.ro_mode_off = isOff(mb) && /Cannot edit/.test(mb.title);
        mb.dispatchEvent(new MouseEvent('click', { bubbles: true }));
        await new Promise(r => setTimeout(r, 300));
        res.ro_stays_viewing = !isEditing();
        await pickRec(back);
        await until('ro_back', () => sel.value === back && document.querySelectorAll('.tier .interval').length > 0, 10000);
        await new Promise(r => setTimeout(r, 600));
      }
    }
    // A recording with no annotation: the page offers to make one from a schema, with the lanes ticked, and says the file it
    // will write. Made from LaMIT with two lanes left out it has the other eight, in order, opens in Edit mode with each
    // interval lane one empty stretch; it is cut, labelled and given a landmark, undone and redone, saved, and a second
    // annotation (TIMIT) of the same recording appears beside it.
    {
      const sel = recSel();
      const back = sel.value;
      const bare = Array.from(sel.options).map(o => o.value).find(v => v === 'zzbare');
      if (bare) {
        const q = (x) => document.querySelector(x);
        const sleep2 = (ms) => new Promise(r => setTimeout(r, ms));
        const key = (k, extra) => window.dispatchEvent(new KeyboardEvent('keydown', Object.assign({ key: k, bubbles: true, cancelable: true }, extra || {})));
        const stat = () => (q('.toolbar .status') || {}).textContent || '';
        const cur = () => parseFloat(((q('.timelane .value') || {}).textContent) || 'NaN');
        const goTo = async (ms) => { for (let i = 0; i < 300 && !(Math.abs(cur() - ms) < 5); i++) { const d = ms - cur(); key(d > 0 ? (d >= 50 ? 'F' : 'f') : (d <= -50 ? 'B' : 'b')); await sleep2(25); } };
        const typeIn = async (text) => {
          await until('na_field', () => !!q('input.label-field'), 3000);
          const f = q('input.label-field'); f.value = text; f.dispatchEvent(new Event('input', { bubbles: true }));
          f.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep2(400);
        };
        await pickRec(bare);
        // The recording has no annotation: its annotation area has the toolbar, empty and saying so; the one thing it offers is New annotation, and
        // the form is not on the page until that is clicked, and then it is the same dialog as for another annotation.
        await until('na_bar', () => /no annotation yet/i.test((q('.toolbar .hint') || {}).textContent || '') && !!q('header button.new'), 10000);
        res.na_bare = { hint: ((q('.toolbar .hint') || {}).textContent || '').trim(), edit_off: ((q('.toolbar button[data-mode=edit]') || document.body).getAttribute('aria-disabled')), find: !!q('.toolbar button.find'), tools: document.querySelectorAll('.toolbar [data-tool]').length, form_before: !!q('form.new-annotation') };
        q('header button.new').click();
        await until('na_panel', () => !!q('dialog[open] form.new-annotation'), 10000);
        res.na_in_dialog = !!q('dialog[open] form.new-annotation') && !!q('dialog[open] form.new-annotation button.cancel');
        res.na_title = (q('form.new-annotation h2') || {}).textContent;
        res.na_no_lanes_yet = !q('.tier[data-tier]') && !q('.pointlane[data-tier]');
        const schemaSel = q('form.new-annotation select');
        schemaSel.value = String(Array.from(schemaSel.options).findIndex(o => o.textContent.trim() === 'LaMIT'));
        schemaSel.dispatchEvent(new Event('change', { bubbles: true })); await sleep2(300);
        res.na_file = (q('form.new-annotation code') || {}).textContent;
        res.na_ticked_all = Array.from(document.querySelectorAll('form.new-annotation input[data-lane]')).length === 10 && Array.from(document.querySelectorAll('form.new-annotation input[data-lane]')).every(b => b.checked);
        for (const lane of ['pred_glottal', 'comments']) { q('form.new-annotation input[data-lane="' + lane + '"]').click(); await sleep2(100); }
        res.na_create_on = q('form.new-annotation button[type=submit]').disabled === false;
        q('form.new-annotation button[type=submit]').click();
        await until('na_made', () => !!q('.tier[data-tier=words]'), 10000);
        await sleep2(600);
        // made and shown in View: only the Edit switch leaves it (W154)
        const madeInView = !isEditing();
        toggleMode();
        await sleep2(400);
        res.na_interval_lanes = Array.from(document.querySelectorAll('.tier[data-tier]')).map(e => e.getAttribute('data-tier')).join(',');
        res.na_point_lanes = Array.from(document.querySelectorAll('.pointlane[data-tier]')).map(e => e.getAttribute('data-tier')).join(',');
        res.na_panel_gone = !q('form.new-annotation');
        res.na_editing = madeInView && isEditing() && /Lane\s+words/.test(stat());
        res.na_counts = [document.querySelectorAll('.tier[data-tier=words] button.interval').length, document.querySelectorAll('.tier[data-tier=words] button.interval.empty').length, document.querySelectorAll('.tier[data-tier="LEXI phoneme"] button.interval.empty').length].join(',');
        res.na_one_stretch = document.querySelectorAll('.tier[data-tier=words] button.interval').length === 1 && document.querySelectorAll('.tier[data-tier=words] button.interval.empty').length === 1;
        // A span dragged on the waveform opens the Annotate dialog (design 17), here on the one empty stretch of words: OK makes the interval, a span
        // across its boundary is refused with the reason and Cancel puts the dialog away, and one undo takes the annotation away again.
        {
          const wl = Array.from(document.querySelectorAll('.lane')).find(l => /waveform/i.test((l.querySelector('.name') || {}).textContent || ''));
          const tr = wl && wl.querySelector('.track');
          if (tr) {
            const r = tr.getBoundingClientRect(), y = r.top + r.height / 2, xs = (f) => r.left + r.width * f;
            const pe = (type, x) => tr.dispatchEvent(new PointerEvent(type, { bubbles: true, cancelable: true, clientX: x, clientY: y, button: 0, pointerId: 9, pointerType: 'mouse', isPrimary: true }));
            const drag = async (x0, x1) => { pe('pointerdown', x0); await sleep2(60); pe('pointermove', (x0 + x1) / 2); pe('pointermove', x1); await sleep2(60); pe('pointerup', x1); tr.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, clientX: x1, clientY: y, button: 0 })); await sleep2(300); };
            const typeLabel = async (t) => { const i = q('dialog[open] form.annotate input.label'); i.value = t; i.dispatchEvent(new Event('input', { bubbles: true })); await sleep2(150); };
            const labelled = () => Array.from(document.querySelectorAll('.tier[data-tier=words] button.interval:not(.empty)')).map(b => b.textContent.trim()).join('|');
            await drag(xs(0.3), xs(0.6));
            const ad = await until('an_dialog', () => q('dialog[open] form.annotate'), 5000);
            if (ad) {
              res.an_title = (q('dialog[open] form.annotate h2') || {}).textContent;
              res.dialog_looks.push(window.__lookOf(q('dialog[open] h2'))); res.dialog_corners.push(window.__cornerOf(q('dialog[open] h2')));
              res.an_focus_label = document.activeElement === q('dialog[open] form.annotate input.label');
              res.an_lane = q('dialog[open] form.annotate select').value;
              res.an_times = [parseFloat(q('dialog[open] input.begin').value), parseFloat(q('dialog[open] input.end').value)];
              res.an_buttons = Array.from(document.querySelectorAll('dialog[open] .actions button')).map(b => b.textContent.trim()).join('|');
              res.an_ok_off = q('dialog[open] button.ok').disabled === true;
              await typeLabel('lo');
              res.an_ok_on = q('dialog[open] button.ok').disabled === false;
              q('dialog[open] button.ok').click();
              await until('an_closed', () => !q('dialog[open]'), 5000);
              await sleep2(500);
              res.an_made = labelled();
              res.an_unsaved = stat();
              res.an_selected = !!q('.tier[data-tier=words] button.interval.selected, .tier[data-tier=words] button.interval[aria-pressed=true]');
              await drag(xs(0.45), xs(0.8));
              const bd = await until('an_dialog2', () => q('dialog[open] form.annotate'), 5000);
              if (bd) {
                await typeLabel('zz');
                q('dialog[open] button.ok').click(); await sleep2(500);
                res.an_refused = ((q('dialog[open] form.annotate [role=alert]') || {}).textContent || '');
                res.an_still_open = !!q('dialog[open] form.annotate');
                q('dialog[open] button.cancel').click();
                await until('an_closed2', () => !q('dialog[open]'), 5000);
              }
              res.an_after_refusal = labelled();
              key('z', { ctrlKey: true }); await sleep2(400);
              res.an_undone = labelled() === '' && /No changes/.test(stat());
              // the keyboard: w and e set the region, a opens the dialog on it, Cancel leaves it so that a opens it again
              await goTo(400); key('w'); await goTo(900); key('e'); await sleep2(200);
              key('a');
              const kd = await until('an_key_dialog', () => q('dialog[open] form.annotate'), 5000);
              if (kd) {
                res.an_key_times = [parseFloat(q('dialog[open] input.begin').value), parseFloat(q('dialog[open] input.end').value)];
                q('dialog[open] button.cancel').click();
                await until('an_key_closed', () => !q('dialog[open]'), 5000);
                key('a');
                res.an_key_again = !!(await until('an_key_dialog2', () => q('dialog[open] form.annotate'), 5000));
                if (q('dialog[open] button.cancel')) q('dialog[open] button.cancel').click();
                await until('an_key_closed2', () => !q('dialog[open]'), 5000);
              }
              res.an_key_opened = !!kd;
            }
          }
        }
        // cut it twice and name the parts, add a landmark
        await goTo(1000); key('Insert'); await typeIn('il');
        await goTo(2500); key('Insert'); await typeIn('gatto');
        res.na_three_intervals = document.querySelectorAll('.tier[data-tier=words] button.interval').length === 3;
        q('.pointlane[data-tier=LM] .name').click(); await sleep2(300);
        res.na_lm_status = stat();
        await goTo(1500); key('Insert'); await sleep2(500); res.na_lm_after = stat() + ' | ' + ((q('.toolbar .note') || {}).textContent || '') + ' | cursor ' + cur();
        await typeIn('V');
        res.na_unsaved = /\d+ unsaved edit/.test(stat());
        // undone step by step to the empty annotation and redone
        for (let i = 0; i < 3; i++) { key('z', { ctrlKey: true }); await sleep2(300); }
        // the lane being edited is LM now, so the one empty stretch of words is not drawn: nothing is, and nothing is unsaved
        res.na_undone = document.querySelectorAll('.tier[data-tier=words] button.interval').length === 0 && /No changes/.test(stat());
        for (let i = 0; i < 3; i++) { key('z', { ctrlKey: true, shiftKey: true }); await sleep2(300); }
        res.na_redone = Array.from(document.querySelectorAll('.tier[data-tier=words] button.interval')).map(b => b.textContent.trim()).join('|') === 'il|gatto' && /3 unsaved edits/.test(stat());
        key('s', { ctrlKey: true });
        await until('na_saved', () => /Saved/.test(((q('.toolbar .note') || {}).textContent) || '') && !/unsaved/.test(stat()), 10000);
        res.na_save_note = (q('.toolbar .note') || {}).textContent || '';
        // a second annotation of the same recording, from another schema, beside the first
        q('header button.new').click();
        await until('na_second_form', () => !!q('form.new-annotation'), 5000);
        res.na_second_title = (q('form.new-annotation h2') || {}).textContent;
        const s2 = q('form.new-annotation select');
        s2.value = String(Array.from(s2.options).findIndex(o => o.textContent.trim() === 'TIMIT'));
        s2.dispatchEvent(new Event('change', { bubbles: true })); await sleep2(300);
        q('form.new-annotation button[type=submit]').click();
        await until('na_second_made', () => !!q('.tier[data-tier=phones]'), 10000);
        await sleep2(600);
        // The lane commands (design 13 §7), on the TIMIT annotation just made: add a landmark lane before phones, move it down, rename
        // it, delete the overflow lane; each saved at once. With an edit unsaved the commands are dimmed and say so.
        {
          const menuOf = async (name) => {
            const host = q('.tier[data-tier="' + name + '"]') || q('.pointlane[data-tier="' + name + '"]');
            host.querySelector('button.lane-menu').click();
            await until('lane_menu', () => !!q('[role=menu]'), 3000);
            await sleep2(100);
          };
          const names = async () => { const j = await (await fetch('/api/tiers/zzbare')).json(); const st = j.sets.find(x => x.source === 'zzbare.timit.annot.json'); return [...st.tiers, ...st.point_tiers].sort((a, b) => a.item - b.item).map(t => t.name).join(','); };
          await menuOf('phones');
          res.lc_menu_items = Array.from(document.querySelectorAll('[role=menuitem]')).map(b => b.textContent.trim()).join('|');
          res.lc_menu_up_on = q('[data-command=up]').disabled === false;
          q('[data-command=add]').click();
          await until('lane_dialog', () => !!q('dialog[open] input[type=text]'), 3000);
          res.lc_dialog_title = (q('dialog[open] h2') || {}).textContent;
          res.dialog_looks.push(window.__lookOf(q('dialog[open] h2'))); res.dialog_corners.push(window.__cornerOf(q('dialog[open] h2')));
          const nm = q('dialog[open] input[type=text]'); nm.value = 'notes'; nm.dispatchEvent(new Event('input', { bubbles: true }));
          q('dialog[open] input[value=point]').click();
          const pl = q('dialog[open] select'); pl.value = 'phones'; pl.dispatchEvent(new Event('change', { bubbles: true })); await sleep2(200);
          q('dialog[open] button[type=submit]').click();
          await until('lane_added', () => !!q('.pointlane[data-tier=notes]') && !q('dialog[open]'), 8000);
          await sleep2(500);
          res.lc_added = await names();
          res.lc_added_editing = (isEditing() && /Lane\s+notes/.test(stat()));
          await menuOf('notes');
          q('[data-command=down]').click();
          for (let i = 0; i < 50 && (await names()) !== 'text,words,words 2,phones,notes'; i++) await sleep2(200);
          await sleep2(500);
          res.lc_moved = await names();
          await menuOf('notes');
          q('[data-command=properties]').click();
          await until('lane_props', () => !!q('dialog[open] input[type=text]'), 3000);
          res.lc_props_title = (q('dialog[open] h2') || {}).textContent;
          res.lc_props_kind_fixed = q('dialog[open] fieldset.kinds').disabled === true;
          const rn = q('dialog[open] input[type=text]'); rn.value = 'comments'; rn.dispatchEvent(new Event('input', { bubbles: true })); await sleep2(150);
          q('dialog[open] button[type=submit]').click();
          // a rename is asked about first, and says it may break existing annotations; Cancel keeps the name and the dialog
          await until('rename_ask', () => !!q('dialog[open] [data-choice=rename]'), 3000);
          res.lc_rename_title = (q('dialog[open] [data-choice=rename]').closest('dialog').querySelector('h2') || {}).textContent;
          res.lc_rename_warns = /may break them/.test((q('dialog[open] [data-choice=rename]').closest('dialog').textContent) || '');
          q('dialog[open] [data-choice=rename]').closest('dialog').querySelector('[data-choice=cancel]').click();
          await sleep2(300);
          res.lc_rename_cancel_kept = !!q('.pointlane[data-tier=notes]') && !q('.pointlane[data-tier=comments]');
          q('dialog[open] button[type=submit]').click();
          await until('rename_ask2', () => !!q('dialog[open] [data-choice=rename]'), 3000);
          q('dialog[open] [data-choice=rename]').click();
          await until('lane_renamed', () => !!q('.pointlane[data-tier=comments]') && !q('dialog[open]'), 8000);
          await sleep2(500);
          res.lc_renamed = await names();
          await menuOf('words 2');
          q('[data-command=delete]').click();
          await until('lane_delete_q', () => !!q('dialog[open]'), 3000);
          res.lc_delete_title = (q('dialog[open] h2') || {}).textContent;
          res.lc_delete_cancel_focused = document.activeElement === q('dialog[open] [data-choice=cancel]');
          q('dialog[open] [data-choice=delete]').click();
          await until('lane_deleted', () => !q('.tier[data-tier="words 2"]') && !q('dialog[open]'), 8000);
          await sleep2(500);
          res.lc_deleted = await names();
          // Properties also holds the lane's nesting, written to the schema's file: the shipped schema is copied to the user's folder at
          // the first change, the comments are kept, the annotation's rules follow at once; and an edit made on a file that has changed since is refused.
          await menuOf('text');
          q('[data-command=properties]').click();
          await until('lane_props2', () => !!q('dialog[open] fieldset.nesting'), 3000);
          res.lc_nesting_shown = /Nesting, in TIMIT/.test((q('dialog[open] fieldset.nesting legend') || {}).textContent || '') && /own copy of this schema/.test((q('dialog[open] fieldset.nesting .hint') || {}).textContent || '');
          const par = q('dialog[open] fieldset.nesting select'); par.value = 'words'; par.dispatchEvent(new Event('change', { bubbles: true })); await sleep2(200);
          q('dialog[open] button[type=submit]').click();
          await until('nesting_done', () => !q('dialog[open]') && /Made your copy of TIMIT/.test(((q('.toolbar .note') || {}).textContent) || ''), 10000);
          res.lc_nesting_note = (q('.toolbar .note') || {}).textContent || '';
          const sj = await (await fetch('/api/annotation-schemas')).json();
          const tm = sj.schemas.find(x => x.short_name === 'timit');
          res.lc_schema_user = !!tm && tm.source === 'user' && tm.revision === 2 && tm.nests.some(n => n.parent === 'words' && n.child === 'text');
          const tj = await (await fetch('/api/tiers/zzbare')).json();
          const tset = tj.sets.find(x => x.source === 'zzbare.timit.annot.json');
          res.lc_rules_follow = !!tset && !!tset.rules && tset.rules.nests.some(n => n.parent === 'words' && n.child === 'text');
          const stale = await fetch('/api/annotation-schemas/timit/edit', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ op: 'set_parent', lane: 'phones', parent: 'words', base_hash: 'not-the-hash' }) });
          res.lc_stale_hash = stale.status;
          // The schema file opens in the person's editor (MXKLAB_EDITOR, a script that, three seconds later, changes the file as a person
          // would); the page says it opened, and then, having read the file again by itself, that it was changed, with its new revision.
          await menuOf('text');
          q('[data-command=properties]').click();
          await until('lane_props3', () => !!q('dialog[open] [data-open-schema]'), 3000);
          q('dialog[open] [data-open-schema]').click();
          await until('editor_opened', () => /Opened .*timit\.yaml/.test(((q('.toolbar .note') || {}).textContent) || ''), 10000);
          res.ed_opened_note = (q('.toolbar .note') || {}).textContent || '';
          q('dialog[open] button.cancel').click();
          await until('dialog_closed', () => !q('dialog[open]'), 3000);
          await until('schema_watched', () => /was changed in its file \(revision 3\)/.test(((q('.toolbar .note') || {}).textContent) || ''), 20000);
          res.ed_watch_note = (q('.toolbar .note') || {}).textContent || '';
          const sj2 = await (await fetch('/api/annotation-schemas')).json();
          res.ed_schema_rev = (sj2.schemas.find(x => x.short_name === 'timit') || {}).revision;
          // A lane of one's own can be added to the schema as well (asked first, a box), and a rename can follow into the schema's file;
          // then the annotation is put back as it was (the lane deleted), and the schema keeps what it was given.
          await menuOf('phones');
          q('[data-command=add]').click();
          await until('own_dialog', () => !!q('dialog[open] input[type=text]'), 3000);
          const on = q('dialog[open] input[type=text]'); on.value = 'tones'; on.dispatchEvent(new Event('input', { bubbles: true })); await sleep2(200);
          res.sc_offer_add = /add it to the schema TIMIT/.test((q('dialog[open] .schema-offer') || {}).textContent || '');
          q('dialog[open] input[data-in-schema]').click(); await sleep2(150);
          q('dialog[open] button[type=submit]').click();
          await until('own_added', () => !q('dialog[open]') && /Wrote the lane tones to/.test(((q('.toolbar .note') || {}).textContent) || ''), 10000);
          res.sc_add_note = (q('.toolbar .note') || {}).textContent || '';
          const sj3 = await (await fetch('/api/annotation-schemas')).json();
          const t3 = sj3.schemas.find(x => x.short_name === 'timit');
          res.sc_added_lanes = t3.lanes.map(l => l.name).join(',');
          res.sc_added_rev = t3.revision;
          await menuOf('tones');
          q('[data-command=properties]').click();
          await until('own_props', () => !!q('dialog[open] fieldset.nesting'), 3000);
          const rn2 = q('dialog[open] input[type=text]'); rn2.value = 'tonal'; rn2.dispatchEvent(new Event('input', { bubbles: true })); await sleep2(200);
          res.sc_offer_rename = /rename .+ in the schema TIMIT/.test((q('dialog[open] .schema-offer') || {}).textContent || '');
          q('dialog[open] input[data-in-schema]').click(); await sleep2(150);
          q('dialog[open] button[type=submit]').click();
          await until('rename_ask3', () => !!q('dialog[open] [data-choice=rename]'), 3000);
          res.sc_rename_ask = /renamed in the schema TIMIT too/.test(q('dialog[open] [data-choice=rename]').closest('dialog').textContent || '');
          q('dialog[open] [data-choice=rename]').click();
          await until('own_renamed', () => !q('dialog[open]') && /Wrote tonal in place of tones to/.test(((q('.toolbar .note') || {}).textContent) || ''), 10000);
          res.sc_rename_note = (q('.toolbar .note') || {}).textContent || '';
          const sj4 = await (await fetch('/api/annotation-schemas')).json();
          const t4 = sj4.schemas.find(x => x.short_name === 'timit');
          res.sc_renamed_lanes = t4.lanes.map(l => l.name).join(',');
          res.sc_renamed_rev = t4.revision;
          await menuOf('tonal');
          q('[data-command=delete]').click();
          await until('own_delete_q', () => !!q('dialog[open]'), 3000);
          res.sc_delete_warns = /may break them/.test((q('dialog[open]') || {}).textContent || '');
          q('dialog[open] [data-choice=delete]').click();
          await until('own_deleted', () => !q('.tier[data-tier=tonal]') && !q('.pointlane[data-tier=tonal]') && !q('dialog[open]'), 8000);
          await sleep2(500);
          res.sc_annotation_after = await names();
          // with an edit unsaved the commands are dimmed, with the reason, and Undo gives them back
          q('.pointlane[data-tier=comments] .name').click(); await sleep2(300);
          await goTo(1000); key('Insert'); await typeIn('x');
          await menuOf('comments');
          res.lc_blocked = Array.from(document.querySelectorAll('[role=menuitem]')).every(b => b.disabled && /Save or undo your edits/.test(b.title));
          document.querySelector('[role=menu] button:not(:disabled), [role=menu]').dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
          await sleep2(200);
          key('z', { ctrlKey: true }); await sleep2(300);
          res.lc_unblocked = /No changes/.test(stat());
        }
        const lv = q('.hint select');
        res.na_levels = lv ? Array.from(lv.options).map(o => o.textContent.trim()).join(',') : null;
        if (lv) { lv.value = '0'; lv.dispatchEvent(new Event('change', { bubbles: true })); await sleep2(500); }
        res.na_first_still = Array.from(document.querySelectorAll('.tier[data-tier=words] button.interval')).map(b => b.textContent.trim()).filter(Boolean).join('|');
        await pickRec(back);
        await until('na_back', () => sel.value === back && document.querySelectorAll('.tier .interval').length > 0, 10000);
        await sleep2(600);
      }
    }
    // Editing: a label selected, then F2, opens a field over it with the label in it; Enter keeps the new text and
    // marks the label as unsaved; Ctrl+S saves the annotation at once (a new revision of its document), asking nothing.
    const rec = recSel();
    const firstRec = rec.value;
    res.first_rec = firstRec;
    const sleep = (ms) => new Promise(r => setTimeout(r, ms));
    const ivs = () => Array.from(document.querySelectorAll('.tier[data-tier=ipa] .interval'));
    const idsOf = async (src) => { const j = await (await fetch('/api/tiers/' + firstRec)).json(); const st = j.sets.find(x => x.source === src) || { tiers: [], point_tiers: [] }; return [...st.tiers.flatMap(t => [t.id, ...t.intervals.map(i => i.id)]), ...st.point_tiers.flatMap(t => [t.id, ...t.points.map(p => p.id)])].join(','); };
    const idsBefore = await idsOf(firstRec + '.textgrid.annot.json');
    let tgt = ivs().find(b => b.textContent.trim() === 'tʰɪŋ');
    tgt.click();
    await sleep(500);
    // View mode first: no handles, and F2 changes nothing but says why. Then Edit mode: one lane marked.
    const modeBtn = () => document.querySelector('.toolbar button.mode[data-mode=edit]');
    const lane = (n) => document.querySelector('.tier[data-tier=' + n + ']');
    res.view_default = modeBtn().getAttribute('aria-pressed') === 'false' && document.querySelector('.toolbar button.mode[data-mode=view]').getAttribute('aria-pressed') === 'true' && document.querySelectorAll('.tier .boundary').length === 0;
    // Save is not there in View mode while nothing is unsaved, and the bar says it is read-only.
    res.save_absent_view = !document.querySelector('.toolbar button.save') && /Click Edit/.test((document.querySelector('.toolbar .hint') || {}).textContent || '');
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'F2', bubbles: true, cancelable: true }));
    await sleep(300);
    res.view_f2 = !dlgLabel() && /Click Edit to change a label/.test((document.querySelector('.toolbar .note') || {}).textContent || '');
    const ensureEdit = async () => { if (!isEditing()) { toggleMode(); await sleep(300); } };
    await ensureEdit();
    res.edit_lane_marked = lane('ipa').classList.contains('editing') && !lane('xsampa').classList.contains('editing') && (isEditing() && /Lane\s+ipa/.test((document.querySelector('.toolbar .status') || {}).textContent || '')) && lane('ipa').querySelectorAll('.boundary').length > 0 && lane('xsampa').querySelectorAll('.boundary').length === 0;
    // The whole side column of another lane chooses it (not only its small name): click its readout, then come back.
    lane('xsampa').querySelector('.name .tier-value').click();
    await sleep(300);
    res.column_chooses = lane('xsampa').classList.contains('editing') && !lane('ipa').classList.contains('editing') && (isEditing() && /Lane\s+xsampa/.test((document.querySelector('.toolbar .status') || {}).textContent || ''));
    lane('ipa').querySelector('.name').click();
    await sleep(300);
    res.column_back = lane('ipa').classList.contains('editing') && !lane('xsampa').classList.contains('editing');
    res.contain_outside = Number((((document.querySelector('.toolbar button.checksbtn') || {}).dataset) || {}).outside || 0);
    // The chip opens a list of the items outside their parent lane, and choosing one goes to it: the popup closes and the
    // cursor is at that item's start. (Then the label the next checks work on is selected again.)
    {
      document.querySelector('.toolbar button.checksbtn').click();
      await sleep(300);
      const rows = Array.from(document.querySelectorAll('.toolbar [role=dialog] button.row'));
      res.outside_rows = rows.length;
      const want = rows.length ? parseInt(rows[0].querySelector('.at').textContent) : -1;
      if (rows.length) rows[0].click();
      await sleep(500);
      const at = parseInt((((document.querySelector('.timelane .value') || {}).textContent || '').match(/\d+/) || [])[0]);
      res.outside_goto = !document.querySelector('.toolbar [role=dialog]') && Math.abs(at - want) <= 1;
      ivs().find(b => b.textContent.trim() === 'tʰɪŋ').click();
      await sleep(500);
    }
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'F2', bubbles: true, cancelable: true }));
    await sleep(400);
    const fld = dlgLabel();
    res.edit_field_label = fld ? fld.value : null;
    res.edit_field_focused = !!fld && document.activeElement === fld;
    if (fld) await dlgOk('tʰɪŋɡ');
    await sleep(500);
    tgt = ivs().find(b => b.textContent.trim() === 'tʰɪŋɡ');
    res.edit_label_shown = !!tgt;
    res.edit_field_gone = !dlgLabel();
    if (tgt) {
      const probe = document.createElement('span'); document.body.appendChild(probe);
      probe.style.color = getComputedStyle(document.documentElement).getPropertyValue('--edited').trim();
      const want = getComputedStyle(probe).color; probe.remove();
      res.edit_marked = tgt.classList.contains('edited') && getComputedStyle(tgt).boxShadow.includes(want);
    }
    res.edit_status = (document.querySelector('.toolbar .status') || {}).textContent || '';
    res.save_present_dirty = /^Save Ctrl S$/.test(((document.querySelector('.toolbar button.save') || {}).textContent || '').replace(/\s+/g, ' ').trim());
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true }));
    await until('saved', () => /Saved/.test(((document.querySelector('.toolbar .note') || {}).textContent) || ''), 8000);
    await sleep(600);
    res.save_asked = !!document.querySelector('dialog[open]');
    res.ids_kept = idsBefore.length > 100 && idsBefore === await idsOf(firstRec + '.textgrid.annot.json');
    res.save_note = ((document.querySelector('.toolbar .note') || {}).textContent) || '';
    res.save_unsaved_left = /unsaved/.test((document.querySelector('.toolbar .status') || {}).textContent || '');
    const lvl = document.querySelector('.hint select'); res.save_level = lvl ? lvl.options[lvl.selectedIndex].textContent.trim() : null;
    res.save_label_after = ivs().some(b => b.textContent.trim() === 'tʰɪŋɡ' && !b.classList.contains('edited'));
    // A second edit is saved the same way, as the next revision, with no question, and Ctrl+Z takes an edit back.
    const retype = async (from, to) => {
      await ensureEdit();
      const b = ivs().find(x => x.textContent.trim() === from);
      b.click(); await sleep(400);
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'F2', bubbles: true, cancelable: true }));
      await sleep(300);
      await dlgOk(to);
    };
    await retype('ɛ', 'ɛː');
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true }));
    await until('saved2', () => /Saved/.test(((document.querySelector('.toolbar .note') || {}).textContent) || ''), 8000);
    await sleep(500);
    res.save2_asked = !!document.querySelector('dialog[open]');
    res.save2_note = ((document.querySelector('.toolbar .note') || {}).textContent) || '';
    await retype('b̥ɐ̃ʲ', 'b̥ɐ̃ʲX');
    res.undo_before = ivs().some(x => x.textContent.trim() === 'b̥ɐ̃ʲX' && x.classList.contains('edited'));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', ctrlKey: true, bubbles: true, cancelable: true }));
    await sleep(400);
    res.undo_after = ivs().some(x => x.textContent.trim() === 'b̥ɐ̃ʲ') && !ivs().some(x => x.textContent.trim() === 'b̥ɐ̃ʲX') && !document.querySelector('.tier .interval.edited');
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', ctrlKey: true, shiftKey: true, bubbles: true, cancelable: true }));
    await sleep(400);
    res.redo_after = ivs().some(x => x.textContent.trim() === 'b̥ɐ̃ʲX' && x.classList.contains('edited'));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', ctrlKey: true, bubbles: true, cancelable: true }));
    await sleep(300);
    // A second recording, for two files with unsaved edits: both are saved, one after the other, and a copy
    // that would write over an earlier copy asks first. Choosing it with nothing unsaved asks nothing.
    const secondRec = Array.from(rec.options).map(o => o.value).find(v => v !== firstRec);
    await pickRec(secondRec);
    await until('tone2_loaded', () => ivs().length > 0 && rec.value === secondRec, 10000);
    await sleep(800);
    res.switch_asked = !!document.querySelector('dialog[open]');
    await retype('ɛ', 'ɛ#');
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true }));
    await until('tone2_saved', () => new RegExp('Saved ' + secondRec + '\\.textgrid\\.annot\\.json').test(((document.querySelector('.toolbar .note') || {}).textContent) || ''), 8000);
    await sleep(600);
    const lvl2 = document.querySelector('.hint select');
    const pick = async (i) => { lvl2.value = String(i); lvl2.dispatchEvent(new Event('change', { bubbles: true })); await sleep(500); };
    await pick(0);
    await retype('ɛ', 'ɛ!');
    await pick(1);
    await retype('b̥ɐ̃ʲ', 'b̥ɐ̃ʲY');
    res.multi_status = (document.querySelector('.toolbar .status') || {}).textContent || '';
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true }));
    await until('multi_saved', () => !/unsaved/.test(((document.querySelector('.toolbar .status') || {}).textContent) || '') && /Saved/.test(((document.querySelector('.toolbar .status') || {}).textContent) || ''), 10000);
    await sleep(600);
    res.multi_left = /unsaved/.test((document.querySelector('.toolbar .status') || {}).textContent || '');
    const served = await (await fetch('/api/tiers/' + secondRec)).json();
    const texts = (src) => ((served.sets.find(x => x.source === src) || { tiers: [] }).tiers.find(t => t.name === 'ipa') || { intervals: [] }).intervals.map(i => i.text);
    res.multi_asked = !!document.querySelector('dialog[open]');
    res.multi_main_texts = texts(secondRec + '.textgrid.annot.json');
    res.multi_other_texts = texts(secondRec + '.B.annot.json');
    // Someone else changes the annotation while the page holds an edit (another program, a hand edit): the save is
    // refused, the dialog says so with Cancel as the answer, the edit is kept; reloading takes the other change and
    // drops the page's.
    {
      const stat2 = () => (document.querySelector('.toolbar .status') || {}).textContent || '';
      await retype('ɛ#', 'ɛ#c');
      const cur = await (await fetch('/api/tiers/' + secondRec)).json();
      const cs = cur.sets.find(x => x.source === secondRec + '.textgrid.annot.json');
      const ct = cs.tiers.find(t => t.name === 'ipa');
      const other = { source: cs.source, base_revision: cs.revision, tiers: [{ item: ct.item, intervals: ct.intervals.map((iv, i) => ({ id: iv.id, start_sample: Math.round(iv.t0_s * 16000), end_sample: Math.round(iv.t1_s * 16000), label: iv.text === 'ɛ#' ? 'ɛ-other' : iv.text })) }] };
      res.conflict_other_saved = (await fetch('/api/tiers/' + secondRec, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(other) })).status === 200;
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true }));
      await until('conflict_dialog', () => !!document.querySelector('dialog[open]'), 8000);
      const cdlg = document.querySelector('dialog[open]');
      res.conflict_title = (cdlg.querySelector('h2') || {}).textContent;
      res.conflict_choices = Array.from(cdlg.querySelectorAll('[data-choice]')).map(b => b.getAttribute('data-choice')).join(',');
      res.conflict_cancel_focused = document.activeElement === cdlg.querySelector('[data-choice=cancel]');
      cdlg.querySelector('[data-choice=cancel]').click();
      await sleep(400);
      res.conflict_kept = /1 unsaved edit/.test(stat2()) && ivs().some(b => b.textContent.trim() === 'ɛ#c') && /Not saved/.test(((document.querySelector('.toolbar .note') || {}).textContent) || '');
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true }));
      await until('conflict_dialog2', () => !!document.querySelector('dialog[open]'), 8000);
      document.querySelector('dialog[open] [data-choice=reload]').click();
      await until('conflict_reloaded', () => !/unsaved/.test(stat2()) && ivs().some(b => b.textContent.trim() === 'ɛ-other'), 8000);
      res.conflict_reloaded = !ivs().some(b => b.textContent.trim() === 'ɛ#c') && /Reloaded/.test(((document.querySelector('.toolbar .note') || {}).textContent) || '');
      // back to the label the later checks expect, saved on top of what was reloaded
      await retype('ɛ-other', 'ɛ#');
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true }));
      await until('conflict_restored', () => /Saved/.test(((document.querySelector('.toolbar .note') || {}).textContent) || '') && !/unsaved/.test(stat2()), 8000);
    }
    // Two annotations with edits, and the SECOND is changed by someone else while the first is saved: the first save
    // refreshes what the page knows of the recording, but the second keeps the revision its edits were made on, so its
    // save is a conflict and not an overwrite of the other change.
    {
      const stat3 = () => (document.querySelector('.toolbar .status') || {}).textContent || '';
      await pick(0);
      await retype('ɛ!', 'ɛ!1');
      await pick(1);
      await retype('b̥ɐ̃ʲY', 'b̥ɐ̃ʲZ');
      const cur2 = await (await fetch('/api/tiers/' + secondRec)).json();
      const cs2 = cur2.sets.find(x => x.source === secondRec + '.textgrid.annot.json');
      const ct2 = cs2.tiers.find(t => t.name === 'ipa');
      const ext = { source: cs2.source, base_revision: cs2.revision, tiers: [{ item: ct2.item, intervals: ct2.intervals.map(iv => ({ id: iv.id, start_sample: Math.round(iv.t0_s * 16000), end_sample: Math.round(iv.t1_s * 16000), label: iv.text === 'kʷa˥˩' ? 'kʷa-ext' : iv.text })) }] };
      await fetch('/api/tiers/' + secondRec, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(ext) });
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true }));
      await until('stale_dialog', () => !!document.querySelector('dialog[open]'), 10000);
      res.stale_title = (document.querySelector('dialog[open] h2') || {}).textContent;
      document.querySelector('dialog[open] [data-choice=cancel]').click();
      await sleep(400);
      const after2 = await (await fetch('/api/tiers/' + secondRec)).json();
      const main2 = after2.sets.find(x => x.source === secondRec + '.textgrid.annot.json').tiers.find(t => t.name === 'ipa').intervals.map(i => i.text);
      const other2 = after2.sets.find(x => x.source === secondRec + '.B.annot.json').tiers.find(t => t.name === 'ipa').intervals.map(i => i.text);
      res.stale_not_overwritten = main2.includes('kʷa-ext') && main2.includes('b̥ɐ̃ʲY') && !main2.includes('b̥ɐ̃ʲZ') && other2.includes('ɛ!1');
      res.stale_edit_kept = /1 unsaved edit/.test(stat3());
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true }));
      await until('stale_dialog2', () => !!document.querySelector('dialog[open]'), 8000);
      document.querySelector('dialog[open] [data-choice=reload]').click();
      await until('stale_reloaded', () => !/unsaved/.test(stat3()), 8000);
    }
    // Moving a boundary: dragging a handle shows the time and changes nothing until it is let go; one lane only;
    // Ctrl+Z puts it back; an arrow key moves a focused handle by a millisecond; the save writes both sides of
    // the boundary to the same time, and the other lane's boundary at that instant stays where it was.
    const ipa = () => document.querySelector('.tier[data-tier=ipa]');
    const hs = () => Array.from(ipa().querySelectorAll('.boundary'));
    const fire = (el, type, x) => { el.dispatchEvent(new PointerEvent(type, { bubbles: true, cancelable: true, clientX: x, button: 0, pointerId: 7 })); };
    const f2 = async () => {
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'F2', bubbles: true, cancelable: true }));
      await sleep(300);
      const open = !!dlgLabel();
      await dlgCancel();
      return open;
    };
    // the third label selected: its start is boundary 2, which is moved below
    Array.from(ipa().querySelectorAll('.interval')).find(b => b.textContent.trim() === 'tʰɪŋ').click();
    await sleep(500);
    const h2 = hs()[1];
    const hr = h2.getBoundingClientRect(), x0 = hr.left + hr.width / 2;
    res.drag_handles = hs().length;
    fire(h2, 'pointerdown', x0); fire(h2, 'pointermove', x0 + 40);
    await sleep(300);
    res.drag_tip = ((h2.querySelector('.drag-time') || {}).textContent) || null;
    // the twin lane's boundary at that instant follows the drag, marked, at the same place; a lane 50 ms off does not
    const xsB = lane('xsampa').querySelector('.boundary.linked');
    res.drag_linked_preview = !!xsB && lane('xsampa').querySelectorAll('.boundary').length === 1 && Math.abs(xsB.getBoundingClientRect().left - h2.getBoundingClientRect().left) < 1.5;
    res.drag_loose_preview = lane('loose').querySelectorAll('.boundary').length > 0;
    // The purple cursor goes with the boundary held (so the spectrum and formants are those at it), and the white mark is the interval's other edge.
    const mid = (el) => { const r = el.getBoundingClientRect(); return r.left + r.width / 2; };
    const cur = () => document.querySelector('.timelane .cursor'), wend = () => document.querySelector('.timelane .end-cursor');
    res.follow_cursor_start = !!cur() && Math.abs(cur().getBoundingClientRect().left - mid(h2)) < 2.5;
    res.follow_white_end = !!wend() && Math.abs(wend().getBoundingClientRect().left - mid(hs()[2])) < 2.5;
    res.drag_before_release = /unsaved/.test((document.querySelector('.toolbar .status') || {}).textContent || '');
    fire(h2, 'pointerup', x0 + 40);
    await sleep(500);
    res.follow_cursor_kept = !!cur() && Math.abs(cur().getBoundingClientRect().left - mid(hs()[1])) < 2.5 && !!wend() && Math.abs(wend().getBoundingClientRect().left - mid(hs()[2])) < 2.5;
    res.drag_status = (document.querySelector('.toolbar .status') || {}).textContent || '';
    res.drag_marked = hs()[1].classList.contains('moved');
    res.drag_linked_marked = !!lane('xsampa').querySelector('.boundary.moved') && lane('loose').querySelectorAll('.boundary').length === 0;
    // the selection stayed on its interval: F2 still finds it, and its end is still marked
    res.follow_f2 = await f2();
    res.follow_end_marked = document.querySelectorAll('.end-cursor').length > 0;
    // the dialog that changes a label is modal: while it is open nothing else on the page can be pressed, so no boundary of any lane moves
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'F2', bubbles: true, cancelable: true }));
    await sleep(300);
    res.lock_other_lane = !!dlgLabel() && dlgLabel().closest('dialog').matches(':modal');
    await dlgCancel();
    await sleep(300);
    res.lock_unchanged = /2 unsaved edits/.test((document.querySelector('.toolbar .status') || {}).textContent || '');
    // The end boundary of the selected interval: the cursor goes with it, the white mark is the start; dropped with Escape, both are back.
    {
      const startX = mid(hs()[1]), endH = hs()[2], endX = mid(endH);
      fire(endH, 'pointerdown', endX); fire(endH, 'pointermove', endX + 30);
      await sleep(300);
      res.follow_end_cursor = !!cur() && Math.abs(cur().getBoundingClientRect().left - mid(endH)) < 2.5 && mid(endH) > endX + 20;
      res.follow_end_white = !!wend() && Math.abs(wend().getBoundingClientRect().left - startX) < 2.5;
      endH.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
      await sleep(400);
      res.follow_dropped = !!cur() && Math.abs(cur().getBoundingClientRect().left - startX) < 2.5 && !!wend() && Math.abs(wend().getBoundingClientRect().left - endX) < 2.5;
    }
    // Ctrl held: the boundary goes alone, the twin lane's stays (no linked preview, nothing more marked there); one undo
    const firedC = (el, type, x) => { el.dispatchEvent(new PointerEvent(type, { bubbles: true, cancelable: true, clientX: x, button: 0, pointerId: 8, ctrlKey: true })); };
    const xsMovedBefore = lane('xsampa').querySelector('.boundary.moved') ? lane('xsampa').querySelector('.boundary.moved').getBoundingClientRect().left : null;
    const h2c = hs()[1], rc = h2c.getBoundingClientRect(), xc = rc.left + rc.width / 2;
    firedC(h2c, 'pointerdown', xc); firedC(h2c, 'pointermove', xc + 30);
    await sleep(300);
    res.alone_no_preview = !lane('xsampa').querySelector('.boundary.linked');
    firedC(h2c, 'pointerup', xc + 30);
    await sleep(500);
    const xsMovedAfter = lane('xsampa').querySelector('.boundary.moved') ? lane('xsampa').querySelector('.boundary.moved').getBoundingClientRect().left : null;
    res.alone_twin_stayed = xsMovedBefore !== null && Math.abs(xsMovedAfter - xsMovedBefore) < 1.5 && Math.abs(hs()[1].getBoundingClientRect().left - rc.left) > 20;
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', ctrlKey: true, bubbles: true, cancelable: true }));
    await sleep(400);
    // one undo took back only the lone move: the linked move before it is still there, at its own place
    res.alone_one_undo = hs()[1].classList.contains('moved') && Math.abs(hs()[1].getBoundingClientRect().left - rc.left) < 1.5 && /2 unsaved edits/.test((document.querySelector('.toolbar .status') || {}).textContent || '');
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', ctrlKey: true, bubbles: true, cancelable: true }));
    await sleep(400);
    res.drag_undone = !hs()[1].classList.contains('moved') && !/unsaved/.test((document.querySelector('.toolbar .status') || {}).textContent || '');
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', ctrlKey: true, shiftKey: true, bubbles: true, cancelable: true }));
    await sleep(400);
    res.drag_redone = hs()[1].classList.contains('moved');
    let moved = hs()[1];
    moved.focus();
    let arrowed = new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true });
    moved.dispatchEvent(arrowed);
    await sleep(400);
    res.nudge_prevented = arrowed.defaultPrevented;
    res.nudge_ms = parseFloat(hs()[1].getAttribute('aria-valuetext'));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true }));
    await until('drag_saved', () => /Saved/.test(((document.querySelector('.toolbar .note') || {}).textContent) || '') && !/unsaved/.test((document.querySelector('.toolbar .status') || {}).textContent || ''), 8000);
    await sleep(600);
    const after = await (await fetch('/api/tiers/' + secondRec)).json();
    const lane2 = (name) => (after.sets.find(x => x.source === secondRec + '.textgrid.annot.json') || { tiers: [] }).tiers.find(t => t.name === name) || { intervals: [] };
    const iv = lane2('ipa').intervals, xs = lane2('xsampa').intervals;
    res.moved_end = iv[1] ? iv[1].t1_s : null; res.moved_start = iv[2] ? iv[2].t0_s : null;
    res.other_lane_end = xs[1] ? xs[1].t1_s : null;
    const lo = lane2('loose').intervals;
    res.loose_end = lo[1] ? lo[1].t1_s : null;
    // Landmarks: clicking a tick in Edit mode makes its lane the edited one and gives the selected landmark a
    // handle; dragged past the end of the phone that holds it (a schema rule), it stops at the end; F2 retypes
    // its label; saved, the file has the one landmark changed and the others as they were.
    {
      const spp = sppOf();
      const anchor = ipa().querySelector('.interval[data-id$=":1:4"]').getBoundingClientRect();
      const xAt = (t) => anchor.left + (t - 1.5) * 16000 / spp;
      const lmLane = document.querySelector('.pointlane[data-tier=LM]');
      lmLane.querySelector('canvas').dispatchEvent(new MouseEvent('click', { bubbles: true, clientX: xAt(1.4) }));
      await sleep(500);
      const lh = (lmLane.querySelector('.handle.picked') || lmLane.querySelector('.handle'));
      res.lm_lane_marked = lmLane.classList.contains('editing') && !ipa().classList.contains('editing');
      res.lm_handle = !!lh && Math.abs(parseFloat(lh.getAttribute('aria-valuetext')) - 1400) < 1.5;
      if (lh) {
        const hr2 = lh.getBoundingClientRect(), hx = hr2.left + hr2.width / 2;
        fire(lh, 'pointerdown', hx); fire(lh, 'pointermove', xAt(1.6));
        await sleep(300);
        res.lm_drag_clamped = Math.abs(parseFloat(lh.getAttribute('aria-valuetext')) - 1500) < 1.5;
        res.lm_cursor_follows = !!cur() && Math.abs(cur().getBoundingClientRect().left - mid(lh)) < 2.5 && /^1500/.test(((document.querySelector('.timelane .value') || {}).textContent || '').trim());
        fire(lh, 'pointerup', xAt(1.6));
        await sleep(500);
        window.dispatchEvent(new KeyboardEvent('keydown', { key: 'F2', bubbles: true, cancelable: true }));
        await sleep(400);
        if (dlgLabel()) await dlgOk('V2');
        await sleep(500);
        res.lm_status_edits = /2 unsaved edits/.test((document.querySelector('.toolbar .status') || {}).textContent || '');
        window.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true }));
        await until('lm_saved', () => /Saved/.test(((document.querySelector('.toolbar .note') || {}).textContent) || '') && !/unsaved/.test((document.querySelector('.toolbar .status') || {}).textContent || ''), 8000);
        await sleep(600);
        const served2 = await (await fetch('/api/tiers/' + secondRec)).json();
        const lmSet = served2.sets.find(x => x.source === secondRec + '.textgrid.annot.json') || { point_tiers: [] };
        const pts = ((lmSet.point_tiers || []).find(t => t.name === 'LM') || { points: [] }).points;
        res.lm_points = pts;
        res.lm_saved = pts.length === 3 && Math.abs(pts[1].t_s - 1.5) < 0.0006 && pts[1].text === 'V2' && pts[0].t_s === 0.25 && pts[0].text === 'V' && pts[2].t_s === 2.75 && pts[2].text === 'Sc';
      }
    }
    // Autosave, opt-in in the settings file: written while the app runs, found when the window is focused. A landmark
    // moved is saved on its own a second after, to the working copy (its destination is settled); with it off again
    // the same edit stays unsaved.
    {
      const setting = async (yaml) => { await fetch('/__check/settings', { method: 'POST', body: yaml }); window.dispatchEvent(new Event('focus')); };
      const stat = () => (document.querySelector('.toolbar .status') || {}).textContent || '';
      await setting('autosave: {enabled: true, seconds: 1}\n');
      await until('autosave_on', () => /autosave on/i.test(stat()), 6000);
      res.autosave_shown = /autosave on/i.test(stat());
      const lh2 = (document.querySelector('.pointlane[data-tier=LM] .handle.picked') || document.querySelector('.pointlane[data-tier=LM] .handle')); lh2.focus();
      lh2.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true }));
      await sleep(300);
      res.autosave_edit_pending = /1 unsaved edit/.test(stat());
      await until('autosaved', () => /No changes/.test(stat()) && /Saved/.test(((document.querySelector('.toolbar .note') || {}).textContent) || ''), 10000);
      res.autosaved = /No changes/.test(stat());
      const served3 = await (await fetch('/api/tiers/' + secondRec)).json();
      const lm3 = ((served3.sets.find(x => x.source === secondRec + '.textgrid.annot.json') || { point_tiers: [] }).point_tiers || []).find(t => t.name === 'LM') || { points: [] };
      res.autosave_point = lm3.points[1] ? lm3.points[1].t_s : null;
      await setting('autosave: {enabled: false, seconds: 1}\n');
      await until('autosave_off', () => !/autosave on/i.test(stat()), 6000);
      const lh3 = (document.querySelector('.pointlane[data-tier=LM] .handle.picked') || document.querySelector('.pointlane[data-tier=LM] .handle')); lh3.focus();
      lh3.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true }));
      await sleep(2500);
      res.autosave_off_holds = /unsaved/.test(stat()) && !/No changes/.test(stat());
      // The font size in the settings file, applied to the whole page when focus next returns to the window and put
      // back when the key is left out; a size out of range is not applied, and the page says why.
      const fs = () => getComputedStyle(document.documentElement).fontSize;
      const baseSize = fs();
      await setting('ui: {font_size: 24}\n');
      await until('font_big', () => fs() === '24px', 6000);
      res.font_size_applied = fs() === '24px' && baseSize !== '24px';
      // the key left out: the page's own size is back (and so only that, not a refusal, put it there)
      await setting('autosave: {enabled: false, seconds: 1}\n');
      await until('font_back', () => fs() === baseSize, 6000);
      res.font_size_back = fs() === baseSize && !setupNotice();
      await setting('ui: {font_size: 24}\n');
      await until('font_big_again', () => fs() === '24px', 6000);
      await setting('ui: {font_size: 99}\n');
      await until('font_refused', () => setupNotice(), 6000);
      res.font_size_refused = fs() === baseSize;
      // and the file put right again clears it
      await setting('autosave: {enabled: false, seconds: 1}\n');
      await until('font_ok_again', () => !setupNotice(), 6000);
    }
    // Find in the labels: Ctrl+F opens the bar with the keyboard in its field; a whole-label search in one lane
    // steps through its matches, coming round (and saying so), and the match is selected with the cursor at its
    // start; a regular expression in the landmark lane goes to a landmark; "zoom to match" zooms and nothing is
    // edited by any of it; Escape closes the bar.
    {
      const bar = () => document.querySelector('[role=search]');
      const field = () => document.querySelector('[role=search] input.text');
      const typeIn = (text) => { field().value = text; field().dispatchEvent(new Event('input', { bubbles: true })); };
      const inLane = (name) => { const sel = document.querySelector('[role=search] select'); sel.value = name; sel.dispatchEvent(new Event('change', { bubbles: true })); };
      const toggle = (title) => Array.from(document.querySelectorAll('[role=search] button.toggle')).find(b => b.title.indexOf(title) >= 0);
      const summary = () => (document.querySelector('[role=search] .summary') || {}).textContent || '';
      const enter = (shiftKey) => { field().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', shiftKey: !!shiftKey, bubbles: true, cancelable: true })); };
      const activeIpa = () => { const a = ipa().querySelector('.interval.active'); return a ? a.getAttribute('data-id') : null; };
      const stat = () => (document.querySelector('.toolbar .status') || {}).textContent || '';
      const editsBefore = stat();
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'f', ctrlKey: true, bubbles: true, cancelable: true }));
      await until('search_open', () => !!bar(), 3000);
      await sleep(100);
      res.search_opened = !!bar() && document.activeElement === field();
      const label4 = ipa().querySelector('.interval[data-id$=":1:4"]').textContent.trim();
      inLane('ipa');
      toggle('whole').click();
      typeIn(label4);
      await sleep(150);
      res.search_count = summary();
      const seen = []; let firstSummary = '';
      for (let i = 0; i < 8; i++) {
        enter();
        await sleep(350);
        if (i === 0) firstSummary = summary();
        seen.push(activeIpa());
        if (/started again/.test(summary())) break;
      }
      res.search_seen = seen.join(',');
      res.search_position = firstSummary;
      res.search_wrapped = /started again/.test(summary());
      const hit = ipa().querySelector('.interval.active');
      const curX = document.querySelector('.timelane .cursor').getBoundingClientRect().left;
      res.search_selects = seen.some(x => x && /:1:4$/.test(x));
      res.search_cursor_at_start = !!hit && Math.abs(curX - hit.getBoundingClientRect().left) < 3;
      // A match out of view: zoomed in well past it, stepping to it brings it into view (the cursor, at its start).
      const first = ipa().querySelector('.interval[data-id$=":1:1"]').textContent.trim();
      for (let i = 0; i < 6; i++) { window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowUp', bubbles: true, cancelable: true })); await sleep(150); }
      const laneBox = ipa().querySelector('.track').getBoundingClientRect();
      typeIn(first); await sleep(150);
      enter(); await sleep(500);
      const cx = document.querySelector('.timelane .cursor').getBoundingClientRect().left;
      const hit1 = ipa().querySelector('.interval.active'); res.search_reveals = !!hit1 && cx >= laneBox.left && cx <= laneBox.right && Math.abs(cx - hit1.getBoundingClientRect().left) < 3 && /^1 of/.test(summary());
      for (let i = 0; i < 6; i++) { window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true })); await sleep(150); }
      const spp0 = sppOf();
      inLane('LM'); toggle('whole').click(); toggle('regular').click(); typeIn('.');
      await sleep(150);
      enter(); await sleep(400);
      res.search_landmark = !!(document.querySelector('.pointlane[data-tier=LM] .handle.picked') || document.querySelector('.pointlane[data-tier=LM] .handle')) && /\d+ of \d+/.test(summary());
      document.querySelector('[role=search] input[type=checkbox]').click();
      await sleep(100);
      enter(); await sleep(500);
      res.search_zoomed = sppOf() < spp0;
      document.querySelector('[role=search] input[type=checkbox]').click();
      res.search_changed_nothing = stat() === editsBefore;
      field().dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
      await sleep(150);
      res.search_closed = !bar();
    }
    // Replace, in Edit mode only and in the lane being edited: unavailable while viewing; "replace all" asks first,
    // cancel changes nothing, and confirmed it is one step to undo; matches in other lanes are left and said so;
    // "replace" goes on to the next match.
    {
      const bar = () => document.querySelector('[role=search]');
      const q = (sel) => document.querySelector(sel);
      const find = () => q('[role=search] input.text:not(.with)');
      const typeIn = (el, text) => { el.value = text; el.dispatchEvent(new Event('input', { bubbles: true })); };
      const inLane = (name) => { const sel = q('[role=search] select'); sel.value = name; sel.dispatchEvent(new Event('change', { bubbles: true })); };
      const summary = () => (q('[role=search] .summary') || {}).textContent || '';
      const stat = () => (q('.toolbar .status') || {}).textContent || '';
      const rbtn = (label) => Array.from(document.querySelectorAll('[role=search] [aria-label="Replace and delete"] button')).find(b => b.textContent === label);
      const modeBtn = () => q('.toolbar button.mode[data-mode=edit]');
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'f', ctrlKey: true, bubbles: true, cancelable: true }));
      await until('replace_bar', () => !!bar(), 3000);
      const caseBtn = Array.from(document.querySelectorAll('[role=search] button.toggle')).find(b => b.title.indexOf('case') >= 0);
      if (caseBtn.getAttribute('aria-pressed') !== 'true') caseBtn.click();
      Array.from(document.querySelectorAll('[role=search] button.toggle')).filter(b => b.getAttribute('aria-pressed') === 'true' && b !== caseBtn).forEach(b => b.click());
      res.replace_edit_mode = (isEditing() && /Lane\s+LM/.test(stat()));
      inLane('LM'); typeIn(find(), 'V'); typeIn(q('[aria-label="Text to replace with"]'), 'W');
      await sleep(150);
      res.replace_before = summary();
      const unsaved = () => ((stat().match(/(\d+) unsaved edit/) || [])[1]) || '0';
      const editsBefore = unsaved();
      rbtn('Replace all').click();
      await until('replace_dialog', () => !!q('dialog[open]'), 3000);
      res.replace_dialog_title = (q('dialog[open] h2') || {}).textContent;
      res.replace_one_cancel = document.querySelectorAll('dialog[open] [data-choice=cancel]').length === 1 && document.activeElement === q('dialog[open] [data-choice=cancel]');
      q('dialog[open] [data-choice=cancel]').click();
      await sleep(300);
      res.replace_cancel_changed_nothing = unsaved() === editsBefore && /2 matches|2 of 2/.test(summary());
      rbtn('Replace all').click();
      await until('replace_dialog2', () => !!q('dialog[open]'), 3000);
      q('dialog[open] [data-choice=replace]').click();
      await sleep(400);
      typeIn(find(), 'W'); await sleep(150);
      res.replace_all_done = /2 matches|of 2/.test(summary());
      typeIn(find(), 'V'); await sleep(150);
      res.replace_all_gone = /No matches/.test(summary());
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', ctrlKey: true, bubbles: true, cancelable: true }));
      await sleep(300);
      res.replace_one_undo = /2 matches|of 2/.test(summary());
      // replace one: the first Enter goes to a match, replace goes on from there
      find().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
      await sleep(300);
      q('[aria-label="Text to replace with"]').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
      await sleep(400);
      typeIn(find(), 'W'); await sleep(150);
      typeIn(find(), 'W!'); await sleep(150);
      const noExtra = /No matches/.test(summary());
      typeIn(find(), 'W'); await sleep(150);
      res.replace_one_replaced_one = /^1 match|1 of 1/.test(summary()) && noExtra;
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', ctrlKey: true, bubbles: true, cancelable: true }));
      await sleep(300);
      // another lane's matches are not changed, and it is said
      inLane(''); typeIn(find(), 'b'); typeIn(q('[aria-label="Text to replace with"]'), 'p');
      await sleep(150);
      rbtn('Replace all').click();
      await sleep(400);
      res.replace_other_lanes = /other lanes/.test(stat()) && !q('dialog[open]');
      // wider than the lane being edited: every lane of this annotation, then every annotation of the recording. Asked first with the
      // numbers by annotation and lane; Cancel changes nothing; confirmed it is one step to undo, whatever the number of annotations.
      const scopeSel = q('[role=search] select.scope');
      res.replace_scope_options = Array.from(scopeSel.options).map(o => o.value).join(',');
      const chooseScope = async (v) => { scopeSel.value = v; scopeSel.dispatchEvent(new Event('change', { bubbles: true })); await sleep(200); };
      const before0 = unsaved();
      await chooseScope('annotation');
      rbtn('Replace all').click();
      await until('wide_dialog', () => !!q('dialog[open]'), 3000);
      res.wide_annotation_title = (q('dialog[open] h2') || {}).textContent || '';
      res.wide_annotation_body = (q('dialog[open] p') || {}).textContent || '';
      q('dialog[open] [data-choice=cancel]').click();
      await sleep(300);
      res.wide_cancel_nothing = unsaved() === before0;
      rbtn('Replace all').click();
      await until('wide_dialog2', () => !!q('dialog[open]'), 3000);
      q('dialog[open] [data-choice=replace]').click();
      await sleep(400);
      const afterAnnotation = unsaved();
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', ctrlKey: true, bubbles: true, cancelable: true }));
      await sleep(300);
      res.wide_annotation_one_step = Number(afterAnnotation) > Number(before0) && unsaved() === before0;
      await chooseScope('recording');
      rbtn('Replace all').click();
      await until('wide_dialog3', () => !!q('dialog[open]'), 3000);
      res.wide_recording_title = (q('dialog[open] h2') || {}).textContent || '';
      res.wide_recording_body = Array.from(document.querySelectorAll('dialog[open] p')).map(x => x.textContent).join(' ');
      q('dialog[open] [data-choice=replace]').click();
      await sleep(400);
      res.wide_recording_more = Number(unsaved()) > Number(afterAnnotation);
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', ctrlKey: true, bubbles: true, cancelable: true }));
      await sleep(300);
      res.wide_recording_one_step = unsaved() === before0;
      await chooseScope('lane');
      // while viewing: unavailable
      toggleMode();
      await sleep(300);
      res.replace_view_disabled = rbtn('Replace all').disabled && rbtn('Replace').disabled && q('[aria-label="Text to replace with"]').disabled;
      // even forced on, the page does not replace while viewing
      const forced = rbtn('Replace all'); forced.disabled = false; forced.click();
      await sleep(300);
      res.replace_view_refused = !q('dialog[open]');
      toggleMode();
      await sleep(300);
      res.replace_edit_enabled = !rbtn('Replace all').disabled;
      find().dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
      await sleep(150);
    }
    // Delete: always asked first, in Edit mode. An interval goes and the one before it is made longer; the question
    // names the interval, offers the linked boundary of another lane as a choice, and has one Cancel, with the focus;
    // Cancel changes nothing; "this lane only" leaves the other lane; one Undo brings back everything a delete took;
    // "linked too" takes the other lane's interval as one step; saved, the file has them numbered down.
    {
      const q = (sel) => document.querySelector(sel);
      const lane = (name) => q('.tier[data-tier=' + name + ']');
      const n = (name) => lane(name).querySelectorAll('.interval').length;
      const stat = () => (q('.toolbar .status') || {}).textContent || '';
      const key = (k, extra) => window.dispatchEvent(new KeyboardEvent('keydown', Object.assign({ key: k, bubbles: true, cancelable: true }, extra || {})));
      const dialog = async () => { await until('delete_dialog', () => !!q('dialog[open]'), 3000); return q('dialog[open]'); };
      const iv3 = () => Array.from(lane('ipa').querySelectorAll('.interval')).find(b => b.textContent.trim() === 'tʰɪŋ');
      const choose = async (value) => { const d = await dialog(); d.querySelector('[data-choice=' + value + ']').click(); await sleep(400); };
      if (!isEditing()) toggleMode();
      await sleep(300);
      const before = { ipa: n('ipa'), xs: n('xsampa') };
      iv3().click(); await sleep(400);
      const oldRight = iv3().getBoundingClientRect().right;
      const prevId = () => lane('ipa').querySelector('.interval[data-id$=":1:2"]');
      key('Delete');
      const d1 = await dialog();
      res.delete_title = (d1.querySelector('h2') || {}).textContent;
      res.delete_choices = Array.from(d1.querySelectorAll('button[data-choice]')).map(b => b.dataset.choice).join(',');
      res.delete_one_cancel = d1.querySelectorAll('[data-choice=cancel]').length === 1 && document.activeElement === d1.querySelector('[data-choice=cancel]');
      res.delete_explains = /Its label is lost/.test(d1.textContent) && /made longer/.test(d1.textContent);
      await choose('cancel');
      res.delete_cancel_nothing = n('ipa') === before.ipa && n('xsampa') === before.xs && !q('dialog[open]');
      key('Delete');
      await choose('here');
      res.delete_here = n('ipa') === before.ipa - 1 && n('xsampa') === before.xs;
      res.delete_absorbed = !!prevId() && Math.abs(prevId().getBoundingClientRect().right - oldRight) < 1.5;
      key('z', { ctrlKey: true }); await sleep(400);
      res.delete_undone = n('ipa') === before.ipa && n('xsampa') === before.xs;
      iv3().click(); await sleep(400);
      key('Delete');
      await choose('linked');
      res.delete_linked = n('ipa') === before.ipa - 1 && n('xsampa') === before.xs - 1;
      key('z', { ctrlKey: true }); await sleep(400);
      res.delete_linked_one_undo = n('ipa') === before.ipa && n('xsampa') === before.xs;
      // and saved: both lanes are numbered down in the file, and the interval before runs to where the deleted one ended
      const counts = (served) => Object.fromEntries(served.sets.map(x => [x.source, [(x.tiers.find(t => t.name === 'ipa') || { intervals: [] }).intervals.length, (x.tiers.find(t => t.name === 'xsampa') || { intervals: [] }).intervals.length]]));
      const recName = recSel().value;
      const filesBefore = counts(await (await fetch('/api/tiers/' + recName)).json());
      iv3().click(); await sleep(400);
      key('Delete');
      await choose('linked');
      key('s', { ctrlKey: true });
      await until('delete_saved', () => !!q('dialog[open]') || /Saved/.test(((q('.toolbar .note') || {}).textContent) || ''), 8000);
      await until('delete_saved2', () => /Saved/.test(((q('.toolbar .note') || {}).textContent) || '') && !/unsaved/.test(stat()), 10000);
      await sleep(600);
      const served = await (await fetch('/api/tiers/' + recSel().value)).json();
      const now = counts(served);
      const set = served.sets.find(x => filesBefore[x.source] && now[x.source][0] === filesBefore[x.source][0] - 1 && now[x.source][1] === filesBefore[x.source][1] - 1);
      res.delete_saved_file = !!set;
      res.delete_saved_texts = set ? set.tiers.find(t => t.name === 'ipa').intervals.map(i => i.text).join('|') : null;
      res.delete_saved_meets = !!set && (() => { const iv = set.tiers.find(t => t.name === 'ipa').intervals; return iv.every((x, i) => i === 0 || x.t0_s === iv[i - 1].t1_s); })();
      // a landmark, from the find bar: Delete takes the current match and goes on; one Undo brings it back
      key('f', { ctrlKey: true });
      await until('delete_bar', () => !!q('[role=search]'), 3000);
      const find = q('[role=search] input.text:not(.with)');
      const typeIn = (text) => { find.value = text; find.dispatchEvent(new Event('input', { bubbles: true })); };
      const sel = q('[role=search] select'); sel.value = 'LM'; sel.dispatchEvent(new Event('change', { bubbles: true }));
      Array.from(document.querySelectorAll('[role=search] button.toggle')).filter(b => b.getAttribute('aria-pressed') === 'true').forEach(b => b.click());
      Array.from(document.querySelectorAll('[role=search] button.toggle')).find(b => b.title.indexOf('regular') >= 0).click();
      typeIn('.'); await sleep(200);
      const summary = () => (q('[role=search] .summary') || {}).textContent || '';
      const lmBefore = (summary().match(/\d+/) || [])[0];
      find.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(300);
      Array.from(document.querySelectorAll('[role=search] button')).find(b => b.textContent === 'Delete').click();
      const d2 = await dialog();
      res.delete_landmark_title = (d2.querySelector('h2') || {}).textContent;
      await choose('here');
      typeIn('.'); await sleep(200);
      res.delete_landmark_gone = Number((summary().match(/\d+/) || [])[0]) === Number(lmBefore) - 1;
      key('z', { ctrlKey: true }); await sleep(400);
      typeIn('.'); await sleep(200);
      res.delete_landmark_back = (summary().match(/\d+/) || [])[0] === lmBefore;
      find.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); await sleep(150);
      // Delete on the bar goes on to the next match even when that begins at the same instant, in another lane
      key('f', { ctrlKey: true });
      await until('delete_bar2', () => !!q('[role=search]'), 3000);
      const find2 = q('[role=search] input.text:not(.with)');
      const type2 = (text) => { find2.value = text; find2.dispatchEvent(new Event('input', { bubbles: true })); };
      const sel2 = q('[role=search] select'); sel2.value = ''; sel2.dispatchEvent(new Event('change', { bubbles: true }));
      const want = { Aa: true, Whole: false, '.*': true };
      Array.from(document.querySelectorAll('[role=search] button.toggle')).forEach(b => { if ((b.getAttribute('aria-pressed') === 'true') !== want[b.textContent.trim()]) b.click(); });
      type2('^[ɑA]$'); await sleep(200);
      const sum2 = () => (q('[role=search] .summary') || {}).textContent || '';
      res.delete_same_instant_count = sum2();
      for (let i = 0; i < 3 && !/^1 of/.test(sum2()); i++) { find2.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(300); }
      const onIpa = /^1 of/.test(sum2()) && lane('ipa').classList.contains('editing');
      Array.from(document.querySelectorAll('[role=search] button')).find(b => b.textContent === 'Delete').click();
      await choose('here');
      res.delete_same_instant_next = onIpa && lane('xsampa').classList.contains('editing') && /^1 of 1/.test(sum2()) && !/started again/.test(sum2());
      key('z', { ctrlKey: true }); await sleep(300);
      // leave a landmark selected, in its lane, as the next check expects
      sel2.value = 'LM'; sel2.dispatchEvent(new Event('change', { bubbles: true }));
      type2('.'); await sleep(200);
      find2.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(400);
      find2.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); await sleep(150);
    }
    // Insert a landmark: Edit mode, the landmark lane being edited, at the cursor: its name is typed at once and the
    // whole is one step to undo; a place that has one already is refused; Escape drops it; saved, the file has it in order.
    {
      const q = (sel) => document.querySelector(sel);
      const stat = () => (q('.toolbar .status') || {}).textContent || '';
      const unsaved = () => Number(((stat().match(/(\d+) unsaved edit/) || [])[1]) || 0);
      const key = (k, extra) => window.dispatchEvent(new KeyboardEvent('keydown', Object.assign({ key: k, bubbles: true, cancelable: true }, extra || {})));
      // the name of what Insert just made is typed in a popup over the page; the name of a label that is changed (F2) over its own interval
      const field = () => document.querySelector('[role=dialog] input.label-field');
      const typeAndEnter = async (text) => { const f = field(); f.value = text; f.dispatchEvent(new Event('input', { bubbles: true })); f.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(300); };
      const lmCount = async () => { const sv = await (await fetch('/api/tiers/' + recSel().value)).json(); return Object.fromEntries(sv.sets.map(x => [x.source, ((x.point_tiers.find(t => t.name === 'LM') || { points: [] }).points || []).length])); };
      if (!(isEditing() && /Lane\s+LM/.test(stat()))) { res.insert_not_in_lm = stat(); }
      key('f'); await sleep(300); // 10 ms on from the landmark that is selected: inside the same phone
      const base = unsaved();
      key('Insert');
      await until('insert_field', () => !!field(), 3000);
      res.insert_field_open = !!field();
      // The name is typed in a popup over the page (above the lane being edited, its arrow on the cursor), not in a field over the
      // lane: the lane stays in view, and its cursor is drawn heavy (the landmark lane draws it on a canvas: a halo to each side).
      {
        const d = q('[role=dialog][aria-label^="New"]');
        const lm = q('.pointlane[data-tier=LM]'), cv = lm.querySelector('canvas');
        const lr = lm.getBoundingClientRect(), pr = d ? d.getBoundingClientRect() : null;
        const cr = q('.tier .cursor').getBoundingClientRect(), cxc = cr.left + cr.width / 2;
        const ar = d ? d.querySelector('.arrow').getBoundingClientRect() : null;
        res.insert_popup = !!d && /New landmark in LM/.test(d.getAttribute('aria-label')) && /Label/.test(d.textContent) && !lm.querySelector('input.label-field') && document.activeElement === d.querySelector('input');
        res.insert_popup_clear = !!pr && (pr.bottom <= lr.top + 0.5 || pr.top >= lr.bottom - 0.5) && lr.height > 0 && lr.top >= 0 && lr.bottom <= innerHeight;
        res.insert_popup_on_cursor = !!pr && cxc >= pr.left && cxc <= pr.right && Math.abs(ar.left + ar.width / 2 - cxc) <= 3;
        const cb = cv.getBoundingClientRect(), dpr = window.devicePixelRatio || 1;
        const alphaAt = (dx) => cv.getContext('2d').getImageData(Math.round((cxc - cb.left + dx) * dpr), Math.round(cb.height * dpr / 2), 1, 1).data[3];
        res.insert_cursor_hot = alphaAt(-3) > 0 && alphaAt(3) > 0;
      }
      await typeAndEnter('Q');
      res.insert_one_edit = unsaved() === base + 1 && !field();
      // F2 and Escape on the name of a landmark added earlier only close the field: they do not take the landmark back
      key('F2'); await until('insert_rename', () => !!dlgLabel(), 3000);
      const renameOpened = !!dlgLabel() && dlgLabel().value === 'Q';
      await dlgCancel();
      res.insert_escape_on_rename = renameOpened && !dlgLabel() && unsaved() === base + 1;
      key('Insert'); await sleep(300);
      res.insert_refused_here = /landmark here already/.test(stat()) && !field() && unsaved() === base + 1;
      key('z', { ctrlKey: true }); await sleep(300);
      res.insert_one_undo = unsaved() === base;
      // after the Undo the landmark is gone, and F2 and Delete have nothing to act on
      key('F2'); await sleep(300);
      key('Delete'); await sleep(300);
      const nothingToActOn = !field() && !q('dialog[open]') && unsaved() === base;
      key('z', { ctrlKey: true, shiftKey: true }); await sleep(300);
      res.insert_redo = unsaved() === base + 1;
      // brought back by Redo, it is not the selected one (nor being named): that selection went with the Undo
      res.insert_undo_clears_selection = nothingToActOn && !field();
      key('f'); key('f'); await sleep(200);
      key('Insert');
      await until('insert_field2', () => !!field(), 3000);
      field().dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); await sleep(300);
      res.insert_escape_drops = unsaved() === base + 1 && !field();
      // Enter on the name it opened with ("?") keeps the landmark, as "?"; one Undo takes it back
      key('f'); key('f'); await sleep(200);
      key('Insert');
      await until('insert_field3', () => !!field(), 3000);
      field().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(300);
      res.insert_default_kept = unsaved() === base + 2 && !field();
      key('z', { ctrlKey: true }); await sleep(300);
      res.insert_default_kept = res.insert_default_kept && unsaved() === base + 1;
      const before = await lmCount();
      key('s', { ctrlKey: true });
      await until('insert_saved', () => !!q('dialog[open]') || /Saved/.test(((q('.toolbar .note') || {}).textContent) || ''), 8000);
      await until('insert_saved2', () => /Saved/.test(((q('.toolbar .note') || {}).textContent) || '') && !/unsaved/.test(stat()), 10000);
      await sleep(600);
      const sv2 = await (await fetch('/api/tiers/' + recSel().value)).json();
      const after = Object.fromEntries(sv2.sets.map(x => [x.source, ((x.point_tiers.find(t => t.name === 'LM') || { points: [] }).points || []).length]));
      const src2 = Object.keys(after).find(k => before[k] !== undefined && after[k] === before[k] + 1);
      const pts = src2 ? sv2.sets.find(x => x.source === src2).point_tiers.find(t => t.name === 'LM').points : [];
      res.insert_saved = !!src2 && pts.some(p => p.text === 'Q') && pts.every((p, i) => i === 0 || p.t_s > pts[i - 1].t_s);
      // leave a landmark selected, in its lane, as the next check expects
      const leaveLandmarkSelected = async () => {
        key('f', { ctrlKey: true });
        await until('insert_bar', () => !!q('[role=search]'), 3000);
        const fb = q('[role=search] input.text:not(.with)');
        const sb = q('[role=search] select'); sb.value = 'LM'; sb.dispatchEvent(new Event('change', { bubbles: true }));
        fb.value = '.'; fb.dispatchEvent(new Event('input', { bubbles: true })); await sleep(200);
        fb.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(400);
        fb.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); await sleep(150);
      };
      await leaveLandmarkSelected();
      // and the landmark that is selected, the same way (the cursor is put back where it was)
      {
        const cursorAt = () => (q('.timelane .value') || {}).textContent;
        key('f'); key('f'); key('f'); key('f'); await sleep(300);
        const c0 = cursorAt();
        const base2 = unsaved();
        key('F2');
        await until('rn_point', () => !!dlgLabel(), 3000);
        const d = dlgLabel() && dlgLabel().closest('dialog');
        res.rn_landmark_popup = !!d && /^LM$/.test((d.querySelector('h2') || {}).textContent || '') && document.activeElement === dlgLabel() && !d.querySelector('input.end');
        await dlgOk('rn');
        res.rn_landmark_done = cursorAt() === c0 && !q('dialog[open]') && unsaved() === base2 + 1;
        key('z', { ctrlKey: true }); await sleep(300);
        res.rn_landmark_undone = unsaved() === base2;
        key('b'); key('b'); key('b'); key('b'); await sleep(300); // the cursor back where it was
      }
    }
    // An interval with no label: clearing a label with Enter leaves a dashed stretch in the lane being edited, named
    // by the schema's empty_means; it can be named again; deleting it asks, naming it; View mode does not draw it.
    {
      const q = (sel) => document.querySelector(sel);
      const lane = (name) => q('.tier[data-tier=' + name + ']');
      const stat = () => (q('.toolbar .status') || {}).textContent || '';
      const unsaved = () => Number(((stat().match(/(\d+) unsaved edit/) || [])[1]) || 0);
      const key = (k, extra) => window.dispatchEvent(new KeyboardEvent('keydown', Object.assign({ key: k, bubbles: true, cancelable: true }, extra || {})));
      const field = () => document.querySelector('[role=dialog] input.label-field');
      const ghosts = () => Array.from(lane('ipa').querySelectorAll('button.interval.empty'));
      const typeEnter = async (text) => { await dlgOk(text); await sleep(300); };
      if (!isEditing()) toggleMode();
      await sleep(300);
      const base = unsaved();
      const first = Array.from(lane('ipa').querySelectorAll('button.interval:not(.empty)'))[0];
      const wasLabel = first.textContent.trim();
      first.click(); await sleep(400);
      key('F2'); await until('empty_field', () => !!dlgLabel(), 3000);
      await typeEnter('');
      res.empty_cleared = ghosts().length === 1 && unsaved() === base + 1;
      res.empty_named_silence = ghosts().length === 1 && ghosts()[0].textContent.trim() === '(silence)';
      // not drawn while viewing
      toggleMode(); await sleep(300);
      res.empty_hidden_in_view = ghosts().length === 0;
      toggleMode(); await sleep(300);
      // named again
      const ghost = ghosts()[0];
      ghost.click(); await sleep(300);
      key('F2'); await until('empty_field2', () => !!dlgLabel(), 3000);
      const opened = dlgLabel().value === '';
      await typeEnter('zz');
      res.empty_renamed = opened && ghosts().length === 0 && Array.from(lane('ipa').querySelectorAll('button.interval')).some(b => b.textContent.trim() === 'zz') && unsaved() === base + 1;
      // cleared once more, then deleted: the question names it
      key('F2'); await until('empty_field3', () => !!dlgLabel(), 3000);
      await typeEnter('');
      ghosts()[0].click(); await sleep(300);
      key('Delete');
      await until('empty_delete_dialog', () => !!q('dialog[open]'), 3000);
      res.empty_delete_asks = (q('dialog[open] h2') || {}).textContent === 'Delete "(silence)" from ipa?';
      q('dialog[open] [data-choice=cancel]').click(); await sleep(300);
      res.empty_delete_asks = res.empty_delete_asks && ghosts().length === 1;
      // put everything back
      for (let i = 0; i < 6 && unsaved() > base; i++) { key('z', { ctrlKey: true }); await sleep(250); }
      res.empty_all_undone = unsaved() === base && ghosts().length === 0 && Array.from(lane('ipa').querySelectorAll('button.interval')).some(b => b.textContent.trim() === wasLabel);
      // leave a landmark selected, in its lane, as the next check expects
      key('f', { ctrlKey: true });
      await until('empty_bar', () => !!q('[role=search]'), 3000);
      const fb = q('[role=search] input.text:not(.with)');
      const sb = q('[role=search] select'); sb.value = 'LM'; sb.dispatchEvent(new Event('change', { bubbles: true }));
      fb.value = '.'; fb.dispatchEvent(new Event('input', { bubbles: true })); await sleep(200);
      fb.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(400);
      fb.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); await sleep(150);
    }
    // Copy and paste (Ctrl+C, Ctrl+V; Edit mode): an interval's label and length, and a landmark's label. A labelled
    // interval takes only the label; one with no label takes the label and the copied length (the rest is left
    // unlabeled); a landmark goes in at the cursor, and not where there is one. Each is one step to undo. The cursor is
    // put back where it was: the checks after this one count on it.
    {
      const q = (sel) => document.querySelector(sel);
      const lane = (name) => q('.tier[data-tier=' + name + ']');
      const stat = () => (q('.toolbar .status') || {}).textContent || '';
      const unsaved = () => Number(((stat().match(/(\d+) unsaved edit/) || [])[1]) || 0);
      const key = (k, extra) => window.dispatchEvent(new KeyboardEvent('keydown', Object.assign({ key: k, bubbles: true, cancelable: true }, extra || {})));
      const all = () => Array.from(lane('ipa').querySelectorAll('button.interval'));
      const labelled = () => all().filter(b => !b.classList.contains('empty'));
      const ghosts = () => all().filter(b => b.classList.contains('empty'));
      const field = () => document.querySelector('[role=dialog] input.label-field');
      const btn = (t) => Array.from(document.querySelectorAll('.toolbar button')).find(b => tbName(b) === t);
      const left = (b) => b.getBoundingClientRect().left, width = (b) => b.getBoundingClientRect().width;
      const cur = () => parseFloat(((q('.timelane .value') || {}).textContent) || 'NaN');
      const goTo = async (ms) => { for (let i = 0; i < 300 && !(Math.abs(cur() - ms) < 5); i++) { const d = ms - cur(); key(d > 0 ? (d >= 50 ? 'F' : 'f') : (d <= -50 ? 'B' : 'b')); await sleep(25); } };
      const wasEditing = isEditing();
      if (!wasEditing) toggleMode();
      await sleep(300);
      const cursor0 = cur();
      const base = unsaved(), n0 = all().length;
      res.cp_no_buttons = !btn('Copy') && !btn('Paste') && !btn('Cut') && !btn('Label') && !btn('Actions');
      // the interval under the cursor, cut 30 ms in, the new part left unlabeled: a short labelled interval and a long ghost
      labelled()[0].click(); await sleep(300);
      await goTo(530); // 30 ms into the long interval that runs from 0.5 s
      key('Insert'); await until('cp_field', () => !!field(), 3000);
      field().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(400);
      const short = labelled().sort((a, b) => width(a) - width(b))[0];
      const label0 = short.textContent.trim(), copiedW = width(short);
      short.click(); await sleep(300);
      key('c', { ctrlKey: true }); await sleep(300);
      res.cp_copied = /Copied/.test(stat()) && unsaved() === base + 1 && width(short) < 40;
      const ghost = ghosts()[0], ghostLeft = left(ghost), ghostW = width(ghost);
      ghost.click(); await sleep(300);
      key('v', { ctrlKey: true }); await sleep(500);
      res.cp_into_unlabeled = /Pasted/.test(stat()) && all().length === n0 + 2 && labelled().some(b => b !== short && b.textContent.trim() === label0 && Math.abs(left(b) - ghostLeft) < 2 && Math.abs(width(b) - copiedW) < 1.5) && ghosts().length === 1 && Math.abs(left(ghosts()[0]) - (ghostLeft + copiedW)) < 2 && Math.abs(width(ghosts()[0]) - (ghostW - copiedW)) < 2;
      // the same label again into the interval that has it: nothing is pasted, nothing to undo
      const pasted = labelled().find(b => b !== short && b.textContent.trim() === label0 && Math.abs(left(b) - ghostLeft) < 2);
      const u1 = unsaved();
      pasted.click(); await sleep(300);
      key('v', { ctrlKey: true }); await sleep(400);
      res.cp_same_label = /already has/.test(stat()) && !/Pasted/.test(stat()) && unsaved() === u1;
      // into one with a label: the label only, the length stays
      const target = labelled().find(b => b !== short && b.textContent.trim() !== label0 && width(b) > 200);
      const tw = width(target), tl = left(target), tname = target.textContent.trim();
      target.click(); await sleep(300);
      key('v', { ctrlKey: true }); await sleep(500);
      res.cp_into_labelled = all().length === n0 + 2 && labelled().some(b => Math.abs(left(b) - tl) < 2 && Math.abs(width(b) - tw) < 1.5 && b.textContent.trim() === label0) && tname !== label0;
      key('z', { ctrlKey: true }); await sleep(300);
      key('z', { ctrlKey: true }); await sleep(300);
      res.cp_ghost_back = all().length === n0 + 1 && ghosts().length === 1 && Math.abs(width(ghosts()[0]) - ghostW) < 2 && unsaved() === base + 1;
      key('z', { ctrlKey: true }); await sleep(300);
      res.cp_undone = all().length === n0 && ghosts().length === 0 && unsaved() === base;
      // a landmark: copied, refused where one is, pasted at the cursor
      key('f', { ctrlKey: true });
      await until('cp_bar', () => !!q('[role=search]'), 3000);
      const fb = q('[role=search] input.text:not(.with)');
      const sb = q('[role=search] select');
      const sb0 = sb.value, fb0 = fb.value;
      sb.value = 'LM'; sb.dispatchEvent(new Event('change', { bubbles: true }));
      fb.value = 'V'; // a literal search: the bar's options are left as they were
      fb.dispatchEvent(new Event('input', { bubbles: true })); await sleep(200);
      fb.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(500);
      fb.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); await sleep(200);
      const h = () => (document.querySelector('.pointlane[data-tier=LM] .handle.picked') || document.querySelector('.pointlane[data-tier=LM] .handle'));
      const at0 = parseFloat(h().getAttribute('aria-valuetext')), name0 = h().getAttribute('aria-label');
      key('c', { ctrlKey: true }); await sleep(300);
      key('v', { ctrlKey: true }); await sleep(300);
      res.cp_point_refused_here = /landmark here already/.test(stat()) && unsaved() === base;
      key('f'); key('f'); key('f'); await sleep(300);
      key('v', { ctrlKey: true }); await sleep(500);
      res.cp_point_pasted = unsaved() === base + 1 && !!h() && Math.abs(parseFloat(h().getAttribute('aria-valuetext')) - (at0 + 30)) <= 1.5 && h().getAttribute('aria-label') === name0;
      key('z', { ctrlKey: true }); await sleep(300);
      res.cp_point_undone = unsaved() === base;
      await goTo(cursor0);
      res.cp_cursor_back = Math.abs(cur() - cursor0) < 5;
      // leave the page as it was found: the bar's kind and text, and the mode
      key('f', { ctrlKey: true });
      await until('cp_bar2', () => !!q('[role=search]'), 3000);
      const fb2 = q('[role=search] input.text:not(.with)'), sb2 = q('[role=search] select');
      sb2.value = sb0; sb2.dispatchEvent(new Event('change', { bubbles: true }));
      fb2.value = fb0; fb2.dispatchEvent(new Event('input', { bubbles: true })); await sleep(200);
      fb2.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); await sleep(200);
      if (!wasEditing) { toggleMode(); await sleep(300); }
    }
    // Cut (Ctrl+X; Edit mode): an interval's label goes to the clipboard and the interval stays, with no label; a
    // landmark goes to the clipboard and is deleted. One step each; Undo gives it back, and pasting puts it again.
    {
      const q = (sel) => document.querySelector(sel);
      const lane = (name) => q('.tier[data-tier=' + name + ']');
      const stat = () => (q('.toolbar .status') || {}).textContent || '';
      const unsaved = () => Number(((stat().match(/(\d+) unsaved edit/) || [])[1]) || 0);
      const key = (k, extra) => window.dispatchEvent(new KeyboardEvent('keydown', Object.assign({ key: k, bubbles: true, cancelable: true }, extra || {})));
      const all = () => Array.from(lane('ipa').querySelectorAll('button.interval'));
      const labelled = () => all().filter(b => !b.classList.contains('empty'));
      const ghosts = () => all().filter(b => b.classList.contains('empty'));
      const btn = (t) => Array.from(document.querySelectorAll('.toolbar button')).find(b => tbName(b) === t);
      const left = (b) => b.getBoundingClientRect().left, width = (b) => b.getBoundingClientRect().width;
      const cur = () => parseFloat(((q('.timelane .value') || {}).textContent) || 'NaN');
      const goTo = async (ms) => { for (let i = 0; i < 300 && !(Math.abs(cur() - ms) < 5); i++) { const d = ms - cur(); key(d > 0 ? (d >= 50 ? 'F' : 'f') : (d <= -50 ? 'B' : 'b')); await sleep(25); } };
      const cursor0 = cur();
      const wasEditing = isEditing();
      if (!wasEditing) toggleMode();
      await sleep(300);
      const base = unsaved(), n0 = all().length, g0 = ghosts().length;
      const target = labelled().find(b => width(b) > 200);
      const tl = left(target), tw = width(target), tname = target.textContent.trim();
      target.click(); await sleep(300);
      res.cx_tools = !!btn('Insert tool') && !btn('Cut') && !btn('Add') && !btn('Split') && !btn('Add landmark');
      key('x', { ctrlKey: true }); await sleep(500);
      res.cx_interval = /Cut/.test(stat()) && all().length === n0 && ghosts().length === g0 + 1 && unsaved() === base + 1 && ghosts().some(b => Math.abs(left(b) - tl) < 2 && Math.abs(width(b) - tw) < 1.5);
      // pasted back into the stretch it left
      const hole = ghosts().find(b => Math.abs(left(b) - tl) < 2);
      hole.click(); await sleep(300);
      key('v', { ctrlKey: true }); await sleep(500);
      res.cx_pasted_back = ghosts().length === g0 && labelled().some(b => Math.abs(left(b) - tl) < 2 && b.textContent.trim() === tname) && all().length === n0;
      key('z', { ctrlKey: true }); await sleep(300);
      key('z', { ctrlKey: true }); await sleep(300);
      res.cx_interval_undone = unsaved() === base && ghosts().length === g0 && labelled().some(b => Math.abs(left(b) - tl) < 2 && b.textContent.trim() === tname);
      // a landmark: found with the bar, cut, and brought back by Undo
      key('f', { ctrlKey: true });
      await until('cut_bar', () => !!q('[role=search]'), 3000);
      const fb = q('[role=search] input.text:not(.with)');
      const sb = q('[role=search] select');
      const sb0 = sb.value, fb0 = fb.value;
      sb.value = 'LM'; sb.dispatchEvent(new Event('change', { bubbles: true }));
      fb.value = 'V'; fb.dispatchEvent(new Event('input', { bubbles: true })); await sleep(200);
      fb.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(500);
      fb.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); await sleep(200);
      const h = () => (document.querySelector('.pointlane[data-tier=LM] .handle.picked') || document.querySelector('.pointlane[data-tier=LM] .handle'));
      const at0 = h() && h().getAttribute('aria-valuetext');
      const hn = () => document.querySelectorAll('.pointlane[data-tier=LM] .handle').length; // every landmark has a handle in the Select tool
      const hn0 = hn();
      key('x', { ctrlKey: true }); await sleep(500);
      res.cx_point = !!at0 && /Cut the landmark/.test(stat()) && unsaved() === base + 1 && hn() === hn0 - 1;
      key('z', { ctrlKey: true }); await sleep(300);
      res.cx_point_undone = unsaved() === base;
      // leave a landmark selected and the bar and mode as they were found
      key('f', { ctrlKey: true });
      await until('cut_bar2', () => !!q('[role=search]'), 3000);
      const fb2 = q('[role=search] input.text:not(.with)'), sb2 = q('[role=search] select');
      sb2.value = 'LM'; sb2.dispatchEvent(new Event('change', { bubbles: true }));
      fb2.value = '.'; fb2.dispatchEvent(new Event('input', { bubbles: true })); await sleep(200);
      fb2.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(400);
      sb2.value = sb0; sb2.dispatchEvent(new Event('change', { bubbles: true }));
      fb2.value = fb0; fb2.dispatchEvent(new Event('input', { bubbles: true })); await sleep(200);
      fb2.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); await sleep(200);
      await goTo(cursor0);
      res.cx_cursor_back = Math.abs(cur() - cursor0) < 5;
      if (!wasEditing) { toggleMode(); await sleep(300); }
    }
    // The toolbar, in groups (design 13 §8): the mode, then history, make, clipboard and remove, review, the status, and Save at
    // the far right. One Insert button does what the Insert key does in the lane being edited and says which; a tool that cannot act is
    // dimmed, with the reason in its tooltip, not hidden; Delete asks first and names what it deletes and the lane.
    {
      const q = (sel) => document.querySelector(sel);
      const lane = (name) => q('.tier[data-tier=' + name + ']');
      const sleep3 = (ms) => new Promise(r => setTimeout(r, ms));
      const btn = (t) => Array.from(document.querySelectorAll('.toolbar button')).find(b => tbName(b) === t);
      const wasEditing = isEditing();
      if (!wasEditing) { toggleMode(); await sleep3(300); }
      const groups = Array.from(document.querySelectorAll('.toolbar .bar [role=group]')).filter(g => !/^(Mode|Checks)$/.test(g.getAttribute('aria-label'))).map(g => g.getAttribute('aria-label') + ':' + Array.from(g.querySelectorAll('button')).map(tbName).join('+'));
      res.tb_groups = groups.join(' | ');
      const order = Array.from(document.querySelectorAll('.toolbar .bar button')).map(b => tbName(b).replace(/ ?\d+$/, '').replace(/ Ctrl S$/, '').replace(/^Saved$/, 'Save'));
      res.tb_order = order.join(',');
      // the tool palette (design 18): three tools in order, Select chosen and the status line saying so; the others dimmed with the step that builds them
      const radios = Array.from(document.querySelectorAll('.toolbar .bar [role=radiogroup][aria-label="Editing tool"] [role=radio]'));
      res.tb_palette = radios.map(r => r.getAttribute('aria-label') + ':' + r.getAttribute('aria-checked') + ':' + (r.getAttribute('aria-disabled') === 'true' ? 'dim' : 'on')).join(',');
      res.tb_palette_chip = !!q('.toolbar .status [data-tool-chip=select]');
      // in the landmark lane being edited, with the landmark the cut check above left selected (a handle on it says so)
      res.tb_landmark_selected = !!(document.querySelector('.pointlane[data-tier=LM] .handle.picked') || document.querySelector('.pointlane[data-tier=LM] .handle'));
      if (!(isEditing() && /Lane\s+LM/.test((q('.toolbar .status') || {}).textContent || ''))) { q('.pointlane[data-tier=LM] .name').click(); await sleep3(300); }
      res.tb_lm_insert = !isOff(btn('Insert tool')) && /click in LM or on the signal to add a landmark/.test(btn('Insert tool').title);
      res.tb_lm_merge_off = isOff(btn('Merge')) && /interval lane/.test(btn('Merge').title);
      res.tb_lm_delete = !isOff(btn('Delete tool')) && /click an item to remove it/.test(btn('Delete tool').title);
      // the Delete key asks for the selected landmark, naming it and its lane (the Delete tool is checked below)
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Delete', bubbles: true, cancelable: true }));
      await until('tb_dialog', () => !!q('dialog[open]'), 3000);
      res.tb_delete_title = (q('dialog[open] h2') || {}).textContent;
      q('dialog[open] [data-choice=cancel]').click(); await sleep3(300);
      // in the interval lane being edited, the selection still in the landmark lane
      lane('ipa').querySelector('.name').click(); await sleep3(300);
      res.tb_iv_insert = /click in ipa or on the signal to cut the interval/.test(btn('Insert tool').title);
      // the selection is a landmark, so Merge (an interval's) is dimmed and says to select one
      res.tb_iv_merge = isOff(btn('Merge')) && /Select an interval/.test(btn('Merge').title);
      // and Cut's key, on a selection in another lane than the one being edited, does nothing and says why
      {
        const before = ((q('.toolbar .state') || {}).textContent || '').trim();
        window.dispatchEvent(new KeyboardEvent('keydown', { key: 'x', ctrlKey: true, bubbles: true, cancelable: true })); await sleep3(300);
        res.tb_other_lane_off = /Click the lane name/.test((q('.toolbar .note') || {}).textContent || '') && ((q('.toolbar .state') || {}).textContent || '').trim() === before;
      }
      // back to the landmark lane, as the next check expects
      q('.pointlane[data-tier=LM] .name').click(); await sleep3(300);
      // viewing: the editing tools are not there, and a line says that it is read-only and how to edit
      toggleMode(); await sleep3(300);
      res.tb_view_off = !q('.toolbar [data-tool=insert]') && !q('.toolbar [data-tool=merge]') && !q('.toolbar [data-tool=delete]') && /Click Edit/.test((q('.toolbar .hint') || {}).textContent || '') && !!q('.toolbar button.find');
      toggleMode(); await sleep3(300);
      res.tb_back_editing = (isEditing() && /Lane\s+LM/.test((q('.toolbar .status') || {}).textContent || ''));
      // the Insert tool (design 18): chosen by its button, a click on an interval of the lane being edited cuts it where the pointer is and
      // asks for the name at once; Escape cuts nothing; a click on the waveform only moves the cursor; Escape goes back to Select
      {
        const radios = Array.from(document.querySelectorAll('.toolbar .bar [role=radiogroup][aria-label="Editing tool"] [role=radio]'));
        const ipa = () => lane('ipa');
        if (!/Lane\s+ipa/.test((q('.toolbar .status') || {}).textContent || '')) { const nm = ipa().querySelector('.name button.tier-name'); if (nm) nm.click(); await sleep3(300); }
        const boxes = () => ipa().querySelectorAll('button.interval').length;
        const n0 = boxes();
        radios[1].click(); await sleep3(200);
        res.tb_insert_chosen = radios[1].getAttribute('aria-checked') === 'true' && !!q('.toolbar .status [data-tool-chip=insert]');
        const iv = Array.from(ipa().querySelectorAll('button.interval')).find(b => b.getBoundingClientRect().width > 60);
        const r = iv.getBoundingClientRect();
        iv.dispatchEvent(new MouseEvent('click', { bubbles: true, clientX: r.left + r.width / 2, clientY: r.top + 5, detail: 1 }));
        await sleep3(400);
        const dlg = q('[role=dialog][aria-label^="New"]');
        res.tb_insert_click_cuts = boxes() === n0 + 1 && !!dlg;
        if (dlg) dlg.querySelector('input').dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
        await sleep3(400);
        res.tb_insert_escape_cuts_nothing = boxes() === n0 && !q('[role=dialog][aria-label^="New"]');
        const wf = q('[data-timeline]');
        const wr = wf.getBoundingClientRect();
        const c0 = (document.querySelector('.cursor') || {}).style ? (document.querySelector('.cursor') || {}).style.left : '';
        wf.dispatchEvent(new MouseEvent('click', { bubbles: true, clientX: wr.left + wr.width * 0.3, clientY: wr.top + 5, detail: 1 }));
        await sleep3(300);
        // the signal is where a boundary is judged: a click on the waveform cuts in the lane being edited, as a click in the lane does
        const dlg2 = q('[role=dialog][aria-label^="New"]');
        res.tb_insert_waveform_click_cuts = boxes() === n0 + 1 && !!dlg2;
        if (dlg2) dlg2.querySelector('input').dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
        await sleep3(400);
        res.tb_insert_waveform_escape_cuts_nothing = boxes() === n0;
        window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); await sleep3(200);
        res.tb_insert_escape_to_select = radios[0].getAttribute('aria-checked') === 'true';
        // the Delete tool: a click on a labelled interval asks, with the merges as other answers and Cancel changing nothing; a click on a
        // boundary asks about the two intervals; the tool stays on until another is chosen
        radios[2].click(); await sleep3(200);
        const unsaved0 = (q('.toolbar .status') || {}).textContent;
        const lab = Array.from(ipa().querySelectorAll('button.interval:not(.empty)')).filter(b => b.getBoundingClientRect().width > 40 && b.textContent.trim() !== '')[2]; // one with a neighbour on each side
        const lr = lab.getBoundingClientRect();
        lab.dispatchEvent(new MouseEvent('click', { bubbles: true, clientX: lr.left + lr.width / 2, clientY: lr.top + 5, detail: 1 }));
        await until('del_dialog', () => !!q('dialog[open]'), 3000);
        const choices = Array.from(document.querySelectorAll('dialog[open] [data-choice]')).map(b => b.getAttribute('data-choice'));
        res.tb_delete_tool_asks = !!q('dialog[open]') && /^Delete/.test((q('dialog[open] h2') || {}).textContent || '') && choices.includes('mergeBefore') && choices.includes('mergeAfter') && choices.includes('here');
        q('dialog[open] [data-choice=cancel]').click(); await sleep3(300);
        const hb = ipa().querySelector('.boundary:not(.passive)');
        hb.dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 1 }));
        await until('del_boundary', () => !!q('dialog[open]'), 3000);
        res.tb_delete_tool_boundary = /^Merge/.test((q('dialog[open] h2') || {}).textContent || '');
        q('dialog[open] [data-choice=cancel]').click(); await sleep3(300);
        res.tb_delete_tool_nothing_changed = (q('.toolbar .status') || {}).textContent === unsaved0 && boxes() === n0;
        res.tb_delete_tool_stays = radios[2].getAttribute('aria-checked') === 'true';
        // the Select tool, which is what Adjust was: every landmark of the landmark lane has a handle; a double-click on an interval opens its properties (label and times),
        // OK changes the label as one step and Undo puts it back; Cancel changes nothing; Select is the tool a lane starts with, and stays
        // choosing a lane puts the tool back on Select, which is the tool wanted
        q('.pointlane[data-tier=LM] .name').click(); await sleep3(300);
        res.tb_select_all_handles = document.querySelectorAll('.pointlane[data-tier=LM] .handle').length >= 2;
        ipa().querySelector('.name').click(); await sleep3(300);
        res.tb_select_chosen = radios[0].getAttribute('aria-checked') === 'true' && !!q('.toolbar .status [data-tool-chip=select]');
        const adj0 = (q('.toolbar .status') || {}).textContent;
        const ivs = Array.from(ipa().querySelectorAll('button.interval:not(.empty)')).filter(b => b.getBoundingClientRect().width > 40 && b.textContent.trim() !== '');
        const target = ivs[2];
        const before = target.textContent.trim();
        const tr = target.getBoundingClientRect();
        target.dispatchEvent(new MouseEvent('click', { bubbles: true, clientX: tr.left + tr.width / 2, clientY: tr.top + 5, detail: 1 }));
        await sleep3(200);
        target.dispatchEvent(new MouseEvent('dblclick', { bubbles: true, clientX: tr.left + tr.width / 2, clientY: tr.top + 5, detail: 2 }));
        await until('props_dialog', () => !!q('dialog[open] form.properties'), 3000);
        res.tb_select_dialog = /^ipa$/.test((q('dialog[open] h2') || {}).textContent || '') && q('dialog[open] input.label').value === before;
        q('dialog[open] button.cancel').click(); await sleep3(300);
        res.tb_select_cancel_nothing = (q('.toolbar .status') || {}).textContent === adj0;
        target.dispatchEvent(new MouseEvent('dblclick', { bubbles: true, clientX: tr.left + tr.width / 2, clientY: tr.top + 5, detail: 2 }));
        await until('props_dialog2', () => !!q('dialog[open] form.properties'), 3000);
        const lf = q('dialog[open] input.label'); lf.value = 'ZZ'; lf.dispatchEvent(new Event('input', { bubbles: true })); await sleep3(100);
        q('dialog[open] button.ok').click(); await sleep3(400);
        res.tb_select_ok_changes = !q('dialog[open]') && Array.from(ipa().querySelectorAll('button.interval')).some(b => b.textContent.trim() === 'ZZ') && (q('.toolbar .status') || {}).textContent !== adj0;
        window.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', ctrlKey: true, bubbles: true, cancelable: true })); await sleep3(400);
        res.tb_select_one_undo = (q('.toolbar .status') || {}).textContent === adj0 && !Array.from(ipa().querySelectorAll('button.interval')).some(b => b.textContent.trim() === 'ZZ');
        res.tb_select_stays = radios[0].getAttribute('aria-checked') === 'true';
      }
      if (!wasEditing) { toggleMode(); await sleep3(300); }
    }
    // Cutting an interval: Insert in an interval lane being edited, at the cursor, cuts the interval under it in two. The
    // first part keeps its label; the second is new and unlabeled, shown as a dashed stretch with its name field open.
    // A place that has a boundary is refused; naming it is part of the same step (one Undo takes both); Escape cuts
    // nothing; Enter on the name as it opened leaves it unlabeled; saved, the file has one more, the parts meeting.
    {
      const q = (sel) => document.querySelector(sel);
      const lane = (name) => q('.tier[data-tier=' + name + ']');
      const stat = () => (q('.toolbar .status') || {}).textContent || '';
      const unsaved = () => Number(((stat().match(/(\d+) unsaved edit/) || [])[1]) || 0);
      const key = (k, extra) => window.dispatchEvent(new KeyboardEvent('keydown', Object.assign({ key: k, bubbles: true, cancelable: true }, extra || {})));
      const field = () => document.querySelector('[role=dialog] input.label-field');
      const boxes = () => lane('ipa').querySelectorAll('button.interval').length;
      const ghosts = () => Array.from(lane('ipa').querySelectorAll('button.interval.empty'));
      const typeEnter = async (text) => { const f = field(); f.value = text; f.dispatchEvent(new Event('input', { bubbles: true })); f.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(300); };
      const counts = (sv) => Object.fromEntries(sv.sets.map(x => [x.source, [(x.tiers.find(t => t.name === 'ipa') || { intervals: [] }).intervals.length, (x.tiers.find(t => t.name === 'xsampa') || { intervals: [] }).intervals.length]]));
      if (!isEditing()) toggleMode();
      await sleep(300);
      const first = Array.from(lane('ipa').querySelectorAll('button.interval:not(.empty)'))[0];
      first.click(); await sleep(400);
      key('Insert'); await sleep(300);
      res.cut_refused_on_boundary = /boundary here already/.test(stat()) && !field();
      key('f'); key('f'); key('f'); await sleep(300); // 30 ms into the interval
      const base = unsaved(), before = boxes();
      key('Insert');
      await until('cut_field', () => !!field(), 3000);
      res.cut_field_open = !!field() && ghosts().length >= 1 && boxes() === before + 1;
      // The same popup for a boundary: above the lane being edited (or below it when there is no room), its arrow on the cursor, the lane
      // in view, the cursor in the lane drawn heavy, and no field over the lane; when the name is given all of it is gone.
      {
        const d = q('[role=dialog][aria-label^="New"]');
        const ln = lane('ipa');
        const lr = ln.getBoundingClientRect(), pr = d ? d.getBoundingClientRect() : null;
        const cur = ln.querySelector('.cursor');
        const cr = cur ? cur.getBoundingClientRect() : { left: -1, width: 0 }, cxc = cr.left + cr.width / 2;
        const ar = d ? d.querySelector('.arrow').getBoundingClientRect() : null;
        res.cut_popup = !!d && /New boundary in ipa/.test(d.getAttribute('aria-label')) && !ln.querySelector('input.label-field') && document.activeElement === field();
        // both sides of the boundary (design 22): the cut interval's label on the left card, the new one on the right, side by side
        // with the boundary's time between them, the focus on the right (the left side is named already), and all of it in the window
        const lc = d && d.querySelector('.left-card'), rc = d && d.querySelector('.right-card');
        const lcr = lc ? lc.getBoundingClientRect() : null, rcr = rc ? rc.getBoundingClientRect() : null;
        res.cut_two_cards = !!lc && !!rc && !d.querySelector('button.more') && (d.querySelector('input.left-field') || {}).value === first.textContent.trim() && field().value === '' && rc.contains(field())
          && rc.classList.contains('focus') && !lc.classList.contains('focus') && /^\d+ ms$/.test(((d.querySelector('.spine .time') || {}).textContent || '').trim())
          && lcr.right <= rcr.left && Math.abs(lcr.top - rcr.top) < 1 && lcr.width > 100 && rcr.width > 100 && pr.left >= 0 && pr.right <= innerWidth;
        res.cut_popup_clear = !!pr && (pr.bottom <= lr.top + 0.5 || pr.top >= lr.bottom - 0.5) && lr.height > 0 && lr.top >= 0 && lr.bottom <= innerHeight;
        res.cut_popup_on_cursor = !!pr && cxc >= pr.left && cxc <= pr.right && Math.abs(ar.left + ar.width / 2 - cxc) <= 3;
        const hot = ln.querySelector('.hot-mark');
        res.cut_cursor_hot = !!hot && hot.getBoundingClientRect().width >= 3;
      }
      await typeEnter('zz');
      res.cut_popup_gone = !q('[role=dialog][aria-label^="New"]') && !lane('ipa').querySelector('.hot-mark');
      res.cut_named_one_edit = unsaved() === base + 1 && !field() && Array.from(lane('ipa').querySelectorAll('button.interval')).some(b => b.textContent.trim() === 'zz');
      key('z', { ctrlKey: true }); await sleep(300);
      res.cut_one_undo = unsaved() === base && boxes() === before;
      key('z', { ctrlKey: true, shiftKey: true }); await sleep(300);
      res.cut_redo = unsaved() === base + 1 && boxes() === before + 1;
      // F2 and Escape on the name of an interval cut earlier only close the field: the cut stays
      Array.from(lane('ipa').querySelectorAll('button.interval')).find(b => b.textContent.trim() === 'zz').click(); await sleep(300);
      key('F2'); await until('cut_rename', () => !!dlgLabel(), 3000);
      const cutRenameOpened = !!dlgLabel() && dlgLabel().value === 'zz';
      await dlgCancel();
      res.cut_escape_on_rename = cutRenameOpened && !dlgLabel() && unsaved() === base + 1 && boxes() === before + 1 && Array.from(lane('ipa').querySelectorAll('button.interval')).some(b => b.textContent.trim() === 'zz');
      // Escape: nothing is cut
      key('f'); key('f'); await sleep(200);
      key('Insert'); await until('cut_field2', () => !!field(), 3000);
      field().dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); await sleep(300);
      res.cut_escape_cuts_nothing = unsaved() === base + 1 && boxes() === before + 1 && !field();
      // the name as it opened: the interval stays, unlabeled
      key('f'); key('f'); await sleep(200);
      key('Insert'); await until('cut_field3', () => !!field(), 3000);
      field().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(300);
      res.cut_unlabeled_kept = unsaved() === base + 2 && boxes() === before + 2 && ghosts().length >= 1 && !field();
      // and F2 then Escape on that one, still unlabeled, leaves it too
      ghosts()[0].click(); await sleep(300);
      key('F2'); await until('cut_rename2', () => !!dlgLabel(), 3000);
      await dlgCancel();
      res.cut_escape_on_unlabeled = !dlgLabel() && unsaved() === base + 2 && boxes() === before + 2;
      key('z', { ctrlKey: true }); await sleep(300);
      res.cut_unlabeled_kept = res.cut_unlabeled_kept && unsaved() === base + 1;
      // saved: the file has one more, and the parts meet
      const recName = recSel().value;
      const filesBefore = counts(await (await fetch('/api/tiers/' + recName)).json());
      key('s', { ctrlKey: true });
      await until('cut_saved', () => !!q('dialog[open]') || /Saved/.test(((q('.toolbar .note') || {}).textContent) || ''), 8000);
      await until('cut_saved2', () => /Saved/.test(((q('.toolbar .note') || {}).textContent) || '') && !/unsaved/.test(stat()), 10000);
      await sleep(600);
      const served = await (await fetch('/api/tiers/' + recName)).json();
      const now = counts(served);
      const src2 = Object.keys(now).find(k => filesBefore[k] && now[k][0] === filesBefore[k][0] + 1 && now[k][1] === filesBefore[k][1]);
      const iv = src2 ? served.sets.find(x => x.source === src2).tiers.find(t => t.name === 'ipa').intervals : [];
      res.cut_saved = !!src2 && iv.some(x => x.text === 'zz') && iv.every((x, i) => i === 0 || x.t0_s === iv[i - 1].t1_s);
      // both sides named in the popup (design 22): the left card renames the interval that was cut, the right names the new one; Enter
      // keeps both as one step with the cut, and one Undo takes all of it back
      {
        const named = () => Array.from(lane('ipa').querySelectorAll('button.interval:not(.empty)'));
        const host = named()[named().length - 1];
        const was = host.textContent.trim();
        host.click(); await sleep(300);
        key('f'); key('f'); key('f'); await sleep(300);
        const n0 = boxes(); // the lane draws the intervals in view, and the click may have scrolled it
        key('Insert'); await until('two_field', () => !!field(), 3000);
        const lf = q('[role=dialog] input.left-field');
        res.two_left_was = !!lf && lf.value === was;
        // Play across plays both sides through Web Audio (W147): it shows Stop while it plays, and Play again when the sound has ended by
        // itself (the context's time ran), with nothing said against the sound
        // Web Audio starts only after a real gesture in WebKit (W147), and these clicks are not one: first, whether this window lets a
        // context run without one (a context of its own, closed again)
        let waRuns = false;
        try {
          const c = new (window.AudioContext || window.webkitAudioContext)();
          res.two_wa_resume = await Promise.race([c.resume().then(() => 'resolved', (e) => 'rejected ' + e), new Promise(r => setTimeout(() => r('timeout'), 3000))]);
          waRuns = res.two_wa_resume === 'resolved' && c.state === 'running';
          c.close();
        } catch (e) { res.two_wa_resume = String(e); }
        // Play across: where the window lets Web Audio run, it shows Stop while it plays and Play again when the sound ended by itself,
        // with nothing said against it; where it does not, the play ends by itself too, saying the system did not let it play (never a
        // Stop that stays). Either way the keyboard stays in the field.
        {
          const across = q('[role=dialog] button.play-across');
          const pressed = () => !!across && across.getAttribute('aria-pressed') === 'true';
          const said = () => q('[role=dialog] .sound');
          if (across) across.click();
          if (waRuns) await until('two_play_on', pressed, 2000);
          const wasOn = pressed();
          await until('two_play_off', () => !pressed() && (waRuns || !!said()), 8000);
          const text = said() ? said().textContent.trim() : '';
          res.two_play = (waRuns ? wasOn && !text : /^The sound did not start: the system did not let it play\. Press Play again\./.test(text)) && !pressed() && document.activeElement === field();
          if (text) res.two_play_said = text;
        }
        if (lf) { lf.value = 'yy'; lf.dispatchEvent(new Event('input', { bubbles: true })); }
        // the boundary moves from the popup (design 22 step 3): › and Alt+. 1 ms later each, Shift+‹ 10 ms earlier; the popup is the same
        // one throughout (it is not made again as the boundary moves), with what was typed in it, and the keyboard in the left field
        {
          // the spine shows whole ms, and a millisecond is a whole number of samples only at some rates: within a millisecond
          const at = () => parseFloat(((q('[role=dialog] .spine .time') || {}).textContent) || 'NaN');
          const t0 = at();
          if (lf) lf.focus();
          const later = q('[role=dialog] .nudge button.later');
          const earlier = q('[role=dialog] .nudge button.earlier');
          if (later) later.click();
          await sleep(150);
          if (lf) lf.dispatchEvent(new KeyboardEvent('keydown', { key: '.', code: 'Period', altKey: true, bubbles: true, cancelable: true }));
          await sleep(150);
          const t2 = at();
          if (earlier) earlier.dispatchEvent(new MouseEvent('click', { bubbles: true, shiftKey: true }));
          await sleep(150);
          const t3 = at();
          const same = q('[role=dialog] input.left-field') === lf;
          res.two_moved = !!later && !!earlier && Math.abs(t2 - t0 - 2) <= 1 && Math.abs(t3 - t0 + 8) <= 1 && t2 > t0 && t3 < t0 && same && !!lf && lf.value === 'yy' && document.activeElement === lf;
          if (!res.two_moved) res.two_moved_dbg = JSON.stringify({ t0, t2, t3, same, v: lf && lf.value, focus: document.activeElement && document.activeElement.className });
        }
        await typeEnter('ww');
        const texts = () => named().map(b => b.textContent.trim());
        const count = (t) => texts().filter(x => x === t).length;
        const k0 = count(was) + 1; // the label may be on other intervals too: the cut one was one of them (named() was read before the cut)
        res.two_named = !field() && count('yy') === 1 && count('ww') === 1 && boxes() === n0 + 1;
        key('z', { ctrlKey: true }); await sleep(300);
        res.two_one_undo = unsaved() === 0 && boxes() === n0 && count('yy') === 0 && count('ww') === 0 && count(was) === k0;
      }
      // a boundary that was there (W150, design 22 Q1): in Select a double click on its handle opens both sides in the two-card popup, not
      // Properties; › moves it and Escape puts it back; a label typed and Enter is one step, which one Undo takes back. In View a right click
      // at the edge of a label opens the same two cards to play only, and View stays View.
      {
        const ipa = () => lane('ipa');
        const dlg = () => q('[role=dialog].label-popup');
        const handles = () => Array.from(ipa().querySelectorAll('.boundary[role=slider]'));
        const h = handles().find(x => parseFloat(x.style.left) > 20 && parseFloat(x.style.left) < ipa().querySelector('.track').clientWidth - 20);
        const u0 = unsaved();
        const at0 = h ? h.getAttribute('aria-valuenow') : null;
        if (h) h.dispatchEvent(new MouseEvent('dblclick', { bubbles: true, cancelable: true }));
        await until('pair_open', () => !!dlg(), 3000);
        const d = dlg();
        const lf = d && d.querySelector('input.left-field');
        const rf = d && d.querySelector('input.right-field');
        res.pair_edit = !!d && !!lf && !!rf && /^Boundary in ipa/.test(d.getAttribute('aria-label') || '') && !q('dialog[open]') && !d.querySelector('button.more');
        // the side being named is lit and the other hatched (design 22 step 4), in the lane and over the signal, meeting at the boundary;
        // the focus moved to the other card swaps them
        const rect = (e) => e.getBoundingClientRect();
        const layers = () => Array.from(document.querySelectorAll('.sides-layer')).map(l => ({ lane: !!l.closest('.tier'), lit: rect(l.querySelector('.side-lit')), dim: rect(l.querySelector('.side-dim')) }));
        if (lf) lf.focus();
        await sleep(150);
        const onLeft = layers();
        if (rf) rf.focus();
        await sleep(150);
        const onRight = layers();
        const meet = (a, b) => Math.abs(a.right - b.left) <= 1.5;
        res.pair_sides = onLeft.length === 2 && onRight.length === 2 && onLeft.filter(x => x.lane).length === 1
          && onLeft.every(x => x.lit.width > 0 && x.dim.width > 0 && meet(x.lit, x.dim)) && onRight.every(x => meet(x.dim, x.lit))
          && Math.abs(onLeft[0].lit.right - onLeft[1].lit.right) <= 1.5;
        if (!res.pair_sides) res.pair_sides_dbg = JSON.stringify({ onLeft, onRight });
        const later = d && d.querySelector('.nudge button.later');
        if (later) { later.click(); await sleep(200); }
        const hNow = () => handles().find(x => x.getAttribute('aria-valuenow') !== at0 && Math.abs(Number(x.getAttribute('aria-valuenow')) - Number(at0)) <= 2);
        const moved = !!hNow();
        if (lf) { lf.focus(); lf.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); }
        await sleep(300);
        res.pair_escape = moved && !dlg() && unsaved() === u0 && !hNow();
        res.pair_sides_gone = !document.querySelector('.sides-layer');
        if (!res.pair_escape) res.pair_dbg = JSON.stringify({ moved, open: !!dlg(), u: unsaved(), u0, at0 });
        // again, and this time a label kept
        const h2 = handles().find(x => x.getAttribute('aria-valuenow') === at0);
        if (h2) h2.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true }));
        await until('pair_open2', () => !!dlg(), 3000);
        const rf2 = dlg() && dlg().querySelector('input.right-field');
        if (rf2) { rf2.value = 'qq'; rf2.dispatchEvent(new Event('input', { bubbles: true })); rf2.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); }
        await sleep(300);
        const named = () => Array.from(ipa().querySelectorAll('button.interval')).filter(b => b.textContent.trim() === 'qq').length;
        const kept = !dlg() && named() === 1 && unsaved() === u0 + 1;
        key('z', { ctrlKey: true }); await sleep(300);
        res.pair_kept = kept && named() === 0 && unsaved() === u0;
        // View: the same two cards, only to play
        if (isEditing() && unsaved() === 0) { toggleMode(); await sleep(500); }
        const box = Array.from(ipa().querySelectorAll('button.interval:not(.clipped)')).find(b => parseFloat(b.style.left) > 20 && parseFloat(b.style.width) > 30);
        if (box) { const r = box.getBoundingClientRect(); box.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: r.left + 1, clientY: r.top + 5 })); }
        await until('pair_view', () => !!dlg(), 3000);
        const v = dlg();
        res.pair_view = !isEditing() && !!v && !v.querySelector('input') && !!v.querySelector('.left-text') && !!v.querySelector('.right-text') && !!v.querySelector('button.play-across') && !!v.querySelector('button.close') && !v.querySelector('.nudge');
        if (!res.pair_view) res.pair_view_dbg = JSON.stringify({ editing: isEditing(), box: !!box, open: !!v, u: unsaved() });
        const close = v && v.querySelector('button.close');
        if (close) { close.click(); await sleep(300); }
        res.pair_view_closed = !dlg() && !isEditing() && unsaved() === 0;
        if (!isEditing()) { toggleMode(); await sleep(500); }
        if (q('.tier[data-tier=ipa]') && !lane('ipa').classList.contains('editing')) { const c = lane('ipa').querySelector('button.tier-name.choose'); if (c) { c.click(); await sleep(300); } }
      }
      // leave a landmark selected, in its lane, as the next check expects
      key('f', { ctrlKey: true });
      await until('cut_bar', () => !!q('[role=search]'), 3000);
      const fb = q('[role=search] input.text:not(.with)');
      const sb = q('[role=search] select'); sb.value = 'LM'; sb.dispatchEvent(new Event('change', { bubbles: true }));
      fb.value = '.'; fb.dispatchEvent(new Event('input', { bubbles: true })); await sleep(200);
      fb.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(400);
      fb.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); await sleep(150);
    }
    // Merging: the selected interval with the one after it (Ctrl+J or the Merge button, Edit mode). With two labels that
    // differ the reader is asked which is kept; one step to undo; Cancel changes nothing; the last interval has none after.
    {
      const q = (sel) => document.querySelector(sel);
      const lane = (name) => q('.tier[data-tier=' + name + ']');
      const stat = () => (q('.toolbar .status') || {}).textContent || '';
      const unsaved = () => Number(((stat().match(/(\d+) unsaved edit/) || [])[1]) || 0);
      const key = (k, extra) => window.dispatchEvent(new KeyboardEvent('keydown', Object.assign({ key: k, bubbles: true, cancelable: true }, extra || {})));
      const all = () => Array.from(lane('ipa').querySelectorAll('button.interval'));
      const dlg = () => q('dialog[open]');
      if (!isEditing()) toggleMode();
      await sleep(300);
      const btn = (t) => Array.from(document.querySelectorAll('.toolbar button')).find(b => tbName(b) === t);
      res.merge_buttons = !!btn('Insert tool') && !!btn('Merge') && !btn('Split') && !btn('Add') && !Array.from(document.querySelectorAll('.toolbar button')).some(b => /Cut interval/.test(b.textContent));
      const base = unsaved(), before = all().length;
      const [a, b] = all(); const ta = a.textContent.trim(), tb = b.textContent.trim();
      a.click(); await sleep(300);
      key('j', { ctrlKey: true }); await until('merge_dialog', () => !!dlg(), 3000);
      res.merge_asks_which = !!dlg() && ta !== tb && dlg().textContent.includes(ta) && dlg().textContent.includes(tb) && unsaved() === base && all().length === before;
      dlg().querySelector('[data-choice=cancel]').click(); await sleep(300);
      res.merge_cancel_changes_nothing = !dlg() && unsaved() === base && all().length === before;
      all()[0].click(); await sleep(300);
      key('j', { ctrlKey: true }); await until('merge_dialog2', () => !!dlg(), 3000);
      dlg().querySelector('[data-choice=join]').click(); await sleep(400);
      res.merge_joined = all().length === before - 1 && unsaved() > base && all()[0].textContent.trim() === ta + ' ' + tb;
      key('z', { ctrlKey: true }); await sleep(300);
      res.merge_one_undo = all().length === before && unsaved() === base && all()[0].textContent.trim() === ta && all()[1].textContent.trim() === tb;
      key('z', { ctrlKey: true, shiftKey: true }); await sleep(300);
      res.merge_redo = all().length === before - 1 && all()[0].textContent.trim() === ta + ' ' + tb;
      key('z', { ctrlKey: true }); await sleep(300);
      // while the question is open the page's shortcuts wait: a redo behind it changes nothing
      all()[0].click(); await sleep(300);
      key('j', { ctrlKey: true }); await until('merge_dialog3', () => !!dlg(), 3000);
      key('z', { ctrlKey: true, shiftKey: true }); key('j', { ctrlKey: true }); await sleep(400);
      res.merge_modal_isolated = !!dlg() && all().length === before && unsaved() === base;
      dlg().querySelector('[data-choice=cancel]').click(); await sleep(300);
      // the last interval has no interval after it
      const last = all()[all().length - 1]; last.click(); await sleep(300);
      key('j', { ctrlKey: true }); await sleep(300);
      res.merge_last_refused = !dlg() && /no interval follows/.test(stat()) && all().length === before && unsaved() === base;
    }
    // A boundary stops at a landmark rather than leave it outside the interval the schema says must hold it: with the
    // interval after the boundary unlabeled (it cannot take the landmark), the end of the interval that holds the
    // landmark may not go before it. Labelled again, it can.
    {
      const q = (sel) => document.querySelector(sel);
      const lane = (name) => q('.tier[data-tier=' + name + ']');
      const stat = () => (q('.toolbar .status') || {}).textContent || '';
      const unsaved = () => Number(((stat().match(/(\d+) unsaved edit/) || [])[1]) || 0);
      const key = (k, extra) => window.dispatchEvent(new KeyboardEvent('keydown', Object.assign({ key: k, bubbles: true, cancelable: true }, extra || {})));
      const ivs = () => Array.from(lane('ipa').querySelectorAll('button.interval:not(.empty)'));
      const rectOf = (el) => el.getBoundingClientRect();
      const field = () => document.querySelector('[role=dialog] input.label-field');
      if (!isEditing()) toggleMode();
      await sleep(300);
      // a landmark, selected with the find bar, and where it is
      key('f', { ctrlKey: true });
      await until('strand_bar', () => !!q('[role=search]'), 3000);
      const fb = q('[role=search] input.text:not(.with)');
      const sb = q('[role=search] select'); sb.value = 'LM'; sb.dispatchEvent(new Event('change', { bubbles: true }));
      const want = { Aa: false, Whole: false, '.*': true };
      Array.from(document.querySelectorAll('[role=search] button.toggle')).forEach(b => { if ((b.getAttribute('aria-pressed') === 'true') !== want[b.textContent.trim()]) b.click(); });
      fb.value = '.'; fb.dispatchEvent(new Event('input', { bubbles: true })); await sleep(200);
      fb.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(500);
      fb.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); await sleep(200);
      const lmH = (document.querySelector('.pointlane[data-tier=LM] .handle.picked') || document.querySelector('.pointlane[data-tier=LM] .handle'));
      const lmMs = parseFloat(lmH.getAttribute('aria-valuetext'));
      const lmX = rectOf(lmH).left + rectOf(lmH).width / 2;
      const holder = () => ivs().find(b => rectOf(b).left <= lmX && lmX < rectOf(b).right);
      const after = (b) => ivs().find(o => Math.abs(rectOf(o).left - rectOf(b).right) < 1.5);
      const endHandle = (b) => Array.from(lane('ipa').querySelectorAll('.boundary[role=slider]')).find(h => Math.abs(rectOf(h).left + rectOf(h).width / 2 - rectOf(b).right) < 3);
      const base = unsaved();
      holder().click(); await sleep(300);
      const lowBefore = Number(endHandle(holder()).getAttribute('aria-valuemin'));
      // the interval after is made unlabeled: it can no longer take the landmark
      after(holder()).click(); await sleep(300);
      key('F2'); await until('strand_field', () => !!dlgLabel(), 3000);
      await dlgOk('');
      holder().click(); await sleep(300);
      const h = endHandle(holder());
      const lowAfter = Number(h.getAttribute('aria-valuemin'));
      res.strand_room = lowAfter > lowBefore && Math.abs(lowAfter - lmMs) <= 1.5;
      // dragged past it, the boundary stops at the landmark (as at any limit)
      const hr = rectOf(h), x0 = hr.left + hr.width / 2;
      const nowBefore = Number(h.getAttribute('aria-valuenow'));
      fire(h, 'pointerdown', x0); fire(h, 'pointermove', lmX - 60); await sleep(200); fire(h, 'pointerup', lmX - 60); await sleep(400);
      const nowAfter = Number(h.getAttribute('aria-valuenow'));
      res.strand_stops_at_landmark = nowAfter < nowBefore && Math.abs(nowAfter - lmMs) <= 1.5;
      // put everything back: the room is the neighbours' again
      for (let i = 0; i < 6 && unsaved() > base; i++) { key('z', { ctrlKey: true }); await sleep(250); }
      holder().click(); await sleep(300);
      res.strand_room_back = unsaved() === base && Number(endHandle(holder()).getAttribute('aria-valuemin')) === lowBefore;
      // and the other way: with the interval BEFORE the holder unlabeled, the start of the holder may not go past the landmark
      const before = (b) => ivs().find(o => Math.abs(rectOf(o).right - rectOf(b).left) < 1.5);
      const startHandle = (b) => Array.from(lane('ipa').querySelectorAll('.boundary[role=slider]')).find(hh => Math.abs(rectOf(hh).left + rectOf(hh).width / 2 - rectOf(b).left) < 3);
      let startOk = false;
      if (holder() && before(holder())) {
        holder().click(); await sleep(300);
        const highBefore = Number(startHandle(holder()).getAttribute('aria-valuemax'));
        before(holder()).click(); await sleep(300);
        key('F2'); await until('strand_field2', () => !!dlgLabel(), 3000);
        await dlgOk('');
        holder().click(); await sleep(300);
        const highAfter = Number(startHandle(holder()).getAttribute('aria-valuemax'));
        startOk = highAfter < highBefore && Math.abs(highAfter - lmMs) <= 1.5;
        for (let i = 0; i < 4 && unsaved() > base; i++) { key('z', { ctrlKey: true }); await sleep(250); }
        holder().click(); await sleep(300);
        startOk = startOk && unsaved() === base && Number(startHandle(holder()).getAttribute('aria-valuemax')) === highBefore;
      }
      res.strand_other_way = startOk;
      // a lane the rule also names may hold the landmark: in xsampa (named by "[ix]*", with ipa, which holds it), the
      // same unlabeled neighbour limits nothing, because the landmark is not stranded
      const xs = () => Array.from(lane('xsampa').querySelectorAll('button.interval:not(.empty)'));
      const xHolder = () => xs().find(b => rectOf(b).left <= lmX && lmX < rectOf(b).right);
      const xAfter = (b) => xs().find(o => Math.abs(rectOf(o).left - rectOf(b).right) < 1.5);
      const xEnd = (b) => Array.from(lane('xsampa').querySelectorAll('.boundary[role=slider]')).find(hh => Math.abs(rectOf(hh).left + rectOf(hh).width / 2 - rectOf(b).right) < 3);
      const xField = () => document.querySelector('[role=dialog] input.label-field');
      let heldOk = false;
      if (xHolder() && xAfter(xHolder())) {
        xHolder().click(); await sleep(300);
        const lowX0 = Number(xEnd(xHolder()).getAttribute('aria-valuemin'));
        xAfter(xHolder()).click(); await sleep(300);
        key('F2'); await until('strand_xfield', () => !!dlgLabel(), 3000);
        await dlgOk('');
        xHolder().click(); await sleep(300);
        const lowX1 = Number(xEnd(xHolder()).getAttribute('aria-valuemin'));
        heldOk = lowX1 === lowX0 && lowX0 < lmMs - 1.5;
        for (let i = 0; i < 4 && unsaved() > base; i++) { key('z', { ctrlKey: true }); await sleep(250); }
        heldOk = heldOk && unsaved() === base;
      }
      res.strand_held_elsewhere = heldOk;
      // leave a landmark selected, in its lane, as the next check expects
      key('f', { ctrlKey: true });
      await until('strand_bar2', () => !!q('[role=search]'), 3000);
      const fb2 = q('[role=search] input.text:not(.with)');
      fb2.value = '.'; fb2.dispatchEvent(new Event('input', { bubbles: true })); await sleep(200);
      fb2.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(400);
      fb2.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); await sleep(150);
    }
    // Where nested lanes disagree: the schema says ipa and xsampa are siblings (one segmentation shown twice). Moving a
    // boundary of one alone, 10 ms, makes a disagreement: the Nesting button counts it, the bar goes through them as search
    // results are gone through (F8, wrapping, each said in words), zoom to each if asked; undone, it is gone. With the schema
    // saying nesting_check: enforced, a save asks first (Cancel saves nothing, "Go to the first" opens the bar, "Save
    // anyway" saves).
    {
      const q = (sel) => document.querySelector(sel);
      const lane = (name) => q('.tier[data-tier=' + name + ']');
      const stat = () => (q('.toolbar .status') || {}).textContent || '';
      const unsaved = () => Number(((stat().match(/(\d+) unsaved edit/) || [])[1]) || 0);
      const key = (k, extra) => window.dispatchEvent(new KeyboardEvent('keydown', Object.assign({ key: k, bubbles: true, cancelable: true }, extra || {})));
      const nesting = () => Number((((q('.toolbar button.checksbtn') || {}).dataset) || {}).nesting || 0);
      const bar = () => q('[role=region][aria-label="Nesting check"]');
      const sentence = () => ((bar() || {}).querySelector ? (bar().querySelector('.sentence') || {}).textContent : null) || '';
      const summary = () => ((bar() || {}).querySelector ? (bar().querySelector('.summary') || {}).textContent : null) || '';
      if (!isEditing()) toggleMode();
      await sleep(300);
      const base = unsaved();
      const n0 = nesting();
      res.nest_button = !!q('.toolbar button.checksbtn') && !q('.toolbar button.nesting');
      const ivs = () => Array.from(lane('ipa').querySelectorAll('button.interval:not(.empty)'));
      const first = ivs()[1] || ivs()[0];
      first.click(); await sleep(300);
      const r = first.getBoundingClientRect();
      const handle = Array.from(lane('ipa').querySelectorAll('.boundary[role=slider]')).find(h => Math.abs(h.getBoundingClientRect().left + h.getBoundingClientRect().width / 2 - r.right) < 3);
      handle.focus();
      // 1 ms off is within the tolerance (2 ms): not a disagreement
      handle.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', ctrlKey: true, bubbles: true, cancelable: true })); await sleep(400);
      res.nest_within_tolerance = nesting() === n0 && unsaved() === base + 1;
      handle.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', shiftKey: true, ctrlKey: true, bubbles: true, cancelable: true })); await sleep(400);
      const n1 = nesting();
      res.nest_counts_it = n1 === n0 + 1 && unsaved() === base + 1; // two nudges, one boundary: one edit
      q('.toolbar button.checksbtn').click(); await sleep(300);
      q('.toolbar [data-step=nesting]').click(); await sleep(300);
      res.nest_bar_open = !!bar() && /\d+ (of \d+ )?disagreement/.test(summary());
      // through them: each said in words, all different, and round again
      const said = [];
      for (let i = 0; i < n1; i++) { key('F8'); await sleep(350); said.push(sentence()); }
      const distinct = new Set(said).size;
      key('F8'); await sleep(350);
      res.nest_goes_through = n1 >= 1 && said.every(t => /nearest boundary of (ipa|xsampa) is [\d.]+ ms (before|after)|has no boundary/.test(t)) && distinct === n1 && sentence() === said[0];
      key('F8', { shiftKey: true }); await sleep(350);
      res.nest_back = n1 === 1 ? sentence() === said[0] : sentence() === said[n1 - 1];
      // zoom to it
      const spp0 = sppOf();
      bar().querySelector('input[type=checkbox]').click(); await sleep(100);
      key('F8'); await sleep(500);
      res.nest_zoom = sppOf() < spp0;
      bar().querySelector('input[type=checkbox]').click(); await sleep(100);
      // undone, it is gone
      for (let i = 0; i < 4 && unsaved() > base; i++) { key('z', { ctrlKey: true }); await sleep(300); }
      res.nest_undone = nesting() === n0 && unsaved() === base;
      bar().querySelector('button.close').click(); await sleep(200);
      res.nest_bar_closed = !bar();
      // enforced: a save asks first
      let enforcedOk = false;
      if (unsaved() === 0) {
        const schema = 'schema: 1\ncontain:\n  - {child: loose, parent: ipa}\n  - {child: LM, parent: ipa}\n  - {child: LM, parent: "[ix]*"}\nsiblings:\n  - [ipa, xsampa]\nempty_means:\n  - {lane: ipa, means: silence}\n';
        const recSel0 = recSel();
        const here = recSel0.value, other = Array.from(recSel0.options).map(o => o.value).find(v => v !== here);
        const reload = async (schemaText) => {
          await fetch('/__check/schema', { method: 'POST', body: schemaText });
          await pickRec(other);
          await until('nest_other', () => recSel0.value === other && lane('ipa') && lane('ipa').querySelectorAll('button.interval').length > 0, 10000);
          await sleep(500);
          await pickRec(here);
          await until('nest_here', () => recSel0.value === here && lane('ipa') && lane('ipa').querySelectorAll('button.interval').length > 0, 10000);
          await sleep(700);
        };
        // no lanes related, declared or inferred: there is nothing to list, and no button
        await reload('schema: 1\ninfer: {nesting: false, min_share: 0.8}\n');
        res.nest_none_no_button = !q('.toolbar button.checksbtn');
        await reload(schema + 'nesting_check: enforced\n');
        res.nest_enforced_shown = nesting() >= 0;
        if (!isEditing()) toggleMode();
        await sleep(300);
        const f2 = ivs()[1] || ivs()[0];
        f2.click(); await sleep(300);
        const r2 = f2.getBoundingClientRect();
        const h2 = Array.from(lane('ipa').querySelectorAll('.boundary[role=slider]')).find(h => Math.abs(h.getBoundingClientRect().left + h.getBoundingClientRect().width / 2 - r2.right) < 3);
        h2.focus();
        h2.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', shiftKey: true, ctrlKey: true, bubbles: true, cancelable: true })); await sleep(400);
        const dirty = unsaved();
        key('s', { ctrlKey: true });
        await until('nest_dialog', () => !!q('dialog[open]'), 4000);
        const title = (q('dialog[open] h2') || {}).textContent;
        q('dialog[open] [data-choice=cancel]').click(); await sleep(300);
        const cancelled = !q('dialog[open]') && unsaved() === dirty;
        key('s', { ctrlKey: true });
        await until('nest_dialog2', () => !!q('dialog[open]'), 4000);
        q('dialog[open] [data-choice=show]').click(); await sleep(500);
        const shown = !!bar() && unsaved() === dirty && sentence() !== '';
        bar().querySelector('button.close').click(); await sleep(200);
        key('s', { ctrlKey: true });
        await until('nest_dialog3', () => !!q('dialog[open]'), 4000);
        q('dialog[open] [data-choice=save]').click();
        await until('nest_saved', () => !/unsaved/.test(stat()) && /Saved/.test(((q('.toolbar .note') || {}).textContent) || ''), 10000).catch(() => {});
        await sleep(500);
        enforcedOk = title === 'Save with nesting disagreements?' && cancelled && shown && unsaved() === 0;
        // advice again
        await reload(schema);
        // and with the schema saying advice (or nothing), a save asks nothing about it
        if (!isEditing()) toggleMode();
        await sleep(300);
        const f3 = ivs()[1] || ivs()[0];
        f3.click(); await sleep(300);
        const r3 = f3.getBoundingClientRect();
        const h3 = Array.from(lane('ipa').querySelectorAll('.boundary[role=slider]')).find(h => Math.abs(h.getBoundingClientRect().left + h.getBoundingClientRect().width / 2 - r3.right) < 3);
        h3.focus();
        h3.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', shiftKey: true, ctrlKey: true, bubbles: true, cancelable: true })); await sleep(400);
        key('s', { ctrlKey: true });
        await sleep(600);
        const asked = !!q('dialog[open]') && /nesting/i.test((q('dialog[open] h2') || {}).textContent || '');
        await until('nest_advice_saved', () => !/unsaved/.test(stat()) && /Saved/.test(((q('.toolbar .note') || {}).textContent) || ''), 10000).catch(() => {});
        res.nest_advice_saves = !asked && unsaved() === 0;
      }
      res.nest_enforced_asks = enforcedOk;
      // leave a landmark selected, in its lane, in Edit mode (a recording opened again is viewed), as the next check expects
      if (!isEditing()) toggleMode();
      await sleep(300);
      key('f', { ctrlKey: true });
      await until('nest_bar2', () => !!q('[role=search]'), 3000);
      const fb = q('[role=search] input.text:not(.with)');
      const sb = q('[role=search] select'); sb.value = 'LM'; sb.dispatchEvent(new Event('change', { bubbles: true }));
      fb.value = '.'; fb.dispatchEvent(new Event('input', { bubbles: true })); await sleep(200);
      fb.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(400);
      fb.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); await sleep(150);
    }
    {
      // Change a label that is already there, without the cursor on it (F2): the popup points at the item's own
      // start, the item is marked there, the cursor stays where it is, and one edit is made. An interval, last of the checks that
      // count on the selection and the view, and then a landmark is selected again for the ones that follow.
      {
        const q = (sel) => document.querySelector(sel);
        const lane = (name) => q('.tier[data-tier=' + name + ']');
        const stat = () => (q('.toolbar .status') || {}).textContent || '';
        const unsaved = () => Number(((stat().match(/(\d+) unsaved edit/) || [])[1]) || 0);
        const key = (k, extra) => window.dispatchEvent(new KeyboardEvent('keydown', Object.assign({ key: k, bubbles: true, cancelable: true }, extra || {})));
        if (!isEditing()) toggleMode();
        await sleep(300);
        const cursorAt = () => (q('.timelane .value') || {}).textContent;
        const lane2 = q('.tier[data-tier=ipa]');
        // an interval whose start is in view, so that the view is not moved by the popup, and that the cursor can be well away from
        const tr = lane2.querySelector('.track').getBoundingClientRect();
        const ivl = Array.from(lane2.querySelectorAll('button.interval:not(.empty)')).filter((b) => { const r = b.getBoundingClientRect(); return r.left > tr.left + 15 && r.left < tr.right - 250; })[0];
        ivl.click(); await sleep(400);
        const startX = ivl.getBoundingClientRect().left, was = ivl.textContent.trim();
        key('F'); key('F'); key('F'); await sleep(500);
        const c0 = cursorAt(), base2 = unsaved();
        key('F2');
        await until('rn_iv', () => !!dlgLabel(), 3000);
        const d = dlgLabel() && dlgLabel().closest('dialog');
        res.rn_interval_popup = !!d && /^ipa$/.test((d.querySelector('h2') || {}).textContent || '') && dlgLabel().value === was && document.activeElement === dlgLabel();
        res.rn_points_at_item = !!d && d.matches(':modal') && !!d.querySelector('input.begin') && !!d.querySelector('input.end');
        await dlgOk('rn2');
        res.rn_interval_done = cursorAt() === c0 && !q('dialog[open]') && unsaved() === base2 + 1 && Array.from(lane2.querySelectorAll('button.interval')).some(b => b.textContent.trim() === 'rn2');
        key('z', { ctrlKey: true }); await sleep(300);
        res.rn_interval_undone = unsaved() === base2;
        // The Begin field: the start of the interval, in ms. A place it may not have is refused with the limits; one it may have moves the
        // start (in this lane only), the cursor stays, it is one step to undo, and opening the dialog again shows the new place; undone, the old.
        {
          const popup = async (name) => { key('F2'); await until(name, () => !!dlgLabel(), 3000); return dlgLabel().closest('dialog'); };
          const typeIn = (d, sel, v) => { const f = d.querySelector(sel); f.value = v; f.dispatchEvent(new Event('input', { bubbles: true })); return f; };
          const submit = async (d) => { d.querySelector('form').requestSubmit(); await sleep(400); };
          let d = await popup('rn_time_popup');
          const t0 = parseFloat(d.querySelector('input.begin').value);
          res.rn_time_shown = !d.querySelector('input.begin').readOnly && Number.isFinite(t0);
          typeIn(d, 'input.begin', String(t0 + 1000000));
          await sleep(200);
          const alert = (d.querySelector('.message') || {}).textContent || '';
          const lim = alert.match(/between ([\d.]+) and ([\d.]+) ms/);
          res.rn_time_refused = !!lim && d.querySelector('button.ok').disabled && unsaved() === base2;
          const target = lim ? (parseFloat(lim[2]) - t0 > 4 ? (t0 + parseFloat(lim[2])) / 2 : (t0 + parseFloat(lim[1])) / 2) : t0;
          typeIn(d, 'input.begin', target.toFixed(2));
          await sleep(200);
          await submit(d);
          res.rn_time_moved = !q('dialog[open]') && unsaved() > base2 && cursorAt() === c0;
          d = await popup('rn_time_popup2');
          // a place is a whole sample (0.0625 ms at 16 kHz): what was typed, to within half of one
          res.rn_time_new_place = Math.abs(parseFloat(d.querySelector('input.begin').value) - target) < 0.04;
          await dlgCancel();
          key('z', { ctrlKey: true }); await sleep(300);
          res.rn_time_one_undo = unsaved() === base2;
          d = await popup('rn_time_popup3');
          res.rn_time_undone = Math.abs(parseFloat(d.querySelector('input.begin').value) - t0) < 0.011;
          await dlgCancel();
        }
        key('B'); key('B'); key('B'); await sleep(400); // the cursor back where it was
      }
      // A right click on an interval changes its label in Edit mode, with the cursor where it was; in View the dialog is read-only, to play, and it stays View. The
      // browser's own menu is kept away on the page, and left alone in a field and for Shift.
      {
        const q = (sel) => document.querySelector(sel);
        const cursorAt = () => (q('.timelane .value') || {}).textContent;
        const lane2 = q('.tier[data-tier=ipa]');
        const tr = lane2.querySelector('.track').getBoundingClientRect();
        const ivl = Array.from(lane2.querySelectorAll('button.interval:not(.empty)')).filter((b) => { const r = b.getBoundingClientRect(); return r.left > tr.left + 15 && r.left < tr.right - 250; })[0];
        if (isEditing()) toggleMode();
        await sleep(300);
        const c0 = cursorAt();
        const inView = new MouseEvent('contextmenu', { bubbles: true, cancelable: true });
        ivl.dispatchEvent(inView);
        await sleep(300);
        res.rc_view = inView.defaultPrevented && !isEditing() && !!dlgLabel() && dlgLabel().readOnly && !q('dialog[open] button.ok') && !!q('dialog[open] button.play') && cursorAt() === c0;
        // from there to the two cards of its boundary, to play only
        const bb = q('dialog[open] button.boundary-end') || q('dialog[open] button.boundary-start');
        if (bb) bb.click();
        await sleep(600);
        res.rc_view_boundary = !!bb && !q('dialog[open]') && !!q('.label-popup') && !isEditing();
        const shut = q('.label-popup button.close') || Array.from(document.querySelectorAll('.label-popup button')).find((b) => b.textContent.trim() === 'Close');
        if (shut) shut.click();
        toggleMode();
        await sleep(300);
        const ev = new MouseEvent('contextmenu', { bubbles: true, cancelable: true });
        ivl.dispatchEvent(ev);
        await until('rc_popup', () => !!dlgLabel(), 3000);
        res.rc_interval = ev.defaultPrevented && isEditing() && !!dlgLabel() && document.activeElement === dlgLabel() && cursorAt() === c0;
        await dlgCancel();
        const onPage = new MouseEvent('contextmenu', { bubbles: true, cancelable: true });
        q('main header h1').dispatchEvent(onPage);
        const shifted = new MouseEvent('contextmenu', { bubbles: true, cancelable: true, shiftKey: true });
        q('main header h1').dispatchEvent(shifted);
        res.rc_menu_kept_away = onPage.defaultPrevented === true && shifted.defaultPrevented === false;
      }
      // The keys dialog is a dialog of the page: never bigger than the window, with a close button, and ? closes it as it opens it.
      {
        const q = (sel) => document.querySelector(sel);
        window.dispatchEvent(new KeyboardEvent('keydown', { key: '?', bubbles: true, cancelable: true }));
        await until('keys_open', () => !!q('dialog[open]'), 3000);
        const dlg = q('dialog[open]'), r = dlg ? dlg.getBoundingClientRect() : null;
        res.keys_bounded = !!r && r.left >= 0 && r.top >= 0 && r.right <= innerWidth && r.bottom <= innerHeight && r.width <= innerWidth && r.height <= innerHeight;
        res.keys_close_button = !!dlg && !!dlg.querySelector('.actions button.close') && document.activeElement === dlg.querySelector('button.close');
        dlg.querySelector('button.close').click(); await sleep(300);
        res.keys_closed_by_button = !q('dialog[open]');
        window.dispatchEvent(new KeyboardEvent('keydown', { key: '?', bubbles: true, cancelable: true }));
        await until('keys_open2', () => !!q('dialog[open]'), 3000);
        q('dialog[open]').dispatchEvent(new KeyboardEvent('keydown', { key: '?', bubbles: true, cancelable: true })); await sleep(300);
        res.keys_closed_by_question_mark = !q('dialog[open]');
        res.keys_page_intact = !!q('main header h1') && !!q('.tier[data-tier=ipa]');
      }
      // a landmark selected again, in its lane, as the close checks need its handle
      {
        const q = (sel) => document.querySelector(sel);
        const key = (k, extra) => window.dispatchEvent(new KeyboardEvent('keydown', Object.assign({ key: k, bubbles: true, cancelable: true }, extra || {})));
        key('f', { ctrlKey: true });
        await until('rn_bar', () => !!q('[role=search]'), 3000);
        const fb = q('[role=search] input.text:not(.with)');
        const sb = q('[role=search] select'); sb.value = 'LM'; sb.dispatchEvent(new Event('change', { bubbles: true }));
        fb.value = '.'; fb.dispatchEvent(new Event('input', { bubbles: true })); await sleep(200);
        fb.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); await sleep(400);
        fb.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })); await sleep(150);
      }
    }
    // Closing the window with an edit not saved: the shell refuses, the page asks; Cancel leaves the
    // window and the edit as they are; and, after the report is sent, "Close without saving" closes the window
    // (the shell notes that it did, in the report).
    const edited = (document.querySelector('.pointlane[data-tier=LM] .handle.picked') || document.querySelector('.pointlane[data-tier=LM] .handle')); edited.focus();
    edited.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true }));
    await sleep(400);
    res.close_dirty = /unsaved/.test((document.querySelector('.toolbar .status') || {}).textContent || '');
    // With edits not saved, taking the annotations off the page asks first (their toolbar, and its Save, goes with them): "There are pending
    // annotations", and Undo and hide, or Cancel. Cancel changes nothing.
    {
      const q = (sel) => document.querySelector(sel);
      const wait = (ms) => new Promise(r => setTimeout(r, ms));
      if (isEditing()) { toggleMode(); await wait(400); } // viewing again, with the edit still not saved
      q('button[aria-haspopup=menu]').click();
      await wait(200);
      const p = q('[data-preset="Waveform only"]');
      if (p) p.click();
      await until('hide_dialog', () => !!q('dialog[open]'), 3000);
      const hd = q('dialog[open]');
      res.hide_title = hd ? (hd.querySelector('h2') || {}).textContent : null;
      res.hide_choices = hd ? Array.from(hd.querySelectorAll('[data-choice]')).map(b => b.getAttribute('data-choice') + ':' + b.textContent.trim().split('\n')[0].trim()) : [];
      if (hd) hd.querySelector('[data-choice=cancel]').click();
      await wait(400);
      res.unsaved_keeps_annotations = !isEditing() && !!q('.tier[data-tier=ipa]') && !!q('.toolbar button.save') && /unsaved/.test((q('.toolbar .status') || {}).textContent || '');
    }
    await fetch('/__check/close', { method: 'POST' });
    await until('close_dialog', () => !!document.querySelector('dialog[open]'), 6000);
    const cd = document.querySelector('dialog[open]');
    res.close_title = cd ? (cd.querySelector('h2') || {}).textContent : null;
    res.close_choices = cd ? Array.from(cd.querySelectorAll('[data-choice]')).map(b => b.getAttribute('data-choice')) : [];
    if (cd) cd.querySelector('[data-choice=cancel]').click();
    await sleep(4000); // longer than the shell's time limit for a page that does not answer
    res.close_kept = !document.querySelector('dialog[open]') && /unsaved/.test((document.querySelector('.toolbar .status') || {}).textContent || '');
    // Several views of the page (design 15, WS1): Add view opens another card on the same recording; the keyboard acts on the active card;
    // an annotation is edited in one card at a time; the close question counts every card; Ctrl+S saves the active card only.
    try {
      const q = (s, r) => (r || document).querySelector(s);
      const qa = (s, r) => Array.from((r || document).querySelectorAll(s));
      const wait = (ms) => new Promise(r => setTimeout(r, ms));
      const cards = () => qa('section.card');
      const curOf = (c) => ((q('.timelane .value', c) || {}).textContent || '');
      const statOf = (c) => ((q('.toolbar .status', c) || {}).textContent || '');
      const keyW = (k, extra) => window.dispatchEvent(new KeyboardEvent('keydown', Object.assign({ key: k, bubbles: true, cancelable: true }, extra || {})));
      const activate = async (c) => { c.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true })); await wait(150); };
      const goTo = async (c, ms) => {
        await activate(c);
        for (let i = 0; i < 300; i++) { const v = parseFloat(curOf(c)); if (Math.abs(v - ms) < 5) break; const d = ms - v; keyW(d > 0 ? (d >= 50 ? 'F' : 'f') : (d <= -50 ? 'B' : 'b')); await wait(25); }
      };
      // the bar across the top is the window's: the mark, Add view, the keys list, then the theme; a view's header has neither button
      res.mc_bar = qa('header.bar > *').map(e => (e.getAttribute('aria-label') || e.textContent || '').trim()).filter(t => t).join('|').replace(/\s+/g, ' ').startsWith('mxklab|Add view|? keys|') && !qa('section.card header button').some(b => /Add view|keys/.test(b.textContent));
      q('header.bar button.help').click(); await wait(400);
      res.mc_bar_keys = qa('dialog[open]').length === 1 && /Keyboard commands/.test((q('dialog[open] h2') || {}).textContent || '');
      q('dialog[open] button.close').click(); await wait(300);
      // print: Print and Ctrl+P ask the platform to print the page, once each. While it is got ready the page is light, with a legend under
      // each view; afterprint puts it back. The window's own controls are marked to stay off paper
      {
        let prints = 0; const realPrint = window.print; window.print = () => { prints++; };
        const chosen = document.documentElement.getAttribute('data-theme');
        qa('header.bar button').find(b => b.textContent.trim() === 'Print').click();
        await until('mc_print_called', () => prints === 1, 4000);
        res.mc_print_light = document.documentElement.getAttribute('data-theme') === 'light' && qa('section.card .legend').length === cards().length && /Hz/.test((q('section.card .legend') || {}).textContent || '');
        window.dispatchEvent(new Event('afterprint')); await wait(400);
        res.mc_print_restored = document.documentElement.getAttribute('data-theme') === chosen && qa('section.card .legend').length === 0 && document.documentElement.style.zoom === '';
        const kp = new KeyboardEvent('keydown', { key: 'p', ctrlKey: true, bubbles: true, cancelable: true });
        window.dispatchEvent(kp); await until('mc_print_second', () => prints === 2, 4000);
        window.dispatchEvent(new Event('afterprint')); await wait(400);
        window.print = realPrint;
        res.mc_print = prints === 2 && kp.defaultPrevented;
        res.mc_print_css = qa('header.bar .no-print').length >= 5 && Array.from(document.styleSheets).some(ss => { try { return Array.from(ss.cssRules).some(r => r.media && /print/.test(r.media.mediaText) && /no-print/.test(r.cssText) && /display:\s*none/.test(r.cssText)); } catch (e) { return false; } });
      }
      res.mc_one_card = cards().length === 1 && !q('button.close-view') && !q('label.columns');

      // another view of the same recording
      qa('header.bar button').find(b => /Add view/.test(b.textContent)).click();
      await until('mc_second', () => cards().length === 2, 5000); await wait(1500);
      const [c1, c2] = cards();
      res.mc_two_cards = cards().length === 2 && c2.classList.contains('active') && !c1.classList.contains('active') && qa('button.close-view').length === 2 && !!q('label.columns');
      res.mc_same_recording = recSel(c1).value === recSel(c2).value;

      // the annotation that card 1 holds with an edit not saved cannot be edited in card 2
      q('button.mode[data-mode=edit]', c2).click(); await wait(500);
      res.mc_edit_refused = q('button.mode[data-mode=edit]', c2).getAttribute('aria-pressed') === 'false' && /editing this annotation/.test((q('.toolbar .note', c2) || {}).textContent || '');

      // each has its own cursor, and a key goes to the active one only
      await goTo(c1, 1000); await goTo(c2, 2500);
      const a1 = curOf(c1), a2 = curOf(c2);
      res.mc_cursors_differ = /ms/.test(a1) && /ms/.test(a2) && a1 !== a2;
      await activate(c1); keyW('F'); await wait(400);
      res.mc_key_to_active = curOf(c1) !== a1 && curOf(c2) === a2;

      // the wheel and a click answer in the active card only; the first press on another card only makes it the active one
      const wheelOn = async (c, dy) => { q('.workspace', c).dispatchEvent(new WheelEvent('wheel', { deltaY: dy, deltaMode: 0, bubbles: true, cancelable: true })); await wait(300); };
      const b1 = curOf(c1), b2 = curOf(c2);
      await wheelOn(c2, 120);
      res.mc_wheel_inactive = curOf(c2) === b2 && c1.classList.contains('active');
      await wheelOn(c1, 120);
      res.mc_wheel_active = curOf(c1) !== b1 && curOf(c2) === b2;
      const wf = q('.lane canvas', c2), wr = wf.getBoundingClientRect();
      const press = async () => {
        for (const [t, C] of [['pointerdown', PointerEvent], ['pointerup', PointerEvent], ['click', MouseEvent]]) wf.dispatchEvent(new C(t, { bubbles: true, cancelable: true, clientX: wr.left + wr.width * 0.8, clientY: wr.top + wr.height / 2, button: 0, pointerId: 5 }));
        await wait(400);
      };
      await press();
      res.mc_click_activates_only = c2.classList.contains('active') && !c1.classList.contains('active') && curOf(c2) === b2;
      await press();
      res.mc_click_active_seeks = curOf(c2) !== b2;
      // the same for a press on a label in the other view (which is not the active one now): it makes that view active and does nothing else
      {
        const before = curOf(c1);
        const iv = qa('.tier button.interval:not(.empty)', c1)[3];
        const hit = async () => {
          for (const [t, C] of [['pointerdown', PointerEvent], ['pointerup', PointerEvent], ['click', MouseEvent]]) iv.dispatchEvent(new C(t, { bubbles: true, cancelable: true, button: 0, pointerId: 6 }));
          await wait(400);
        };
        await hit();
        res.mc_label_activates_only = !!iv && c1.classList.contains('active') && !c2.classList.contains('active') && curOf(c1) === before;
        await hit();
        res.mc_label_active_acts = curOf(c1) !== before;
      }

      // card 2 looks at the other recording and edits it: an edit there is its own
      await pickRec('zzbare', c2);
      await until('mc_other', () => !!q('.tier[data-tier=words]', c2), 10000); await wait(800);
      res.mc_other_recording = recSel(c1).value !== 'zzbare' && recSel(c2).value === 'zzbare';
      q('button.mode[data-mode=edit]', c2).click(); await wait(500);
      await goTo(c2, 3500);
      // the first interval of the lane being edited gets a label (one edit), through its label popup
      const setLabel = async (text) => {
        q('.tier button.interval', c2).click(); await wait(300);
        keyW('F2');
        await until('mc_label', () => !!dlgLabel(), 3000);
        await dlgOk(text); await wait(100);
      };
      await setLabel('zz');
      res.mc_second_dirty = /unsaved/.test(statOf(c2)) && /unsaved/.test(statOf(c1));

      // export: every view's data in view, as one CSV file, handed to the shell with the file's own type; the second view shows everything
      q('button[aria-haspopup=menu]', c2).click(); await wait(200);
      q('[data-preset="Everything"]', c2).click(); await wait(1500);
      await goTo(c2, 2000); await wait(2500); // the cursor is back at the start in a new recording, where there is no spectrum; the formants are read at the cursor
      {
        const sent = []; const realFetch = window.fetch;
        window.fetch = (u, init) => { if (String(u).indexOf('/__shell/save') === 0) sent.push({ url: String(u), type: new Headers((init || {}).headers).get('content-type'), blobType: init && init.body && init.body.type }); return realFetch(u, init); };
        qa('header.bar button').find(b => b.textContent.trim() === 'Export').click();
        await until('mc_export_note', () => /^Saved /.test((q('header.bar .note') || {}).textContent || ''), 8000);
        window.fetch = realFetch;
        res.mc_export_sent = sent.length === 1 && /^\/__shell\/save\?name=mxklab-view-\d{8}-\d{6}\.csv$/.test(sent[0].url) && sent[0].type === 'text/csv;charset=utf-8' && sent[0].blobType === 'text/csv;charset=utf-8';
        res.mc_export_note = (q('header.bar .note') || {}).textContent;
      }

      // a third view of that recording, on the other annotation: it can be edited there while the second edits its own, it may not be
      // switched to the one the second is editing, and when the second saves it still shows the annotation it was on
      qa('header.bar button').find(b => /Add view/.test(b.textContent)).click();
      await until('mc_third', () => cards().length === 3, 5000); await wait(1500);
      const c3 = cards()[2];
      const pick = async (re) => {
        const sel = q('p.hint select', c3);
        const i = Array.from(sel.options).findIndex(o => re.test(o.textContent));
        sel.value = String(i); sel.dispatchEvent(new Event('change', { bubbles: true })); await wait(600);
        return sel;
      };
      const shows = () => (q('p.hint select', c3).selectedOptions[0] || {}).textContent || '';
      const first = shows();
      const other = /timit/i.test(first) ? /lamit/i : /timit/i;
      await pick(other); const onOther = shows();
      q('button.mode[data-mode=edit]', c3).click(); await wait(500);
      res.mc_third_edits_other = q('button.mode[data-mode=edit]', c3).getAttribute('aria-pressed') === 'true' && onOther !== first;
      await pick(new RegExp(first.trim().split(/[ (]/)[0], 'i')); // back to the annotation the second is editing, while editing
      res.mc_switch_refused = shows() === onOther && /editing this annotation/.test((q('.toolbar .note', c3) || {}).textContent || '');
      q('button.mode[data-mode=view]', c3).click(); await wait(400);

      // the close question counts both
      await fetch('/__check/close', { method: 'POST' });
      await until('mc_close_dialog', () => !!q('dialog[open]'), 6000);
      const d1 = q('dialog[open]');
      res.mc_close_choices = d1 ? qa('[data-choice]', d1).map(b => b.getAttribute('data-choice')) : [];
      res.mc_close_body = d1 ? (d1.textContent || '') : '';
      if (d1) q('[data-choice=cancel]', d1).click();
      await wait(500);

      // Ctrl+S saves the active card (2) and not the other
      await activate(c2); keyW('s', { ctrlKey: true });
      for (let i = 0; i < 40 && /unsaved/.test(statOf(c2)); i++) await wait(100);
      res.mc_third_kept_annotation = shows() === onOther;
      res.mc_save_active_only = !/unsaved/.test(statOf(c2)) && /unsaved/.test(statOf(c1));
      // (put back as it was, and saved again: the file is read at the end of the run by another check)
      await setLabel(''); keyW('s', { ctrlKey: true });
      for (let i = 0; i < 40 && /unsaved/.test(statOf(c2)); i++) await wait(100);
      res.mc_put_back = !/unsaved/.test(statOf(c2)) && /unlabeled/.test((q('.tier button.interval', c2) || {}).textContent || '');

      // hiding the annotations with an edit pending: "Undo the pending changes and hide the annotation track" drops the edit, leaves Edit mode
      // and hides the lanes; shown again, the label is as it was saved
      await setLabel('zz2');
      q('button[aria-haspopup=menu]', c2).click(); await wait(200);
      q('[data-preset="Waveform only"]', c2).click();
      await until('mc_hide_dialog', () => !!q('dialog[open]'), 3000);
      const hdlg = q('dialog[open]');
      if (hdlg) q('[data-choice=undo]', hdlg).click();
      await wait(600);
      res.mc_undo_and_hide = !q('dialog[open]') && !q('.tier', c2) && !q('.toolbar', c2);
      q('button[aria-haspopup=menu]', c2).click(); await wait(200);
      q('[data-preset="Everything"]', c2).click();
      await until('mc_tier_back', () => qa('.tier', c2).length > 0 && !!q('button.mode[data-mode=edit]', c2), 5000); await wait(500);
      q('button.mode[data-mode=edit]', c2).click(); await wait(600); // an interval with no label is drawn only in the lane being edited
      res.mc_undone_label = !/unsaved/.test(statOf(c2)) && /unlabeled/.test((q('.tier .interval', c2) || {}).textContent || '');
      q('button.mode[data-mode=view]', c2).click(); await wait(400);

      // so the close question is about one card now
      await fetch('/__check/close', { method: 'POST' });
      await until('mc_close_dialog2', () => !!q('dialog[open]'), 6000);
      const d2 = q('dialog[open]');
      res.mc_close_choices_one = d2 ? qa('[data-choice]', d2).map(b => b.getAttribute('data-choice')) : [];
      if (d2) q('[data-choice=cancel]', d2).click();
      await wait(500);

      q('button.close-view', c3).click(); await wait(500);
      // closing the saved card leaves the other, with its edit
      q('button.close-view', c2).click(); await wait(600);
      res.mc_closed = cards().length === 1 && /unsaved/.test(statOf(cards()[0])) && !q('button.close-view') && cards()[0].classList.contains('active') === false;
    } catch (e) { res.mc_exception = String(e && e.message || e); }
  } catch (e) { res.exception = String(e && e.message || e); }
  res.close_final = !res.exception;
  await fetch('/__check', { method: 'POST', body: JSON.stringify(res) });
  if (res.close_final) {
    await fetch('/__check/close', { method: 'POST' });
    for (let i = 0; i < 60 && !document.querySelector('dialog[open]'); i++) await new Promise(r => setTimeout(r, 100));
    const d2 = document.querySelector('dialog[open] [data-choice=discard]');
    if (d2) d2.click();
  }
})();
`

func writeReport(path, body string) { _ = os.WriteFile(path, []byte(body), 0o600) }

// markReport adds window_closed_by_guard to the report the page wrote.
func markReport(path string, closed bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var rep map[string]any
	if json.Unmarshal(b, &rep) != nil {
		return
	}
	rep["window_closed_by_guard"] = closed
	if out, err := json.Marshal(rep); err == nil {
		writeReport(path, string(out))
	}
}

// checkReceiver takes the page's report. A report that says it asked for the last close (close_final) is
// not the end of the run: the window is going, through the close guard, and that is what is being checked.
// The window's closing marks the report (markReport) and ends the run; if it has not closed in 8 seconds
// the report says so and the run ends.
func checkReceiver(out string, done func(), closedByGuard *atomic.Bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		writeReport(out, string(b))
		w.WriteHeader(http.StatusNoContent)
		var rep map[string]any
		if json.Unmarshal(b, &rep) != nil || rep["close_final"] != true {
			go done()
			return
		}
		time.AfterFunc(8*time.Second, func() {
			if !closedByGuard.Load() {
				markReport(out, false)
			}
			done()
		})
	})
}
