# Design language: "Dark glass editorial"

A reusable UI/UX specification distilled from the Open Wallet web app, which was modeled on the visual language of [diventaredesigner.com](https://www.diventaredesigner.com/). It describes *style*, not assets: never copy logos, photos, copy or illustrations from the reference site.

**How to use this file:** give it to an AI assistant or a developer with a prompt such as:

> Apply the design language in `design-language.md` to this project. Keep existing behavior, map our components to its recipes, and run through its checklist when you're done.

---

## 1. Character in one paragraph

A near-black, cinematic canvas lit by soft colored glows in its corners. Warm cream text instead of pure white. Huge, heavy, tightly tracked display type for headlines and key figures, paired with quiet system text everywhere else. Content sits in large, very rounded translucent "glass" panels with a subtle bevel highlight and a deep shadow. Primary actions are solid cream pills; secondary actions are frosted glass pills. Color is used sparingly and *means something*: the accent shows the sign or health of what's displayed (green good, red bad), not decoration.

## 2. Principles

1. **Dark first, light supported.** Design in dark mode; derive light mode from the same tokens with `light-dark()`. Offer System / Light / Dark and remember the choice per browser.
2. **Few surfaces, big radii.** Prefer one large panel over many small boxes. Group with spacing and hairline dividers, not nested cards.
3. **Typography carries hierarchy.** Size and weight contrast (900 vs 450) do the work that colors and borders usually do.
4. **Color is semantic.** One accent token, switched by meaning (positive/negative, healthy/over budget). Blue/violet is reserved for ambient glow, focus and selection.
5. **Calm motion.** Short (≈150 ms) transforms and fades only; everything stills under `prefers-reduced-motion`.
6. **Honest UI.** Show stale or incomplete states explicitly (warning callouts, markers on charts) instead of hiding them.

## 3. Design tokens

Copy this block verbatim as the foundation. All components reference only these variables.

```css
:root {
  font: 15px/1.5 "SF Pro Text", -apple-system, BlinkMacSystemFont, Inter, "Segoe UI", sans-serif;
  color-scheme: light dark;
  font-variant-numeric: tabular-nums;
  -webkit-font-smoothing: antialiased;

  /* Type */
  --display: "Onest Variable", "SF Pro Display", -apple-system, Inter, sans-serif;

  /* Neutrals */
  --canvas:  light-dark(#f2efe7, #050507);            /* page background */
  --ink:     light-dark(#0a0a0f, #f2efe7);            /* primary text, primary button fill */
  --label:   light-dark(rgb(10 10 15 / .82), rgb(242 239 231 / .88));
  --muted:   light-dark(rgb(10 10 15 / .60), rgb(242 239 231 / .62));
  --edge:    light-dark(rgb(10 10 15 / .09), rgb(242 239 231 / .10)); /* hairlines */
  --surface: light-dark(rgb(255 255 255 / .62), rgb(255 255 255 / .035)); /* glass fill */
  --solid:   light-dark(#fbfaf6, #0d0d12);            /* opaque surfaces: dialogs, menus */

  /* Semantic colors */
  --up:     light-dark(#1b7a52, #6fe2b6);   /* positive / healthy */
  --down:   light-dark(#c0362c, #ff7d6e);   /* negative / losing / over limit */
  --violet: light-dark(#3b3fd0, #b4b7ff);   /* focus ring, selection, progress end */
  --stale:  light-dark(#b87514, #f4be6a);   /* outdated data */

  /* Light and depth */
  --glow-blue: light-dark(rgb(26 53 255 / .12), rgb(26 53 255 / .32));
  --glass:
    radial-gradient(60% 120% at 94% 6%, rgb(255 255 255 / .10), transparent 72%),
    linear-gradient(135deg, rgb(255 255 255 / .07), rgb(255 255 255 / .01) 45%, rgb(255 255 255 / .04));
  --bevel:
    inset 1px 1px 1px -.5px light-dark(rgb(255 255 255 / .9), rgb(255 255 255 / .36)),
    inset -1px -1px 1px -.5px light-dark(rgb(10 10 15 / .06), rgb(255 255 255 / .18)),
    inset 0 0 16px light-dark(rgb(255 255 255 / .3), rgb(255 255 255 / .04));
  --lift: 0 24px 50px -24px light-dark(rgb(40 36 20 / .25), rgb(0 0 0 / .8));

  color: var(--ink);
  background: var(--canvas);
}
:root[data-theme="light"] { color-scheme: light; }
:root[data-theme="dark"]  { color-scheme: dark; }

/* Semantic accent: set .up or .down on any scope; children inherit. */
:root, .up { --accent: var(--up); }
.down      { --accent: var(--down); }
:root, .up, .down {
  --tint: color-mix(in srgb, var(--accent) 14%, transparent);       /* icon chips, code, hover fills */
  --chart: var(--accent);
  --glow-accent: color-mix(in srgb, var(--accent) 20%, transparent);
}

/* Ambient corner glows on the app shell / landing wrapper. */
.shell, .welcome {
  background:
    radial-gradient(55% 45% at 0% 0%,   var(--glow-blue),   transparent 70%),
    radial-gradient(50% 40% at 100% 0%, var(--glow-accent), transparent 70%);
  background-attachment: fixed;
}
```

### Token rules

- Never use pure `#fff` or `#000` for text or canvas; use `--ink` and `--canvas`.
- Never hard-code green/red in components; use `--accent`, `--tint` and `--chart`, and set `.up`/`.down` on the nearest meaningful scope.
- Custom properties derived from `--accent` must be redeclared wherever `.up`/`.down` is set (as above), otherwise they keep the parent's value.
- Brand marks (logo gradient) are the only place fixed colors are allowed.

## 4. Typography

| Role | Font | Size | Weight | Tracking | Line height |
|---|---|---|---|---|---|
| Hero figure / key number | display | `clamp(2.6rem, 5.2vw, 4.6rem)` | 900 | −0.065em | 0.95 |
| Secondary key number | display | `clamp(2.3rem, 3.8vw, 3.4rem)` | 900 | −0.065em | 0.95 |
| Landing headline (h1) | display | `clamp(2.3rem, 4vw, 3.4rem)` | 800 | −0.045em | 1.02 |
| Page title (h1) | display | 2.6rem (2rem mobile) | 800 | −0.045em | 1.02 |
| Section (h2) | display | 1.75rem | 800 | −0.045em | 1.02 |
| Card title (h3) | display | 1.2rem | 800 | −0.03em | 1.02 |
| Wordmark | display | 1.15rem, UPPERCASE | 900 | −0.04em | — |
| Body | system | 15px | 400–450 | normal | 1.5 |
| Label | system | 0.9rem | 550, `--label` | normal | — |
| Small / caption | system | 0.83rem | 450, `--muted` | normal | — |
| Button | system | 0.94rem (secondary 0.88rem) | 600 | normal | — |

- Load the display face self-hosted (e.g. `@fontsource-variable/onest`, OFL-licensed); don't rely on a CDN, which keeps CSP strict and works offline.
- Use `font-variant-numeric: tabular-nums` globally so numbers align in lists.
- Landing headline may fade from ink into violet: `background: linear-gradient(100deg, var(--ink) 45%, var(--violet) 85%); background-clip: text; color: transparent;`.
- Paragraphs are `--muted`; only headings, figures and emphasized values use full `--ink`.

## 5. Shape, spacing and depth

| Element | Radius |
|---|---|
| Panels / cards | **38px** (24px under 760px) |
| Hero container (sign-in / landing split) | 44px (32px mobile) |
| Dialogs | 38px |
| Buttons, segmented controls, search, selects in toolbars | 99px (pill) |
| Text inputs in forms | 16px |
| Callouts (warning/error) | 18px |
| Inline code, small chips | 8px |
| Icon chips / avatars | 50% (38px circle) |

- Panel padding: 28px 30px desktop, 20px mobile. Gap between panels: 20px (14px mobile).
- Main content max width ≈ 1220px, padding `clamp(22px, 4vw, 60px)`.
- Depth comes from **glass + bevel + lift**, never from thick borders. Borders are 1px `--edge` hairlines.
- Backdrop blur: panels `blur(10px) saturate(1.4)`, pills `blur(5px) saturate(1.6)`, sidebar `blur(14px)`, dialog backdrop `blur(8px)`.

## 6. Component recipes

### Glass panel (card)
```css
article {
  background: var(--glass), var(--surface);
  border: 1px solid var(--edge);
  box-shadow: var(--bevel), var(--lift);
  backdrop-filter: blur(10px) saturate(1.4);
  padding: 28px 30px;
  border-radius: 38px;
}
```
Inside a panel: header row (title left, small muted meta or actions right), then content. List rows are separated by `border-top: 1px solid var(--edge)` with 14px vertical padding.

### Color feature panel
For the one most important "status" card on a screen (e.g. monthly savings). A radial gradient derived from the accent, so it flips red automatically:
```css
.feature {
  background:
    radial-gradient(80% 90% at 100% 0%, rgb(255 255 255 / .12), transparent 65%),
    radial-gradient(70% 100% at 78% 60%,
      color-mix(in srgb, var(--accent) 55%, var(--canvas)),
      color-mix(in srgb, var(--accent) 22%, var(--canvas)) 58%,
      var(--canvas));
  border-color: color-mix(in srgb, var(--accent) 28%, transparent);
}
```
Use at most one or two per screen.

### Buttons
| Kind | Look | Use |
|---|---|---|
| **Primary** | Solid `--ink` fill, `--canvas` text, pill, 12px 20px, weight 600 | The single main action of a view ("Add transaction", "Sign in") |
| **Secondary** | `var(--glass), var(--surface)` + `--bevel` + blur, `--ink` text, icon in `--accent`, 9px 16px, 0.88rem | Supporting actions in panel headers ("+ Account", "Connect bank") |
| **Link** | No fill, `--accent` text, underline on hover | Inline/low-emphasis actions, list row actions, pagination |
| **Title link** | Card title styled as h3 + chevron, inherits ink | Navigates from a summary card to its full page |

States: hover `filter: brightness(.92)` (primary) or `--tint` fill (secondary); active `transform: scale(.98)`; disabled `opacity: .5`; focus-visible `outline: 2px solid var(--violet); outline-offset: 3px`. Transitions 0.15s ease on transform/filter/background.

### Segmented control (e.g. theme picker, tabs, period switch)
Glass pill container with 4px padding; segments are transparent with `--muted` icons/text; the **active segment is a solid cream (`--ink`) pill with `--canvas` content**. Use `role="group"` + `aria-pressed` (toggles) or `role="tablist"` (tabs).

### Inputs and selects
Full width, 16px radius (pill inside toolbars), `--surface` fill, `--edge` border, `--bevel` inset, 11px 16px padding, weight 450. Hover darkens border to ~22% ink. Placeholder `--muted`. Labels sit above inputs (grid, 8px gap) in `--label` weight 550. Forms max 470px wide, 18px gap.
- Custom select chevron drawn with two linear-gradients (no `data:` URIs, so it works under a strict CSP).
- `option` elements get `--solid` background so native dropdowns aren't transparent.

### Sidebar navigation (desktop) / scroll strip (mobile)
- 248px sticky sidebar, translucent (`rgb(10 10 15 / .55)` dark), blur 14px, right hairline.
- Order: wordmark, context selector (pill select), nav, profile/logout pinned to bottom.
- Nav items: pill rows, icon + label, `--label` color; hover `--surface`; current item = glass + bevel, ink text, icon in `--accent`, `aria-current="page"`.
- Under 760px: sidebar becomes a top bar (brand, selector, avatar) with nav as a horizontally scrolling row below.

### Icon chip
38px circle, `--tint` background, `--accent` icon. Inherits `.up`/`.down` from its row, so a losing item shows a red chip automatically.

### Key figure + chart
- Huge 900-weight number (see Typography), small muted context line above ("Last 6 months · EUR").
- Line chart: smooth cubic curve, 2.5px stroke in `--chart`, area fill gradient from `--chart` at 35% opacity to 0, dashed `--edge` gridlines, point markers with `--solid` stroke; last point larger. Stale points use `--stale`; mark incomplete/stale in axis labels (`*`, `†`) with a legend.
- Give the SVG `role="img"` and an `aria-label` listing every value.

### Value rows (lists)
`[icon chip] [title + muted meta] ........ [value, right-aligned]`. Secondary delta under the value in small 600-weight `--accent` text with an explicit sign (`+€792.00`, `−€214.00`, using a real minus sign). On `.down` rows the value itself also turns `--accent`.

### Progress / meters
8px pill track in `--edge`; fill `linear-gradient(90deg, var(--chart), var(--violet))`. Put `.down` on the meter when over the limit.

### Callouts
- Warning: amber text on `rgb(244 190 106 / .12)` with an amber hairline, 18px radius, 14px 16px padding. Use `<details>` to collapse long lists of warnings.
- Error: `role="alert"`, same shape in coral/red.
- Empty states: one muted sentence telling the user the next action ("Set category limits for this month.").

### Dialogs
`--solid` background, hairline, bevel + deep shadow, 38px radius, 32px padding, `min(480px, 94%)` wide, backdrop `rgb(5 5 7 / .55)` + blur 8px.

### Landing / sign-in
Single centered glass container (max 1000px, 44px radius) split 1.15 : 1 into an **intro side** (wordmark + theme picker, gradient headline, one-line pitch, a live but fictional preview card with glows) and a **form side** (h2, muted hint, fields, primary pill CTA with arrow icon, link to switch sign-in/register). On mobile it stacks and hides the pitch paragraph.

### Settings page
A pill search box at the top filters setting panels by keywords (each panel declares a keyword string; show a "No matching settings · Clear search" state). Each concern is its own glass panel with an h3.

## 7. UX rules

- **One primary action per view**, top-right of the page header next to contextual controls (e.g. date picker). Everything else is secondary or link.
- **Summary → detail navigation:** overview cards have title links with a chevron that open the full page; overview lists show the top 5 items.
- **Semantic color scope:** decide what each region represents and put `.up`/`.down` there: page/shell = overall health, feature panel = its own metric, each row = its own value or gain, each meter = within/over limit. Never color by category or decoration.
- **Always show signs and units.** Money is formatted with `Intl.NumberFormat` and a currency; deltas carry `+`/`−`.
- **Explain consequences in place:** short muted sentences under headings ("Pairing codes last five minutes."), and one-time secrets shown in a warning callout with a Hide action.
- **Destructive actions** confirm with a plain-language question and live behind link-style buttons, never primary pills.
- **Permissions shape the UI:** hide actions the user can't perform instead of showing disabled controls, and explain read-only states in one sentence.
- **Loading and errors:** plain text "Loading…" in muted style; errors in a `role="alert"` callout near the top; API messages are user-readable sentences.
- **Theme choice** persists in `localStorage` and is applied before first paint via `document.documentElement.dataset.theme`.

## 8. Accessibility

- Contrast: cream on near-black for body text; muted text stays ≥ 60% opacity. Check accent-on-panel combinations in both themes.
- Visible focus everywhere: 2px violet outline, 3px offset.
- Icon-only buttons need `aria-label` and `title`. Toggles use `aria-pressed`; current nav uses `aria-current`.
- Charts and decorative previews: meaningful `aria-label` on real charts, `aria-hidden` on fictional demos.
- Animated content has a pause control and stops under `prefers-reduced-motion`; disable transitions there too.
- Color is never the only signal: deltas include a sign, warnings include text.

## 9. Responsive breakpoints

| Width | Change |
|---|---|
| ≤ 1040px | Sidebar 200px; two-column grids rebalance |
| ≤ 950px | Main dashboard grid collapses to one column |
| ≤ 760px | Sidebar → top bar + scrolling nav; panels 24px radius, 20px padding; h1 2rem; landing stacks |

## 10. Implementation notes

- Pure CSS with custom properties; no UI framework required. `light-dark()` and `color-mix()` need current evergreen browsers.
- Keep a strict CSP compatible: no inline `data:` images, self-hosted fonts, no external CSS.
- Icons: a single thin-stroke line set (e.g. Lucide) at 15–19px, `flex-shrink: 0`.
- Format with Prettier; keep all colors in the token block.

## 11. Native iOS mapping (SwiftUI, iOS 26 Liquid Glass)

Apply the same language natively; no web views. Reference implementation: [apps/ios/App/Theme.swift](../apps/ios/App/Theme.swift).

| Web concept | SwiftUI on iOS 26 |
|---|---|
| Tokens with `light-dark()` | `Color(uiColor: UIColor { traits in … })` dynamic colors; follow the system appearance |
| `--canvas` + corner glows | `Backdrop` view: canvas color + two `RadialGradient`s (blue top-leading, accent top-trailing), `.ignoresSafeArea()`; also an asset-catalog `Canvas` color for `UILaunchScreen` |
| Glass panel (38px) | `.glassEffect(.regular, in: .rect(cornerRadius: 32))` with 22pt padding; 32pt suits phone widths and concentric corners |
| Color feature panel | `.glassEffect(.regular.tint(accent.opacity(0.35)), …)` |
| Primary cream pill | `.buttonStyle(.glassProminent)` (one per screen, e.g. the toolbar's primary action) |
| Secondary glass pill | `.buttonStyle(.glass)` |
| Segmented control, cream active | `UISegmentedControl.appearance().selectedSegmentTintColor = ink`, selected title color = canvas |
| Display font | Bundle the Onest variable TTF (`UIAppFonts`); select weight via the `wght` axis (`kCTFontVariationAttribute`), scale with `UIFontMetrics` for Dynamic Type; `.tracking(-0.065 × size)` for figures |
| Page title | Large navigation title in Onest 800 via `UINavigationBarAppearance`; context switcher as `.toolbarTitleMenu` |
| `.up` / `.down` scopes | A `Sign` value computed from the data; `Theme.accent(sign)` for tint, chips, chart and deltas |
| Line chart | Swift Charts `LineMark` + `AreaMark` (`.catmullRom`), accent gradient, stale points in amber, per-point accessibility labels |
| Forms | Native `Form` with `.scrollContentBackground(.hidden)` over the `Backdrop` |
| Money | `Decimal.formatted(.currency(code:))` in the user's locale; signed deltas with a real minus |

Keep the platform conventions where they conflict with the web layout: system navigation, title menus, confirmation dialogs, Dynamic Type and VoiceOver grouping (`.accessibilityElement(children: .combine)` on value rows).

## 12. Review checklist

- [ ] Canvas is `--canvas`, text is `--ink`; no pure white/black.
- [ ] Display font is self-hosted; headings 800, key figures 900 with negative tracking.
- [ ] Panels are 38px glass with bevel + lift; no thick borders or nested cards.
- [ ] Exactly one primary cream pill per view; secondary actions are glass pills.
- [ ] Segmented controls show the active segment as a cream pill.
- [ ] Accent color is only `--accent`/`--tint`/`--chart`, driven by `.up`/`.down` on meaningful scopes.
- [ ] Positive renders green, negative/losing renders red, in both themes.
- [ ] Ambient blue + accent corner glows on the shell.
- [ ] Focus rings visible; icon buttons labeled; reduced motion respected.
- [ ] Layout works at 1280, 950 and 375px widths; light, dark and system themes all checked.
