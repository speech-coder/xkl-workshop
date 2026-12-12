import { describe, expect, it, vi, afterEach } from 'vitest';
import { report } from './log';

afterEach(() => vi.restoreAllMocks());

describe('report', () => {
	it('writes to the console at its level and tells the shell, with the detail in words', () => {
		const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
		const sent: { url: string; body: string }[] = [];
		report('warn', 'No audio output was found.', ['audioinput'], (url, init) => { sent.push({ url: String(url), body: String(init?.body) }); return Promise.resolve(new Response()); });
		expect(warn).toHaveBeenCalledWith('No audio output was found.', ['audioinput']);
		expect(sent).toHaveLength(1);
		expect(sent[0].url).toBe('/__shell/log');
		expect(JSON.parse(sent[0].body)).toEqual({ level: 'warn', message: 'No audio output was found. ["audioinput"]' });
	});
	it('names an Error by its name and message', () => {
		vi.spyOn(console, 'error').mockImplementation(() => {});
		let body = '';
		report('error', 'Record: the microphone could not be opened', new DOMException('no device', 'NotFoundError'), (_u, init) => { body = String(init?.body); return Promise.resolve(new Response()); });
		expect(JSON.parse(body).message).toBe('Record: the microphone could not be opened: NotFoundError: no device');
	});
	it('does not fail when there is no shell behind the page', () => {
		vi.spyOn(console, 'warn').mockImplementation(() => {});
		expect(() => report('warn', 'x', undefined, () => Promise.reject(new TypeError('offline')))).not.toThrow();
		expect(() => report('warn', 'x', undefined, () => { throw new Error('sync'); })).not.toThrow();
	});
});
