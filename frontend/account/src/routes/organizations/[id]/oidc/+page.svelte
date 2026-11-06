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
</script>

<div class="page-head">
	<h1>
		<a href="/organizations" class="crumb">Organizations</a>
		<span class="crumb-sep">/</span>
		<a href={`/organizations/${orgId}`} class="crumb">{orgName || orgId}</a>
		<span class="crumb-sep">/</span>
		OIDC
	</h1>
	<LinkButton variant="secondary" href={`/organizations/${orgId}`}>Back</LinkButton>
</div>

{#if loading}
	<p class="muted">Loading…</p>
{:else if error}
	<p class="error">{error}</p>
{:else if info}
	<div class="card">
		{#each Object.entries(info) as [k, v]}
			<div class="row"><span class="key">{k}</span><code>{v}</code></div>
		{/each}
	</div>
{/if}

<style>
	.crumb { color: var(--text-muted); text-decoration: none; }
	.crumb:hover { color: var(--primary); text-decoration: none; }
	.crumb-sep { color: var(--text-faint); margin: 0 0.35rem; }
	.row { display: flex; flex-direction: column; gap: 0.25rem; padding: 0.5rem 0; border-bottom: 1px solid var(--border, #eee); }
	.key { font-weight: 600; font-size: 0.85rem; color: var(--text-muted); }
</style>
