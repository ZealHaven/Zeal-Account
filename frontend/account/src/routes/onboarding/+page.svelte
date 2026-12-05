<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '../../lib/api';
	import { Form, FormField, Button } from '@zeal-haven/design-system';
	import { RecoveryCodes } from '@zeal-haven/design-system';
	import type { AccountIdentity, MeResponse } from '../../lib/types';

	let name = $state('');
	let identityID = $state('');
	let description = $state('');
	let identities = $state<AccountIdentity[]>([]);

	// Google sign-up issues recovery codes once; they are shown before the
	// first persona so the user can save their only fallback.
	let pendingCodes = $state<string[] | null>(null);
	let codesAck = $state(false);

	// Identity belongs to the account and is created/verified in Settings.
	// Prefer a verified identity; never let persona creation mint a new claim.
	onMount(async () => {
		try {
			const me = await api<MeResponse>('/api/me');
			identities = me.identities ?? [];
			const chosen = identities.find((i) => i.status === 'verified') ?? identities[0];
			if (chosen) identityID = chosen.id;
		} catch {
			// Persona can still be created without an identity.
		}
		if (page.url.searchParams.get('recovery') === '1') {
			try {
				const res = await api<{ recovery_codes: string[] }>('/api/me/recovery-codes/initial');
				pendingCodes = res.recovery_codes;
			} catch {
				// Nothing pending (already collected or issued elsewhere).
			}
		}
	});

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
					identity_id: identityID || undefined,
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
		{#if pendingCodes}
			<h1>Save your recovery codes</h1>
			<p class="sub">Ten one-time codes — each resets your password once.</p>
			<RecoveryCodes
				codes={pendingCodes}
				bind:acknowledged={codesAck}
				warning="You cannot view these codes again after leaving this page — save them now"
			/>
			<div class="btn-row">
				<Button
					type="button"
					variant="primary"
					class="w-full"
					disabled={!codesAck}
					onclick={() => {
						pendingCodes = null;
						codesAck = false;
					}}
				>
					Continue
				</Button>
			</div>
		{:else}
			<h1>Create your first persona</h1>
			<p class="sub">A persona is the identity products see. You can create more later.</p>
			<Form onsubmit={submit} {...({ onfocusout: handleBlur } as any)}>
			<FormField id="name" label="Name" bind:value={name} error={errors.name} autocomplete="name" />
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
				Identities are added and verified in <a href="/settings">Settings</a>. You can create
				the persona without one.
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
			<Button type="submit" variant="primary" class="w-full" disabled={submitting} {...({ 'aria-busy': submitting } as any)}>
				{#if submitting}
					<svg class="spinner" viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
						<path d="M21 12a9 9 0 1 1-6.219-8.56" />
					</svg>
				{/if}
				{submitting ? 'Creating…' : 'Create persona'}
			</Button>
		</Form>
		{/if}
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