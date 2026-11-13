<script lang="ts">
	import { Avatar, LinkButton } from '@zeal-haven/design-system';
	import { onMount } from 'svelte';
	import { api, ApiError, redirectIfLoggedOut } from '../lib/api';
	import type { MeResponse } from '../lib/types';

	let loading = $state(true);
	let error = $state('');
	let data = $state<MeResponse | null>(null);

	async function load() {
		loading = true;
		error = '';
		try {
			data = await api<MeResponse>('/api/me');
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) {
				redirectIfLoggedOut(err, '/');
				return;
			}
			error = err instanceof ApiError ? err.message : 'Failed to load';
		} finally {
			loading = false;
		}
	}

	onMount(load);
</script>

{#if loading}
	<p class="muted" role="status" aria-live="polite">Loading…</p>
{:else if error}
	<p class="error" role="alert">{error}</p>
	<button type="button" class="btn-row" onclick={load}>Try again</button>
{:else if data}
	<div class="page-head">
		<div>
			<h1>Overview</h1>
			<p class="muted" style="margin: 0">Signed in as <strong>{data.account.username}</strong></p>
		</div>
	</div>

	<section class="card" style="margin-bottom: 1rem">
		<div class="section-head">
			<h2 style="margin: 0">Your personas</h2>
			<LinkButton variant="secondary" size="sm" href="/personas/new">New persona</LinkButton>
		</div>

		{#if data.personas.length === 0}
			<div class="empty">
				<p>No personas yet — a persona is the identity products see.</p>
				<LinkButton variant="primary" href="/onboarding">Create your first persona</LinkButton>
			</div>
		{:else}
			<div class="prow-list">
				{#each data.personas as p (p.id)}
					<a class="prow" href={`/personas/${p.id}`}>
						<Avatar name={p.name} />
						<span class="prow-main">
							<span class="prow-name">{p.name}</span>
							{#if p.identity}
								<span class="prow-identity">{p.identity}</span>
							{/if}
						</span>
						<span class="prow-chevron" aria-hidden="true">
							<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
								<path d="m9 18 6-6-6-6" />
							</svg>
						</span>
					</a>
				{/each}
			</div>
		{/if}
	</section>

	<div class="tiles">
		<a class="tile" href="/settings">
			<span class="tile-title">Settings</span>
			<span class="tile-desc">Username, password, recovery codes</span>
		</a>
	</div>
{/if}

<style>
	.section-head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		margin-bottom: 1rem;
	}

	.prow-list {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
	}

	.prow {
		display: flex;
		align-items: center;
		gap: 0.85rem;
		padding: 0.65rem 0.75rem;
		border-radius: var(--radius-sm);
		color: var(--text);
		text-decoration: none;
		transition: background-color var(--speed) ease;
	}

	.prow:hover {
		background: var(--surface-3);
		text-decoration: none;
	}

	.prow-main {
		display: flex;
		flex-direction: column;
		min-width: 0;
		flex: 1;
	}

	.prow-name {
		font-weight: 600;
		font-size: 0.95rem;
	}

	.prow-identity {
		color: var(--text-muted);
		font-size: 0.85rem;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.prow-chevron {
		color: var(--text-faint);
		font-size: 1.3rem;
		line-height: 1;
	}

	.tiles {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(11rem, 1fr));
		gap: 0.75rem;
	}

	.tile {
		display: flex;
		flex-direction: column;
		gap: 0.2rem;
		background: var(--surface);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		padding: 1rem 1.1rem;
		color: var(--text);
		text-decoration: none;
		box-shadow: var(--shadow-sm);
		transition:
			border-color var(--speed) ease,
			box-shadow var(--speed) ease;
	}

	.tile:hover {
		border-color: var(--border-strong);
		box-shadow: var(--shadow);
		text-decoration: none;
	}

	.tile-title {
		font-weight: 600;
		font-size: 0.95rem;
	}

	.tile-desc {
		color: var(--text-muted);
		font-size: 0.8rem;
	}
</style>
