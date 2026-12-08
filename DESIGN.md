---
name: paratrack
description: Time tracker as a strict, honest ledger on a warm sheet of paper, built as a calm React UI on shadcn/ui.
colors:
  # Light theme. These oklch values are the normative source, copied from
  # web/src/ui.css. Activity colours are hex there and stay hex here.
  background: "oklch(0.975 0.012 85)"
  foreground: "oklch(0.17 0.008 75)"
  card: "oklch(0.99 0.008 85)"
  primary: "oklch(0.52 0.185 284)"
  primary-foreground: "oklch(0.99 0 0)"
  muted: "oklch(0.945 0.013 85)"
  muted-foreground: "oklch(0.49 0.01 75)"
  border: "oklch(0.922 0 0)"
  destructive: "oklch(0.577 0.245 27.325)"
  brand: "oklch(0.52 0.185 284)"
  positive: "oklch(0.55 0.128 163)"
  warning: "oklch(0.769 0.188 70.08)"
  pending: "oklch(0.72 0.155 70)"
  activity-1: "#6366f1"
  activity-2: "#0ea5e9"
  activity-3: "#14b8a6"
  activity-4: "#10b981"
  activity-5: "#84cc16"
  activity-6: "#d97706"
  activity-7: "#f97316"
  activity-8: "#8b5cf6"
  activity-9: "#a855f7"
  activity-10: "#ec4899"
  # Dark theme, on [data-theme=paratrack-dark].
  dark-background: "oklch(0.145 0 0)"
  dark-foreground: "oklch(0.985 0 0)"
  dark-card: "oklch(0.205 0 0)"
  dark-muted: "oklch(0.269 0 0)"
  dark-destructive: "oklch(0.704 0.191 22.216)"
  # Public landing: warm print stock and the same violet approval stamp.
  site-paper: "#f4f1e8"
  site-paper-deep: "#ebe6d9"
  site-sheet: "#fffdf7"
  site-ink: "#1a1d23"
  site-ink-2: "#4b5563"
  site-ink-3: "#5b6470"
  site-rule: "#d6d0c2"
  site-rule-strong: "#b8b0a0"
  site-violet: "#5b4bdb"
  site-violet-ink: "#4436b8"
  site-violet-wash: "#ece9ff"
  site-violet-deep: "#4f46e5"
  site-green: "#047857"
  site-green-wash: "#e3f3eb"
  site-amber: "#92400e"
  site-amber-wash: "#f8edcf"
  site-red: "#b42318"
  site-dark-paper: "#15171c"
  site-dark-paper-deep: "#101217"
  site-dark-sheet: "#1d2027"
  site-dark-ink: "#f1efe8"
  site-dark-ink-2: "#c4c0b5"
  site-dark-ink-3: "#a39f94"
  site-dark-rule: "#353941"
  site-dark-rule-strong: "#4b505a"
  site-dark-violet: "#a9a0ff"
  site-dark-violet-ink: "#c5beff"
  site-dark-violet-wash: "#2a2745"
  site-dark-green: "#6ee7b7"
  site-dark-green-wash: "#16382c"
  site-dark-amber: "#fcd34d"
  site-dark-amber-wash: "#3b3013"
  site-dark-red: "#fda29b"
typography:
  body:
    fontFamily: "Inter, ui-sans-serif, system-ui, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.55
  figures:
    fontFamily: "JetBrains Mono, ui-monospace, monospace"
    fontVariantNumeric: "tabular-nums"
  wordmark:
    fontFamily: "Inter, ui-sans-serif, system-ui, sans-serif"
    fontWeight: 750
    letterSpacing: "-0.045em"
  siteWordmark:
    fontFamily: "Fraunces, Georgia, serif"
    fontWeight: 620
    letterSpacing: "-0.03em"
rounded:
  base: "0.625rem"
  scale:
    xs: "4px"
    sm: "6px"
    md: "8px"
    lg: "10px"
    xl: "12px"
    full: "calc(infinity * 1px)"
spacing:
  unit: "4px"
