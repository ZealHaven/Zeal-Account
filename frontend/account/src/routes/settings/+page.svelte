<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { api, ApiError, redirectIfLoggedOut } from '../../lib/api';
	import { Form, FormField, Button, Modal, LinkButton } from '@zeal-haven/design-system';
	import { RecoveryCodes } from '@zeal-haven/design-system';
	import type { AccountIdentity, AuthMethod, MeResponse } from '../../lib/types';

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
	let passwordCodes = $state<string[] | null>(null);
	let passwordCodesAck = $state(false);

	let regenCodes = $state<string[] | null>(null);
	let regenAcknowledged = $state(false);
	let regenLoading = $state(false);
	let regenError = $state('');
	let regenOpen = $state(false);

	let deleteOpen = $state(false);
	let deleteInput = $state('');
	let deleting = $state(false);
	let deleteError = $state('');
	let deleted = $state(false);
	let purgeAt = $state<Date | null>(null);

	let identities = $state<AccountIdentity[]>([]);
	let identityValue = $state('');
	let identityError = $state('');
	let identityNotice = $state('');
	let identityBusy = $state(false);
	let identityBusyID = $state<string | null>(null);
	let verifyID = $state<string | null>(null);
	let verifyCode = $state('');
	let verifyBusy = $state(false);
	let verifyError = $state('');
	let authMethods = $state<AuthMethod[]>([]);
	let googleEnabled = $state(false);
	let hasPassword = $state(false);
	let hasGoogle = $derived(authMethods.some((m) => m.provider === 'google'));

	// Google identities are created by linking Google, never by typing an
	// email. OTP remains the manual-identity path.
	let googleError = $derived.by(() => {
		const code = page.url.searchParams.get('error');
		if (!code) return '';
		const messages: Record<string, string> = {
			google_cancelled: 'Google linking was cancelled.',
			google_state_missing: 'Google linking session expired. Please try again.',
			google_state_invalid: 'Google linking session expired. Please try again.',
			google_state_mismatch: 'Google linking could not be verified. Please try again.',
			google_code_missing: 'Google did not return an authorization code.',
			google_verify_failed: 'Could not verify your Google account.',
			google_link_failed: 'Could not link Google. Please try again.',
			google_email_unverified: 'Google did not verify that email address, so it cannot be added.'
		};
		return messages[code] ?? 'Google linking failed. Please try again.';
	});
	let googleNotice = $derived(
		page.url.searchParams.get('success') === 'google_linked'
			? 'Google linked. Your verified Google email was added as an account identity.'
			: ''
	);

	function validateUsernameField() {
		if (!newUsername.trim()) usernameError = 'Username is required';
		else if (newUsername.trim().length < 3 || newUsername.trim().length > 32) usernameError = 'Username must be 3-32 characters';
		else if (!/^[a-z0-9._-]+$/i.test(newUsername.trim())) usernameError = 'Only letters, numbers, dots, underscores, hyphens';
		else usernameError = '';
	}

	function validatePasswordField(field: 'current' | 'new' | 'confirm') {
		const next = { ...passwordErrors };
		if (field === 'current') {
			if (!hasPassword) delete next.current;
			else if (!currentPassword) next.current = 'Current password is required';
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
			hasPassword = res.account.has_password ?? false;
			identities = res.identities ?? [];
			try {
				const methods = await api<{ auth_methods: AuthMethod[] }>('/api/me/auth-methods');
				authMethods = methods.auth_methods;
			} catch {
				authMethods = [];
			}
			try {
				const status = await api<{ enabled: boolean }>('/api/auth/google/status');
				googleEnabled = status.enabled;
			} catch {
				googleEnabled = false;
			}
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
		if (hasPassword && !currentPassword) e.current = 'Current password is required';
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
			if (hasPassword) {
				await api('/api/me/password', {
					method: 'POST',
					body: { current_password: currentPassword, new_password: newPassword }
				});
				passwordSuccess = 'Password updated';
			} else {
				const res = await api<{ recovery_codes: string[] }>('/api/me/password', {
					method: 'POST',
					body: { new_password: newPassword }
				});
				passwordCodes = res.recovery_codes;
				passwordCodesAck = false;
				passwordSuccess = 'Password set';
				hasPassword = true;
			}
			currentPassword = '';
			newPassword = '';
			confirmPassword = '';
		} catch (err) {
			if (err instanceof ApiError && err.status === 400 && hasPassword) {
				passwordServerError = 'Current password is incorrect';
			} else {
				passwordServerError = err instanceof ApiError ? err.message : 'Failed to update';
			}
		} finally {
			passwordSaving = false;
		}
	}

	async function reloadIdentities() {
		const res = await api<{ identities: AccountIdentity[] }>('/api/me/identities');
		identities = res.identities ?? [];
	}

	async function addIdentity(event: SubmitEvent) {
		event.preventDefault();
		identityError = '';
		identityNotice = '';
		const value = identityValue.trim();
		if (!value) {
			identityError = 'Identity is required';
			return;
		}
		identityBusy = true;
		try {
			const created = await api<AccountIdentity>('/api/me/identities', {
				method: 'POST',
				body: { value }
			});
			await reloadIdentities();
			identityValue = '';
			if (created.status === 'pending') {
				verifyID = created.id;
				identityNotice = 'Identity added. Verify it to use it with your personas.';
			} else {
				identityNotice = 'Identity added.';
			}
		} catch (err) {
			identityError = err instanceof ApiError ? err.message : 'Failed to add identity';
		} finally {
			identityBusy = false;
		}
	}

	async function sendCode(id: string) {
		identityError = '';
		verifyError = '';
		identityNotice = '';
		identityBusyID = id;
		try {
			await api(`/api/me/identities/${id}/verify`, { method: 'POST' });
			verifyID = id;
			verifyCode = '';
			identityNotice = 'Verification code sent. It expires in 15 minutes.';
		} catch (err) {
			identityError = err instanceof ApiError ? err.message : 'Could not send verification code';
		} finally {
			identityBusyID = null;
		}
	}

	async function confirmCode(id: string) {
		verifyError = '';
		identityNotice = '';
		if (!verifyCode.trim()) {
			verifyError = 'Enter the code';
			return;
		}
		verifyBusy = true;
		try {
			await api(`/api/me/identities/${id}/confirm`, {
				method: 'POST',
				body: { code: verifyCode.trim() }
			});
			await reloadIdentities();
			verifyID = null;
			verifyCode = '';
			identityNotice = 'Identity verified.';
		} catch (err) {
			verifyError = err instanceof ApiError ? err.message : 'Could not verify identity';
		} finally {
			verifyBusy = false;
		}
	}

	async function removeIdentity(id: string) {
		identityError = '';
		identityNotice = '';
		identityBusyID = id;
		try {
			await api(`/api/me/identities/${id}`, { method: 'DELETE' });
			if (verifyID === id) verifyID = null;
			await reloadIdentities();
			identityNotice = 'Identity removed. Personas using it were unlinked.';
		} catch (err) {
			identityError = err instanceof ApiError ? err.message : 'Failed to remove identity';
		} finally {
			identityBusyID = null;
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

	async function deleteAccount() {
		deleting = true;
		deleteError = '';
		try {
			const res = await api<{ purge_at: string }>('/api/me', {
				method: 'DELETE',
				body: { confirmation: deleteInput }
			});
			deleteOpen = false;
			deleted = true;
			purgeAt = new Date(res.purge_at);
		} catch (err) {
			deleteError = err instanceof ApiError ? err.message : 'Failed to delete account';
		} finally {
			deleting = false;
		}
	}
</script>

<div class="narrow">
	{#if deleted}
		<section class="card">
			<h2>Account scheduled for deletion</h2>
			<p class="muted">You have been signed out on all devices.</p>
			<p class="muted">
				Your account will be permanently erased on {purgeAt?.toLocaleString() ?? ''}.
			</p>
			<div class="btn-row">
				<Button variant="primary" onclick={() => window.location.assign('/login')}>
					Go to login
				</Button>
			</div>
		</section>
	{:else if loading}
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
				<h2>Sign-in methods & identity</h2>
				<p class="muted" style="margin-bottom: 0.5rem">
					Password: {hasPassword ? 'enabled' : 'not set'} · Google: {hasGoogle ? 'linked' : 'not linked'}
				</p>
				{#if identities.length}
					<ul class="identity-list">
						{#each identities as identity (identity.id)}
							<li>
								<span>{identity.value}</span>
								<span class="badge" class:verified={identity.status === 'verified'}>
									{identity.status === 'verified' ? 'verified' : 'pending'}
								</span>
								{#if identity.status === 'pending' && identity.source !== 'google'}
									<Button
										type="button"
										variant="ghost"
										disabled={identityBusyID === identity.id}
										onclick={() => sendCode(identity.id)}
									>
										Verify
									</Button>
								{/if}
								<Button
									type="button"
									variant="ghost"
									disabled={identityBusyID === identity.id}
									onclick={() => removeIdentity(identity.id)}
								>
									{identity.source === 'google' ? 'Unlink & remove' : 'Remove'}
								</Button>
							</li>
							{#if verifyID === identity.id}
								<li class="verify-row">
									<Form
										onsubmit={(event) => {
											event.preventDefault();
											confirmCode(identity.id);
										}}
									>
										<FormField
											id={`verifyCode-${identity.id}`}
											label="Verification code"
											bind:value={verifyCode}
											error={verifyError}
											autocomplete="one-time-code"
										/>
										<div class="btn-row" style="margin-top: 0">
											<Button type="submit" variant="primary" disabled={verifyBusy}>
												{verifyBusy ? 'Verifying…' : 'Confirm code'}
											</Button>
										</div>
									</Form>
								</li>
							{/if}
						{/each}
					</ul>
				{:else}
					<p class="hint">No account identity yet.</p>
				{/if}
				{#if googleError}
					<p class="error" role="alert">{googleError}</p>
				{/if}
				{#if googleNotice}
					<p class="success" role="status" aria-live="polite">{googleNotice}</p>
				{/if}
				{#if identityError}
					<p class="error" role="alert">{identityError}</p>
				{/if}
				{#if identityNotice}
					<p class="success" role="status" aria-live="polite">{identityNotice}</p>
				{/if}
				<Form onsubmit={addIdentity}>
					<FormField
						id="newIdentity"
						label="Add identity manually"
						bind:value={identityValue}
						placeholder="email, phone, handle…"
					/>
					<div class="btn-row" style="margin-top: 0">
						<Button type="submit" variant="secondary" disabled={identityBusy}>
							{identityBusy ? 'Adding…' : 'Add identity'}
						</Button>
					</div>
				</Form>
				<p class="hint">
					Manual identities are verified with a one-time email code. Google identities are
					added by signing in with Google — never by typing the email here.
				</p>
				{#if googleEnabled && !hasGoogle}
					<div class="btn-row" style="margin-top: 0">
						<LinkButton variant="secondary" href="/api/auth/google/start?mode=link">
							Add identity with Google
						</LinkButton>
					</div>
					<p class="hint">
						Adds your Google email as a verified identity and links Google as a sign-in method.
					</p>
				{:else if hasGoogle}
					<p class="hint">Google is linked; its verified email is listed above.</p>
				{/if}
				<p class="hint">
					Identities belong to your account. Pending identities collide freely; the first
					account to verify one owns it, and personas can point at verified identities.
					Removing a Google identity also unlinks Google sign-in.
				</p>
			</section>

			<section class="card">
				<h2>{hasPassword ? 'Password' : 'Set password'}</h2>
				<p class="hint" style="margin-bottom: 1rem">
					{#if hasPassword}
						Changing your password requires your current password.
					{:else}
						Your account was created with Google. Setting a password adds a second way to
						sign in and issues your first recovery codes.
					{/if}
				</p>
				<Form onsubmit={savePassword}>
					{#if hasPassword}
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
					{/if}
					<div onfocusout={() => validatePasswordField('new')}>
						<FormField
							id="newPassword"
							label={hasPassword ? 'New password' : 'Password'}
							type="password"
							bind:value={newPassword}
							error={passwordErrors.new}
							autocomplete="new-password"
						/>
					</div>
					<div onfocusout={() => validatePasswordField('confirm')}>
						<FormField
							id="confirmPassword"
							label={hasPassword ? 'Confirm new password' : 'Confirm password'}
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
										{passwordSaving ? 'Saving…' : hasPassword ? 'Update password' : 'Set password'}
									</Button>
					</div>
				</Form>
				{#if passwordCodes}
					<h3>Your recovery codes</h3>
					<RecoveryCodes
						codes={passwordCodes}
						bind:acknowledged={passwordCodesAck}
						warning="You cannot view these codes again after leaving this page — save them now"
					/>
					<div class="btn-row" style="margin-top: 0">
						<Button
							type="button"
							variant="secondary"
							disabled={!passwordCodesAck}
							onclick={() => (passwordCodes = null)}
						>
							Done
						</Button>
					</div>
				{/if}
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

			<section class="card danger-zone">
				<h2>Danger zone</h2>
				<p class="muted" style="margin-bottom: 0.75rem">
					Deleting your account signs you out everywhere immediately. The deletion is
					irreversible after the purge.
				</p>
				<Button
					variant="danger"
					onclick={() => {
						deleteOpen = true;
						deleteInput = '';
						deleteError = '';
					}}
				>
					Delete account
				</Button>
			</section>

			<Modal open={deleteOpen} title="Delete account" size="lg" onclose={() => (deleteOpen = false)}>
				<p>Deleting your account has the following consequences:</p>
				<ul class="impact-list">
					<li>
						You will be signed out on this device and all other devices immediately; active
						sessions and OIDC tokens are revoked.
					</li>
					<li>Sign-in stops working right away, including recovery codes.</li>
					<li>
						After 30 days the account, its personas, identity claims, recovery codes and
						notifications are permanently erased — this cannot be undone after the purge.
					</li>
					<li>
						Zeal products that already stored data under your persona IDs will keep that data;
						deleting here does not remove it from those products. A deleted username can be
						re-registered only after the purge.
					</li>
				</ul>
				<FormField
					id="deleteConfirm"
					label="Type your username to confirm"
					bind:value={deleteInput}
					placeholder={currentUsername}
				/>
				{#if deleteError}
					<p class="error" role="alert">{deleteError}</p>
				{/if}
				{#snippet footer()}
					<div class="flex items-center gap-2 justify-end">
						<Button variant="ghost" onclick={() => (deleteOpen = false)}>Cancel</Button>
						<Button
							variant="danger"
							disabled={deleteInput !== currentUsername || deleting}
							onclick={deleteAccount}
						>
							{deleting ? 'Deleting…' : 'Delete account'}
						</Button>
					</div>
				{/snippet}
			</Modal>
		</div>
	{/if}
</div>

<style>
	.identity-list {
		list-style: none;
		margin: 0 0 0.75rem;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 0.4rem;
	}
	.identity-list li {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem;
		word-break: break-all;
	}
	.identity-list li > span:first-child {
		flex: 1;
	}
	.identity-list li.verify-row {
		display: block;
	}
	.verify-row :global(form) {
		margin: 0;
	}
	.badge {
		font-size: 0.75rem;
		padding: 0.1rem 0.45rem;
		border-radius: 999px;
		border: 1px solid var(--border);
		color: var(--text-muted);
	}
	.badge.verified {
		border-color: var(--success, var(--border));
		color: var(--success, var(--text));
	}
	.danger-zone {
		border-color: var(--error);
	}
	.impact-list {
		margin: 0 0 1rem;
		padding-left: 1.25rem;
		color: var(--text-muted);
	}
	.impact-list li {
		margin-bottom: 0.5rem;
	}
</style>
