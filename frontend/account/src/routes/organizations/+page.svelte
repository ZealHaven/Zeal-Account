<script lang="ts">
	import { Avatar, Button, LinkButton } from '@zeal-haven/design-system';
	import { onMount } from 'svelte';
	import { api, ApiError, redirectIfLoggedOut } from '../../lib/api';
	import type { OrganizationsResponse, Organization } from '../../lib/types';

	let loading = $state(true);
	let error = $state('');
	let orgs = $state<Organization[]>([]);

	onMount(load);

	async function load() {
		loading = true;
		error = '';
		try {
			const res = await api<OrganizationsResponse>('/api/organizations');
			orgs = res.organizations;
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) {
				redirectIfLoggedOut(err, '/organizations');
				return;
			}
			error = err instanceof ApiError ? err.message : 'Failed to load';
		} finally {
			loading = false;
		}
	}

	function initial(name: string): string {
		return (name.trim()[0] ?? '?').toUpperCase();
	}
</script>

<div class="page-head">
	<h1>Organizations</h1>
	<LinkButton variant="primary" href="/organizations/new">New organization</LinkButton>
</div>

{#if loading}
	<p class="muted" role="status" aria-live="polite">Loading…</p>
{:else if error}
	<p class="error" role="alert">{error}</p>
	<Button variant="secondary" onclick={load}>Try again</Button>
{:else if orgs.length === 0}
	<div class="empty">
		<p>No organizations yet — create one to configure apps and OIDC.</p>
		<LinkButton variant="primary" href="/organizations/new">Create your first organization</LinkButton>
	</div>
{:else}
	<div class="stack">
		{#each orgs as o (o.id)}
			<a class="card card-hover org-card" href={`/organizations/${o.id}`}>
				<Avatar name={o.name} />
				<span class="org-main">
					<span class="org-name">{o.name}</span>
					<span class="org-meta">Created {new Date(o.created_at).toLocaleDateString()}</span>
				</span>
				<span class="org-chevron" aria-hidden="true">
					<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m9 18 6-6-6-6" /></svg>
				</span>
			</a>
		{/each}
	</div>
{/if}

<style>
	.org-card {
		display: flex;
		align-items: flex-start;
		gap: 0.95rem;
		padding: 1.1rem 1.2rem;
	}

	.org-main {
		display: flex;
		flex-direction: column;
		gap: 0.15rem;
		min-width: 0;
		flex: 1;
	}

	.org-name {
		font-weight: 600;
		font-size: 1.05rem;
		letter-spacing: -0.01em;
	}

	.org-meta {
		color: var(--text-muted);
		font-size: 0.775rem;
		margin-top: 0.35rem;
	}

	.org-chevron {
		color: var(--text-muted);
		font-size: 1.4rem;
		line-height: 1;
		align-self: center;
	}

	.stack {
		display: flex;
		flex-direction: column;
		gap: 0.75rem;
	}
</style>
