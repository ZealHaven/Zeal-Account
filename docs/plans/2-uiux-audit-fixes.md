# Plan 2 — UI/UX Audit Fixes

Source: full ui-ux-pro-max review of all 18 routes + app shell (2026-11-12).
Verdict: **ship-after-fixes** — foundations are solid (FormField labels, field-level
`role="alert"` errors, password show/hide, autocomplete, empty states, global
`prefers-reduced-motion`, no emoji icons); gaps concentrate in ARIA wiring, contrast
tokens, touch targets, and destructive-action safety.

Status legend: ☐ todo · 🔄 in progress · ✅ done · ⏭️ deferred

---

## Batch 1 — Design tokens & global CSS (`src/app.css`) ✅

Contrast computed against actual backgrounds (WCAG 2.1: 4.5:1 body text, 3:1 UI/large).

- ✅ Light `--text-faint: #64748b` → `#52607a` (4.47:1 → ≈5.5:1 on `#f6f8fb`)
- ✅ Dark `--text-faint: #7c8494` → `#9aa3b2` (3.95:1 on `surface-3 #232735` → ≈5.5:1)
- ✅ Light `--success: #16a34a` → `#15803d` (3.10:1 → 4.71:1); `.success` class was
  the only consumer — token change covers it (dark `#4ade80` already passes)
- ✅ Borders: light `--border` → `#cbd5e1`, `--border-strong` → `#94a3b8`; dark
  `--border` → `#394152`, `--border-strong` → `#525b6e`
- ✅ New `--border-input` token for form controls (decorative borders may stay
  sub-3:1; input boundaries must hit 3:1): light `#848fa0` (3.3:1 vs white fill,
  3.1:1 vs page), dark `#626b80` (3.2:1 vs surface-2, 3.6:1 vs bg). Inputs/textareas
  now use it; hover = `color-mix(border-input 60%, text)`
- ✅ Global affordances: `button:not(:disabled), a, [role="button"], summary,
  label[for], select { cursor: pointer }`; disabled → `cursor: not-allowed`
- ✅ Removed dead token `--primary-text` (0 references; DS uses
  `--zeal-color-primary-foreground`)
- ✅ Touch-target stopgap: DS `Button`/`LinkButton`/`Input` ship `h-8`/`h-10`
  (32/40px) → `button/a/input.h-8|h-10 { min-height: 2.75rem }` in app.css
  (unlayered outranks DS `@layer utilities`). Remove when upstream ships `h-11`
  (batch 10)
- ✅ Verified: `npm run build` passes

## Batch 2 — App shell (`src/routes/+layout.svelte`) ✅

- ✅ Mobile nav: added `isMobile` via `matchMedia('(max-width: 767px)')` (listener
  kept on change). <768px the sidebar-host becomes a fixed overlay drawer
  (`translateX(-100%)` closed → `0` open, z-50) with a click-to-close backdrop
  (z-40); drawer defaults closed on mobile (stored pref only applies to desktop
  rail); `afterNavigate` closes it after any link tap; Escape closes it and
  returns focus to the hamburger
- ✅ Touch targets: `.icon-btn` → `min-width/height: 2.75rem`;
  `.topbar-actions button` → `min-height: 2.75rem` (+ `min-width` for `p-2` icon
  buttons) — covers DS ThemeToggle/bell/UserMenu
- ✅ Sidebar link rows: `aside nav a { padding-block: 0.75rem }` (36px → 44px),
  both themes/breakpoints
- ✅ Dropdown keyboard: window keydown closes any `.topbar-actions
  [aria-expanded="true"]` (bell + user menu) via `.click()` and restores focus to
  the trigger (both DS components only handle outside-click)
- ✅ Skip link: first tab stop, slides in on `:focus`, targets `main#main`
- ⏭️ Collapsed-sidebar dot has no tooltip/aria-label — it lives in the DS
  `Sidebar` component internals; moved to batch 10
- ✅ Verified: `npm run check` 0 errors (9 pre-existing warnings elsewhere),
  `npm run build` passes

## Batch 3 — ARIA announcement wiring (many pages) ✅

Rule: loading/success/info → `role="status"` + `aria-live="polite"`; errors →
`role="alert"`.

