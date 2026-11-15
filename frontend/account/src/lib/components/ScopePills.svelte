<script lang="ts">
	import { AVAILABLE_SCOPES, REQUIRED_SCOPES } from '../scopes';

	interface Props {
		/** referenced by the group's aria-labelledby */
		id: string;
		label: string;
		/** bindable set of granted scopes */
		scopes: string[];
		hint?: string;
		/** validation error from the owner ("keep at least one scope") */
		error?: string;
	}

	let { id, label, scopes = $bindable([]), hint = '', error = '' }: Props = $props();

	// Locked scopes are always granted — normalise clients seeded without them
	// (and the effect settles once they are present).
	$effect(() => {
		const missing = REQUIRED_SCOPES.filter((s) => !scopes.includes(s));
		if (missing.length) scopes = [...scopes, ...missing];
	});

	function toggle(scope: string) {
		scopes = scopes.includes(scope) ? scopes.filter((s) => s !== scope) : [...scopes, scope];
	}
</script>

<div class="editor-field">
	<span class="pill-label" {id}>{label}</span>
	<div class="pills" role="group" aria-labelledby={id}>
		{#each AVAILABLE_SCOPES as scope (scope)}
			{#if REQUIRED_SCOPES.includes(scope)}
				<span class="pill on locked" title="Always granted">
					<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
						<path d="M20 6 9 17l-5-5" />
					</svg>
					{scope}
					<span class="visually-hidden">(always granted)</span>
				</span>
			{:else}
				<button
					type="button"
					class="pill"
					class:on={scopes.includes(scope)}
					aria-pressed={scopes.includes(scope)}
					onclick={() => toggle(scope)}
				>
					{#if scopes.includes(scope)}
						<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
							<path d="M20 6 9 17l-5-5" />
						</svg>
					{/if}
					{scope}
				</button>
			{/if}
		{/each}
	</div>

	{#if error}
		<p class="error" id={`${id}-error`} role="alert">{error}</p>
	{/if}
	{#if hint}
		<p class="hint" id={`${id}-hint`}>{hint}</p>
	{/if}
</div>

<style>
	.editor-field {
		display: flex;
		flex-direction: column;
		gap: 0.35rem;
		margin-bottom: 0.75rem;
	}

	.pill-label {
		font-size: 0.875rem;
		font-weight: 500;
		color: var(--text);
	}

	.pills {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem;
	}

	.pill {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		gap: 0.35rem;
		min-height: 2.75rem;
		padding: 0 0.85rem;
		border: 1px solid var(--border-strong);
		border-radius: 999px;
		background: var(--surface-2);
		color: var(--text-muted);
		font: inherit;
		font-size: 0.8rem;
		font-weight: 500;
		transition:
			background-color var(--speed) ease,
			border-color var(--speed) ease,
			color var(--speed) ease;
	}

	button.pill {
		cursor: pointer;
	}

	button.pill:hover {
		border-color: var(--primary);
		color: var(--text);
	}

	.pill.on {
		background: var(--primary-soft);
		border-color: var(--primary);
		color: var(--text);
	}

	/* Locked scope: on for good, so no hover affordance. */
	.pill.locked {
		cursor: default;
	}

	.pill:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: 2px;
	}

	.visually-hidden {
		position: absolute;
		width: 1px;
		height: 1px;
		margin: -1px;
		padding: 0;
		overflow: hidden;
		clip-path: inset(50%);
		white-space: nowrap;
		border: 0;
	}

	.editor-field .error {
		margin: 0.15rem 0 0;
		font-size: 0.8rem;
	}

	.editor-field .hint {
		margin: 0;
	}
</style>
