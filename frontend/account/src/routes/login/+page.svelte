<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '../../lib/api';
	import { Form, FormField, Button } from '@zeal-haven/design-system';
	import type { LoginResponse } from '../../lib/types';
	import { clientIdFromNext, clientDisplayName } from '../../lib/clients';

	let username = $state('');
	let password = $state('');
	let errors = $state<{ username?: string; password?: string }>({});
	let submitting = $state(false);
	let serverError = $state('');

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
	.spinner {
		animation: spin 0.8s linear infinite;
	}
	@keyframes spin {
		to {
			transform: rotate(360deg);
		}
	}
</style>