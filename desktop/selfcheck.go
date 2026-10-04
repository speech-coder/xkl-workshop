package main

import (
	"io"
	"net/http"
	"os"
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
    while (Date.now() < end) { try { const v = fn(); if (v) return v; } catch {} await new Promise(r => setTimeout(r, 100)); }
    res[name + '_timed_out'] = true; return null;
  };
  try {
    await until('app', () => document.querySelector('header select'));
    await until('listed', () => document.querySelectorAll('header select option').length > 0);
    await until('tiers', () => document.querySelectorAll('.interval span').length > 0);
    await document.fonts.ready; await new Promise(r => setTimeout(r, 300)); await document.fonts.ready;
    res.login_card_shown = !!document.querySelector('.tiny-auth');
    res.sign_out_shown = !!Array.from(document.querySelectorAll('button')).find(b => b.textContent.trim() === 'Sign out');
    res.recordings = Array.from(document.querySelectorAll('header select option')).map(o => o.textContent.trim());
    // The recording is 4 s long; the page shows its default 1 s until the analysis has answered.
    await until('analysed', () => /\b4\.00 s/.test(document.querySelector('header .meta')?.textContent || ''));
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
  } catch (e) { res.exception = String(e && e.message || e); }
  await fetch('/__check', { method: 'POST', body: JSON.stringify(res) });
})();
`

func writeReport(path, body string) { _ = os.WriteFile(path, []byte(body), 0o600) }

func checkReceiver(out string, done func()) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		writeReport(out, string(b))
		w.WriteHeader(http.StatusNoContent)
		go done()
	})
}
