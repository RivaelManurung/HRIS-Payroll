# Design System: Sistem Payroll & HRIS Indonesia (Spasial-Clean Style)
**Project:** Sistem Payroll Internal & Employee Self-Service Portal  
**Design Language:** Minimalist Modern Enterprise (Spasial Clean Aesthetic)  
**UI Engine:** shadcn/ui + Tailwind CSS + Radix UI + Lucide Icons  
**Typography:** Inter (Sans-serif) + Tabular Nums for Financials  

---

## 1. Visual Theme & Atmosphere

### 1.1 Aesthetic Philosophy
The interface embodies a **"Boutique Enterprise"** character: combining the precision, security, and authority of Indonesian regulatory compliance (UU HPP, PMK 168/2023, BPJS) with the airy, high-contrast, and frictionless ergonomics of top-tier modern productivity tools (Linear, Notion, Spasial).

- **Contrast-Driven Hierarchy**: Deep Slate-Navy (`#0d1527` / `#0f172a`) anchor surfaces juxtaposed with crisp pure white card modules (`#ffffff`) over an ultra-soft cool-slate background (`#f8fafc`).
- **Signature "Spasial" Sidebar**: An intentional, dark-mode navigation rail framed with generous internal padding, uppercase tracked category headers, and a stark, high-contrast **solid white active pill** with dark typography that instantly grounds the user's location.
- **Micro-Density & Rhythm**: Generous outer whitespace (p-6 to p-8) balanced by compact, information-dense components (text-xs metadata, tabular-nums alignment, multi-line table cells).
- **Subtle Organic Elevations**: Border strokes dominate depth (`border-slate-200/80`); shadows are whisper-soft (`shadow-xs` / `shadow-sm`) to maintain an uncluttered, distraction-free environment.

---

## 2. Color Palette & Roles

| Semantic Role | Name | Hex Code | HSL (shadcn/ui) | Purpose / Application |
|---|---|---|---|---|
| **Primary Navy Anchor** | *Midnight Slate* | `#0d1527` | `222 47% 10%` | Sidebar background, primary stat card hero, executive emphasis |
| **Sidebar Card Surface**| *Deep Ink Navy* | `#111c30` | `222 47% 13%` | Inner containers, active dark highlights, user badge background |
| **Canvas Background** | *Whisper Slate* | `#f8fafc` | `210 40% 98%` | Global application workspace background |
| **Card Surface** | *Pure White* | `#ffffff` | `0 0% 100%` | Content cards, data tables, modal dialogs, active navigation pill |
| **Card Border** | *Subtle Slate* | `#e2e8f0` | `214 32% 91%` | Hairline dividers, card outlines, form borders |
| **Brand Primary** | *Indigo Royal* | `#4f46e5` | `243 75% 59%` | Primary buttons, active links, focused states, interactive badges |
| **Accent Gold** | *Warm Amber* | `#f59e0b` | `38 92% 50%` | User profile avatar initial, active tab underline, pending alerts |
| **Alert Notification** | *Crimson Coral* | `#ef4444` | `0 84% 60%` | Notification badges (e.g., "Meja Saya [1]"), rejection tags |
| **Success Status** | *Emerald Mint* | `#10b981` | `160 84% 39%` | Disetujui/Terjadwal tags, locked payroll status, positive nets |
| **Foreground Main** | *Charcoal Black* | `#0f172a` | `222 47% 11%` | Main page titles, primary metrics, active text |
| **Foreground Muted** | *Cool Gray* | `#64748b` | `215 16% 47%` | Field descriptions, subtitles, inactive table headers |

---

## 3. Typography Rules

### 3.1 Typeface Family
- **Primary Typeface**: `Inter` via `next/font/google` (`subsets: ["latin"]`, `variable: "--font-inter"`).
- **Numerical Financials**: `Inter` with OpenType `tabular-nums` feature enabled (`font-variant-numeric: tabular-nums`) for currency (Rupiah), percentages, tax brackets, and calculation metrics.
- **Rule**: Absolutely **no monospace (`font-mono`)** fonts across standard UI elements. Numbers align cleanly using standard Inter `tabular-nums`.

