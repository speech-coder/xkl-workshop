package main

// The page asks each question and puts what it saw, not what it hoped, in the report.
const page = `<!doctype html><html><head><meta charset="utf-8"><title>spike</title></head><body>
<h1>spike</h1><pre id="log"></pre><audio id="a" muted></audio>
<script type="module">
import { Call } from '/wails/runtime.js';
const res = { userAgent: navigator.userAgent };
const note = (k, v) => { res[k] = v; document.getElementById('log').textContent += k + ': ' + JSON.stringify(v) + '\n'; };
const wav = (secs, rate) => {
  const n = secs * rate, b = new ArrayBuffer(44 + n * 2), v = new DataView(b);
  const s = (o, t) => [...t].forEach((c, i) => v.setUint8(o + i, c.charCodeAt(0)));
  s(0, 'RIFF'); v.setUint32(4, 36 + n * 2, true); s(8, 'WAVEfmt '); v.setUint32(16, 16, true);
  v.setUint16(20, 1, true); v.setUint16(22, 1, true); v.setUint32(24, rate, true); v.setUint32(28, rate * 2, true);
  v.setUint16(32, 2, true); v.setUint16(34, 16, true); s(36, 'data'); v.setUint32(40, n * 2, true);
  for (let i = 0; i < n; i++) v.setInt16(44 + i * 2, Math.sin(2 * Math.PI * 440 * i / rate) * 12000, true);
  return b;
};
const step = async (name, fn) => { try { note(name, await fn()); } catch (e) { note(name, { error: String(e && e.message || e) }); } };

await step('ipc_ping', () => Call.ByName('main.Spike.Ping', 'hello'));
await step('fetch_health', async () => { const r = await fetch('/api/health'); return { status: r.status, body: await r.json() }; });
await step('sidecar_via_orchestrator', async () => { await new Promise((r) => setTimeout(r, 2500)); const r = await fetch('/api/services'); return await r.json(); });
const body = wav(5, 16000);
await step('put_blob', async () => {
  const r = await fetch('/api/store/blobs/spike/tone.wav', { method: 'PUT', headers: { 'Content-Type': 'audio/wav', 'If-None-Match': '*' }, body });
  return { status: r.status, sent: body.byteLength };
});
await step('fetch_range', async () => {
  const r = await fetch('/api/store/blobs/spike/tone.wav', { headers: { Range: 'bytes=0-99' } });
  return { status: r.status, contentType: r.headers.get('content-type'), acceptRanges: r.headers.get('accept-ranges'), contentRange: r.headers.get('content-range'), bytes: (await r.arrayBuffer()).byteLength };
});
const probeAudio = async (src) => {
  const a = new Audio(); a.muted = true; a.preload = 'auto';
  const waitFor = (ev) => new Promise((res, rej) => { a.addEventListener(ev, res, { once: true }); a.addEventListener('error', () => rej(new Error('audio error code ' + (a.error && a.error.code) + ' ' + (a.error && a.error.message))), { once: true }); setTimeout(() => rej(new Error('timeout waiting for ' + ev)), 15000); });
  a.src = src;
  await waitFor('canplay');
  const out = { duration: a.duration, readyState: a.readyState };
  a.currentTime = 3.5;
  await waitFor('seeked');
  out.afterSeek = a.currentTime;
  await a.play();
  await new Promise((r) => setTimeout(r, 500));
  out.playedTo = a.currentTime;
  out.seekable = a.seekable.length ? [a.seekable.start(0), a.seekable.end(0)] : [];
  a.pause();
  return out;
};
note('can_play_type', { wav: new Audio().canPlayType('audio/wav'), ogg: new Audio().canPlayType('audio/ogg; codecs=vorbis'), mp3: new Audio().canPlayType('audio/mpeg') });
// The control: the same bytes from a blob: URL, which no handler of ours is in the path of.
await step('audio_blob_control', () => probeAudio(URL.createObjectURL(new Blob([body], { type: 'audio/wav' }))));
await step('audio_plain_handler_whole_200', () => probeAudio('/spike/whole.wav'));
await step('audio_plain_handler_ranged_206', () => probeAudio('/spike/ranged.wav'));
await step('audio_fetch_into_blob_url', async () => {
  const r = await fetch('/api/store/blobs/spike/tone.wav');
  const blob = await r.blob();
  return { fetched: blob.size, ...(await probeAudio(URL.createObjectURL(blob))) };
});
await step('audio_loopback_http', async () => probeAudio(await (await fetch('/spike/loopback')).text()));
await step('audio_through_handler', () => probeAudio('/api/store/blobs/spike/tone.wav'));
await Call.ByName('main.Spike.Report', JSON.stringify(res));
</script></body></html>`
