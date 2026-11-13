<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '../../lib/api';
	import { Form, FormField, Button } from '@zeal-haven/design-system';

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

	function validateField(field: 'name') {
		const e = { ...errors };
		delete e.name;
		if (field === 'name' && !name.trim()) e.name = 'Name is required';
		errors = e;
	}

	function handleBlur(event: FocusEvent) {
		const id = (event.target as HTMLElement | null)?.id;
		if (id === 'name') validateField('name');
	}

	function navigateAfterCreate(next: string | null) {
		const target = next && next.startsWith('/') && !next.startsWith('//') ? next : '/';
		if (target.startsWith('/authorize')) {
			window.location.assign(target);
			return;
		}
		goto(target);
	}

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
			navigateAfterCreate(page.url.searchParams.get('next'));
		} catch (err) {
			serverError = err instanceof ApiError ? err.message : 'Something went wrong';
		} finally {
			submitting = false;
		}
	}
</script>

<div class="auth">
	<div class="auth-card">
		<h1>Create your first persona</h1>
		<p class="sub">A persona is the identity products see. You can create more later.</p>
		<Form onsubmit={submit} {...({ onfocusout: handleBlur } as any)}>
			<FormField id="name" label="Name" bind:value={name} error={errors.name} autocomplete="name" />
			<FormField
				id="identity"
				label="Identity (optional)"
				bind:value={identity}
				placeholder="email, phone, handle…"
			/>
			<p class="hint">Pending claims may collide — the first account to verify owns the identity.</p>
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
			<Button type="submit" variant="primary" class="w-full" disabled={submitting} {...({ 'aria-busy': submitting } as any)}>
				{#if submitting}
					<svg class="spinner" viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
						<path d="M21 12a9 9 0 1 1-6.219-8.56" />
					</svg>
				{/if}
				{submitting ? 'Creating…' : 'Create persona'}
			</Button>
		</Form>
	</div>
</div>

<style>
	.spinner {
		animation: spin 0.8s linear infinite;
	}
	@keyframes spin {
		to {
			transform: rotate(360deg);
		}
	}
</style>