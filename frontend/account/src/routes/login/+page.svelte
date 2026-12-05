<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '../../lib/api';
	import { Form, FormField, Button, LinkButton } from '@zeal-haven/design-system';
	import type { LoginResponse } from '../../lib/types';
	import { clientIdFromNext, clientDisplayName } from '../../lib/clients';

	let username = $state('');
	let password = $state('');
	let errors = $state<{ username?: string; password?: string }>({});
	let submitting = $state(false);
	let serverError = $state('');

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
	const googleErrorMessages: Record<string, string> = {
		google_cancelled: 'Google sign-in was cancelled.',
		google_state_missing: 'Google sign-in session expired. Please try again.',
		google_state_invalid: 'Google sign-in session expired. Please try again.',
		google_state_mismatch: 'Google sign-in could not be verified. Please try again.',
		google_code_missing: 'Google did not return an authorization code.',
		google_verify_failed: 'Could not verify your Google account. Please try again.',
		google_login_failed: 'Could not sign in with Google. Please try again.'
	};
	let googleError = $derived.by(() => {
		const code = page.url.searchParams.get('error');
		return code ? (googleErrorMessages[code] ?? 'Google sign-in failed. Please try again.') : '';
	});

	let registerHref = $derived.by(() => {
		const next = page.url.searchParams.get('next');
		return next ? `/register?next=${encodeURIComponent(next)}` : '/register';
	});
	let oidcClientId = $derived(clientIdFromNext(page.url.searchParams.get('next')));
	let clientNameParam = $derived(page.url.searchParams.get('client_name') ?? page.url.searchParams.get('client') ?? '');
	let oidcClientName = $derived(clientNameParam || (oidcClientId ? clientDisplayName(oidcClientId) : ''));
	let isOidc = $derived(!!oidcClientId);

	function validate(): boolean {
		const e: { username?: string; password?: string } = {};
		if (!username) e.username = 'Username is required';
		if (!password) e.password = 'Password is required';
		errors = e;
		return Object.keys(e).length === 0;
	}

	function validateField(field: 'username' | 'password') {
		const e = { ...errors };
		if (field === 'username') {
			delete e.username;
			if (!username) e.username = 'Username is required';
		} else {
			delete e.password;
			if (!password) e.password = 'Password is required';
		}
		errors = e;
	}

	function handleBlur(event: FocusEvent) {
		const id = (event.target as HTMLElement | null)?.id;
		if (id === 'username' || id === 'password') {
			validateField(id as 'username' | 'password');
		}
	}

	// `next` is either an app route or a Go front-door route (/authorize…).
	// goto() only accepts SvelteKit routes — for anything else it throws
	// navigation_route_missing and the user would be stuck here, so those
	// get a full page load (same as the persona picker's post-select
	// redirect). Same-origin paths only: no open redirects.
	function navigateAfterLogin(next: string | null) {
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
			await api<LoginResponse>('/api/auth/login', {
				method: 'POST',
				body: { username, password }
			});
			navigateAfterLogin(page.url.searchParams.get('next'));
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) {
				serverError = 'Invalid username or password';
			} else {
				serverError = err instanceof ApiError ? err.message : 'Something went wrong';
			}
		} finally {
			submitting = false;
		}
	}
</script>

<div class="auth">
	<div class="auth-card">
		{#if isOidc && oidcClientName}
			<h1>Log in to {oidcClientName}</h1>
			<p class="sub">Sign in with your Zeal account to continue to {oidcClientName}.</p>
		{:else if isOidc}
			<h1>Log in</h1>
			<p class="sub">Sign in with your Zeal account to continue to the application that sent you here.</p>
		{:else}
			<h1>Log in</h1>
			<p class="sub">Sign in to your Zeal account.</p>
		{/if}
		{#if googleError}
			<p class="error" role="alert">{googleError}</p>
		{/if}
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
			<p class="or-label">or use your username</p>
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
				autocomplete="current-password"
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
				{submitting ? 'Signing in…' : 'Log in'}
			</Button>
		</Form>
		<div class="auth-foot">
			<a href="/forgot-password">Forgot password?</a>
			<span>No account? <a href={registerHref}>Register</a></span>
		</div>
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