<script lang="ts">
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import '@zeal-haven/design-system/styles.css';
	import '../app.css';
	import { api } from '../lib/api';
	import NotificationBell from '../lib/components/NotificationBell.svelte';
	import { ThemeToggle, Sidebar, UserMenu } from '@zeal-haven/design-system';
	import type { SidebarItem } from '@zeal-haven/design-system';

	let { children } = $props();

	let pathname = $derived(page.url.pathname);
	// Session controls (bell, log out) are pointless on the auth pages
	// themselves — you're signed out there by definition.
	let hideSessionUi = $derived(
		pathname === '/login' ||
		pathname === '/register' ||
		pathname === '/forgot-password' ||
		pathname === '/onboarding' ||
		pathname === '/persona/select'
	);

	let sidebarOpen = $state(true);
	let username = $state('');

	const sidebarItems: SidebarItem[] = [
		{ href: '/personas', label: 'Personas' },
		{ href: '/organizations', label: 'Organizations' },
		{ href: '/notifications', label: 'Notifications' }
	];

	async function handleLogout() {
		try {
			await api('/api/auth/logout', { method: 'POST' });
		} catch {
			// ignore
		}
		window.location.assign('/login');
	}

	onMount(() => {
		try {
			const stored = localStorage.getItem('account.sidebar.open');
			if (stored !== null) {
				sidebarOpen = stored !== 'false';
			}
		} catch {
			// ignore storage errors
		}
		(async () => {
			try {
				const res = await api<{ account: { username: string } }>('/api/me');
				username = res.account.username;
			} catch {
				// ignore
			}
		})();
	});
</script>

<header class="topbar">
	<div class="topbar-inner">
		<div class="topbar-left">
			{#if !hideSessionUi}
				<button
					type="button"
					class="icon-btn hamburger"
					aria-label="Toggle navigation"
					aria-expanded={sidebarOpen}
					onclick={() => {
						sidebarOpen = !sidebarOpen;
						try {
							localStorage.setItem('account.sidebar.open', String(sidebarOpen));
						} catch {
							// ignore
						}
					}}
				>
					<!-- menu (lucide) -->
					<svg
						viewBox="0 0 24 24"
						width="17"
						height="17"
						fill="none"
						stroke="currentColor"
						stroke-width="1.8"
						stroke-linecap="round"
						stroke-linejoin="round"
						aria-hidden="true"
					>
						<line x1="4" x2="20" y1="6" y2="6" />
						<line x1="4" x2="20" y1="12" y2="12" />
						<line x1="4" x2="20" y1="18" y2="18" />
					</svg>
				</button>
			{/if}
			<a href="/" class="wordmark">Zeal Account</a>
		</div>
		<div class="topbar-actions">
			<ThemeToggle />
			{#if !hideSessionUi}
				<NotificationBell />
				<UserMenu username={username} onLogout={handleLogout} />
			{/if}
		</div>
	</div>
</header>

<div class="shell">
	{#if !hideSessionUi}
		<Sidebar bind:open={sidebarOpen} items={sidebarItems} path={pathname} />
	{/if}
	<div class="content">
		<main class="container">
			{@render children()}
		</main>
	</div>
</div>

<style>
	.topbar-inner {
		max-width: none;
		margin: 0;
	}

	.topbar-left {
		display: flex;
		align-items: center;
		gap: 0.75rem;
	}

	.hamburger {
		padding: 0.42rem 0.5rem;
	}

	.shell {
		display: flex;
		flex: 1;
		min-height: 0;
	}

	.content {
		flex: 1;
		min-width: 0;
	}

	/* Desktop: keep page content left-aligned instead of force-centered. */
	.content .container {
		margin: 0;
	}
</style>
