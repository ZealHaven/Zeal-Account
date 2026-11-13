<script lang="ts">
	import { onMount } from 'svelte';
	import { api, ApiError, redirectIfLoggedOut } from '../../lib/api';
	import { Form, FormField, Button, Modal } from '@zeal-haven/design-system';
	import { RecoveryCodes } from '@zeal-haven/design-system';
	import type { MeResponse } from '../../lib/types';

	let loading = $state(true);
	let loadError = $state('');

	let currentUsername = $state('');
	let newUsername = $state('');
	let usernameError = $state('');
	let usernameSaving = $state(false);
	let usernameSuccess = $state('');
	let usernameServerError = $state('');

	let currentPassword = $state('');
	let newPassword = $state('');
	let confirmPassword = $state('');
	let passwordErrors = $state<{ current?: string; new?: string; confirm?: string }>({});
	let passwordSaving = $state(false);
	let passwordSuccess = $state('');
	let passwordServerError = $state('');

	let regenCodes = $state<string[] | null>(null);
	let regenAcknowledged = $state(false);
	let regenLoading = $state(false);
	let regenError = $state('');
	let regenOpen = $state(false);

	function validateUsernameField() {
		if (!newUsername.trim()) usernameError = 'Username is required';
		else if (newUsername.trim().length < 3 || newUsername.trim().length > 32) usernameError = 'Username must be 3-32 characters';
		else if (!/^[a-z0-9._-]+$/i.test(newUsername.trim())) usernameError = 'Only letters, numbers, dots, underscores, hyphens';
		else usernameError = '';
	}

	function validatePasswordField(field: 'current' | 'new' | 'confirm') {
		const next = { ...passwordErrors };
		if (field === 'current') {
			if (!currentPassword) next.current = 'Current password is required';
			else delete next.current;
		} else if (field === 'new') {
			if (newPassword.length < 8) next.new = 'Password must be at least 8 characters';
			else delete next.new;
		} else {
			if (confirmPassword !== newPassword) next.confirm = 'Passwords must match';
			else delete next.confirm;
		}
		passwordErrors = next;
	}

	onMount(async () => {
		try {
			const res = await api<MeResponse>('/api/me');
			currentUsername = res.account.username;
			newUsername = res.account.username;
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) {
				redirectIfLoggedOut(err, '/settings');
				return;
			}
			loadError = err instanceof ApiError ? err.message : 'Failed to load';
		} finally {
			loading = false;
		}
	});

	async function saveUsername(event: SubmitEvent) {
		event.preventDefault();
		usernameError = '';
		usernameSuccess = '';
		usernameServerError = '';
		if (!newUsername.trim()) {
			usernameError = 'Username is required';
			return;
		}
		if (newUsername.trim().length < 3 || newUsername.trim().length > 32) {
			usernameError = 'Username must be 3-32 characters';
			return;
		}
		if (!/^[a-z0-9._-]+$/i.test(newUsername.trim())) {
			usernameError = 'Only letters, numbers, dots, underscores, hyphens';
			return;
		}
		usernameSaving = true;
		try {
			await api('/api/me', {
				method: 'PATCH',
				body: { username: newUsername.trim() }
			});
			currentUsername = newUsername.trim();
			usernameSuccess = 'Username updated';
		} catch (err) {
			if (err instanceof ApiError && err.status === 409) {
				usernameServerError = 'Username already taken';
			} else {
				usernameServerError = err instanceof ApiError ? err.message : 'Failed to update';
			}
		} finally {
			usernameSaving = false;
		}
	}

	function validatePassword(): boolean {
		const e: { current?: string; new?: string; confirm?: string } = {};
		if (!currentPassword) e.current = 'Current password is required';
		if (newPassword.length < 8) e.new = 'Password must be at least 8 characters';
		if (confirmPassword !== newPassword) e.confirm = 'Passwords must match';
		passwordErrors = e;
		return Object.keys(e).length === 0;
	}

	async function savePassword(event: SubmitEvent) {
		event.preventDefault();
		passwordSuccess = '';
		passwordServerError = '';
		if (!validatePassword()) return;
		passwordSaving = true;
		try {
			await api('/api/me/password', {
				method: 'POST',
				body: { current_password: currentPassword, new_password: newPassword }
			});
			currentPassword = '';
			newPassword = '';
			confirmPassword = '';
			passwordSuccess = 'Password updated';
		} catch (err) {
			if (err instanceof ApiError && err.status === 400) {
				passwordServerError = 'Current password is incorrect';
			} else {
				passwordServerError = err instanceof ApiError ? err.message : 'Failed to update';
			}
		} finally {
			passwordSaving = false;
		}
	}

	async function regenerate() {
		regenError = '';
		regenLoading = true;
		try {
			const res = await api<{ recovery_codes: string[] }>('/api/me/recovery-codes', {
				method: 'POST'
			});
			regenCodes = res.recovery_codes;
			regenAcknowledged = false;
			regenOpen = false;
		} catch (err) {
			regenError = err instanceof ApiError ? err.message : 'Failed to regenerate';
		} finally {
			regenLoading = false;
		}
	}