### 3.2 Type Scale & Hierarchy
- **Page Titles**: `text-2xl font-bold tracking-tight text-slate-900`
- **Page Subtitles**: `text-xs font-normal text-slate-500 mt-1`
- **Category Labels**: `text-[10px] font-bold uppercase tracking-wider text-slate-400`
- **Hero Metrics (Large Numbers)**: `text-3xl font-extrabold tracking-tight tabular-nums`
- **Card Titles**: `text-xs font-medium text-slate-500`
- **Table Headers**: `text-[11px] font-semibold uppercase tracking-wider text-slate-400`
- **Table Cell Primary**: `text-sm font-semibold text-slate-900`
- **Table Cell Secondary / Metadata**: `text-xs text-slate-500`
- **Badges / Chips**: `text-[11px] font-medium px-2 py-0.5 rounded-full`

---

## 4. Component Stylings (shadcn/ui Implementation)

### 4.1 The Spasial Dark Navy Sidebar
- **Container**: `w-64 bg-[#0d1527] text-slate-200 flex flex-col shrink-0 min-h-screen p-4 border-r border-slate-800/40`
- **Brand Header**:
  - Logo: stylized vector badge `size-9 rounded-xl bg-white/10 flex items-center justify-center text-white backdrop-blur-sm`
  - Title: `text-sm font-bold text-white tracking-wide`
  - Subtitle: `text-[11px] text-slate-400 font-medium`
- **Section Headers**:
  - `px-3 pt-5 pb-2 text-[10px] font-bold uppercase tracking-wider text-slate-400/90`
- **Navigation Links**:
  - **Inactive**: `flex items-center gap-3 px-3 py-2.5 rounded-xl text-xs font-medium text-slate-300 hover:text-white hover:bg-white/5 transition-all`
  - **Active State (Spasial Signature)**: `flex items-center gap-3 px-3 py-2.5 rounded-xl text-xs font-semibold bg-white text-slate-900 shadow-sm transition-all`
- **Notification Badges**:
  - `size-4.5 rounded-full bg-red-500 text-white text-[10px] font-bold flex items-center justify-center ml-auto`
- **User Profile Pill**:
  - Avatar: `size-8 rounded-full bg-amber-500 text-slate-950 font-bold flex items-center justify-center text-xs shrink-0`
  - User details: Name in `text-xs font-semibold text-white`, role in `text-[11px] text-slate-400`

```tsx
// Example Sidebar Nav Item in shadcn/ui style
<Link
  href="/admin/payroll"
  className={cn(
    "flex items-center gap-3 px-3 py-2.5 rounded-xl text-xs transition-all",
    isActive
      ? "bg-white text-slate-900 font-semibold shadow-sm"
      : "text-slate-300 hover:text-white hover:bg-white/5 font-medium"
  )}
>
  <Calculator className={cn("size-4", isActive ? "text-slate-900" : "text-slate-400")} />
  <span>Proses Payroll</span>
  {badgeCount && (
    <span className="ml-auto size-4.5 rounded-full bg-red-500 text-white text-[10px] font-bold flex items-center justify-center">
      {badgeCount}
    </span>
  )}
</Link>
```

---

### 4.2 Horizontal Tab Bar
- Flat horizontal tabs with minimalist amber/orange active underline indicator:
- **Inactive Tab**: `px-4 py-2.5 text-xs font-medium text-slate-500 hover:text-slate-900 transition-colors`
- **Active Tab**: `px-4 py-2.5 text-xs font-semibold text-slate-900 border-b-2 border-amber-500`
- **Tab Counter Badge**: `ml-1.5 px-1.5 py-0.2 bg-amber-50 text-amber-700 rounded-full text-[10px] font-bold border border-amber-200/50`

---

### 4.3 High-Contrast Stat Cards (Spasial Hero & Clean Cards)
- **Primary Accent Hero Card** (Dark Midnight Slate):
  - Class: `bg-[#0d1527] text-white rounded-2xl p-5 shadow-sm border border-slate-800/30 flex flex-col justify-between`
  - Title: `text-xs font-medium text-slate-300`
  - Value: `text-3xl font-extrabold text-white tracking-tight tabular-nums mt-2`
  - Subtitle: `text-xs text-slate-400 mt-2`
- **Secondary Stat Cards** (Crisp White):
  - Class: `bg-white rounded-2xl p-5 border border-slate-200/80 shadow-xs flex flex-col justify-between`
  - Title: `text-xs font-medium text-slate-500`
  - Value: `text-3xl font-extrabold text-slate-900 tracking-tight tabular-nums mt-2`
  - Subtitle: `text-xs text-slate-400 mt-2`