components:
  button-primary:
    backgroundColor: "{colors.primary}"
    textColor: "{colors.primary-foreground}"
    typography: "{typography.body}"
    rounded: "{rounded.scale.xl}"
    height: "40px"
    padding: "0 24px"
  button-outline:
    backgroundColor: "{colors.card}"
    textColor: "{colors.foreground}"
    rounded: "{rounded.scale.xl}"
    height: "40px"
    padding: "0 24px"
  button-ghost:
    backgroundColor: "transparent"
    textColor: "{colors.foreground}"
    rounded: "{rounded.scale.xl}"
    height: "32px"
    padding: "0 16px"
  input:
    backgroundColor: "transparent"
    textColor: "{colors.foreground}"
    typography: "{typography.body}"
    rounded: "{rounded.scale.xl}"
    height: "40px"
    padding: "4px 10px"
  card:
    backgroundColor: "{colors.card}"
    textColor: "{colors.foreground}"
    rounded: "{rounded.scale.xl}"
    padding: "16px"
---

# Design system: paratrack

## Overview

**Creative North Star: "The Ledger Sheet"**

paratrack is a ledger of where time goes. The page is a warm sheet of paper
with ink on it. Figures stand in monospaced columns, hairline rules separate
rows, and the only colour on a screen belongs to the person's own activities.
Nothing decorates: the numbers have to be trusted enough to bill and pay from,
so they are set plainly.

The UI is a React application built on the official shadcn/ui components
(`radix-nova` style, `web/components.json`). Components in `web/src/components/ui`
are copied from shadcn and stay as supplied; the application binds them to its
data and translations. There is no other UI layer: the server-rendered pages
and the daisyUI/Alpine/htmx stack were removed.

Confirmed rejections: gradient text, glass effects, decorative blur, a shadow
on a resting card, and a colour used as the ink of a label.

**Key Characteristics:**
- Warm paper ground in light (hue 85, low chroma), neutral in dark.
- Figures in JetBrains Mono with tabular numerals, always in columns.
- One colour per activity, shown as a 3px spine beside the name.
- Flat at rest; shadows only on layers that float above the page.
- One easing curve and three durations for all motion.

### Source of truth

- Tokens: `web/src/ui.css`. Light values are on `:root`, dark on
  `[data-theme=paratrack-dark]`. The theme follows the system unless the person
  picks one; `app-bootstrap.js` applies it before the first paint.
- Components: `web/src/components/ui` (shadcn, unchanged) and the app's own
  screens under `web/src/<area>/`.
- Layout shell: `web/src/shell/app-shell.tsx` and `web/src/components/app-sidebar.tsx`
  (desktop), `web/src/components/mobile-nav.tsx` (phone).
- Feedback: `web/src/offline/` (offline banner, toasts, phone mini bar),
  `web/src/components/confirmation-dialog.tsx` (destructive confirmations).
- Waiting and empty: `web/src/components/page-skeleton.tsx` (the screen a page
  loads into, under the name of the menu item that was clicked) and
  `web/src/components/empty-state.tsx` (one shape for "nothing here yet": what
  the place is, why it is worth filling, one next step; left-aligned to match
  the card titles).
- Email letters and the public site have their own rules below; they are not
  React screens.

## Colors

The neutral tokens carry the interface. Light values are oklch and exact in `ui.css`.

| Role | Light | Dark |
|---|---|---|
| Page (`--background`) | `oklch(0.975 0.012 85)` warm paper | `oklch(0.145 0 0)` |
| Text (`--foreground`) | `oklch(0.17 0.008 75)` warm ink | `oklch(0.985 0 0)` |
| Card (`--card`) | `oklch(0.99 0.008 85)` | `oklch(0.205 0 0)` |
| Primary action (`--primary`) | `oklch(0.52 0.185 284)` brand violet | `oklch(0.82 0.11 284)` |
| Quiet fill (`--muted`) | `oklch(0.945 0.013 85)` | `oklch(0.269 0 0)` |
| Secondary ink (`--muted-foreground`) | `oklch(0.49 0.01 75)` | `oklch(0.708 0 0)` |
| Hairline (`--border`) | `oklch(0.922 0 0)` | `oklch(1 0 0 / 10%)` |
| Error (`--destructive`) | `oklch(0.577 0.245 27.325)` | `oklch(0.704 0.191 22.216)` |

