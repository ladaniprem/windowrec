// Windows only: one desktopCapturer call covers both "screen" and "window".
export function shouldEnumerateSourceTypesSeparately(
	_platform: NodeJS.Platform,
	_env: Partial<NodeJS.ProcessEnv>,
): boolean {
	return false;
}

export async function getSourcesByType<T>(
	opts: Electron.SourcesOptions,
	getSources: (opts: Electron.SourcesOptions) => Promise<T[]>,
	separately: boolean,
): Promise<T[]> {
	if (!separately || opts.types.length < 2) return getSources(opts);
	const sources: T[] = [];
	// Sequential on purpose: running them in parallel is the failure.
	for (const type of opts.types) {
		sources.push(...(await getSources({ ...opts, types: [type] })));
	}
	return sources;
}
