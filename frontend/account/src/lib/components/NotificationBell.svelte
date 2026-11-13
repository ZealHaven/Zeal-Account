<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, redirectIfLoggedOut } from '../api';
	import type { Notification } from '../types';
	import { timeAgo } from '../timeAgo';
	import { NotificationBell as NotificationBellShell } from '@zeal-haven/design-system';

	let open = $state(false);
	let count = $state(0);
	let items = $state<Notification[]>([]);
	let loading = $state(false);
	let error = $state('');
	let markingAll = $state(false);

	async function fetchCount() {
		try {
			const res = await api<{ unread: number }>('/api/notifications/unread-count');
			count = res.unread;
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) {
				redirectIfLoggedOut(err);
			}
		}
	}

	async function fetchList() {
		loading = true;
		error = '';
		try {
			const res = await api<{ notifications: Notification[] }>('/api/notifications?limit=10');
			items = res.notifications;
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) {
				redirectIfLoggedOut(err);
				return;
			}
			error = err instanceof ApiError ? err.message : 'Failed to load';
		} finally {
			loading = false;
		}
	}

	async function markRead(n: Notification) {
		if (n.read_at) return;
		const previous = items.find((x) => x.id === n.id)?.read_at ?? null;
		const previousCount = count;
		const now = new Date().toISOString();
		items = items.map((x) => (x.id === n.id ? { ...x, read_at: now } : x));
		count = Math.max(0, count - 1);
		try {
			await api(`/api/notifications/${n.id}/read`, { method: 'POST' });
		} catch (err) {
			items = items.map((x) => (x.id === n.id ? { ...x, read_at: previous } : x));
			count = previousCount;
			if (err instanceof ApiError && err.status === 401) {
				redirectIfLoggedOut(err);
			} else {
				error = err instanceof ApiError ? err.message : 'Failed to mark read';
			}
		}
	}

	async function markAll() {
		markingAll = true;
		error = '';
		try {
			await api('/api/notifications/read-all', { method: 'POST' });
			const now = new Date().toISOString();
			items = items.map((x) => ({ ...x, read_at: x.read_at ?? now }));
			count = 0;
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) {
				redirectIfLoggedOut(err);
			} else {
				error = err instanceof ApiError ? err.message : 'Failed to mark all read';
			}
		} finally {
			markingAll = false;
		}
	}

	function onItemClick(n: Notification) {
		if (!n.read_at) markRead(n);
		if (n.type === 'identity_claim_removed') {
			open = false;
			goto('/personas');
		} else {
			open = false;
		}
	}

	onMount(() => {
		fetchCount();
	});
</script>

{#snippet item(n: Notification)}
	<span class="flex items-baseline justify-between gap-2">
		<span class="text-sm font-semibold">{n.title}</span>
		<span class="text-xs text-muted-foreground whitespace-nowrap">{timeAgo(n.created_at)}</span>
	</span>
	<span class="text-xs text-muted-foreground">{n.body}</span>
{/snippet}

<NotificationBellShell
	bind:open
	{count}
	{items}
	{loading}
	{error}
	{markingAll}
	onOpen={() => {
		if (items.length === 0 && !loading) fetchList();
	}}
	onMarkAll={markAll}
	onItemClick={onItemClick}
	{item}
/>