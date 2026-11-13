<script lang="ts">
	import { goto } from '$app/navigation';
	import { api, ApiError } from '../../../lib/api';
	import { FormField, Button, LinkButton } from '@zeal-haven/design-system';

	let name = $state('');

	let errors = $state<{ name?: string }>({});
	let submitting = $state(false);
	let serverError = $state('');
	$effect(() => {
		void name;
		serverError = '';
	});

	function validate(): boolean {
		const e: { name?: string } = {};
		if (!name.trim()) e.name = 'Name is required';
		errors = e;
		return Object.keys(e).length === 0;
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		serverError = '';
		if (!validate()) return;
		submitting = true;
		try {
			await api('/api/organizations', {
				method: 'POST',
				body: { name: name.trim() }
			});
			goto('/organizations');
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
			New organization
		</h1>
	</div>

	<div class="card">
		<form onsubmit={submit}>
			<FormField id="name" label="Name" bind:value={name} error={errors.name} required />
			{#if serverError}
				<p class="error" role="alert">{serverError}</p>
			{/if}
			<div class="btn-row">
				<Button type="submit" variant="primary" disabled={submitting}>
					{submitting ? 'Creating…' : 'Create organization'}
				</Button>
				<LinkButton variant="ghost" href="/organizations">Cancel</LinkButton>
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
