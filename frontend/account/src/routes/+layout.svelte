<script lang="ts">
	import { page } from '$app/state';
	import { afterNavigate } from '$app/navigation';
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
	// Below 768px the sidebar becomes an overlay drawer (see .sidebar-host
	// styles) instead of an in-flow rail that overflows the viewport.
	let isMobile = $state(false);
	let username = $state('');
	let hamburger: HTMLButtonElement | undefined = $state();

	const sidebarItems: SidebarItem[] = [
		{ href: '/personas', label: 'Personas', icon: personasIcon },
		{ href: '/organizations', label: 'Organizations', icon: organizationsIcon },
		{ href: '/notifications', label: 'Notifications', icon: notificationsIcon }
	];

	function applyViewport() {
		const mobile = window.matchMedia('(max-width: 767px)').matches;
		isMobile = mobile;
		if (mobile) {
			sidebarOpen = false;
		} else {
			// The stored preference only describes the desktop rail; mobile
			// always starts with the drawer closed.
			try {
				const stored = localStorage.getItem('account.sidebar.open');
				sidebarOpen = stored !== 'false';
			} catch {
				sidebarOpen = true;
			}
		}
	}

	function toggleSidebar() {
		sidebarOpen = !sidebarOpen;
		if (!isMobile) {
			try {
				localStorage.setItem('account.sidebar.open', String(sidebarOpen));
			} catch {
				// ignore storage errors
			}
		}
	}

	// Escape closes the mobile drawer (focus returns to the toggle) and any
	// open topbar dropdown (bell, user menu — both track aria-expanded).
	function handleKeydown(e: KeyboardEvent) {
		if (e.key !== 'Escape') return;
		if (!hideSessionUi && isMobile && sidebarOpen) {
			sidebarOpen = false;
			hamburger?.focus();
			return;
		}
		const triggers = document.querySelectorAll<HTMLButtonElement>(
			'.topbar-actions [aria-expanded="true"]'
		);
		if (triggers.length > 0) {
			for (const trigger of triggers) trigger.click();
			triggers[0].focus();
		}
	}

	// Navigating from a drawer link should close the drawer.
	afterNavigate(() => {
		if (isMobile) sidebarOpen = false;
	});

	async function handleLogout() {
		try {
			await api('/api/auth/logout', { method: 'POST' });
		} catch {
			// ignore
		}
		window.location.assign('/login');
	}

	onMount(() => {
		const mq = window.matchMedia('(max-width: 767px)');
		applyViewport();
		mq.addEventListener('change', applyViewport);
		(async () => {
			try {
				const res = await api<{ account: { username: string } }>('/api/me');
				username = res.account.username;
			} catch {
				// ignore
			}
		})();
		return () => mq.removeEventListener('change', applyViewport);
	});
</script>

<!-- Sidebar icons (lucide): shown before the label while the rail is open,
     alone when it is collapsed. The design system hides them from screen
     readers — the label stays in the DOM as the accessible name. -->
{#snippet personasIcon()}
	<svg
		viewBox="0 0 24 24"
		width="16"
		height="16"
		fill="none"
		stroke="currentColor"
		stroke-width="1.8"
		stroke-linecap="round"
		stroke-linejoin="round"
	>
		<path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2" />
		<circle cx="9" cy="7" r="4" />
		<path d="M22 21v-2a4 4 0 0 0-3-3.87" />
		<path d="M16 3.13a4 4 0 0 1 0 7.75" />
	</svg>
{/snippet}

{#snippet organizationsIcon()}
	<svg
		viewBox="0 0 24 24"
		width="16"
		height="16"
		fill="none"
		stroke="currentColor"
		stroke-width="1.8"
		stroke-linecap="round"
		stroke-linejoin="round"
	>
		<path d="M6 22V4a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2v18Z" />
		<path d="M6 12H4a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2h2" />
		<path d="M18 9h2a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2h-2" />
		<path d="M10 6h4" />
		<path d="M10 10h4" />
		<path d="M10 14h4" />
		<path d="M10 18h4" />
	</svg>
{/snippet}

{#snippet notificationsIcon()}
	<svg
		viewBox="0 0 24 24"
		width="16"
		height="16"
		fill="none"
		stroke="currentColor"
		stroke-width="1.8"
		stroke-linecap="round"
		stroke-linejoin="round"
	>
		<path d="M10.268 21a2 2 0 0 0 3.464 0" />
		<path
			d="M3.262 15.326A1 1 0 0 0 4 17h16a1 1 0 0 0 .74-1.673C19.41 13.956 18 12.499 18 8A6 6 0 0 0 6 8c0 4.499-1.411 5.956-2.738 7.326"
		/>
	</svg>
{/snippet}

<svelte:window onkeydown={handleKeydown} />

<a href="#main" class="skip-link">Skip to content</a>

<header class="topbar">
	<div class="topbar-inner">
		<div class="topbar-left">
			{#if !hideSessionUi}
				<button
					bind:this={hamburger}
					type="button"
					class="icon-btn hamburger"
					aria-label="Toggle navigation"
					aria-expanded={sidebarOpen}
					onclick={toggleSidebar}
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
		{#if isMobile && sidebarOpen}
			<button
				type="button"
				class="drawer-backdrop"
				aria-label="Close navigation"
				onclick={() => (sidebarOpen = false)}
			></button>
		{/if}
		<div class="sidebar-host" class:open={sidebarOpen} class:mobile={isMobile}>
			<Sidebar bind:open={sidebarOpen} items={sidebarItems} path={pathname} />
		</div>
	{/if}
	<div class="content">
		<main class="container" id="main">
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

	.sidebar-host {
		display: flex;
		flex-shrink: 0;
	}

	/* Sidebar link rows: py-2 + 20px line-height = 36px < 44px target. */
	.sidebar-host :global(aside nav a) {
		padding-block: 0.75rem;
	}

	/* Collapsed rail: the label is sr-only, so a row is just its icon. The
	   open-row padding above would otherwise make it 24px wide × 40px tall —
	   a tall sliver. Trim the rail's inline padding and let aspect-ratio do
	   the rest, so the icon's highlight is a perfect square with the icon
	   centered (39 × 39 once the rail's 1px border is accounted for). */
	.sidebar-host:not(.open) :global(aside) {
		padding-inline: 0.25rem;
	}

	.sidebar-host:not(.open) :global(aside nav a) {
		width: 100%;
		aspect-ratio: 1;
		padding: 0;
		gap: 0;
	}

	.drawer-backdrop {
		position: fixed;
		inset: 0;
		z-index: 40;
		background: rgb(0 0 0 / 0.5);
		border: 0;
		padding: 0;
		cursor: pointer;
	}

	/* Mobile: the DS sidebar leaves the flex flow and slides in as an
	   overlay drawer. Closed = translated fully off-screen (its w-12
	   collapsed rail would otherwise still cover the left edge). */
	@media (max-width: 767px) {
		.sidebar-host.mobile {
			position: fixed;
			top: 0;
			left: 0;
			bottom: 0;
			z-index: 50;
			transform: translateX(-100%);
			transition: transform var(--speed) ease;
			box-shadow: var(--shadow-lg);
		}

		.sidebar-host.mobile.open {
			transform: translateX(0);
		}

		.sidebar-host.mobile :global(aside) {
			height: 100%;
			background: var(--surface);
		}
	}
</style>
