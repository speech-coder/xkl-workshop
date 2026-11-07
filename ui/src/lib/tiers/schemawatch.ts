import type { AnnotationSchema } from '../api/client';

/**
 * The schema files are read again while the page is open, because a person may change one in an editor (design 13 §5.3). What
 * is said when a reading differs from the one before it: the schema of the annotation on screen changed, went, or was replaced
 * by the shipped one (the person's file cannot be used now), and any file that cannot be used that was not a problem before.
 * Nothing is said for a reading that is the same.
 */
export function schemaChangeNote(
	before: AnnotationSchema | undefined,
	after: AnnotationSchema[],
	problemsBefore: string[],
	problemsAfter: string[]
): { text: string; failed: boolean } | null {
	const fresh = problemsAfter.filter((p) => !problemsBefore.includes(p));
	const worse = fresh.length > 0 ? `A file in your schemas folder cannot be used: ${fresh.join('; ')}.` : '';
	if (!before) return worse ? { text: worse, failed: true } : null;
	const now = after.find((s) => s.id === before.id);
	if (!now) return { text: `The schema ${before.name} is no longer there. ${worse}`.trim(), failed: true };
	if (now.hash === before.hash && now.source === before.source) return worse ? { text: worse, failed: true } : null;
	if (before.source === 'user' && now.source === 'shipped') {
		return { text: `Your file of ${before.name} cannot be used, so the shipped one is used. ${worse}`.trim(), failed: true };
	}
	const rev = now.revision !== before.revision ? ` (revision ${now.revision})` : '';
	return { text: `The schema ${now.name} was changed in its file${rev}: it is read again, and its rules with it. ${worse}`.trim(), failed: worse !== '' };
}
