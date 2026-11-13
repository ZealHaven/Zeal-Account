<script lang="ts">
	import { Avatar, Button, LinkButton, Modal } from '@zeal-haven/design-system';
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { api, ApiError, redirectIfLoggedOut } from '../../../../lib/api';
	import type { OrgMember, OrgMembersResponse, Organization } from '../../../../lib/types';

	const orgId = $derived(page.params.id);

	let loading = $state(true);
	let error = $state('');
	let orgName = $state('');
	let members = $state<OrgMember[]>([]);

	let roleError = $state('');
	let roleSuccess = $state('');

	// Remove member modal state
	let removeOpen = $state(false);
	let removeTarget = $state<{ accountId: string; username: string } | null>(null);
	let removing = $state(false);
	let removeError = $state('');

	// Role elevation confirmation modal state
	let roleConfirmOpen = $state(false);
	let rolePending = $state<{ accountId: string; username: string; currentRole: string; newRole: string } | null>(null);
	let roleChanging = $state(false);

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

	function openRemove(m: OrgMember) {
		removeTarget = { accountId: m.account_id, username: m.username ?? m.account_id };
		removeError = '';
		removeOpen = true;
	}

	async function confirmRemove() {
		if (!removeTarget) return;
		removing = true;
		removeError = '';
		try {
			await api(`/api/organizations/${orgId}/members/${removeTarget.accountId}`, { method: 'DELETE' });
			members = members.filter((m) => m.account_id !== removeTarget!.accountId);
			removeOpen = false;
			removeTarget = null;
		} catch (err) {
			removeError = err instanceof ApiError ? err.message : 'Failed to remove';
		} finally {
			removing = false;
		}
	}

	function requestRoleChange(m: OrgMember, newRole: string) {
		roleError = '';
		roleSuccess = '';
		if (newRole === 'superadmin' && m.role !== 'superadmin') {
			rolePending = { accountId: m.account_id, username: m.username ?? m.account_id, currentRole: m.role, newRole };
			roleConfirmOpen = true;
			return;
		}
		performRoleChange(m.account_id, m.username ?? m.account_id, newRole);
	}

	async function performRoleChange(accountId: string, username: string, newRole: string) {
		roleChanging = true;
		roleError = '';
		try {
			await api(`/api/organizations/${orgId}/members/${accountId}`, {
				method: 'PATCH',
				body: { role: newRole }
			});
			members = members.map((m) => (m.account_id === accountId ? { ...m, role: newRole as 'superadmin' | 'member' } : m));
			roleSuccess = `Role updated for ${username}.`;
		} catch (err) {
			roleError = err instanceof ApiError ? err.message : 'Failed to update role';
		} finally {
			roleChanging = false;
			roleConfirmOpen = false;
			rolePending = null;
		}
	}

	async function confirmRoleChange() {
		if (!rolePending) return;
		await performRoleChange(rolePending.accountId, rolePending.username, rolePending.newRole);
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

<nav class="subnav" aria-label="Organization sections">
	<a href={`/organizations/${orgId}/members`} aria-current="page">Members</a>
	<a href={`/organizations/${orgId}/apps`}>Apps &amp; OIDC</a>
	<a href={`/organizations/${orgId}/oidc`}>OIDC provider reference</a>
</nav>

{#if loading}
	<p class="muted" role="status" aria-live="polite">Loading…</p>
{:else if error}
	<p class="error" role="alert">{error}</p>
{:else if members.length === 0}
	<div class="empty">
		<p>No members yet.</p>
		<LinkButton variant="primary" href={`/organizations/${orgId}/members/new`}>Add your first member</LinkButton>
	</div>
{:else}
	{#if roleError}
		<p class="error" role="alert">{roleError}</p>
	{/if}
	{#if roleSuccess}
		<p class="success" role="status" aria-live="polite">{roleSuccess}</p>
	{/if}
	<div class="stack">
		{#each members as m (m.account_id)}
			<div class="card member-card">
				<Avatar name={m.username ?? m.account_id} />
				<span class="member-main">
					<span class="member-name">{m.username ?? m.account_id}</span>
					<span class="member-meta">Current role: {m.role}</span>
				</span>
				<div class="member-actions">
					<label class="sr-only" for={`role-${m.account_id}`}>Role for {m.username ?? m.account_id}</label>
					<select
						id={`role-${m.account_id}`}
						class="input role-select"
						value={m.role}
						onchange={(e) => requestRoleChange(m, (e.target as HTMLSelectElement).value)}
					>
						<option value="member">member</option>
						<option value="superadmin">superadmin</option>
					</select>
					<Button variant="danger" onclick={() => openRemove(m)}>Remove</Button>
				</div>
			</div>
		{/each}
	</div>
{/if}

<Modal open={removeOpen} title="Remove member" onclose={() => (removeOpen = false)}>
	<p>Remove {removeTarget?.username} from this organization? They lose access immediately.</p>
	{#if removeError}
		<p class="error" role="alert">{removeError}</p>
	{/if}
	{#snippet footer()}
		<div class="flex items-center gap-2 justify-end">
			<Button variant="ghost" onclick={() => (removeOpen = false)}>Cancel</Button>
			<Button variant="danger" disabled={removing} onclick={confirmRemove}>
				{removing ? 'Removing…' : 'Remove'}
			</Button>
		</div>
	{/snippet}
</Modal>

<Modal open={roleConfirmOpen} title="Elevate to superadmin" onclose={() => (roleConfirmOpen = false)}>
	<p>
		Grant superadmin to {rolePending?.username}? Superadmins can manage members, apps, and OIDC settings.
		Current role: {rolePending?.currentRole}.
	</p>
	{#snippet footer()}
		<div class="flex items-center gap-2 justify-end">
			<Button variant="ghost" onclick={() => { roleConfirmOpen = false; rolePending = null; }}>Cancel</Button>
			<Button variant="danger" disabled={roleChanging} onclick={confirmRoleChange}>
				{roleChanging ? 'Updating…' : 'Confirm'}
			</Button>
		</div>
	{/snippet}
</Modal>

<style>
	.crumb { color: var(--text-muted); text-decoration: none; }
	.crumb:hover { color: var(--primary); text-decoration: none; }
	.crumb-sep { color: var(--text-faint); margin: 0 0.35rem; }

	.subnav { display: flex; gap: 1rem; margin-bottom: 1rem; flex-wrap: wrap; }
	.subnav a { color: var(--primary); text-decoration: none; font-weight: 500; padding: 0.25rem 0; border-bottom: 2px solid transparent; }
	.subnav a:hover { text-decoration: underline; }
	.subnav a[aria-current="page"] { text-decoration: underline; font-weight: 600; }

	.member-card {
		display: flex;
		align-items: center;
		gap: 0.95rem;
		padding: 1.1rem 1.2rem;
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

	.role-select {
		min-height: 2.75rem;
	}

	.stack {
		display: flex;
		flex-direction: column;
		gap: 0.75rem;
	}

	.sr-only {
		position: absolute;
		width: 1px;
		height: 1px;
		padding: 0;
		margin: -1px;
		overflow: hidden;
		clip: rect(0, 0, 0, 0);
		clip-path: inset(50%);
		white-space: nowrap;
		border: 0;
	}
</style>