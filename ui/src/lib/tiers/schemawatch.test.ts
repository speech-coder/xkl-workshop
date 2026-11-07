import { describe, expect, it } from 'vitest';
import type { AnnotationSchema } from '../api/client';
import { schemaChangeNote } from './schemawatch';

const sch = (o: Partial<AnnotationSchema> = {}): AnnotationSchema => ({
	id: 's1', revision: 1, name: 'TIMIT', short_name: 'timit', lanes: [], source: 'user', hash: 'a', ...o
});

describe('schemaChangeNote', () => {
	it('says nothing for a reading that is the same', () => {
		expect(schemaChangeNote(sch(), [sch()], [], [])).toBeNull();
		expect(schemaChangeNote(undefined, [sch()], [], [])).toBeNull();
	});
	it('says the file was changed, with the new revision, when its hash differs', () => {
		const n = schemaChangeNote(sch(), [sch({ hash: 'b', revision: 3 })], [], []);
		expect(n?.failed).toBe(false);
		expect(n?.text).toContain('TIMIT was changed in its file (revision 3)');
	});
	it('says the shipped one is used when the person\'s file can no longer be used', () => {
		const n = schemaChangeNote(sch(), [sch({ source: 'shipped', hash: 'z' })], [], ['timit.yaml: line 4: bad']);
		expect(n?.failed).toBe(true);
		expect(n?.text).toContain('shipped one is used');
		expect(n?.text).toContain('line 4');
	});
	it('says a schema that is gone', () => {
		expect(schemaChangeNote(sch(), [], [], [])?.text).toContain('no longer there');
	});
	it('names only the files that are a problem now and were not before', () => {
		expect(schemaChangeNote(sch(), [sch()], ['a.yaml: was bad'], ['a.yaml: was bad'])).toBeNull();
		const n = schemaChangeNote(sch(), [sch()], ['a.yaml: was bad'], ['a.yaml: was bad', 'my.yaml: broken']);
		expect(n?.text).toContain('my.yaml: broken');
		expect(n?.text).not.toContain('was bad');
		expect(n?.failed).toBe(true);
	});
});
