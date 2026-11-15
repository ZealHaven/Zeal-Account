<script lang="ts">
	import { Button } from '@zeal-haven/design-system';

	interface Props {
		/** id of the "add" input; the visible label points at it. */
		id: string;
		label: string;
		/** bindable list of registered URIs */
		uris: string[];
		required?: boolean;
		hint?: string;
		placeholder?: string;
		/** validation error from the owner ("at least one required") */
		error?: string;
	}

	let {
		id,
		label,
		uris = $bindable([]),
		required = false,
		hint = '',
		placeholder = 'https://app.example.com/callback',
		error = ''
	}: Props = $props();

	let draft = $state('');
	let draftError = $state('');
	let input: HTMLInputElement | undefined = $state();

	const describedBy = $derived(
		[
			draftError ? `${id}-draft-error` : '',
			error ? `${id}-error` : '',
			hint ? `${id}-hint` : ''
		]
			.filter(Boolean)
			.join(' ') || undefined
	);

	// fosite matches redirect URIs byte-for-byte, so reject the mistakes that
	// only surface later as `invalid_redirect_uri` at /authorize.
	function check(value: string): string {
		if (!value) return 'Enter a redirect URI';
		if (/\s/.test(value)) return 'A redirect URI must not contain spaces';
		let parsed: URL;
		try {
			parsed = new URL(value);
		} catch {
			return 'Not a valid URI — include the scheme, e.g. https://app.example.com/callback';
		}
		if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
			return 'Must start with http:// or https:// — e.g. http://localhost:5173/callback';
		}
		if (parsed.hash) return 'A redirect URI must not contain a fragment (#…)';
		if (uris.includes(value)) return 'This URI is already in the list';
		return '';
	}

	function add() {
		const value = draft.trim();
		const problem = check(value);
		if (problem) {
			draftError = problem;
			return;
		}
		uris = [...uris, value];
		draft = '';
		draftError = '';
		input?.focus();
	}

	function removeAt(index: number) {
		uris = uris.filter((_, i) => i !== index);
		draftError = '';
	}

	function onKeydown(e: KeyboardEvent) {
		if (e.key !== 'Enter') return;
		// Enter adds a row; it must not submit the surrounding form.
		e.preventDefault();
		add();
	}
</script>

<div class="editor-field">
	<label for={id}>
		{label}{#if required}<span class="req" aria-hidden="true">*</span>{/if}
	</label>

	{#if uris.length > 0}
		<ul class="uri-list">
			{#each uris as uri, i (uri)}
				<li class="uri-row">
					<code>{uri}</code>
					<button
						type="button"
						class="uri-remove"
						aria-label="Remove {uri}"
						title="Remove {uri}"
						onclick={() => removeAt(i)}
					>
						<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
							<path d="M18 6 6 18" />
							<path d="m6 6 12 12" />
						</svg>
					</button>
				</li>
			{/each}
		</ul>
	{:else}
		<p class="uri-empty">No redirect URIs yet — add at least one.</p>
	{/if}

	<div class="uri-add">
		<input
			bind:this={input}
			{id}
			class="input"
			type="text"
			bind:value={draft}
			{placeholder}
			aria-invalid={draftError ? 'true' : undefined}
			aria-describedby={describedBy}
			onkeydown={onKeydown}
		/>
		<Button type="button" variant="secondary" onclick={add} disabled={!draft.trim()}>Add</Button>
	</div>

	{#if draftError}
		<p class="error" id={`${id}-draft-error`} role="alert">{draftError}</p>
	{/if}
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

	.editor-field label {
		font-size: 0.875rem;
		font-weight: 500;
		color: var(--text);
	}

	.req {
		color: var(--error);
	}

	.uri-list {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 0.4rem;
	}

	.uri-row {
		display: flex;
		align-items: stretch;
		min-height: 2.75rem;
		background: var(--surface-2);
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		overflow: hidden;
		transition: border-color var(--speed) ease;
	}

	.uri-row:hover {
		border-color: var(--border-strong);
	}

	.uri-row code {
		flex: 1;
		min-width: 0;
		align-self: center;
		padding: 0.4rem 0.7rem;
		font-size: 0.85rem;
		overflow-wrap: anywhere;
	}

	.uri-remove {
		flex-shrink: 0;
		width: 2.75rem;
		display: inline-flex;
		align-items: center;
		justify-content: center;
		background: transparent;
		border: none;
		border-left: 1px solid var(--border);
		color: var(--text-muted);
		cursor: pointer;
		transition:
			background-color var(--speed) ease,
			color var(--speed) ease;
	}

	.uri-remove:hover {
		background: var(--surface-3);
		color: var(--error);
	}

	.uri-remove:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: -2px;
	}

	.uri-empty {
		margin: 0;
		padding: 0.6rem 0.7rem;
		border: 1px dashed var(--border-strong);
		border-radius: var(--radius-sm);
		color: var(--text-faint);
		font-size: 0.8rem;
	}

	.uri-add {
		display: flex;
		align-items: stretch;
		gap: 0.5rem;
	}

	.uri-add .input {
		flex: 1;
		min-width: 0;
	}

	/* app.css .error/.hint carry their own vertical rhythm for standalone
	   use; inside a stacked field the gap already does that job. */
	.editor-field .error {
		margin: 0.15rem 0 0;
		font-size: 0.8rem;
	}

	.editor-field .hint {
		margin: 0;
	}
</style>
