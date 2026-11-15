// Scopes the portal lets you pick for an app.
//
// Keep in sync with `service.SupportedScopes` in the backend — that same list
// is what OIDC discovery advertises as `scopes_supported`, and the API rejects
// anything outside it (400 unsupported scope).
export const AVAILABLE_SCOPES: string[] = ['openid', 'profile', 'email'];

// Without `openid` there is no ID token, so the app could not sign anyone in.
// Granted always, not toggleable.
export const REQUIRED_SCOPES: string[] = ['openid'];
