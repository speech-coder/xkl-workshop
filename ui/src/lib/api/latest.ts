/**
 * "Only the answer to the latest ask counts." `begin()` marks a new ask and returns a function that says whether that
 * ask is still the latest; an answer arriving after a newer ask was begun is stale and is to be dropped.
 */
export function latestOnly(): () => () => boolean {
	let n = 0;
	return () => {
		const mine = ++n;
		return () => mine === n;
	};
}
