import { describe, expect, it } from 'vitest';
import type { AnnotationSchema } from '../api/client';
import { allLanes, fileNameOf, lanesProblem, lanesToSend, recordingName, variantProblem } from './newannotation';

const schema: AnnotationSchema = {
	id: '0190a1c2-5b3e-7000-8000-0000000000d2',
	revision: 1,
	name: 'LaMIT',
	short_name: 'lamit',
	lanes: [
		{ name: 'words', kind: 'interval' },
		{ name: 'LM', kind: 'point' },
		{ name: 'LmMods', kind: 'point', role: 'modification', modifies: 'LM' }
	]
};

describe('the file a new annotation is written to', () => {
	it('is the recording, the name and .annot.json', () => {
		expect(fileNameOf('MGDB_003_v1', 'lamit')).toBe('MGDB_003_v1.lamit.annot.json');
		expect(recordingName('003/MGDB_003_v1')).toBe('MGDB_003_v1');
		expect(recordingName('tone')).toBe('tone');
	});
});

describe('the name', () => {
	it('is legal and free', () => {
		expect(variantProblem('lamit', [])).toBeNull();
		expect(variantProblem('lamit-anna_2', ['x'])).toBeNull();
		expect(variantProblem('', [])).toMatch(/Name the annotation/);
		expect(variantProblem('my name', [])).toMatch(/letters, digits/);
		expect(variantProblem('a/b', [])).toMatch(/letters, digits/);
		expect(variantProblem('é', [])).toMatch(/letters, digits/);
		expect(variantProblem('x'.repeat(65), [])).toMatch(/up to 64/);
		expect(variantProblem('x'.repeat(64), [])).toBeNull();
		expect(variantProblem('lamit', ['lamit'])).toMatch(/exists/);
		expect(variantProblem('lamit', ['Lamit'])).toMatch(/exists/); // a file called Lamit is the file called lamit on Windows and macOS
	});
});

describe('the lanes', () => {
	it('start all ticked and are all sent as none named, so the server makes every one in the schema’s order', () => {
		expect(lanesToSend(schema, allLanes(schema))).toBeUndefined();
	});
	it('a subset is sent by name, in the schema’s order whatever order they were ticked in', () => {
		expect(lanesToSend(schema, new Set(['LM', 'words']))).toEqual(['words', 'LM']);
	});
	it('need at least one', () => {
		expect(lanesProblem(schema, new Set())).toMatch(/at least one/);
		expect(lanesProblem(schema, allLanes(schema))).toBeNull();
	});
	it('a modification lane needs the lane it modifies', () => {
		expect(lanesProblem(schema, new Set(['LmMods']))).toMatch(/LmMods modifies LM/);
		expect(lanesProblem(schema, new Set(['LmMods', 'LM']))).toBeNull();
		expect(lanesProblem(schema, new Set(['words', 'LM']))).toBeNull();
	});
});