### Primary

- **The primary action is brand violet on every screen.** A form's one primary
  button is `--primary`, the same violet as the dashboard's «Старт». It used to be
  charcoal on the desktop and violet on the phone, so «Создать» and «Старт» read
  as two different primaries; one colour now means "the main thing here".
- **Activity colours belong to the person's activities.** `--activity-1` to
  `--activity-10` are the default palette (indigo first). An activity colour is a
  3px spine beside neutral text: it is never the ink of a label. A colour that
  becomes a background gets a computed contrast-safe ink.

### Secondary

- **Brand violet** (`--brand`, `oklch(0.52 0.185 284)`) is the marked primary action
  (`[data-action-primary]`, hover one step darker, disabled mixed toward the muted
  fill) and the selected period tab (`--brand-soft` ground). The focus ring is a
  separate token, `--ring`, at the same hue. Violet is never a surface colour.

### Status

- **One green for everything that went right** (`--positive`): a running
  timer and a settled invoice. Its text partner is `--positive-ink`.
- **Amber marks money that is waiting**, not lost (`--warning`, `--pending`).
  Red stays with destructive actions only.
- **Status is text plus tint.** Document statuses (draft, sent, paid) are
  badges with their name written out; colour repeats the word, never replaces it.

### Named rules

**The Ledger Paper Rule.** The page is a warm sheet, never pure white. The
warmth is a hue of 85 at low chroma, so the activity colours stay the only
chroma on a screen.

**The Charts Literal Rule.** A canvas cannot read `var()`, so the graph resolves
each activity token to a literal colour when it paints
(`web/src/graph/timeline-chart.ts`) and repaints on a theme change.

## Typography

Two faces, both self-hosted from `/static/fonts`, and no third:

- **Inter** for everything read: headings, labels, body, controls. Body text is
  16px with a line height of 1.55 (`#paratrack-react-root` in `ui.css`), and a
  dense row is 14px.
- **JetBrains Mono** for every figure a person compares down a column: durations,
  money, times, counts. Always `tabular-nums`, and never for prose.
