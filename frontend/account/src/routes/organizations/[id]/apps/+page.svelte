<script lang="ts">
	import { Button, LinkButton, Modal } from '@zeal-haven/design-system';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, ApiError, redirectIfLoggedOut } from '../../../../lib/api';
	import type { OrgApp, OrgAppsResponse, Organization } from '../../../../lib/types';

	const orgId = $derived(page.params.id);

	let loading = $state(true);
	let error = $state('');
	let orgName = $state('');
	let apps = $state<OrgApp[]>([]);
	let info = $state<Record<string, string> | null>(null);
	let showCreate = $state(false);
	let newId = $state('');
	let newName = $state('');
	let isPublic = $state(true);
	let redirectUris = $state('');
	let scopes = $state('openid,profile');
	let creating = $state(false);
	let createError = $state('');
	let createdSecret = $state('');
	let createdConfig = $state<{ appId: string; name: string; isPublic: boolean; redirectUri: string; secret?: string; issuer: string } | null>(null);
	let copied = $state('');
let editingId = $state<string | null>(null);
let editName = $state('');
let editError = $state('');
let editSaving = $state(false);

	// Regenerate secret modal
	let regenOpen = $state(false);
	let regenTargetId = $state<string | null>(null);
	let regenLoading = $state(false);
	let regenError = $state('');

	// Delete app modal
	let deleteOpen = $state(false);
	let deleteTargetId = $state<string | null>(null);
	let deleteLoading = $state(false);
	let deleteError = $state('');

	// Disable app modal
	let disableOpen = $state(false);
	let disableTargetId = $state<string | null>(null);
	let disableLoading = $state(false);
	let disableError = $state('');

	onMount(load);

	async function copy(key: string, value: string) {
		try {
			await navigator.clipboard.writeText(value);
			copied = key;
			setTimeout(() => (copied = ''), 1500);
		} catch {
			/* ignore */
		}
	}

	const createdSnippet = $derived(
		createdConfig
			? [
					`OIDC_ISSUER=${createdConfig.issuer}`,
					`OIDC_CLIENT_ID=${createdConfig.appId}`,
					createdConfig.secret ? `OIDC_CLIENT_SECRET=${createdConfig.secret}` : '# public client: no secret (PKCE only)',
					`OIDC_REDIRECT_URI=${createdConfig.redirectUri}`,
					'',
					'# Endpoints (see the "OIDC endpoints" tab for the full list):',
					`# authorization: ${createdConfig.issuer}/authorize`,
					`# token:        ${createdConfig.issuer}/token`,
					`# userinfo:     ${createdConfig.issuer}/userinfo`,
					`# jwks:        ${createdConfig.issuer}/.well-known/jwks.json`
				].join('\n')
			: ''
	);

	async function load() {
		loading = true;
		error = '';
		try {
			const orgRes = await api<{ organization: Organization }>(`/api/organizations/${orgId}`);
			orgName = orgRes.organization.name;
			info = await api<Record<string, string>>(`/api/organizations/${orgId}/oidc`).catch(() => null);
			const res = await api<OrgAppsResponse>(`/api/organizations/${orgId}/apps`);
			apps = res.apps;
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) {
				redirectIfLoggedOut(err, `/organizations/${orgId}/apps`);
				return;
			}
			error = err instanceof ApiError ? err.message : 'Failed to load';
		} finally {
			loading = false;
		}
	}

	async function createApp(e: SubmitEvent) {
		e.preventDefault();
		createError = '';
		createdSecret = '';
		creating = true;
		try {
			const uris = redirectUris.split('\n').map((s) => s.trim()).filter(Boolean);
			const sc = scopes.split(',').map((s) => s.trim()).filter(Boolean);
			const res = await api<{ app: OrgApp; client_secret?: string }>(`/api/organizations/${orgId}/apps`, {
				method: 'POST',
				body: {
					id: newId.trim() || undefined,
					name: newName,
					is_public: isPublic,
					scopes: sc,
					redirect_uris: uris
				}
			});
			apps = [...apps, res.app];
			if (res.client_secret) createdSecret = res.client_secret;
			createdConfig = {
				appId: res.app.id,
				name: res.app.name,
				isPublic: res.app.is_public,
				redirectUri: res.app.redirect_uris[0] ?? '',
				secret: res.client_secret,
				issuer: info?.issuer ?? ''
			};
			newId = '';
			newName = '';
			redirectUris = '';
			showCreate = false;
		} catch (err) {
			createError = err instanceof ApiError ? err.message : 'Failed to create';
		} finally {
			creating = false;
		}
	}

	function openRegen(id: string) {
		regenTargetId = id;
		regenError = '';
		regenOpen = true;
	}

	async function confirmRegen() {
		if (!regenTargetId) return;
		regenLoading = true;
		regenError = '';
		try {
			const res = await api<{ client_secret: string }>(`/api/organizations/${orgId}/apps/${regenTargetId}/secret`, {
				method: 'POST'
			});
			createdSecret = res.client_secret;
			const app = apps.find((a) => a.id === regenTargetId);
			if (app) {
				createdConfig = {
					appId: app.id,
					name: app.name,
					isPublic: app.is_public,
					redirectUri: app.redirect_uris[0] ?? '',
					secret: res.client_secret,
					issuer: info?.issuer ?? ''
				};
			}
			regenOpen = false;
			regenTargetId = null;
		} catch (err) {
			regenError = err instanceof ApiError ? err.message : 'Failed';
		} finally {
			regenLoading = false;
		}
	}

	function openDisable(id: string) {
		disableTargetId = id;
		disableError = '';
		disableOpen = true;
	}

	async function confirmDisable() {
		if (!disableTargetId) return;
		disableLoading = true;
		disableError = '';
		try {
			await api(`/api/organizations/${orgId}/apps/${disableTargetId}`, {
				method: 'PATCH',
				body: { status: 'disabled' }
			});
			apps = apps.map((a) => (a.id === disableTargetId ? { ...a, status: 'disabled' } : a));
			disableOpen = false;
			disableTargetId = null;
		} catch (err) {
			disableError = err instanceof ApiError ? err.message : 'Failed';
		} finally {
			disableLoading = false;
		}
	}

	function openDelete(id: string) {
		deleteTargetId = id;
		deleteError = '';
		deleteOpen = true;
	}

	async function confirmDelete() {
		if (!deleteTargetId) return;
		deleteLoading = true;
		deleteError = '';
		try {
			await api(`/api/organizations/${orgId}/apps/${deleteTargetId}`, { method: 'DELETE' });
			apps = apps.filter((a) => a.id !== deleteTargetId);
			deleteOpen = false;
			deleteTargetId = null;
		} catch (err) {
			deleteError = err instanceof ApiError ? err.message : 'Failed';
		} finally {
			deleteLoading = false;
		}
	}

	function startEdit(a: OrgApp) {
		editingId = a.id;
		editName = a.name;
		editError = '';
	}

	function cancelEdit() {
		editingId = null;
		editName = '';
		editError = '';
	}

	async function saveEdit(a: OrgApp) {
		editError = '';
		editSaving = true;
		try {
			const res = await api<{ app: OrgApp }>(`/api/organizations/${orgId}/apps/${a.id}`, {
				method: 'PATCH',
				body: {
					name: editName,
					status: a.status,
					scopes: a.scopes,
					redirect_uris: a.redirect_uris
				}
			});
			apps = apps.map((x) => (x.id === a.id ? res.app : x));
			cancelEdit();
		} catch (err) {
			editError = err instanceof ApiError ? err.message : 'Failed to save';
		} finally {
			editSaving = false;
		}
	}
