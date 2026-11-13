<script lang="ts">
	import { LinkButton } from '@zeal-haven/design-system';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, ApiError, redirectIfLoggedOut } from '../../../../lib/api';
	import type { Organization } from '../../../../lib/types';

	const orgId = $derived(page.params.id);

	let loading = $state(true);
	let error = $state('');
	let orgName = $state('');
	let info = $state<Record<string, string> | null>(null);
	let copied = $state('');

	onMount(load);

	async function load() {
		loading = true;
		error = '';
		try {
			const orgRes = await api<{ organization: Organization }>(`/api/organizations/${orgId}`);
			orgName = orgRes.organization.name;
			info = await api<Record<string, string>>(`/api/organizations/${orgId}/oidc`);
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) {
				redirectIfLoggedOut(err, `/organizations/${orgId}/oidc`);
				return;
			}
			error = err instanceof ApiError ? err.message : 'Failed to load';
		} finally {
			loading = false;
		}
	}

	async function copy(key: string, value: string) {
		try {
			await navigator.clipboard.writeText(value);
			copied = key;
			setTimeout(() => (copied = ''), 1500);
		} catch {
			/* ignore */
		}
	}

	// Display metadata for each endpoint returned by the backend. Order matters.
	const rows = $derived([
		{ key: 'issuer', label: 'Issuer', desc: 'Set this as OIDC_ISSUER in your product.' },
		{ key: 'authorization_endpoint', label: 'Authorization endpoint', desc: 'Redirect users here to start login (with PKCE S256).' },
		{ key: 'token_endpoint', label: 'Token endpoint', desc: 'Exchange the authorization code for tokens here.' },
		{ key: 'userinfo_endpoint', label: 'UserInfo endpoint', desc: 'Fetch claims for an access token.' },
		{ key: 'jwks_uri', label: 'JWKS URI', desc: 'Validate ID/access tokens locally (RS256). Cache and re-fetch on unknown kid.' }
	]);

	const envSnippet = $derived(
		info
			? `OIDC_ISSUER=${info.issuer}\n# OIDC_CLIENT_ID=<your client id>\n# OIDC_CLIENT_SECRET=<your client secret, confidential only>\n# OIDC_REDIRECT_URI=<one of your registered redirect URIs>`
			: ''
	);
</script>

<div class="page-head">
	<h1>
		<a href="/organizations" class="crumb">Organizations</a>
		<span class="crumb-sep">/</span>
		<a href={`/organizations/${orgId}`} class="crumb">{orgName || orgId}</a>
		<span class="crumb-sep">/</span>
		OIDC provider reference
	</h1>
	<LinkButton variant="secondary" href={`/organizations/${orgId}`}>Back</LinkButton>
</div>

<nav class="subnav" aria-label="Organization sections">
	<a href={`/organizations/${orgId}/members`}>Members</a>
	<a href={`/organizations/${orgId}/apps`}>Apps &amp; OIDC</a>
	<a href={`/organizations/${orgId}/oidc`} aria-current="page">OIDC provider reference</a>
</nav>

<p class="intro">
	These are <strong>Zeal Account's OIDC provider endpoints</strong>. Every app registered under this
	organization authenticates against them. They are the <strong>same for all organizations</strong> — shown here
	for convenience next to your app configuration. Products should discover them from
	<code>/.well-known/openid-configuration</code> rather than hard-coding, but the values below are what that
	document returns.
</p>

{#if loading}
	<p class="muted" role="status" aria-live="polite">Loading…</p>
{:else if error}
	<p class="error" role="alert">{error}</p>
{:else if info}
	<div class="card">
		{#each rows as r (r.key)}
			{#if info[r.key]}
				<div class="row">
					<div class="row-head">
						<span class="key">{r.label}</span>
						<button class="copy" onclick={() => copy(r.key, info![r.key])}>
							{copied === r.key ? 'Copied' : 'Copy'}
						</button>
					</div>
					<code>{info![r.key]}</code>
					<p class="desc">{r.desc}</p>
				</div>
			{/if}
		{/each}
	</div>

	<div class="card">
		<h2>Discovery (machine-readable)</h2>
		<div class="row">
			<div class="row-head">
				<span class="key">OpenID Configuration</span>
				<button class="copy" onclick={() => copy('discovery', `${info!.issuer}/.well-known/openid-configuration`)}>
					{copied === 'discovery' ? 'Copied' : 'Copy'}
				</button>
			</div>
			<code>{info.issuer}/.well-known/openid-configuration</code>
			<p class="desc">Fetch this in your client library to get issuer, endpoints, and supported algorithms.</p>
		</div>
	</div>

	<div class="card">
		<h2>Use these in your product</h2>
		<p class="desc">
			PKCE (S256) is <strong>mandatory for every client</strong>, public or confidential. <code>sub</code> in the
			issued tokens is the <strong>Persona ID</strong> — key all authorization and per-product data on it.
		</p>
		<p class="caption">Example — replace placeholders with your values.</p>
		<pre class="snippet">{envSnippet}</pre>
		<p class="muted small">
			See <code>docs/integration.md</code> in the repo for the full step-by-step (client registration, redirect
			setup, JWKS validation, refresh rotation, gotchas).
		</p>
	</div>
{/if}

<style>
	.crumb { color: var(--text-muted); text-decoration: none; }
	.crumb:hover { color: var(--primary); text-decoration: none; }
	.crumb-sep { color: var(--text-faint); margin: 0 0.35rem; }
	.intro { margin: 0.5rem 0 1rem; line-height: 1.5; max-width: 60rem; }
	.card { padding: 1rem; margin-bottom: 1rem; }
	.card h2 { margin: 0 0 0.5rem; font-size: 1rem; }
	.row { display: flex; flex-direction: column; gap: 0.25rem; padding: 0.5rem 0; border-bottom: 1px solid var(--border, #eee); }
	.row:last-child { border-bottom: none; }
	.row-head { display: flex; align-items: center; justify-content: space-between; gap: 0.5rem; }
	.key { font-weight: 600; font-size: 0.85rem; color: var(--text-muted); }
	.copy { font-size: 0.75rem; padding: 0.15rem 0.5rem; cursor: pointer; min-height: 2.75rem; }
	.desc { margin: 0.25rem 0 0; font-size: 0.8rem; color: var(--text-muted); }
	.snippet { background: var(--surface-2); padding: 0.75rem; border-radius: 0.375rem; overflow-x: auto; font-size: 0.8rem; white-space: pre; }
	.muted { color: var(--text-muted); }
	.muted.small { font-size: 0.8rem; }
	.error { color: var(--error); }
	code { word-break: break-all; }
	.caption { font-size: 0.8rem; color: var(--text-muted); margin: 0.25rem 0 0.5rem; font-style: italic; }
	.subnav { display: flex; gap: 1rem; margin-bottom: 1rem; flex-wrap: wrap; }
	.subnav a { color: var(--primary); text-decoration: none; font-weight: 500; padding: 0.25rem 0; border-bottom: 2px solid transparent; }
	.subnav a:hover { text-decoration: underline; }
	.subnav a[aria-current="page"] { text-decoration: underline; font-weight: 600; }
</style>