<script lang="ts">
	// Topbar account menu. Shows the signed-in username; clicking opens a
	// dropdown with Settings and Log out. Logout logic mirrors the previous
	// LogoutButton: POST /api/auth/logout then full reload to /login.
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import { api, ApiError, redirectIfLoggedOut } from '../api';
	import type { MeResponse } from '../types';

	let open = $state(false);
	let busy = $state(false);
	let username = $state('');
	let container: HTMLElement | undefined = $state();

	async function load() {
		try {
			const res = await api<MeResponse>('/api/me');
			username = res.account.username;
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) {
				redirectIfLoggedOut(err);
			}
		}
	}

	function toggle() {
		open = !open;
	}

	async function logout() {
		if (busy) return;
		busy = true;
		try {
			await api('/api/auth/logout', { method: 'POST' });
		} catch {
			// Network failure: session may survive server-side, but cookie is
			// httpOnly so the browser can do nothing more here. Still navigate.
		}
		window.location.assign('/login');
	}

	onMount(() => {
		load();
		const onClick = (e: MouseEvent) => {
			if (container && !container.contains(e.target as Node)) {
				open = false;
			}
		};
		window.addEventListener('click', onClick);
		return () => window.removeEventListener('click', onClick);
	});
</script>

<div class="user-menu" bind:this={container}>
	<button
		type="button"
		class="user-trigger"
		aria-haspopup="menu"
		aria-expanded={open}
		onclick={toggle}
	>
		<span class="username">{username || 'Account'}</span>
		<svg
			viewBox="0 0 24 24"
			width="14"
			height="14"
			fill="none"
			stroke="currentColor"
			stroke-width="2"
			stroke-linecap="round"
			stroke-linejoin="round"
			aria-hidden="true"
			class:caret-open={open}
		>
			<polyline points="6 9 12 15 18 9" />
		</svg>
	</button>

	{#if open}
		<div class="menu" role="menu" aria-label="Account">
			<a
				href="/settings"
				role="menuitem"
				class="menu-item"
				onclick={() => (open = false)}
			>
				Settings
			</a>
			<button
				type="button"
				role="menuitem"
				class="menu-item"
				disabled={busy}
				onclick={logout}
			>
				{busy ? 'Signing out…' : 'Log out'}
			</button>
		</div>
	{/if}
</div>

<style>
	.user-menu {
		position: relative;
	}

	.user-trigger {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		background: var(--surface-2);
		border: 1px solid var(--border);
		color: var(--text);
		border-radius: var(--radius-sm);
		padding: 0.42rem 0.7rem;
		cursor: pointer;
		font-size: 0.85rem;
		font-weight: 500;
		transition:
			background-color var(--speed) ease,
			border-color var(--speed) ease;
	}

	.user-trigger:hover {
		background: var(--surface-3);
		border-color: var(--border-strong);
	}

	.username {
		max-width: 12rem;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.caret-open {
		transform: rotate(180deg);
	}

	.menu {
		position: absolute;
		right: 0;
		top: calc(100% + 0.5rem);
		min-width: 10rem;
		background: var(--surface);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		padding: 0.35rem;
		z-index: 50;
		box-shadow: var(--shadow-lg);
		display: flex;
		flex-direction: column;
		gap: 0.15rem;
	}

	.menu-item {
		width: 100%;
		text-align: left;
		background: transparent;
		border: none;
		color: var(--text);
		padding: 0.5rem 0.65rem;
		border-radius: var(--radius-sm);
		cursor: pointer;
		font: inherit;
		font-size: 0.875rem;
		text-decoration: none;
		transition: background-color var(--speed) ease;
	}

	.menu-item:hover {
		background: var(--surface-3);
		text-decoration: none;
	}

	.menu-item:disabled {
		opacity: 0.6;
		cursor: wait;
	}
</style>