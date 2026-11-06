<script lang="ts">
	import { Avatar, Button, LinkButton } from '@zeal-haven/design-system';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, ApiError, redirectIfLoggedOut } from '../../../../lib/api';
	import type { OrgMember, OrgMembersResponse, Organization } from '../../../../lib/types';

	const orgId = $derived(page.params.id);

	let loading = $state(true);
	let error = $state('');
	let orgName = $state('');
	let members = $state<OrgMember[]>([]);

	onMount(load);

	async function load() {
		loading = true;
		error = '';
		try {
			const orgRes = await api<{ organization: Organization }>(`/api/organizations/${orgId}`);
			orgName = orgRes.organization.name;
			const res = await api<OrgMembersResponse>(`/api/organizations/${orgId}/members`);
			members = res.members;
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) {
				redirectIfLoggedOut(err, `/organizations/${orgId}/members`);
				return;
			}
			error = err instanceof ApiError ? err.message : 'Failed to load';
		} finally {
			loading = false;
		}
	}

	async function removeMember(accountId: string) {
		if (!confirm('Remove this member?')) return;
		try {
			await api(`/api/organizations/${orgId}/members/${accountId}`, { method: 'DELETE' });
			members = members.filter((m) => m.account_id !== accountId);
		} catch (err) {
			alert(err instanceof ApiError ? err.message : 'Failed to remove');
		}
	}

	async function changeRole(accountId: string, newRole: string) {
		try {
			await api(`/api/organizations/${orgId}/members/${accountId}`, {
				method: 'PATCH',
				body: { role: newRole }
			});
			members = members.map((m) => (m.account_id === accountId ? { ...m, role: newRole as 'superadmin' | 'member' } : m));
		} catch (err) {
			alert(err instanceof ApiError ? err.message : 'Failed to update role');
		}
	}

	function initial(name: string): string {
		return (name.trim()[0] ?? '?').toUpperCase();
	}
</script>

<div class="page-head">
	<h1>
		<a href="/organizations" class="crumb">Organizations</a>
		<span class="crumb-sep">/</span>
		<a href={`/organizations/${orgId}`} class="crumb">{orgName || orgId}</a>
		<span class="crumb-sep">/</span>
		Members
	</h1>
	<LinkButton variant="primary" href={`/organizations/${orgId}/members/new`}>Add member</LinkButton>
</div>

{#if loading}
	<p class="muted">Loading…</p>
{:else if error}
	<p class="error">{error}</p>
{:else if members.length === 0}
	<div class="empty">
		<p>No members yet.</p>
		<LinkButton variant="primary" href={`/organizations/${orgId}/members/new`}>Add your first member</LinkButton>
	</div>
{:else}
	<div class="stack">
		{#each members as m (m.account_id)}
			<div class="card member-card">
				<Avatar name={m.username ?? m.account_id} />
				<span class="member-main">
					<span class="member-name">{m.username ?? m.account_id}</span>
					<span class="member-meta">{m.role}</span>
				</span>
				<div class="member-actions">
					<select class="input" value={m.role} onchange={(e) => changeRole(m.account_id, (e.target as HTMLSelectElement).value)}>
						<option value="member">member</option>
						<option value="superadmin">superadmin</option>
					</select>
					<Button variant="danger" onclick={() => removeMember(m.account_id)}>Remove</Button>
				</div>
			</div>
		{/each}
	</div>
{/if}

<style>
	.crumb { color: var(--text-muted); text-decoration: none; }
	.crumb:hover { color: var(--primary); text-decoration: none; }
	.crumb-sep { color: var(--text-faint); margin: 0 0.35rem; }

	.member-card {
		display: flex;
		align-items: center;
		gap: 0.95rem;
		padding: 1.1rem 1.2rem;
	}

	.avatar {
		width: 2.25rem;
		height: 2.25rem;
		border-radius: 50%;
		background: var(--primary-soft);
		color: var(--primary);
		display: inline-flex;
		align-items: center;
		justify-content: center;
		font-weight: 600;
		flex-shrink: 0;
	}

	.member-main {
		display: flex;
		flex-direction: column;
		gap: 0.15rem;
		min-width: 0;
		flex: 1;
	}

	.member-name {
		font-weight: 600;
		font-size: 1.05rem;
		letter-spacing: -0.01em;
	}

	.member-meta {
		color: var(--text-faint);
		font-size: 0.775rem;
		margin-top: 0.35rem;
	}

	.member-actions {
		display: flex;
		gap: 0.5rem;
		align-items: center;
		flex-wrap: wrap;
	}

	.stack {
		display: flex;
		flex-direction: column;
		gap: 0.75rem;
	}
</style>