- ✅ Applied across `routes/+page.svelte`, `personas/+page.svelte`,
  `personas/[id]`, `settings`, `notifications`, `forgot-password`,
  `persona/select` (loading `aria-live`, both error paragraphs `role="alert"`)
- ⏭️ `aria-describedby` input→error: `FormField` is the vendor component that
  renders both nodes — moved to batch 10 (it already has `for`/`id`,
  `aria-invalid`, `role="alert"` on the error)

## Batch 4 — Destructive-action confirmations ✅

Rule: design-system Modal, explicit consequence copy, Cancel before destructive
button, loading state while request runs. Native `confirm()`/`alert()` removed.

- ✅ `settings` — regen recovery codes now confirms via Modal ("current codes
  stop working immediately… shown only once") + `aria-busy`
- ✅ `organizations/[id]/apps` — regen secret confirms **before** with "current
  secret stops working immediately"; `createdConfig` rebuilt with the new secret
  (snippet no longer stale); new secret card has its own copy button; delete +
  disable apps use Modals with consequence copy + loading (native `confirm` gone)
- ✅ `organizations/[id]/members` — superadmin elevation confirms with
  consequence; remove-member Modal replaces native confirm; role errors inline
  `role="alert"`, success `role="status"`
- ✅ `personas/[id]` — delete modal: Cancel → Delete order,
  `placeholder={persona.name}`

## Batch 5 — Form labels, validation, primitives ✅

- ✅ `organizations/[id]/apps` — `for`/`id` on App ID/Name/URIs/Scopes + clickable
  checkbox label; edit-name label; createError moved above submit +
  `role="alert"`
- ✅ `organizations/[id]/members` — sr-only `<label>` on role `<select>`
- ✅ `required` passed to FormField: `organizations/new`, `members/new`,
  `personas/new` (name)
- ✅ Blur validation (onfocusout) on login, register, forgot-password,
  onboarding, personas/new, settings (username/password)
- ✅ Form primitive unified on DS `Form`: converted `register`,
  `forgot-password` (both steps), `onboarding`, `settings` (both forms) — also
  fixes latent field spacing in settings (wrapper divs bypassed the
  `form > div.flex.flex-col` margin rule; `Form`'s `gap-4` handles it)
- ✅ `members/new` — role label `--text` + superadmin helper text
- ✅ `onboarding` — `autocomplete="name"` + identity claim-then-verify helper text

## Batch 6 — Auth flow clarity ✅

- ✅ `forgot-password` — "Step 1 of 2 / Step 2 of 2" indicator + purpose line;
  `autocomplete="one-time-code"`; "Back to step 1" (rendered as a `<button>`,
  not `href="#"` — svelte a11y); "Resetting password for {username}" in step 2;
  no-codes help line
- ✅ `persona/select` — consequences helper text (first pick = default, picker
  won't re-run, `prompt=select_account` forces it)
- ✅ `register` — strengthened one-time warning via `RecoveryCodes` `warning` prop
- ✅ `login` — unknown OIDC client no longer shows raw `client_id`:
  `clientDisplayName` returns `''` for unknown ids; headings fall back to
  generic "the application that sent you here" copy (login + persona/select)
- ✅ Spinners + `aria-busy` on submit buttons (login, register, forgot-password,
  onboarding); `aria-live="polite"` on persona-select loading

## Batch 7 — Notifications page ✅

- ✅ Nested `<button>`+`<a>` restructured: row is a `role="button"` div (Enter/
  Space handled, `aria-label="Unread"`), link is a child sibling
- ✅ Unread not color-only: unread dot + sr-only "Unread" text
- ✅ `markRead` reverts optimistic update on failure; `markAll` surfaces
  non-401 errors (page + NotificationBell wrapper)
- ✅ Read items non-interactive (scoped `cursor: default`); "View personas"
  link enlarged

## Batch 8 — Org pages polish ✅

- ✅ Subnav now on all org subpages (index/members/members-new/apps/oidc) with
  `aria-current="page"` + underline + hover (not color-only)
- ✅ `organizations` list — meta `--text-muted`; chevron "›" → inline SVG; retry
  button on error; loading/error roles
- ✅ `organizations/[id]` — org UUID copy button
- ✅ `oidc` — `var(--error)` (no dead `--danger` fallback); "Example — replace
  placeholders" caption; copy buttons `min-height: 2.75rem`
- ✅ `apps` — empty-state CTA; `#f5f5f5` → `var(--surface-2)`

## Batch 9 — Portal polish ✅

- ✅ Overview + personas list — "Try again" retry buttons; spinner +
  `role="status"` loading
- ✅ Chevron glyphs → inline lucide SVGs (overview, personas list, orgs list);
  "✓" → check SVG in persona-select
- ✅ `personas/new` — autofocus, `aria-busy`, verification helper text
- ✅ `personas/[id]` — verify step explanation; "Identity cleared from {n}
  other persona(s)."; Copy button ≥44px (Batch 1 `h-8` override); dead
  `.modal-backdrop`/`.modal` CSS removed
- ✅ `personas` list — "no identity" as muted `.hint`
- ✅ `settings` — password-required helper text per form; `aria-busy` on regen
- ✅ `+page.svelte` — unused `initial()` removed

## Batch 10 — Design-system vendor notes ⏭️ (outside this repo)

Findings in `@zeal-haven/design-system` (vendor tgz — fix upstream, not here):

- ☐ `Button`/`LinkButton`: 40px `h-10` / `sm` 32px < 44px touch target; missing
  `cursor: pointer`
- ☐ `FormField`: wire `aria-describedby` input→error internally
- ☐ `Modal`: focus trap + return focus on close
- ⏭️ Until upstream: cover via `app.css` overrides (Batch 1) where possible

---

## Verification (run after all batches)

- [x] `just check` passes (backend `go vet`/`gofmt` + `svelte-check` 0 errors /
      0 warnings); `npm run build` passes
- [x] Contrast: token values computed vs actual backgrounds in batch 1 (both
      themes); `--border-input` dedicated for 3:1 form-control boundaries
- [ ] Manual pass at 375 / 768 / 1024 / 1440 px: no horizontal scroll, sidebar
      drawer works, tables don't overflow — **needs a browser**
- [ ] Keyboard pass: skip link, tab through topbar→sidebar→content, Escape closes
      dropdowns/modals, focus visible everywhere, focus returns to trigger —
      **needs a browser** (code paths implemented: skip link, Escape handlers,
      focus return to trigger)
- [ ] Screen-reader smoke (axe or VoiceOver): all loading/success/error announced,
      labels associated, `aria-current` on subnav — **needs a browser**
- [x] Destructive flows: regen recovery codes, regen secret, delete app, disable
      app, elevate role, remove member — all confirm via Modal with consequence
      copy first (grep-verified: 0 native `confirm()`/`alert()` in `src/`)
- [x] No native `confirm()`/`alert()` remains in `src/routes`
- [x] No emoji/text-glyph icons (grep for emoji + "›"/"✓" = 0 hits); icons inline
      SVG; 54 `role="status"`/`role="alert"` announcements across routes;
      `aria-current="page"` on all 4 org subnavs

## Deviations

Record here if a finding turns out invalid or is deferred:

- `--border`/`--border-strong` remain below 3:1 in both themes on purpose:
  WCAG 1.4.11 applies to boundaries needed to identify components — input
  boundaries get the new `--border-input` token (verified ≥3:1); decorative
  card/divider borders are exempt and raising them further hurt the visual
  hierarchy.
- "Form primitive unified on `Form`" converted the four files named in the
  finding (register, forgot-password, onboarding, settings). Other native
  `<form>` elements (organizations/new, members/new, personas/new,
  personas/[id] save, apps create) were **not** in the finding's scope —
  they work correctly; converting them is optional cleanup, not a defect.
- "Copy button sm → 44px" resolved via the Batch 1 global
  `button.h-8/h-10 { min-height: 2.75rem }` override instead of per-page CSS —
  one rule covers every DS-sized button.
- Batch 10 (design-system vendor package) items remain open by design:
  upstream `h-11` sizing, `aria-describedby` in `FormField`, Modal focus trap,
  collapsed-sidebar dot label. Local `app.css` overrides cover sizing/cursor
  until then.