- **Fraunces is not used in the app.** The app wordmark is Inter 750 at
  `-0.045em` (`type-wordmark`, and the phone shell's brand). The public site is
  the only place Fraunces appears (see Public site).

### The scale is roles, not sizes

A heading names what it is; the step comes from the class, so a page cannot
quietly invent a fifth size. The classes live in `ui.css` and are the whole
scale:

| Role | Class | Size / weight | Where |
|---|---|---|---|
| Page | `type-page` | 24 / 600, tracking −0.01em | the single `h1` of a screen, on every screen |
| Section | `type-section` | 16 / 600 | a page-level section, a dialog title |
| Subsection | `type-subsection` | 14 / 600 | a card title, a block inside a card |
| Label | `type-label` | 12 / 600, `0.04em`, upper | a group label over a cluster: sidebar МЕНЮ, kanban columns, search groups, card sub-labels. Never a title, and it is a `<p>`, not a heading |
| Wordmark | `type-wordmark` | 17 / 750, tracking −0.045em | the name of the product |

Body and meta stay on the utilities, because they are sizes and not roles:
`text-base` 16 for reading and phone fields, `text-sm` 14 for rows and controls,
`text-xs` 12 for meta and timestamps. **A figure has three steps**: 14 in a row,
16 in a card, 24 for the one number a screen is about. There is no 11px, no
18px and no 30px in the app.

- Input text is 16px on a phone. iOS zooms a page when a field under 16px takes
  focus and does not always zoom back, so a field inside a smaller step says
  `{ fontSize: 16 }` through the `style` prop.
- Headings: one `h1` per page, naming the page. Cards open with a title, not a
  heading level jump. A label is not a heading, so a cluster of card sub-labels
  does not put four `h2`s in a screen reader's outline.
- Weights: 600 for every heading, label and document total; 500 for controls;
  400 for body. Nothing else.
- Measure: body text holds 65–75ch by container width.

Measured before this scale existed: one screen carried `h2` at 12, 14, 16 and
18px with four weights, the wordmark was set three ways (18 tight on auth, 16
semibold in the sidebar, 1.1rem in the shell), and two arbitrary sizes (11px and
`.7rem`) sat outside any token. `e2e/identity_audit.py` now reports each role by
its class, so a role that takes two sizes shows up as a split.

### Named rules

**The Figures Rule.** Every figure that a person compares down a column is
JetBrains Mono with `tabular-nums`.

## Layout

- Content sits in one column (`max-w-6xl`). Grids appear only where items are
  peers.
- **Desktop (1024px and up):** a shadcn `sidebar-01` sidebar. Groups: Меню,
  Анализ, Деньги, Команда, Данные, Настройки. A group of one item has no
  heading. «Команда» and «Данные» fold on a screen shorter than 1000px unless the
  person is inside them; on taller screens each group's last choice is remembered
  in the browser. Below 1000px the rows are 28px and the group headings 24px, so
  every heading stays above the footer and the «Ещё» hint does not cover one.
- **Phone (below 1024px):** a Material 3 navigation bar, 80dp tall, with a
  64x32dp active indicator and 12px labels. A fixed bottom bar with four destinations
  (Обзор, Табель, Статистика, По часам) and «Ещё», which opens a sheet with the
  rest and the account. The bar's settings group appears once, in the sheet.
  On the timesheet, statistics and the graph a floating timer button opens the
  timer with the caret in the field.
- **Running timers on the dashboard:** a list of live lines, one per activity,
  each with its own pause and stop. On a phone the line's actions sit under its
  meta line, flush left; on a wide screen they sit at the right of the line.
  Several activities can run at once; «Только эта» pauses the others. While any
  timer is open the start form collapses to `Новый таймер` and `Быстрый старт`.
  Two or more open timers show the sum of their tracked durations beside the
  unique time without overlaps, in the same mono figures as the rows.
- **Running timer on a phone:** a bar above the tab bar on every page but the
  dashboard, with the running timer and its pause and stop controls. Its
  controls are 48dp.
- Scrollable strips (settings tabs) fade at their right edge on a phone to show
  there is more to scroll.
- **The public doors** (sign in, register, password reset, the one-time code)
  put one card in the middle of the screen on both axes. Their column is the
  viewport and its gutters are even, which is the exception: a page inside a
  session keeps a deeper bottom padding for the footer and the phone bar, and
  that allowance would push a short form off the eye line.
- Body keeps clear of the notch and the home indicator in an installed app.

## The kit and its named exceptions

`web/src/components/ui/` is the kit: nineteen primitives (button, card, input,
label, select, checkbox, textarea, table, badge, progress, separator, sheet,
sidebar, dropdown menu, tooltip, breadcrumb, disclosure, skeleton, field). A
screen composes them; it does not redraw them.

Measured, not asserted: `Button` appears in 66 of 82 page files, `Card` in 50,
`Label` in 46, `Input` in 44, `Select` in 25.

Five things are drawn outside the kit on purpose, and each one is a category
rather than a slip:

- **The phone shell** (`components/mobile-nav.tsx`, the top bar in
  `shell/app-shell.tsx`): a bottom bar, its rows and the «Ещё» sheet are the
  Material 3 navigation itself, sized in `ui.css`, not buttons in a page.
- **Calendar day cells** (`components/date-field.tsx`, the month grid): a cell
  is a number in a 7-column grid, and its hit area is the cell.
- **Disclosure rows**: a full-width row that expands a record (a deal, a task, a
  client) is drawn by the screen, because it is a row of a list.
- **Inline text buttons**: an underlined «Добавить» inside a sentence is a link
  with a button, and takes the link's 48px hit area on a phone.
- **Native `<select>` in dense cells and filters** (11 uses, 6 files): the
  browser's own dropdown, styled in `ui.css` so its corner and height match the
  kit's field. A portalled listbox inside a table cell costs more than it gives.

Two families that used to be split are now one each, and both are closed to a
single source:

- **Tables.** Every table in the app is the `Table` primitive: 25 of them, in 16
  screens. It carries two densities. `density="default"` is the ledger: a 48px
  header, 40px cells, a hovered row. `density="dense"` is the record listing
  inside a card: `border-collapse`, a 32px header and cells in muted type, and
  no row hover, because a row there is not a choice. A dense table is the same
  object as a default one, drawn smaller; a screen that needs a table passes
  `density`, it does not write `<table>`. A grid with editing controls or a
  multiline week row keeps its own height and is not a third table density.
- **Disclosures.** Every expanding block is `Disclosure`, built on the native
  `<details>`/`<summary>`: a dated primitive is focusable, toggles from the
  keyboard, finds itself with the browser's own search and prints open. The
  component owns the 12px panel corner, the pointer cursor, the focus ring, the
  hidden marker and the chevron a screen puts in the trigger, and it syncs the
  `open` prop both ways, so a form error inside it can open it
  (`disclosure:open`). It replaced both the radix `Collapsible` and the 10
  hand-written `<details>` in 6 screens: 18 disclosures in 10 screens now. One
  interaction it does not cover: a
  record that expands in place (a deal, a task, a lead, a project, a calendar
  event). That is still a row with a button and `aria-expanded`, and it is the
  **Disclosure rows** exception above.

## Elevation & Depth

Depth is flat at rest. A card is a sheet separated from the paper by a 1px ring,
not a shadow. Shadows appear only on layers that float above the page:

- **Floating date calendar and toasts** (`shadow-md`, Tailwind v4 default):
  `0 4px 6px -1px rgb(0 0 0 / 0.1), 0 2px 4px -2px rgb(0 0 0 / 0.1)`.
- **Confirmation dialog** (`shadow-lg`): `0 10px 15px -3px rgb(0 0 0 / 0.1),
  0 4px 6px -4px rgb(0 0 0 / 0.1)`, above a 50% black scrim.
- **Phone timer button** (`.mobile-nav-fab`): `0 6px 16px rgb(0 0 0 / .18)`.

Modal layers dim the page: the confirmation dialog at 50% black, the phone's
bottom sheet at 10% black with a light backdrop blur where the browser supports it.

### Named rules

**The Resting Flat Rule.** Cards and rows are flat at rest. A shadow appears only
as a response to a layer that floats above the page.

## Shapes

- **Radius base** is `0.625rem` (10px), the `--radius` token, and one scale
  derives from it: `xs` 4px, `sm` 6px, `md` 8px, `lg` 10px, `xl` 12px, `full`
  (Tailwind's `rounded-full`, written once in `--radius-full` as
  `calc(infinity * 1px)` so the browser reports one value).
- **A pressable control is a panel.** Buttons, tabs, chips, the settings
  sub-navigation and the phone's segmented strip take `xl` (12px), the same
  corner as the field beside them. The two heights are 40px and 32px. Only an
  icon-only button keeps the circle, because it is square and carries no text
  to line up with anything.
- **A panel is `xl` (12px).** A card, a section drawn with a border, a
  disclosure, an alert or a notice standing on the page, a popover sheet, a
  dropdown menu, a text field or a select trigger: one corner for every
  bordered box, because a person reads a box as one object whatever drew it.
  A selectable card (`data-card`) is a panel a person can press and keeps the
  panel corner.
- **An inner box is `md` (8px).** A menu row, a badge, a tag, a row inside a
  card. **A status pill is `sm` (6px)**, the corner that stops a 22px label
  reading as a stadium. **A checkbox is `xs` (4px)**, and a dot is `50%`.
- **A table cell is square**, and fills the row it sits in.
- **Fields** carry a 1px border at 3:1 contrast against the card, 40px tall
  with a mouse and 56px on a touch screen; the corner is the panel's on both.
- **Clipping:** the card paints with `overflow-hidden`, so the popover rendered
  inside it is portalled out (see Components).
- **On the phone (below 1024px)** the Material 3 shapes apply where they do not
  fight the rule above: cards 12dp with no ring (a tonal surface), the dialog
  and the bottom sheet 28dp, the timer button 16dp, the snackbar 4dp, fields
  56dp tall. Buttons, tabs and chips keep the 12dp panel corner.

Measured, not asserted: `e2e/identity_audit.py` walks every role in the app and
reports the ones drawn with more than one shape, and `e2e/button_audit.py`
counts the distinct button geometries. Before this section matched the code,
the payouts screen alone carried cards at 12, sections at 10 and a notice at 12
while a field was 12 and a chip 8; the button role carried three radii.

## Components

**Material 3 on the phone.** The phone shell follows Material 3 at the baseline
sizes: the navigation bar (80dp), the top app bar (64dp), the emphasized
easing for every transition, 12dp buttons (40dp), 12dp segmented tabs, the
bottom sheet and the dialog at a 28dp corner, text fields 56dp tall at a 4dp corner
(compact table cells keep their size), assist and filter chips 32dp at a 12dp corner,
and the timer button a 56dp FAB at a 16dp corner.
On the phone the colour roles and the type scale are Material 3 too. Primary is
the brand violet on every screen (see Colors), cards are
tonal surfaces (`--card` as a surface container, no ring), and the type roles are
the M3 baseline sizes in Inter: headline small 24/32, title medium 16/24 medium,
label large 14/20 medium, label medium 12/16 medium. The desktop keeps the neutral
ledger. The activity colours are not M3 roles; they stay as the person's marks.

**Phone type and spacing (24 screens).** Every text element on the phone is on the
M3 baseline scale: headline small 24/32 (page titles, regular weight), title medium
16/24 and title small 14/20 (card and section titles, medium), body large 16/24 and
body medium 14/20, label large 14/20 and label medium 12/16 (medium), and the
figure at 18px became title large 22/28 regular. There is no 600 or 700 on the
phone: emphasis is medium. Spacing sits on the 4dp grid; the 6px and 10px steps
move to 8px and 12px. Centring margins (`mx-auto`) are not spacing choices and
are not on the grid.

**Full phone audit (24 screens, light and dark).** Every element with a size
in the spec was measured against the Material Web 2.5.0 values: buttons 40dp
with paratrack's 12dp corner, inputs 56dp, dropdown triggers 56dp, cards 12dp, chips 32dp, checkboxes
18dp, FAB 56dp at 16dp, primary tabs 48dp, segmented buttons 40dp, menu items
48dp, one-line list items 56dp, two-line 72dp, top app bar 64dp, navigation
bar 80dp. Zero deviations remain. Three exceptions are kept on purpose:
the timesheet's extended FAB keeps its 56dp height (it is an FAB, not a button),
the graph legend chips are two-line (name and total) and M3 has no two-line
chip, and choice cards on the sections page are cards, not buttons. Paratrack
keeps its 12px panel corner on pressable controls instead of M3's 8dp chip.

**Outside Material 3 by decision.** Status badges (`Badge`: draft, sent, paid),
disclosure blocks (`Disclosure`: the optional fields and saved snapshots) and
skeletons (`Skeleton`: the loading placeholders) are paratrack's own components.
Material 3 has no matching spec for a status label, a disclosure in this form,
or a skeleton (M3 has a progress indicator for loading), so they follow this
DESIGN.md and are not measured against M3.

**List items on the phone.** A one-line list item is 56dp (`data-list-item="1"`:
notification topics), a two-line item is 72dp (`data-list-item="2"`: the project
row). Tables and cards that carry forms or buttons are not list items.

For each component: the character line first, then shape, colour and states.

### Buttons
- **Shape:** the 12px panel corner at every size and on both devices;
  icon-only buttons are circles. `default` 40px tall, `sm` 32px, `icon` 40px
  square, `icon-sm` 32px square. One variant per cluster; do not mix sizes in a row.
- **Touch floor:** 48px is the hit area, drawn 4px outside the visible shape in
  `::after` (8px for the small sizes), so the shape keeps its own height
  (`test_mobile_navigation.py` measures the area, not only the box).
- **Primary:** brand violet `oklch(0.52 0.185 284)` with `oklch(0.99 0 0)` text
  (dark theme: pale violet with a deep violet ink).
- **Outline:** card ground with a hairline border on the paper.
- **Ghost:** no ground at rest, the muted fill on hover. Row actions use ghost:
  «Только эта», «Пауза», «Стоп». Stop takes the destructive ink.
- **Touch targets:** 48dp on a phone for every control that is pressed
  (`test_mobile_navigation.py` measures the running-timer controls and the
  shell's touch floor). Text links inside a phone screen get their 48dp hit
  area from `::after` too, without moving the text.

### Inputs and fields
- **Style:** transparent ground, 1px `--input` border at 3:1 against the card
  and the muted row, the panel's 12px radius, 40px tall and 56px on a touch
  screen. A dense table cell keeps 32px. Dropdown triggers, menus and the
  textarea take the same corner.
- **Text size:** 16px on a phone (iOS zoom), 14px from `md` up.
- **Focus:** the `--ring` colour with a 3px ring at 50% opacity.
- **Date and time fields** use `DateField` / `DateTimeField`
  (`web/src/components/date-field.tsx`). They read the document language, accept
  the screen's own order and ISO, and submit nothing for a value they cannot
  read. The calendar portals to the React root and opens upwards when there is
  no room below. Native `<input type="date">` is not used.

### Cards
- **Shape:** 12px radius, 1px ring, `--card` ground on the warm paper. A section
  drawn with a border instead of the `Card` component takes the same corner.
- **Title and body** align together. An empty state inside a card follows the
  card's title, not a centred block.
- **Tables** become labelled cards on a phone; cells that carry a time or a sum
  keep one line.

### Running timer row
- **Shape:** one row per live activity, separated by a hairline.
- **Spine:** a 3px by 20px pill in the activity colour, at the start of the name.
- **Clock:** JetBrains Mono, tabular, secondary ink.
- **Actions:** «Только эта», «Пауза» (or «Продолжить» when paused), «Стоп».

### Disclosures and destructive actions
- **Disclosures** (optional fields, saved snapshots) show a chevron so they read
  as buttons, not labels.
- **Forms with a destructive action** ask first through the confirmation dialog
  (`data-confirm` forms and `requestConfirmation`). Deleting is not undone by a
  second click.

### Navigation
- **Desktop:** shadcn sidebar, text labels, the active item on a muted fill.
- **Phone:** a fixed bottom bar with four labelled destinations and «Ещё»; the
  active destination carries a pill behind its icon.

### Feedback
- **Success:** a toast at the bottom of the screen, short, the same words the
  server names (`X-Toast`). It leaves on its own after about four seconds.
- **Undo:** stopping a timer puts the way back in the same strip, not a toast.
- **Errors:** the message under the control that failed, in the text the server
  names. JSON errors show their message, not their markup.
- **Offline:** a banner says what is saved and what waits. Actions taken with no
  connection are queued and sent in order when it returns, with their original
  click time; a refused action waits for a retry or a removal.
- **Empty states** explain the next step in one line and offer that step. A
  page-level empty state stays centred; a card's empty state follows the card's
  title alignment.
- **Loading:** the shell shows its skeleton before the page data arrives.

### Motion
- One easing token, `--m3-easing-emphasized` (`cubic-bezier(0.2, 0, 0, 1)`), is
  used by every transition and entrance.
- Three durations: `--motion-quick` 150ms for small state changes,
  `--motion-base` 250ms for panels, `--motion-thorough` 400ms for containers.
  Skeletons breathe on `--motion-loop` (1.6s).
- `prefers-reduced-motion` removes movement and duration but keeps the state
  change and the hierarchy.

## Do's and Don'ts

### Do
- **Do** keep depth flat: tone and 1px rings at rest; a shadow only on a floating layer.
- **Do** render every comparable figure in JetBrains Mono with `tabular-nums`.
- **Do** put one `h1` on each page and one primary action per form.
- **Do** let names truncate: `min-width: 0` on the container and `truncate` on the name.
- **Do** theme browser surfaces: selection, caret and scrollbar follow the palette.
- **Do** name what a control does and what will happen; cut any sentence the screen already says.

### Don't
- **Don't** use Fraunces, gradient text, glass effects or decorative blur in the app.
- **Don't** paint user-authored colours as text ink.
- **Don't** rely on hover for anything a touch user must reach.
- **Don't** wrap the header onto a second row: truncate the workspace name instead.
- **Don't** add a page without a reason to exist; a feature that is not reachable from a menu is not finished.
- **Don't** drop `prefers-reduced-motion`.

## Email

Letters (invoice to a client, password reset, team invite) share one
layout, `templates/email.html`, previewed at `/settings/email-preview`
(`?kind=invoice|reset|invite`, `&text=1` for the plain part).

- **Built for mail clients, not browsers:** tables and inline styles only,
  560 px sheet on `#f3f4f6`, white card with a 1 px `#e5e7eb` hairline,
  12 px radius. `color-scheme: light` so dark-mode clients don't invert it.
- **Type:** web fonts don't load reliably in mail, so body text uses the
  system stack `-apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto,
  Inter, Arial, sans-serif` (Inter where installed); figures use the
  system mono stack; the wordmark is Georgia, the closest safe serif to
  the app's display face.
- **One dark button** (`#1a1d23`, white 15 px/600) with the raw link under
  it; the amount on an invoice sits under the 2 px total rule, like the
  ledger. Every letter also ships an identical plain-text part.

## Public site

The GitHub Pages site (`site/`) keeps the honest-ledger world. The docs use
`site/assets/site.css`; the landing uses `site/assets/landing.css` and is composed
as a working ledger rather than a feature catalogue. Every product rule above
holds; these are the things only the public site needs.

- **Job ticket:** warm ivory stock (`#f4f1e8`), white sheets, ink text, hairline
  rules, a violet action and green only for a settled state. Perforations and
  carbon-copy strips divide work from document; they are functional, not
  decoration. The page is flat, without glass, gradient text or resting shadows.
  In dark, the ground is `#15171c`, sheets are `#1d2027`, and the rules are
  `#353941` / `#4b505a`; the closing panel keeps the deeper `#4f46e5` violet.
- **First viewport:** a two-column hero puts the offer and primary action on the
  left, with live timers, their sum/union/overlap and the invoice they produce on
  the right. A four-step strip beneath names Время → Неделя → Документ → Деньги.
  On phone the copy and action precede the ledger. The primary action is a review
  of the visitor's current month; registration stays secondary.
- **Marketing headings:** Inter 650–700 with tighter tracking than the app's
  headline. Landing `h1` is `clamp(2.8rem, 5.1vw, 5.1rem)`, lh 1.04,
  −0.045em, one per page. Section `h2` is `clamp(2rem, 3.4vw, 3.15rem)`.
  Docs keep their own reading scale in `site.css`. Fraunces is the site's
  wordmark face only.
- **Live-fed figures:** JetBrains Mono with tabular numerals, bold ink, never
  indigo. Indigo stays for the primary action, focus, selection and approval.
- **Empty cells:** an empty table cell, or a "not included" cell, gets the
  stroked minus icon in `--ink-3` with `aria-label="нет"`. Never a bare dash or
  a blank cell.
- **Truth:** the landing labels demo data and never promises a live card charge,
  a completed 1C import or an EDO operator signature. The exchange package is
  described as prepared for import, with external gates named explicitly.