```tsx
<div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
  {/* Primary Hero Card */}
  <div className="bg-[#0d1527] text-white rounded-2xl p-5 shadow-sm border border-slate-800/40">
    <p className="text-xs font-medium text-slate-300">Total Karyawan</p>
    <p className="text-3xl font-extrabold text-white tracking-tight tabular-nums mt-2">13</p>
    <p className="text-xs text-slate-400 mt-2">semua status aktif</p>
  </div>

  {/* Secondary White Card */}
  <div className="bg-white rounded-2xl p-5 border border-slate-200/80 shadow-xs">
    <p className="text-xs font-medium text-slate-500">Menunggu Persetujuan</p>
    <p className="text-3xl font-extrabold text-slate-900 tracking-tight tabular-nums mt-2">1</p>
    <p className="text-xs text-slate-400 mt-2">Draf · Review · Final</p>
  </div>
</div>
```

---

### 4.4 Action Pill Buttons
- Outline external link buttons modeled directly from `[↗ Buka Database di Sheet]`:
- Class: `inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-slate-200 bg-white text-xs font-medium text-slate-700 hover:bg-slate-50 hover:text-slate-900 transition-colors shadow-xs`
- Icon: `<ArrowUpRight className="size-3.5 text-slate-400" />`

---

### 4.5 Task / Approval Data Table
- **Card Wrapper**: `bg-white rounded-2xl border border-slate-200/80 shadow-xs overflow-hidden`
- **Section Header**:
  - Title: `text-sm font-bold text-slate-900 flex items-center gap-2`
  - Badge counter: `px-2 py-0.5 rounded-full bg-indigo-50 text-indigo-700 text-xs font-bold border border-indigo-100`
- **Table Structure**:
  - Header: `bg-slate-50/50 border-b border-slate-100`
  - Th: `text-[11px] font-semibold uppercase tracking-wider text-slate-400 py-3 px-4`
  - Td: `py-3.5 px-4 text-xs border-b border-slate-100/80 hover:bg-slate-50/50 transition-colors`
  - Cell Multi-line pattern:
    - Top line: `font-semibold text-slate-900 text-xs`
    - Sub line: `text-[11px] text-slate-500 mt-0.5`

---

## 5. Layout Principles & Spacing

1. **Root Canvas Structure**:
   ```
   ┌─────────────────────────────────────────────────────────────┐
   │ [Sidebar: #0d1527] │ [Main Canvas: #f8fafc]                 │
   │ - Brand Header     │  - Topbar Header (Breadcrumbs + Actions)│
   │ - KERJA SAYA       │  - Page Title + Subtitle               │
   │ - PROGRAM          │  - Horizontal Tab Underline Bar         │
   │ - SISTEM           │  - Informational Banner                 │
   │                    │  - Stat Cards Grid (Hero Navy + White) │
   │                    │  - Action Links ([↗ Ekspor Bank])      │
   │ - User Profile     │  - Data Table Card (Task / Approvals)   │
   └─────────────────────────────────────────────────────────────┘
   ```
2. **Spacing Grid**:
   - Page container: `max-w-7xl mx-auto space-y-6 p-8`
   - Content gap: `gap-4` for stat cards, `gap-6` between sections
   - Inner card padding: `p-5` for stat metrics, `p-6` for tables and forms
3. **Corner Radius Scale**:
   - Outer Cards: `rounded-2xl` (`1rem` / 16px)
   - Navigation Items & Buttons: `rounded-xl` (`0.75rem` / 12px)
   - Badges & Pills: `rounded-full` (`9999px`)
   - Inputs & Table Wrappers: `rounded-xl` (`0.75rem` / 12px)

---

## 6. Token Mapping for `globals.css` (shadcn/ui compatible)

```css
:root {
  --background: 210 40% 98%;      /* #f8fafc */
  --foreground: 222 47% 11%;      /* #0f172a */

  --card: 0 0% 100%;              /* #ffffff */
  --card-foreground: 222 47% 11%;

  --sidebar: 222 47% 10%;         /* #0d1527 (Midnight Slate) */
  --sidebar-foreground: 210 40% 98%;
  --sidebar-accent: 0 0% 100%;    /* #ffffff (Active pill) */
  --sidebar-accent-foreground: 222 47% 11%;

  --primary: 243 75% 59%;         /* #4f46e5 (Indigo Royal) */
  --primary-foreground: 210 40% 98%;

  --border: 214 32% 91%;          /* #e2e8f0 */
  --radius: 0.75rem;              /* 12px default */
}
```
