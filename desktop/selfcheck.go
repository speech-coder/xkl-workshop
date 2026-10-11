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
    // "Go to time" is a dialog of the page's own with a title of its own, not the engine's prompt
    // (which this window titled "JavaScript - wails://localhost/").
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 't', bubbles: true }));
    const dlg = await until('goto_dialog', () => document.querySelector('dialog[open]'), 5000);
    if (dlg) {
      res.goto_title = (dlg.querySelector('h2') || {}).textContent;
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
    // A double-click on a label zooms to that interval and half its length either side: the third label
    // (1.0 to 1.5 s of the 4 s recording) fills the middle half of the lane, and the view is a quarter
    // of the recording wide.
    const sppOf = () => parseFloat((document.querySelector('header .meta').textContent.match(/([\d.]+) samples\/px/) || [])[1]);
    const lab = document.querySelectorAll('.interval')[2];
    const sppBefore = sppOf();
    lab.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
    await new Promise(r => setTimeout(r, 800));
    const trk = lab.closest('.track').getBoundingClientRect(), lr = lab.getBoundingClientRect();
    res.dbl_zoom_ratio = sppBefore / sppOf();
    res.dbl_left = (lr.left - trk.left) / trk.width;
    res.dbl_right = (lr.right - trk.left) / trk.width;
    // Zoomed in, the intervals that began before the lane are cut to it and the ones that ended before it are
    // not drawn: no two labels may share a spot, and the first box in the lane starts at its left edge.
    // Lane by lane: two lanes have boxes at the same places, one above the other.
    res.lane_boxes = 0; res.lane_overlaps = 0; res.lane_first_left = 0;
    document.querySelectorAll('.tier').forEach(tier => {
      const boxes = Array.from(tier.querySelectorAll('.interval')).map(e => e.getBoundingClientRect())
        .filter(r => r.right > trk.left + 0.5 && r.left < trk.right - 0.5).sort((x, y) => x.left - y.left);
      res.lane_boxes += boxes.length;
      res.lane_overlaps += boxes.filter((r, i) => i > 0 && r.left < boxes[i - 1].right - 0.5).length;
      if (boxes.length) res.lane_first_left = Math.max(res.lane_first_left, Math.abs(boxes[0].left - trk.left));
    });
    // Selecting a label draws the END of its interval as a thin line in every lane on the time axis, and
    // the line goes as soon as the cursor moves. The canvases (waveform, spectrogram, energy, F0) are read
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
    [res.end_line_wave, res.end_line_gram, res.end_line_energy, res.end_line_f0] = shown.canvases;
    res.end_line_time = shown.time; res.end_line_tiers = shown.tiers;
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'f', bubbles: true }));
    await new Promise(r => setTimeout(r, 800));
    const gone = endLine();
    [res.end_gone_wave, res.end_gone_gram, res.end_gone_energy, res.end_gone_f0] = gone.canvases;
    res.end_gone_elements = document.querySelectorAll('.end-cursor').length;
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
