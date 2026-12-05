<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError, redirectIfLoggedOut } from '../../../lib/api';
	import { FormField, Button, LinkButton, Modal } from '@zeal-haven/design-system';
	import type { AccountIdentity, Persona, PersonasResponse } from '../../../lib/types';

	let id = $derived(page.params.id);

	let loading = $state(true);
	let error = $state('');
	let notFound = $state(false);
	let persona = $state<Persona | null>(null);
	let identities = $state<AccountIdentity[]>([]);

	let name = $state('');
	// '' = no identity; otherwise an account identity row ID.
	let identityID = $state('');
	let description = $state('');

	let original = $state<{ name: string; identityID: string; description: string } | null>(null);

	let saving = $state(false);
	let saveError = $state('');
	let saved = $state(false);
	let copied = $state(false);

	let deleteOpen = $state(false);
	let deleteInput = $state('');
	let deleting = $state(false);
	let deleteError = $state('');

	onMount(async () => {
		try {
			const [res, me] = await Promise.all([
				api<PersonasResponse>('/api/personas'),
				api<{ identities: AccountIdentity[] }>('/api/me/identities')
			]);
			identities = me.identities ?? [];
			const found = res.personas.find((p) => p.id === id);
			if (!found) {
				notFound = true;
				return;
			}
			persona = found;
			name = found.name;
			identityID = found.identity_id ?? '';
			description = found.description ?? '';
			original = {
				name: found.name,
				identityID: found.identity_id ?? '',
				description: found.description ?? ''
			};
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) {
				redirectIfLoggedOut(err, `/personas/${id}`);
				return;
			}
			error = err instanceof ApiError ? err.message : 'Failed to load';
		} finally {
			loading = false;
		}
	});

	async function copyId() {
		if (!persona) return;
		try {
			await navigator.clipboard.writeText(persona.id);
			copied = true;
			setTimeout(() => (copied = false), 2000);
		} catch {
			// ignore
		}
	}

	async function deletePersona() {
		if (!persona) return;
		deleting = true;
		deleteError = '';
		try {
			await api(`/api/personas/${persona.id}`, { method: 'DELETE' });
			goto('/personas');
		} catch (err) {
			deleteError = err instanceof ApiError ? err.message : 'Failed to delete';
		} finally {
			deleting = false;
		}
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!persona || !original) return;
		saveError = '';
		saved = false;

		const patch: Record<string, string> = {};
		if (name.trim() !== original.name) patch.name = name.trim();
		// Empty string explicitly clears the pointer; identities themselves
		// are created/verified in Settings.
		if (identityID !== original.identityID) patch.identity_id = identityID;
		if (description.trim() !== original.description) patch.description = description.trim();

		if (Object.keys(patch).length === 0) {
			saved = true;
			return;
		}

		saving = true;
		try {
			const updated = await api<Persona>(`/api/personas/${persona.id}`, {
				method: 'PATCH',
				body: patch
			});
			persona = updated;
			name = updated.name;
			identityID = updated.identity_id ?? '';
			description = updated.description ?? '';
			original = {
				name: updated.name,
				identityID: updated.identity_id ?? '',
				description: updated.description ?? ''
			};
			saved = true;
		} catch (err) {
			saveError = err instanceof ApiError ? err.message : 'Failed to save';
		} finally {
			saving = false;
		}
	}
</script>

<div class="narrow">
	{#if loading}
		<p class="muted" role="status" aria-live="polite">Loading…</p>
	{:else if error}
		<p class="error" role="alert">{error}</p>
	{:else if notFound}
		<p class="error" role="alert">Persona not found.</p>
		<p><a href="/personas">Back to personas</a></p>
	{:else if persona}
		<div class="page-head">
			<h1>
				<a href="/personas" class="crumb">Personas</a>
				<span class="crumb-sep">/</span>
				{persona.name}
			</h1>
			<LinkButton variant="ghost" size="sm" href="/personas">← Back</LinkButton>
		</div>

		<div class="card id-block">
			<span class="id-label">Persona ID</span>
			<div class="id-row">
				<code class="id mono">{persona.id}</code>
				<Button type="button" variant="secondary" size="sm" onclick={copyId}>
					{copied ? 'Copied!' : 'Copy'}
				</Button>
			</div>
			<p class="hint" style="margin: 0.5rem 0 0">
				This is the identity products see. Read-only.
			</p>
		</div>

		<div class="card" style="margin-top: 1rem">
			<h2>Profile</h2>
			<form onsubmit={save}>
				<FormField id="name" label="Name" bind:value={name} />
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
					Identities are added and verified in <a href="/settings">Settings</a>. A persona can
					only point at one your account already has.
				</p>
				<FormField id="description" label="Description" textarea bind:value={description} rows={3} />
				{#if saveError}
					<p class="error" role="alert">{saveError}</p>
				{/if}
				{#if saved}
					<p class="success" role="status" aria-live="polite">Saved</p>
				{/if}
				<div class="btn-row">
					<Button type="submit" variant="primary" disabled={saving}>
								{saving ? 'Saving…' : 'Save changes'}
							</Button>
				</div>
			</form>
		</div>

		<div class="card danger-zone" style="margin-top: 1rem">
			<h2>Danger zone</h2>
			<p class="muted" style="margin-bottom: 0.75rem">
				Deleting a persona is permanent and cannot be undone.
			</p>
			<Button
				variant="danger"
				onclick={() => {
					deleteOpen = true;
					deleteInput = '';
					deleteError = '';
				}}
			>
				Delete persona
			</Button>
		</div>
	{/if}

	<Modal open={deleteOpen} title="Delete persona" onclose={() => (deleteOpen = false)}>
		<p>
			This will permanently delete <strong>{persona?.name}</strong>. Type the persona name to
			confirm.
		</p>
		<FormField id="deleteConfirm" label="Persona name" bind:value={deleteInput} placeholder={persona?.name ?? ''} />
		{#if deleteError}
			<p class="error" role="alert">{deleteError}</p>
		{/if}
		{#snippet footer()}
			<div class="flex items-center gap-2 justify-end">
				<Button variant="ghost" onclick={() => (deleteOpen = false)}>Cancel</Button>
				<Button
					variant="danger"
					disabled={deleteInput !== persona?.name || deleting}
					onclick={deletePersona}
				>
					{deleting ? 'Deleting…' : 'Delete'}
				</Button>
			</div>
		{/snippet}
	</Modal>
</div>

<style>
	.id-block {
		background: var(--surface);
	}
	.id-label {
		display: block;
		font-size: 0.8rem;
		font-weight: 500;
		color: var(--text-muted);
		margin-bottom: 0.4rem;
	}
	.id-row {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		flex-wrap: wrap;
	}
	.id {
		font-size: 0.875rem;
		word-break: break-all;
		color: var(--text);
		background: var(--code-bg);
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		padding: 0.35rem 0.55rem;
	}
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
	.danger-zone {
		border-color: var(--error);
	}
</style>
