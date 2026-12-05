<script lang="ts">
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import { api, ApiError } from '../../../lib/api';
	import { FormField, Button, LinkButton } from '@zeal-haven/design-system';
	import type { AccountIdentity } from '../../../lib/types';

	let name = $state('');
	let identityID = $state('');
	let description = $state('');
	let identities = $state<AccountIdentity[]>([]);

	let errors = $state<{ name?: string }>({});
	let submitting = $state(false);
	let serverError = $state('');

	function validate(): boolean {
		const e: { name?: string } = {};
		if (!name.trim()) e.name = 'Name is required';
		errors = e;
		return Object.keys(e).length === 0;
	}

	function validateName() {
		if (!name.trim()) errors = { ...errors, name: 'Name is required' };
		else {
			const { name: _n, ...rest } = errors;
			errors = rest;
		}
	}

	onMount(() => {
		document.getElementById('name')?.focus();
		api<{ identities: AccountIdentity[] }>('/api/me/identities')
			.then((res) => {
				identities = res.identities ?? [];
			})
			.catch(() => {
				identities = [];
			});
	});

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		serverError = '';
		if (!validate()) return;
		submitting = true;
		try {
			await api('/api/personas', {
				method: 'POST',
				body: {
					name: name.trim(),
					identity_id: identityID || undefined,
					description: description.trim() || undefined
				}
			});
			goto('/personas');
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
			<a href="/personas" class="crumb">Personas</a>
			<span class="crumb-sep">/</span>
			New persona
		</h1>
	</div>

	<div class="card">
		<form onsubmit={submit}>
			<div onfocusout={validateName}>
				<FormField id="name" label="Name" required={true} bind:value={name} error={errors.name} />
			</div>
			<div class="field">
				<label class="label" for="identity">Identity</label>
				<select id="identity" class="input" bind:value={identityID}>
					<option value="">No identity</option>
					{#each identities as identity (identity.id)}
						<option value={identity.id}>
							{identity.value} ({identity.status})
						</option>
					{/each}
				</select>
			</div>
			<p class="hint">
				Identities are added and verified in <a href="/settings">Settings</a>. A persona can
				only point at one your account already has.
			</p>
			<FormField
				id="description"
				label="Description (optional)"
				textarea
				bind:value={description}
				rows={3}
			/>
			{#if serverError}
				<p class="error" role="alert">{serverError}</p>
			{/if}
			<div class="btn-row">
				<Button type="submit" variant="primary" disabled={submitting} {...({ 'aria-busy': submitting } as any)}>
					{submitting ? 'Creating…' : 'Create persona'}
				</Button>
				<LinkButton variant="ghost" href="/personas">Cancel</LinkButton>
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
</style>
