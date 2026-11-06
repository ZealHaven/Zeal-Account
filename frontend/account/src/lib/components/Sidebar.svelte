<script lang="ts">
	import { page } from '$app/state';

	let { open = $bindable(true) } = $props();

	const items = [
		{ href: '/personas', label: 'Personas' },
		{ href: '/organizations', label: 'Organizations' },
		{ href: '/notifications', label: 'Notifications' }
	];

	let pathname = $derived(page.url.pathname);

	function isActive(href: string): boolean {
		return pathname === href || pathname.startsWith(href + '/');
	}
</script>

<aside class="sidebar" class:collapsed={!open} aria-label="Main navigation">
	<nav>
		<ul class="nav-list">
			{#each items as item (item.href)}
				<li>
					<a
						href={item.href}
						class="nav-link"
						class:active={isActive(item.href)}
					>
						{#if open}
							<span class="label">{item.label}</span>
						{:else}
							<span class="dot" aria-hidden="true"></span>
						{/if}
					</a>
				</li>
			{/each}
		</ul>
	</nav>
</aside>

<style>
	.sidebar {
		width: 16rem;
		flex-shrink: 0;
		background: var(--surface);
		border-right: 1px solid var(--border);
		padding: 1.25rem 0.75rem;
		transition: width var(--speed) ease;
		overflow: hidden;
	}

	.sidebar.collapsed {
		width: 3rem;
		padding: 1.25rem 0.5rem;
	}

	.nav-list {
		list-style: none;
		padding: 0;
		margin: 0;
		display: flex;
		flex-direction: column;
		gap: 0.25rem;
	}

	.nav-link {
		display: flex;
		align-items: center;
		padding: 0.6rem 0.75rem;
		border-radius: var(--radius-sm);
		color: var(--text);
		text-decoration: none;
		font-weight: 500;
		font-size: 0.9rem;
		white-space: nowrap;
		transition: background-color var(--speed) ease;
	}

	.nav-link:hover {
		background: var(--surface-3);
		text-decoration: none;
	}

	.nav-link.active {
		background: var(--primary-soft);
		color: var(--primary);
	}

	.dot {
		width: 6px;
		height: 6px;
		border-radius: 50%;
		background: currentColor;
		opacity: 0.6;
	}
</style>