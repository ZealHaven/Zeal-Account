<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '../../lib/api';
	import { Form, FormField, Button, LinkButton } from '@zeal-haven/design-system';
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

	let googleEnabled = $state(false);
	onMount(async () => {
		try {
			const res = await api<{ enabled: boolean }>('/api/auth/google/status');
			googleEnabled = res.enabled;
		} catch {
			googleEnabled = false;
		}
	});
	let googleStartHref = $derived.by(() => {
		const next = page.url.searchParams.get('next');
		return next ? `/api/auth/google/start?next=${encodeURIComponent(next)}` : '/api/auth/google/start';
	});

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
			<p class="sub">Username and password — or continue with Google.</p>
			{#if googleEnabled}
				<LinkButton variant="secondary" class="w-full google-btn" href={googleStartHref}>
					<svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">
						<path fill="#4285F4" d="M21.6 12.23c0-.71-.06-1.4-.18-2.06H12v3.9h5.38a4.6 4.6 0 0 1-2 3.02v2.5h3.23c1.89-1.74 2.99-4.3 2.99-7.36Z" />
						<path fill="#34A853" d="M12 22c2.7 0 4.96-.9 6.61-2.41l-3.23-2.5c-.9.6-2.05.96-3.38.96-2.6 0-4.8-1.75-5.59-4.11H3.07v2.58A10 10 0 0 0 12 22Z" />
						<path fill="#FBBC05" d="M6.41 13.94A6 6 0 0 1 6.1 12c0-.68.11-1.34.31-1.94V7.48H3.07A10 10 0 0 0 2 12c0 1.61.39 3.14 1.07 4.52l3.34-2.58Z" />
						<path fill="#EA4335" d="M12 5.95c1.47 0 2.79.5 3.83 1.5l2.87-2.87A9.6 9.6 0 0 0 12 2a10 10 0 0 0-8.93 5.48l3.34 2.58C7.2 7.7 9.4 5.95 12 5.95Z" />
					</svg>
					Continue with Google
				</LinkButton>
				<hr class="divider" />
				<p class="or-label">or create with a username</p>
			{/if}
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
	.or-label {
		color: var(--text-muted);
		font-size: 0.85rem;
		margin: -0.75rem 0 1rem;
		text-align: center;
	}
	:global(.auth-card .google-btn svg) {
		margin-right: 0.5rem;
		vertical-align: middle;
	}
	.spinner {
		animation: spin 0.8s linear infinite;
	}
	@keyframes spin {
		to {
			transform: rotate(360deg);
		}
	}
</style>