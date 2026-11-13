<script lang="ts">
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { api, ApiError } from '../../../../../lib/api';
	import { FormField, Button, LinkButton } from '@zeal-haven/design-system';
	import type { Organization } from '../../../../../lib/types';

	const orgId = $derived(page.params.id);

	let orgName = $state('');
	let username = $state('');
	let role = $state('member');

	let errors = $state<{ username?: string }>({});
	let submitting = $state(false);
	let serverError = $state('');

	async function loadOrg() {
		try {
			const res = await api<{ organization: Organization }>(`/api/organizations/${orgId}`);
			orgName = res.organization.name;
		} catch {
			// ignore; breadcrumb falls back to id
		}
	}

	$effect(() => {
		orgId;
		loadOrg();
	});

	function validate(): boolean {
		const e: { username?: string } = {};
		if (!username.trim()) e.username = 'Username is required';
		errors = e;
		return Object.keys(e).length === 0;
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		serverError = '';
		if (!validate()) return;
		submitting = true;
		try {
			await api(`/api/organizations/${orgId}/members`, {
				method: 'POST',
				body: { username: username.trim(), role }
			});
			goto(`/organizations/${orgId}/members`);
		} catch (err) {
			serverError = err instanceof ApiError ? err.message : 'Something went wrong';
		} finally {
			submitting = false;
		}
	}
</script>

<div class="narrow">
	<div class="page-head">
		<h1>
			<a href="/organizations" class="crumb">Organizations</a>
			<span class="crumb-sep">/</span>
			<a href={`/organizations/${orgId}`} class="crumb">{orgName || orgId}</a>
			<span class="crumb-sep">/</span>
			<a href={`/organizations/${orgId}/members`} class="crumb">Members</a>
			<span class="crumb-sep">/</span>
			Add member
		</h1>
	</div>

	<nav class="subnav" aria-label="Organization sections">
		<a href={`/organizations/${orgId}/members`} aria-current="page">Members</a>
		<a href={`/organizations/${orgId}/apps`}>Apps &amp; OIDC</a>
		<a href={`/organizations/${orgId}/oidc`}>OIDC provider reference</a>
	</nav>

	<div class="card">
		<form onsubmit={submit}>
			<FormField id="username" label="Username" bind:value={username} error={errors.username} required />
			<div class="field">
				<label for="role">Role</label>
				<select id="role" class="input" bind:value={role}>
					<option value="member">member</option>
					<option value="superadmin">superadmin</option>
				</select>
				<p class="hint">Superadmins can manage members, apps, and OIDC settings for this organization.</p>
			</div>
			{#if serverError}
				<p class="error" role="alert">{serverError}</p>
			{/if}
			<div class="btn-row">
				<Button type="submit" variant="primary" disabled={submitting}>
					{submitting ? 'Adding…' : 'Add member'}
				</Button>
				<LinkButton variant="ghost" href={`/organizations/${orgId}/members`}>Cancel</LinkButton>
			</div>
		</form>
	</div>
</div>

<style>
	.crumb {
		color: var(--text-muted);
		text-decoration: none;
	}
	.crumb:hover {
		color: var(--primary);
		text-decoration: none;
	}
	.crumb-sep {
		color: var(--text-faint);
		margin: 0 0.35rem;
	}
	.subnav { display: flex; gap: 1rem; margin-bottom: 1rem; flex-wrap: wrap; }
	.subnav a { color: var(--primary); text-decoration: none; font-weight: 500; padding: 0.25rem 0; border-bottom: 2px solid transparent; }
	.subnav a:hover { text-decoration: underline; }
	.subnav a[aria-current="page"] { text-decoration: underline; font-weight: 600; }
	.field {
		margin-bottom: 1rem;
		display: flex;
		flex-direction: column;
		gap: 0.25rem;
	}
	.field label {
		font-size: 0.85rem;
		color: var(--text);
	}
	.hint {
		font-size: 0.8rem;
		color: var(--text-muted);
		margin: 0.25rem 0 0;
	}
</style>