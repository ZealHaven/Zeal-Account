<script lang="ts">
	import { api, ApiError } from '../../lib/api';
	import { Form, FormField, Button } from '@zeal-haven/design-system';

	let step = $state(1);
	let username = $state('');
	let recoveryCode = $state('');
	let newPassword = $state('');
	let confirm = $state('');

	let errors = $state<{ username?: string; recoveryCode?: string; newPassword?: string; confirm?: string }>({});
	let submitting = $state(false);
	let serverError = $state('');
	let success = $state(false);

	function validateStep1(): boolean {
		const e: { username?: string } = {};
		if (!username) e.username = 'Username is required';
		errors = e;
		return Object.keys(e).length === 0;
	}

	function validateStep2(): boolean {
		const e: { recoveryCode?: string; newPassword?: string; confirm?: string } = {};
		if (!recoveryCode) e.recoveryCode = 'Recovery code is required';
		if (newPassword.length < 8) e.newPassword = 'Password must be at least 8 characters';
		if (confirm !== newPassword) e.confirm = 'Passwords must match';
		errors = e;
		return Object.keys(e).length === 0;
	}

	function validateField(field: 'username' | 'recoveryCode' | 'newPassword' | 'confirm') {
		const e = { ...errors };
		delete e[field];
		if (field === 'username') {
			if (!username) e.username = 'Username is required';
		} else if (field === 'recoveryCode') {
			if (!recoveryCode) e.recoveryCode = 'Recovery code is required';
		} else if (field === 'newPassword') {
			if (newPassword.length < 8) e.newPassword = 'Password must be at least 8 characters';
		} else {
			if (confirm !== newPassword) e.confirm = 'Passwords must match';
		}
		errors = e;
	}

	function handleBlur(event: FocusEvent) {
		const id = (event.target as HTMLElement | null)?.id;
		if (id === 'username' || id === 'recoveryCode' || id === 'newPassword' || id === 'confirm') {
			validateField(id as 'username' | 'recoveryCode' | 'newPassword' | 'confirm');
		}
	}

	async function submitStep1(event: SubmitEvent) {
		event.preventDefault();
		serverError = '';
		if (!validateStep1()) return;
		submitting = true;
		try {
			await api('/api/auth/forgot-password', {
				method: 'POST',
				body: { username }
			});
			step = 2;
		} catch (err) {
			serverError = err instanceof ApiError ? err.message : 'Something went wrong';
		} finally {
			submitting = false;
		}
	}

	async function submitStep2(event: SubmitEvent) {
		event.preventDefault();
		serverError = '';
		if (!validateStep2()) return;
		submitting = true;
		try {
			await api('/api/auth/reset-password', {
				method: 'POST',
				body: { username, recovery_code: recoveryCode, new_password: newPassword }
			});
			success = true;
		} catch (err) {
			if (err instanceof ApiError && err.status === 400) {
				serverError = 'Invalid or expired recovery code';
			} else {
				serverError = err instanceof ApiError ? err.message : 'Something went wrong';
			}
		} finally {
			submitting = false;
		}
	}

	function backToStep1(event: MouseEvent) {
		event.preventDefault();
		step = 1;
		errors = {};
		serverError = '';
	}
</script>

<div class="auth">
	<div class="auth-card">
		<h1>Forgot password</h1>

		{#if success}
			<p class="success" role="status" aria-live="polite">Password reset. You can now log in.</p>
			<div class="auth-foot">
				<a href="/login">Go to login</a>
			</div>
		{:else if step === 1}
			<p class="step">Step 1 of 2</p>
			<p class="sub">Reset it with one of your recovery codes.</p>
			<Form onsubmit={submitStep1} {...({ onfocusout: handleBlur } as any)}>
				<FormField
					id="username"
					label="Username"
					bind:value={username}
					error={errors.username}
					autocomplete="username"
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
					{submitting ? 'Sending…' : 'Continue'}
				</Button>
			</Form>
			<p class="hint">Don't have your recovery codes? There is no email reset — your codes are the only way.</p>
			<div class="auth-foot">
				<a href="/login">Back to login</a>
			</div>
		{:else}
			<p class="step">Step 2 of 2</p>
			<p class="sub">Resetting password for {username}. Enter a recovery code and choose a new password.</p>
			<Form onsubmit={submitStep2} {...({ onfocusout: handleBlur } as any)}>
				<FormField
					id="recoveryCode"
					label="Recovery code"
					bind:value={recoveryCode}
					error={errors.recoveryCode}
					autocomplete="one-time-code"
				/>
				<FormField
					id="newPassword"
					label="New password"
					type="password"
					bind:value={newPassword}
					error={errors.newPassword}
					autocomplete="new-password"
				/>
				<FormField
					id="confirm"
					label="Confirm new password"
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
					{submitting ? 'Resetting…' : 'Reset password'}
				</Button>
			</Form>
			<div class="auth-foot">
				<button type="button" class="link-btn" onclick={backToStep1}>Back to step 1</button>
				<a href="/login">Back to login</a>
			</div>
		{/if}
	</div>
</div>

<style>
	.step {
		font-size: 0.75rem;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.06em;
		color: var(--text-muted);
		margin: 0 0 0.5rem;
	}
	.spinner {
		animation: spin 0.8s linear infinite;
	}
	/* back link styled as text, but it's an action (button), not a URL */
	.link-btn {
		background: none;
		border: 0;
		padding: 0;
		font: inherit;
		color: var(--link);
		transition: color var(--speed) ease;
	}
	.link-btn:hover {
		color: var(--primary);
		text-decoration: underline;
	}
	@keyframes spin {
		to {
			transform: rotate(360deg);
		}
	}
</style>