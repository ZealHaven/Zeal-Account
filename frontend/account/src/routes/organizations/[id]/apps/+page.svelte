<script lang="ts">
	import { Badge, Button, FormField, LinkButton, Modal } from '@zeal-haven/design-system';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, ApiError, redirectIfLoggedOut } from '../../../../lib/api';
	import ScopePills from '../../../../lib/components/ScopePills.svelte';
	import UriListEditor from '../../../../lib/components/UriListEditor.svelte';
	import { timeAgo } from '../../../../lib/timeAgo';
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
	let createUris = $state<string[]>([]);
	let createScopes = $state<string[]>(['openid', 'profile']);
	let createUrisError = $state('');
	let creating = $state(false);
	let createError = $state('');
	let createdSecret = $state('');
	let createdConfig = $state<{ appId: string; name: string; isPublic: boolean; redirectUri: string; secret?: string; issuer: string } | null>(null);
	let copied = $state('');
	let flash = $state('');

	// Edit modal — mirrors create, minus App ID: the id is the OAuth
	// client_id every integration sends, so it stays immutable.
	let editOpen = $state(false);
	let editApp = $state<OrgApp | null>(null);
	let editName = $state('');
	let editIsPublic = $state(false);
	let editUris = $state<string[]>([]);
	let editScopes = $state<string[]>([]);
	let editErrors = $state<{ name?: string; uris?: string; scopes?: string }>({});
	let editError = $state('');
	let editSaving = $state(false);
	// Element that opened the dialog — focus is handed back on close.
	let editTrigger: HTMLElement | null = null;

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

	// Re-enable is non-destructive, so it runs inline (no confirmation).
	let enablingId = $state<string | null>(null);
	let enableError = $state('');

	onMount(load);

	// WAI-ARIA dialog: focus the first field when it opens, hand focus back to
	// the row button that opened it when it closes (effects run post-render).
	$effect(() => {
		if (editOpen) {
			document.getElementById('editName')?.focus();
		} else if (editTrigger?.isConnected) {
			editTrigger.focus();
		}
	});

	// "1 redirect URI" / "2 redirect URIs"
	const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`;

	function flashFor(message: string) {
		flash = message;
		setTimeout(() => {
			if (flash === message) flash = '';
		}, 5000);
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

	function toggleCreate() {
		showCreate = !showCreate;
		createError = '';
	}

	async function createApp(e: SubmitEvent) {
		e.preventDefault();
		createError = '';
		createUrisError = '';
		createdSecret = '';
		if (createUris.length === 0) {
			createUrisError = 'Add at least one redirect URI';
			return;
		}
		creating = true;
		try {
			const res = await api<{ app: OrgApp; client_secret?: string }>(`/api/organizations/${orgId}/apps`, {
				method: 'POST',
				body: {
					id: newId.trim() || undefined,
					name: newName,
					is_public: isPublic,
					scopes: createScopes,
					redirect_uris: createUris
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
			createUris = [];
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

	async function enableApp(a: OrgApp) {
		enableError = '';
		enablingId = a.id;
		try {
			const res = await api<{ app: OrgApp }>(`/api/organizations/${orgId}/apps/${a.id}`, {
				method: 'PATCH',
				body: { status: 'active' }
			});
			apps = apps.map((x) => (x.id === a.id ? res.app : x));
			flashFor(`"${res.app.name}" re-enabled.`);
		} catch (err) {
			enableError = err instanceof ApiError ? err.message : 'Failed to enable';
		} finally {
			enablingId = null;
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
		editTrigger = document.activeElement instanceof HTMLElement ? document.activeElement : null;
		editApp = a;
		editName = a.name;
		editIsPublic = a.is_public;
		editUris = [...a.redirect_uris];
		editScopes = [...a.scopes];
		editErrors = {};
		editError = '';
		editOpen = true;
	}

	function cancelEdit() {
		editOpen = false;
		editApp = null;
		editErrors = {};
		editError = '';
	}

	function validateEdit(): boolean {
		const e: { name?: string; uris?: string; scopes?: string } = {};
		if (!editName.trim()) e.name = 'Name is required';
		else if (editName.trim().length > 80) e.name = 'Name must be 80 characters or fewer';
		if (editUris.length === 0) e.uris = 'Add at least one redirect URI';
		if (editScopes.length === 0) e.scopes = 'Keep at least one scope';
		editErrors = e;
		return Object.keys(e).length === 0;
	}

	function submitEdit(e: SubmitEvent) {
		e.preventDefault();
		saveEdit();
	}

	async function saveEdit() {
		if (!editApp || editSaving) return;
		editError = '';
		if (!validateEdit()) return;
		const target = editApp;
		const typeChanged = target.is_public !== editIsPublic;
		editSaving = true;
		try {
			const res = await api<{ app: OrgApp; client_secret?: string }>(
				`/api/organizations/${orgId}/apps/${target.id}`,
				{
					method: 'PATCH',
					body: {
						name: editName.trim(),
						is_public: editIsPublic,
						scopes: editScopes,
						redirect_uris: editUris
					}
				}
			);
			apps = apps.map((x) => (x.id === target.id ? res.app : x));
			if (res.client_secret) {
				// Became confidential: surface the one-time secret + a fresh
				// integration snippet, same as regenerating a secret.
				createdSecret = res.client_secret;
				createdConfig = {
					appId: res.app.id,
					name: res.app.name,
					isPublic: res.app.is_public,
					redirectUri: res.app.redirect_uris[0] ?? '',
					secret: res.client_secret,
					issuer: info?.issuer ?? ''
				};
				flashFor('App updated — a new client secret was generated. Copy it now, it is shown once.');
			} else if (typeChanged && res.app.is_public) {
				flashFor('App updated — it is now public, so its client secret was removed.');
			} else {
				flashFor('App updated.');
			}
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
		<Button variant="primary" onclick={toggleCreate}>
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

{#if flash}
	<p class="flash" role="status">{flash}</p>
{/if}

{#if showCreate}
	<div class="card create-card">
		<form onsubmit={createApp}>
			<div class="field">
				<label for="newId">App ID (optional)</label>
				<input id="newId" class="input" bind:value={newId} placeholder="auto-generated if empty" />
				<p class="hint">The OAuth <code>client_id</code> — letters, digits, dash, underscore. Immutable after creation.</p>
			</div>
			<div class="field">
				<label for="newName">Name</label>
				<input id="newName" class="input" bind:value={newName} required />
			</div>
			<div class="field">
				<label class="check" for="isPublic">
					<input id="isPublic" type="checkbox" bind:checked={isPublic} />
					<span>Public (SPA, PKCE only)</span>
				</label>
				<p class="hint">
					Public clients authenticate with PKCE and never send a secret. Confidential clients also send a
					<code>client_secret</code> (generated once at creation).
				</p>
			</div>
			<UriListEditor
				id="redirectUris"
				label="Redirect URIs"
				required
				bind:uris={createUris}
				error={createUris.length === 0 ? createUrisError : ''}
				hint="Matched exactly — scheme, host, port, path. Register every origin you use (dev, prod)."
			/>
			<ScopePills
				id="scopes"
				label="Scopes"
				bind:scopes={createScopes}
				hint="Click a pill to toggle. openid is always granted — it is required for sign-in."
			/>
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
	{#if enableError}
		<p class="error" role="alert">{enableError}</p>
	{/if}
	<div class="stack">
		{#each apps as a (a.id)}
			<div class="card app-card">
				<div class="app-main">
					<div class="app-title">
						<span class="app-name">{a.name}</span>
						<Badge size="sm" variant={a.is_public ? 'info' : 'secondary'}>{a.is_public ? 'public' : 'confidential'}</Badge>
						<Badge size="sm" variant={a.status === 'active' ? 'success' : 'danger'}>{a.status}</Badge>
					</div>
					<div class="app-id">
						<code>{a.id}</code>
						<button type="button" class="copy" onclick={() => copy(`id-${a.id}`, a.id)}>
							{copied === `id-${a.id}` ? 'Copied' : 'Copy ID'}
						</button>
					</div>
					<span class="app-meta">
						{plural(a.redirect_uris.length, 'redirect URI')} · {plural(a.scopes.length, 'scope')} ·
						updated {timeAgo(a.updated_at)}
					</span>
				</div>
				<div class="app-actions">
					<Button variant="secondary" onclick={() => startEdit(a)}>Edit</Button>
					{#if !a.is_public}
						<Button variant="secondary" onclick={() => openRegen(a.id)}>Regenerate secret</Button>
					{/if}
					{#if a.status === 'active'}
						<Button variant="secondary" onclick={() => openDisable(a.id)}>Disable</Button>
					{:else}
						<Button variant="secondary" disabled={enablingId === a.id} onclick={() => enableApp(a)}>
							{enablingId === a.id ? 'Enabling…' : 'Enable'}
						</Button>
					{/if}
					<Button variant="danger" onclick={() => openDelete(a.id)}>Delete</Button>
				</div>
			</div>
		{/each}
	</div>
{/if}

<Modal open={editOpen} size="lg" title="Edit app" class="edit-app-panel" onclose={cancelEdit}>
	<form onsubmit={submitEdit}>
		{#if editApp}
			<div class="field">
				<span class="static-label">App ID</span>
				<code class="app-id-static">{editApp.id}</code>
				<p class="hint">
					Permanent — this is the OAuth <code>client_id</code> your product sends, so it can't be changed.
				</p>
			</div>
			<div class="field">
				<FormField id="editName" label="Name" required bind:value={editName} error={editErrors.name} />
			</div>
			<div class="field">
				<label class="check" for="editIsPublic">
					<input id="editIsPublic" type="checkbox" bind:checked={editIsPublic} />
					<span>Public (SPA, PKCE only)</span>
				</label>
				<p class="hint">
					Public clients authenticate with PKCE and never send a secret. Confidential clients also send a
					<code>client_secret</code>.
				</p>
				{#if editApp.is_public !== editIsPublic}
					<p class="notice" role="status">
						<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
							<path d="M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0Z" />
							<line x1="12" y1="9" x2="12" y2="13" />
							<line x1="12" y1="17" x2="12.01" y2="17" />
						</svg>
						<span>
							{#if editIsPublic}
								This app becomes public: its client secret is deleted and any integration using it
								will stop authenticating.
							{:else}
								This app becomes confidential: a new client secret is generated and shown once after saving.
							{/if}
						</span>
					</p>
				{/if}
			</div>
			<UriListEditor
				id="editUris"
				label="Redirect URIs"
				required
				bind:uris={editUris}
				error={editUris.length === 0 ? editErrors.uris : ''}
				hint="Matched exactly — scheme, host, port, path. Register every origin you use (dev, prod)."
			/>
			<ScopePills
				id="editScopes"
				label="Scopes"
				bind:scopes={editScopes}
				error={editScopes.length === 0 ? editErrors.scopes : ''}
				hint="Click a pill to toggle. openid is always granted — it is required for sign-in."
			/>
			{#if editError}
				<p class="error" role="alert">{editError}</p>
			{/if}
		{/if}
	</form>
	{#snippet footer()}
		<div class="flex items-center gap-2 justify-end">
			<Button variant="ghost" onclick={cancelEdit}>Cancel</Button>
			<Button variant="primary" disabled={editSaving} onclick={saveEdit}>
				{editSaving ? 'Saving…' : 'Save changes'}
			</Button>
		</div>
	{/snippet}
</Modal>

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
	.field { margin-bottom: 0.75rem; display: flex; flex-direction: column; gap: 0.35rem; }
	.field label { font-size: 0.875rem; font-weight: 500; color: var(--text); }
	.hint { margin: 0; }
	.flash {
		margin: 0 0 1rem;
		padding: 0.6rem 0.85rem;
		border: 1px solid color-mix(in srgb, var(--success) 45%, transparent);
		background: color-mix(in srgb, var(--success) 12%, transparent);
		color: var(--success);
		border-radius: var(--radius-sm);
		font-size: 0.85rem;
	}
	/* Checkbox rows: label wraps the control so the whole line is clickable. */
	.check {
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		font-size: 0.875rem;
		font-weight: 500;
		color: var(--text);
		cursor: pointer;
	}
	.check input[type='checkbox'] {
		width: 1.05rem;
		height: 1.05rem;
		accent-color: var(--primary);
		cursor: pointer;
	}
	.notice {
		display: flex;
		align-items: flex-start;
		gap: 0.5rem;
		margin: 0.25rem 0 0;
		padding: 0.5rem 0.65rem;
		border: 1px solid color-mix(in srgb, var(--warning) 45%, transparent);
		background: color-mix(in srgb, var(--warning) 12%, transparent);
		color: var(--warning);
		border-radius: var(--radius-sm);
		font-size: 0.8rem;
		line-height: 1.45;
	}
	.notice svg { flex-shrink: 0; margin-top: 0.15rem; }
	.static-label { font-size: 0.875rem; font-weight: 500; color: var(--text); }
	.app-id-static {
		display: block;
		font-size: 0.85rem;
		background: var(--surface-2);
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		padding: 0.55rem 0.7rem;
		word-break: break-all;
	}
	.stack { display: flex; flex-direction: column; gap: 0.75rem; }
	.app-card { display: flex; align-items: center; justify-content: space-between; gap: 1rem; padding: 0.85rem 1rem; }
	.app-main { display: flex; flex-direction: column; gap: 0.3rem; min-width: 0; }
	.app-title { display: flex; align-items: center; gap: 0.5rem; flex-wrap: wrap; }
	.app-name { font-weight: 600; }
	.app-id { display: flex; align-items: center; gap: 0.5rem; font-size: 0.85rem; min-width: 0; }
	.app-id code { word-break: break-all; }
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
	/* The DS modal panel has no height limit; cap it so the footer stays
	   reachable on short viewports instead of being clipped off-screen. */
	:global(.edit-app-panel) {
		max-height: calc(100dvh - 2rem);
		overflow-y: auto;
		overscroll-behavior: contain;
	}
</style>