</script>

<div class="narrow">
	{#if loading}
		<p class="muted" role="status" aria-live="polite">Loading…</p>
	{:else if loadError}
		<p class="error" role="alert">{loadError}</p>
	{:else}
		<div class="page-head">
			<h1>Settings</h1>
		</div>

		<div class="stack">
			<section class="card">
				<h2>Username</h2>
				<p class="muted" style="margin-bottom: 1rem">
					Current: <strong>{currentUsername}</strong>
				</p>
				<p class="hint" style="margin-bottom: 1rem">
					Changing your username does not require your current password.
				</p>
				<Form onsubmit={saveUsername}>
					<div onfocusout={validateUsernameField}>
						<FormField
							id="newUsername"
							label="New username"
							bind:value={newUsername}
							error={usernameError}
							autocomplete="username"
						/>
					</div>
					{#if usernameServerError}
						<p class="error" role="alert">{usernameServerError}</p>
					{/if}
					{#if usernameSuccess}
						<p class="success" role="status" aria-live="polite">{usernameSuccess}</p>
					{/if}
					<div class="btn-row" style="margin-top: 0">
						<Button type="submit" variant="primary" disabled={usernameSaving}>
										{usernameSaving ? 'Saving…' : 'Update username'}
									</Button>
					</div>
				</Form>
			</section>

			<section class="card">
				<h2>Password</h2>
				<p class="hint" style="margin-bottom: 1rem">
					Changing your password requires your current password.
				</p>
				<Form onsubmit={savePassword}>
					<div onfocusout={() => validatePasswordField('current')}>
						<FormField
							id="currentPassword"
							label="Current password"
							type="password"
							bind:value={currentPassword}
							error={passwordErrors.current}
							autocomplete="current-password"
						/>
					</div>
					<div onfocusout={() => validatePasswordField('new')}>
						<FormField
							id="newPassword"
							label="New password"
							type="password"
							bind:value={newPassword}
							error={passwordErrors.new}
							autocomplete="new-password"
						/>
					</div>
					<div onfocusout={() => validatePasswordField('confirm')}>
						<FormField
							id="confirmPassword"
							label="Confirm new password"
							type="password"
							bind:value={confirmPassword}
							error={passwordErrors.confirm}
							autocomplete="new-password"
						/>
					</div>
					{#if passwordServerError}
						<p class="error" role="alert">{passwordServerError}</p>
					{/if}
					{#if passwordSuccess}
						<p class="success" role="status" aria-live="polite">{passwordSuccess}</p>
					{/if}
					<div class="btn-row" style="margin-top: 0">
						<Button type="submit" variant="primary" disabled={passwordSaving}>
										{passwordSaving ? 'Saving…' : 'Update password'}
									</Button>
					</div>
				</Form>
			</section>

			<section class="card">
				<h2>Recovery codes</h2>
				<p class="muted">Regenerating invalidates all previous codes.</p>
				{#if regenError}
					<p class="error" role="alert">{regenError}</p>
				{/if}
				{#if regenCodes}
					<RecoveryCodes codes={regenCodes} bind:acknowledged={regenAcknowledged} />
				{:else}
					<div class="btn-row" style="margin-top: 0">
						<Button type="button" variant="primary" disabled={regenLoading} onclick={() => (regenOpen = true)}>
									Regenerate recovery codes
								</Button>
					</div>
				{/if}

				<Modal open={regenOpen} title="Regenerate recovery codes" onclose={() => (regenOpen = false)}>
					<p>Your current codes stop working immediately. The new codes are shown only once.</p>
					{#if regenError}
						<p class="error" role="alert">{regenError}</p>
					{/if}
					{#snippet footer()}
						<div class="flex items-center gap-2 justify-end">
							<Button variant="ghost" onclick={() => (regenOpen = false)}>Cancel</Button>
							<Button variant="primary" disabled={regenLoading} {...({ 'aria-busy': regenLoading } as any)} onclick={regenerate}>
								{regenLoading ? 'Regenerating…' : 'Regenerate'}
							</Button>
						</div>
					{/snippet}
				</Modal>
			</section>
		</div>
	{/if}
</div>
