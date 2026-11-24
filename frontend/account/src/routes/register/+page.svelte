<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '../../lib/api';
	import { Form, FormField, Button } from '@zeal-haven/design-system';
	import { RecoveryCodes } from '@zeal-haven/design-system';
	import type { RegisterResponse } from '../../lib/types';

	let username = $state('');
	let password = $state('');
	let confirm = $state('');

	let errors = $state<{ username?: string; password?: string; confirm?: string }>({});
	let submitting = $state(false);
	let serverError = $state('');
	let recoveryCodes = $state<string[] | null>(null);
	let acknowledged = $state(false);

	function validate(): boolean {
		const e: { username?: string; password?: string; confirm?: string } = {};
		if (username.length < 3 || username.length > 32) {
			e.username = 'Username must be 3-32 characters';
		} else if (!/^[a-z0-9._-]+$/i.test(username)) {
			e.username = 'Only letters, numbers, dots, underscores, hyphens';
		}
		if (password.length < 8) {
			e.password = 'Password must be at least 8 characters';
		}
		if (confirm !== password) {
			e.confirm = 'Passwords must match';
		}
		errors = e;
		return Object.keys(e).length === 0;
	}

	function validateField(field: 'username' | 'password' | 'confirm') {
		const e = { ...errors };
		delete e[field];
		if (field === 'username') {
			if (username.length < 3 || username.length > 32) {
				e.username = 'Username must be 3-32 characters';
			} else if (username && !/^[a-z0-9._-]+$/i.test(username)) {
				e.username = 'Only letters, numbers, dots, underscores, hyphens';
			}
		} else if (field === 'password') {
			if (password.length < 8) e.password = 'Password must be at least 8 characters';
		} else {
			if (confirm !== password) e.confirm = 'Passwords must match';
		}
		errors = e;
	}

	function handleBlur(event: FocusEvent) {
		const id = (event.target as HTMLElement | null)?.id;
		if (id === 'username' || id === 'password' || id === 'confirm') {
			validateField(id as 'username' | 'password' | 'confirm');
		}
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		serverError = '';
		if (!validate()) return;
		submitting = true;
		try {
			const res = await api<RegisterResponse>('/api/auth/register', {
				method: 'POST',
				body: { username, password }
			});
			recoveryCodes = res.recovery_codes;
		} catch (err) {
			serverError = err instanceof ApiError ? err.message : 'Something went wrong';
		} finally {
			submitting = false;
		}
	}

	// Preserve the OIDC `next` through registration so a new user lands back
	// in the app that started the flow instead of the account portal.
	function withNext(path: string): string {
		const next = page.url.searchParams.get('next');
		return next ? `${path}?next=${encodeURIComponent(next)}` : path;
	}

	let loginHref = $derived(withNext('/login'));

	function continueOnboarding() {
		goto(withNext('/onboarding'));
	}
</script>

<div class="auth">
	<div class="auth-card">
		{#if recoveryCodes}
			<h1>Save your recovery codes</h1>
			<p class="sub">Ten one-time codes — each resets your password once.</p>
			<RecoveryCodes
				codes={recoveryCodes}
				bind:acknowledged
				warning="You cannot view these codes again after leaving this page — save them now"
			/>
			<div class="btn-row">
				<Button
					type="button"
					variant="primary"
					class="w-full"
					disabled={!acknowledged}
					onclick={continueOnboarding}
				>
					Continue
				</Button>
			</div>
		{:else}
			<h1>Create account</h1>
			<p class="sub">Username and password — nothing else.</p>
			<Form onsubmit={submit} {...({ onfocusout: handleBlur } as any)}>
				<FormField
					id="username"
					label="Username"
					bind:value={username}
					error={errors.username}
					autocomplete="username"
				/>
				<FormField
					id="password"
					label="Password"
					type="password"
					bind:value={password}
					error={errors.password}
					autocomplete="new-password"
				/>
				<FormField
					id="confirm"
					label="Confirm password"
					type="password"
					bind:value={confirm}
					error={errors.confirm}
					autocomplete="new-password"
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
					{submitting ? 'Creating…' : 'Create account'}
				</Button>
			</Form>
			<div class="auth-foot">
				<span>Already have an account? <a href={loginHref}>Log in</a></span>
			</div>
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