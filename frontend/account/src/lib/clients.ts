// Friendly display names for known OAuth clients. Account's login and
// persona-picker screens are shared across products; this lets us tailor
// the copy ("Sign in to Zeal Connect") without a client-info endpoint.
const CLIENT_NAMES: Record<string, string> = {
	connect: 'Zeal Connect'
};

export function clientDisplayName(id: string): string {
	if (!id) return '';
	// Unknown clients get '' — callers fall back to generic copy rather
	// than showing a raw client_id in headings.
	return CLIENT_NAMES[id] ?? '';
}

// Extract a client_id from an OIDC /authorize?... URL (the `next` value used
// throughout the auth flow). Returns '' when not an authorize request.
export function clientIdFromNext(next: string | null): string {
	if (!next) return '';
	try {
		const u = new URL(next, window.location.origin);
		if (u.pathname !== '/authorize') return '';
		return u.searchParams.get('client_id') ?? '';
	} catch {
		return '';
	}
}