</script>

<div class="page-head">
	<h1>
		<a href="/organizations" class="crumb">Organizations</a>
		<span class="crumb-sep">/</span>
		<a href={`/organizations/${orgId}`} class="crumb">{orgName || orgId}</a>
		<span class="crumb-sep">/</span>
		Apps
	</h1>
	<div class="head-actions">
		<LinkButton variant="secondary" href={`/organizations/${orgId}`}>Back</LinkButton>
		<Button variant="primary" onclick={() => (showCreate = !showCreate)}>
			{showCreate ? 'Cancel' : 'New app'}
		</Button>
	</div>
</div>

<nav class="subnav" aria-label="Organization sections">
	<a href={`/organizations/${orgId}/members`}>Members</a>
	<a href={`/organizations/${orgId}/apps`} aria-current="page">Apps &amp; OIDC</a>
	<a href={`/organizations/${orgId}/oidc`}>OIDC provider reference</a>
</nav>

{#if createdSecret}
	<div class="card secret-card">
		<p><strong>Client secret (copy now, shown once):</strong></p>
		<code class="secret">{createdSecret}</code>
		<button class="copy" onclick={() => copy('secret', createdSecret)}>
			{copied === 'secret' ? 'Copied' : 'Copy secret'}
		</button>
	</div>
{/if}

{#if createdConfig}
	<div class="card config-card">
		<div class="row-head">
			<p><strong>Integration config for "{createdConfig.name}"</strong> — copy into your product's environment:</p>
			<button class="copy" onclick={() => copy('config', createdSnippet)}>
				{copied === 'config' ? 'Copied' : 'Copy all'}
			</button>
		</div>
		<pre class="snippet">{createdSnippet}</pre>
		<p class="muted small">
			PKCE (S256) is mandatory. <code>sub</code> in issued tokens is the Persona ID — key your users on it.
			See <code>docs/integration.md</code> for the full flow.
		</p>
		<button class="dismiss" onclick={() => (createdConfig = null)}>Dismiss</button>
	</div>
{/if}

{#if showCreate}
	<div class="card create-card">
		<form onsubmit={createApp}>
			<div class="field">
				<label for="newId">App ID (optional)</label>
				<input id="newId" class="input" bind:value={newId} placeholder="auto-generated if empty" />
			</div>
			<div class="field">
				<label for="newName">Name</label>
				<input id="newName" class="input" bind:value={newName} required />
			</div>
			<div class="field">
				<input id="isPublic" type="checkbox" bind:checked={isPublic} />
				<label for="isPublic">Public (SPA, PKCE only)</label>
			</div>
			<div class="field">
				<label for="redirectUris">Redirect URIs (one per line)</label>
				<textarea id="redirectUris" class="input" bind:value={redirectUris} rows="3" required></textarea>
			</div>
			<div class="field">
				<label for="scopes">Scopes (comma separated)</label>
				<input id="scopes" class="input" bind:value={scopes} />
			</div>
			{#if createError}
				<p class="error" role="alert">{createError}</p>
			{/if}
			<Button variant="primary" type="submit" disabled={creating}>{creating ? 'Creating…' : 'Create app'}</Button>
		</form>
	</div>
{/if}

{#if loading}
	<p class="muted" role="status" aria-live="polite">Loading…</p>
{:else if error}
	<p class="error" role="alert">{error}</p>
{:else if apps.length === 0}
	<div class="empty"><p>No apps yet.</p><Button variant="primary" onclick={() => (showCreate = true)}>Create your first app</Button></div>
{:else}
	<div class="stack">
		{#each apps as a (a.id)}
			<div class="card app-card">
				<div class="app-main">
					{#if editingId === a.id}
						<div class="field">
							<label for={`edit-${a.id}`}>Name</label>
							<input id={`edit-${a.id}`} class="input" bind:value={editName} />
						</div>
						{#if editError}
							<p class="error" style="margin: 0.25rem 0 0" role="alert">{editError}</p>
						{/if}
					{:else}
						<span class="app-name">{a.name}</span>
					{/if}
					<span class="app-id"><code>{a.id}</code></span>
					<span class="app-meta">{a.is_public ? 'public' : 'confidential'} · {a.status} · {a.redirect_uris.length} redirect(s)</span>
				</div>
				<div class="app-actions">
					{#if editingId === a.id}
						<Button variant="primary" disabled={editSaving} onclick={() => saveEdit(a)}>{editSaving ? 'Saving…' : 'Save'}</Button>
						<Button variant="secondary" onclick={cancelEdit}>Cancel</Button>
					{:else}
						<Button variant="secondary" onclick={() => startEdit(a)}>Edit</Button>
						{#if !a.is_public}
							<Button variant="secondary" onclick={() => openRegen(a.id)}>Regenerate secret</Button>
						{/if}
						{#if a.status === 'active'}
							<Button variant="secondary" onclick={() => openDisable(a.id)}>Disable</Button>
						{/if}
						<Button variant="danger" onclick={() => openDelete(a.id)}>Delete</Button>
					{/if}
				</div>
			</div>
		{/each}
	</div>
{/if}

<Modal open={regenOpen} title="Regenerate secret" onclose={() => (regenOpen = false)}>
	<p>The current secret stops working immediately. Any integration using it will break until updated.</p>
	{#if regenError}
		<p class="error" role="alert">{regenError}</p>
	{/if}
	{#snippet footer()}
		<div class="flex items-center gap-2 justify-end">
			<Button variant="ghost" onclick={() => (regenOpen = false)}>Cancel</Button>
			<Button variant="danger" disabled={regenLoading} onclick={confirmRegen}>
				{regenLoading ? 'Regenerating…' : 'Regenerate'}
			</Button>
		</div>
	{/snippet}
</Modal>

<Modal open={deleteOpen} title="Delete app" onclose={() => (deleteOpen = false)}>
	<p>Apps and tokens using this client stop working.</p>
	{#if deleteError}
		<p class="error" role="alert">{deleteError}</p>
	{/if}
	{#snippet footer()}
		<div class="flex items-center gap-2 justify-end">
			<Button variant="ghost" onclick={() => (deleteOpen = false)}>Cancel</Button>
			<Button variant="danger" disabled={deleteLoading} onclick={confirmDelete}>
				{deleteLoading ? 'Deleting…' : 'Delete'}
			</Button>
		</div>
	{/snippet}
</Modal>

<Modal open={disableOpen} title="Disable app" onclose={() => (disableOpen = false)}>
	<p>The app will be disabled and can no longer authenticate users.</p>
	{#if disableError}
		<p class="error" role="alert">{disableError}</p>
	{/if}
	{#snippet footer()}
		<div class="flex items-center gap-2 justify-end">
			<Button variant="ghost" onclick={() => (disableOpen = false)}>Cancel</Button>
			<Button variant="danger" disabled={disableLoading} onclick={confirmDisable}>
				{disableLoading ? 'Disabling…' : 'Disable'}
			</Button>
		</div>
	{/snippet}
</Modal>

<style>
	.crumb { color: var(--text-muted); text-decoration: none; }
	.crumb:hover { color: var(--primary); text-decoration: none; }
	.crumb-sep { color: var(--text-faint); margin: 0 0.35rem; }
	.head-actions { display: flex; gap: 0.5rem; }
	.create-card { padding: 1rem; margin-bottom: 1rem; }
	.field { margin-bottom: 0.75rem; display: flex; flex-direction: column; gap: 0.25rem; }
	.field label { font-size: 0.85rem; color: var(--text-muted); }
	.stack { display: flex; flex-direction: column; gap: 0.75rem; }
	.app-card { display: flex; align-items: center; justify-content: space-between; gap: 1rem; padding: 0.85rem 1rem; }
	.app-main { display: flex; flex-direction: column; gap: 0.15rem; }
	.app-name { font-weight: 600; }
	.app-id { font-size: 0.85rem; }
	.app-meta { color: var(--text-muted); font-size: 0.8rem; }
	.app-actions { display: flex; gap: 0.5rem; flex-wrap: wrap; }
	.secret-card { padding: 1rem; margin-bottom: 1rem; background: var(--surface-2); }
	.secret { display: block; word-break: break-all; margin-top: 0.5rem; }
	.config-card { padding: 1rem; margin-bottom: 1rem; }
	.row-head { display: flex; align-items: center; justify-content: space-between; gap: 0.5rem; margin-bottom: 0.5rem; }
	.copy { font-size: 0.75rem; padding: 0.15rem 0.5rem; cursor: pointer; min-height: 2.75rem; }
	.snippet { background: var(--surface-2); padding: 0.75rem; border-radius: 0.375rem; overflow-x: auto; font-size: 0.8rem; white-space: pre; margin: 0.5rem 0; }
	.dismiss { font-size: 0.75rem; margin-top: 0.5rem; cursor: pointer; }
	.muted.small { font-size: 0.8rem; color: var(--text-muted); }
	.subnav { display: flex; gap: 1rem; margin-bottom: 1rem; flex-wrap: wrap; }
	.subnav a { color: var(--primary); text-decoration: none; font-weight: 500; padding: 0.25rem 0; border-bottom: 2px solid transparent; }
	.subnav a:hover { text-decoration: underline; }
	.subnav a[aria-current="page"] { text-decoration: underline; font-weight: 600; }
</style>