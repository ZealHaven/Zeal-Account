<script lang="ts">
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import { api, ApiError } from '../../../lib/api';
	import { FormField, Button, LinkButton } from '@zeal-haven/design-system';

	let name = $state('');
	let identity = $state('');
	let description = $state('');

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
					identity: identity.trim() || undefined,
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
			<FormField
				id="identity"
				label="Identity (optional)"
				bind:value={identity}
				placeholder="email, phone, handle…"
			/>
			<p class="hint">Optional — you can verify an identity later via email.</p>
			<FormField
				id="description"
				label="Description (optional)"
				textarea
				bind:value={description}
				rows={3}
			/>
			<p class="hint">Optional — you can verify an identity later via email.</p>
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
