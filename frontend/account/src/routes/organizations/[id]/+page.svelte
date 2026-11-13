<script lang="ts">
	import { LinkButton, Button } from '@zeal-haven/design-system';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, ApiError, redirectIfLoggedOut } from '../../../lib/api';
	import type { Organization } from '../../../lib/types';

	const orgId = $derived(page.params.id);

	let loading = $state(true);
	let error = $state('');
	let org = $state<Organization | null>(null);
	let copied = $state(false);

	onMount(load);
	$effect(() => { orgId; load(); });

	async function load() {
		loading = true;
		error = '';
		try {
			const res = await api<{ organization: Organization }>(`/api/organizations/${orgId}`);
			org = res.organization;
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) {
				redirectIfLoggedOut(err, `/organizations/${orgId}`);
				return;
			}
			error = err instanceof ApiError ? err.message : 'Failed to load';
		} finally {
			loading = false;
		}
	}

	async function copyId() {
		if (!org) return;
		try {
			await navigator.clipboard.writeText(org.id);
			copied = true;
			setTimeout(() => (copied = false), 2000);
		} catch {
			// ignore
		}
	}
</script>

{#if loading}
	<p class="muted" role="status" aria-live="polite">Loading…</p>
{:else if error}
	<p class="error" role="alert">{error}</p>
{:else if org}
	<div class="page-head">
		<h1>
			<a href="/organizations" class="crumb">Organizations</a>
			<span class="crumb-sep">/</span>
			{org.name}
		</h1>
	</div>
	<nav class="subnav" aria-label="Organization sections">
		<a href={`/organizations/${org.id}/members`}>Members</a>
		<a href={`/organizations/${org.id}/apps`}>Apps &amp; OIDC</a>
		<a href={`/organizations/${org.id}/oidc`}>OIDC provider reference</a>
	</nav>
	<div class="card">
		<p class="muted">Organization ID: <code>{org.id}</code>
			<Button type="button" variant="secondary" size="sm" onclick={copyId}>
				{copied ? 'Copied!' : 'Copy'}
			</Button>
		</p>
	</div>
{/if}

<style>
	.subnav { display: flex; gap: 1rem; margin-bottom: 1rem; flex-wrap: wrap; }
	.subnav a { color: var(--primary); text-decoration: none; font-weight: 500; padding: 0.25rem 0; border-bottom: 2px solid transparent; }
	.subnav a:hover { text-decoration: underline; }
	.crumb { color: var(--text-muted); text-decoration: none; }
	.crumb:hover { color: var(--primary); text-decoration: none; }
	.crumb-sep { color: var(--text-faint); margin: 0 0.35rem; }
</style>