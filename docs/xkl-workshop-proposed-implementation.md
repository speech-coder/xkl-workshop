
## Xkl Workshop — Project Specification & Scaffold

> **Historical proposal.** Where it names Tauri as the desktop shell, W51 in [`decisions.md`](decisions.md) replaced that with Wails v3 on 2026-11-11.


#### Table of Contents

    Overview
    Architecture
    Tech Stack
    Design Philosophy
    Project Structure
    Quick Start (Bun)
    Frontend: SvelteKit SPA (Static Mode)
    Backend: Go Orchestrator
    xkl C++ Microservice (Drogon)
    Text Tier Annotation Web Service or Go Module 
    Infrastructure
    Data Flow
    Design Notes

#### Overview

Acoustic voice analysis and annotation tool. SvelteKit SPA frontend (compiled to static assets, embedded in a Go binary). Go orchestrator serves the SPA and proxies API requests to a C++ Drogon microservice (xkl-ws/Klatt). Audio files stored in Garage S3 or on the local filesystem, accessed via URLs. Metadata in Sqlite.  

The whole app needs to be deployed into two modes:

  - web app hosted on my own domain officinavoce.it via HTTPS and a Caddy reverse proxy.
  - local, on a user's machine, as a single executable via Tauri and a sidecar Go binary. User machines can be Linux, macOS, or Windows.
  - Svelte UI container and componentsshould be designed as reusable, that are easy to test, and can be embedded in the future in a Marimo Python notebook via anywidgets.
  
Architecture
┌─────────────────────────────────────────────────────┐
│                    Production                        │
│                                                      │
│  ┌─────────────────────────────────────────────────┐ │
│  │              Go Binary (single executable)       │ │
│  │                                                 │ │
│  │  ┌──────────┐    ┌───────────────────────────┐  │ │
│  │  │ Go HTTP  │    │  Embedded Static Assets    │  │ │
│  │  │ Server   │───►│  (SvelteKit SPA build)     │  │ │
│  │  │ :8080    │    │  index.html + JS + CSS    │  │ │
│  │  │          │    └───────────────────────────┘  │ │
│  │  │  Routes: │                                   │ │
│  │  │  /  → SPA │    ┌───────────────────────────┐  │ │
│  │  │  /api/* → │───►│  xkl C++ (xkl-ws)          │  │ │
│  │  │    handler│    │  localhost:8001            │  │ │
│  │  └──────────┘    │  /api/formants              │  │ │
│  │                  │  /api/spectrogram           │  │ │
│  │                  │  /api/spectral-slice...     │  │ │
│  │                  └───────────────────────────┘  │ │
│  │                                                 │ │
│  │  ┌──────────────────────────────────────────┐  │ │
│  │  │  Garage S3 Client / local filesystem     │  │ │
│  │  │  - Signed URLs for audio files            │  │ │
│  │  │  - Upload recordings                      │  │ │
│  │  └──────────────────────────────────────────┘  │ │
│  └─────────────────────────────────────────────────┘ │
│                        │                             │
│                        ▼                             │
│                  If web app: Caddy :443                          │
│                  (SSL + reverse proxy)               │
└─────────────────────────────────────────────────────┘
Tech Stack

Layer	Technology

Frontend	

SvelteKit 2 (SPA mode, no SSR), Svelte 5 (runes)
UI Components, style and themes:	shadcn-svelte shadcn-svelte style
Audio Engine	wavesurfer.js v7 + Regions/Timeline/Cursor plugins
Chart components (spectal slices, waveform, enery, pitch) Vega-Lite
Vega-Lite is a high-level grammar of interactive graphics. It provides a concise, declarative JSON syntax
Icons	lucide-svelte
Two typefaces: Lilex for code and annotations (timestamps, frequencies, labels) and IBM plex sans for the Ui
Package Manager	Bun

Backend	

Go (single binary, embeds SPA)
concierge component for authentication, session management, user profile management (Sqlite)
passwordless authentication via email magic link and supertokens (session management)
Web service routing and delegating (dsp, S3, filesystem, annotation)

speech analysis microsservices 

xkl-ws C++ / Drogon (xkl/Klatt analysis)

We should be able to register and deploy dsp microservices and register them automatically at runtime via Yaml. Initially, we will register the xkl-ws microservices via Yaml configuration. We provide simple Yaml based configuration and registration for each microservice. For example, adding a microservice that perform pitch and prosody analysis, or ceate automatic annotation of speech signal into text tiers. 

Object Storage	

All waveforms and analysis are stored in the object storage.
S3-compatible client (storing to officinavoce.it) or file system.

Database	

Sqlite for user profiles and session management, corpus annotation rules and metadata. 

UI Design Philosophy

    Waveform component, tier annotations component, spectrograms component and spectal slice conponent are the heros; 
    there is also a console log component that shows the dsp microservice logs.
    The windows are time aligned and scrollable horizontally. You move forward or backward by dragging or using the
    vertical line pointer tool, or by keyboard shortcuts.
    Subtle borders (50% opacity), muted backgrounds, tabular nums everywhere
    Every interaction has a purpose and a response (150-200ms transitions)

Color System

Primary	Proton purple hsl(262 83% 58%)
Waveform (played)	Primary, full opacity
Waveform (unplayed)	Primary, 25% opacity
Active interval	Primary at 15% background
Formant F1	Red hsl(0 70% 50%)
Formant F2	Orange hsl(35 80% 50%)
Formant F3	Green hsl(120 50% 40%)
Background (dark or light)	Near-black or sandy with slight blue tint hsl(240 10% 3.9%)
Recording indicator	Red, pulsing

Layout

┌─────────────────────────────────────────────────────────────┐
│  ┌──────┐                                           [⌘K] [⚙] │
│  │      │                                                     │
│  │  S   │  ┌───────────────────────────────────────────────┐  │
│  │  i   │  │                                               │  │
│  │  d   │  │        ▓▓▓▓▓░░▓▓▓▓▓▓▓░░░▓▓▓▓▓░░▓▓▓▓▓▓▓░        │  │
│  │  e   │  │        ──────●───────────────────                │  │
│  │  b   │  │        0:03.42                    0:12.80       │  │
│  │  a   │  └───────────────────────────────────────────────┘  │
│  │  r   │  ┌───────────────────────────────────────────────┐  │
│  │      │  │ ┃ Phone   ┃ a ┃ e ┃ i ┃ o ┃ u ┃ a ┃         │  │
│  │      │  │ ┃ Word    ┃ casa ┃ ── del ┃ sole ┃            │  │
│  │      │  │ ┃ Tone    ┃ H* ┃ L+H* ┃ H* ┃                │  │
│  │      │  └───────────────────────────────────────────────┘  │
│  │      │  ┌───────────────────────────────────────────────┐  │
│  │      │  │  Other windows...                             │  │
│  │      │  │  F0 tracking, Energy, Formant tracking, Spectral Slices...                   │  │
│  │      │  └───────────────────────────────────────────────┘  │
│  └──────┘                                                     │
└─────────────────────────────────────────────────────────────┘

Suggested Draft Project Structure

```
xkl-workshop/
├── frontend/                    # SvelteKit SPA
│   ├── src/
│   ├── config/
│   ├── test/
│   ├── docs/
│   ├── src/
│   │   ├── lib/
│   │   │   ├── components/
│   │   │   │   ├── ui/           # shadcn-svelte (generated)
│   │   │   │   ├── WaveformViewer.svelte
│   │   │   │   ├── AnnotationTiers.svelte
│   │   │   │   ├── Spectrogram.svelte
│   │   │   │   ├── SpectralSlice.svelte
│   │   │   │   ├── RecordingOverlay.svelte
│   │   │   │   └── Sidebar.svelte
│   │   │   ├── types.ts
│   │   │   └── utils/
│   │   │       ├── api.ts
│   │   │       └── data.ts
│   │   │       └── formatters.ts
│   │   │       └── user.ts
│   │   │       └── session.ts
│   │   │       └── preferences.ts
│   │   │       └── annotations.ts
│   │   ├── routes/
│   │   │   ├── +layout.svelte
│   │   │   ├── +layout.ts        # ssr = false
│   │   │   └── +page.svelte
│   │   ├── app.css
│   │   └── app.html
│   ├── static/
│   │   └── sample.wav
│   ├── svelte.config.js          # adapter-static
│   ├── vite.config.ts            # dev proxy to Go
│   └── package.json
│
├── backend/                     # Go orchestrator
│   ├── main.go
│   ├── config/
│   ├── test/
│   ├── docs/
│   ├── handlers/
│   │   ├── concierge.go
│   │   ├── web-services.go
│   │   ├── authentication.go
│   │   ├── storage.go
│   │   └── sessions.go
│   ├── storage/
│   │   └── s3-client.go      
│   │   └── file-system.go         
│   ├── db/
│   │   └── Sqlite.go        
│   ├── go.mod
│   └── go.sum
│
├── services  # C++ Drogon/Klatt Dsp microservice
│   ├── xkl-ws/
│   │   ├── config/
│   │   ├── test/
│   │   ├── docs/
│   │   ├── spectrogram.cpp
│   │   ├── main.cpp
│   │   ├── formants.cpp
│   │   ├── spectrogram.cpp
│   │   └── ...cpp
│   ├── xkl-text-tiers/      # Go text annotations microservice
│   │   ├── config/
│   │   ├── test/
│   │   ├── docs/
│   │   ├── main.go
│   │   ├── text-tiers.go
│   │   └── ....go
│   └── CMakeLists.txt
└── Makefile
```


Draft Quick Start (Bun)

# 1. Create SvelteKit project
bunx sv create xkl-workshop
# Select: Minimal, TypeScript, ESLint+Prettier

cd xkl-workshop
bun install

# 2. Add Tailwind CSS
bunx sv add tailwindcss

# 3. Initialize shadcn-svelte
bunx shadcn-svelte init
# Pick: Slate base color, CSS variables yes

# 4. Add UI components
bunx shadcn-svelte add button card slider switch dialog tabs \
  scroll-area command sonner tooltip separator skeleton

# 5. Install audio + icon deps
bun add wavesurfer.js lucide-svelte

# 6. Add static adapter
bun add -D @sveltejs/adapter-static

# 7. Drop a sample audio file
cp ~/path/to/sample.wav static/sample.wav

# 8. Start dev server
bun run dev
Frontend: SvelteKit SPA (Static Mode)
Configuration

svelte.config.js:

```javascript

import adapter from '@sveltejs/adapter-static'
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte'

export default {
  preprocess: vitePreprocess(),
  kit: {
    adapter: adapter({
      fallback: 'index.html',
      precompress: false,
      strict: false,
    }),
    prerender: { entries: [] },
  },
}

vite.config.ts (dev proxy to Go):
import { sveltekit } from '@sveltejs/vite-plugin-svelte'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [sveltekit()],
  server: {
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
    },
  },
})

```
`
.env:

```dotenv
VITE_API_BASE=http://localhost:8080
SSR=Disabled
```

src/routes/+layout.ts:

```typescript

export const ssr = false
export const prerender = false
export const trailingSlash = 'always'

```

HTML Shell

src/app.html:

```html

<!doctype html>
<html lang="en" class="dark">
  <head>
    <meta charset="utf-8" />
    <link rel="icon" href="%sveltekit.assets%/favicon.png" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>Xkl Workshop</title>
    %sveltekit.head%
  </head>
  <body data-sveltekit-preload-data="hover" class="bg-background text-foreground">
    <div style="display: contents">%sveltekit.body%</div>
  </body>
</html>

```
  
Types

src/lib/types.ts:

```typescript
export interface Session {
  id: string
  name: string
  audioUrl: string
  duration: number
  sampleRate: number
  format: string
  createdAt: string
}

export interface Interval {
  start: number
  end: number
  label: string
}

export interface Tier {
  name: string
  type: 'segmental' | 'lexical' | 'prosodic' | 'custom'
  intervals: Interval[]
}

export interface FormantData {
  time: number
  f1: number
  f2: number
  f3: number
  pitch: number
}

export interface AnalysisResult {
  formants: FormantData[]
  spectrogramImage?: string
}

```

Formatters

src/lib/utils/formatters.ts:

```typescript

export function formatTime(seconds: number): string {
  const m = Math.floor(seconds / 60)
  const s = (seconds % 60).toFixed(2).padStart(5, '0')
  return `${m}:${s}`
}

export function formatFrequency(hz: number): string {
  return `${hz.toFixed(0)} Hz`
}

export function formatPercent(value: number): string {
  return `${(value * 100).toFixed(1)}%`
}

export function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString('en-US', {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

API Client

```typescript

src/lib/utils/api.ts:
import { env } from '$app/env'

const BASE = env.VITE_API_BASE || ''

export async function apiFetch(path: string, options: RequestInit = {}) {
  const res = await fetch(`${BASE}${path}`, {
    ...options,
    headers: {
      'Content-Type': 'application/json',
      ...options.headers,
    },
  })

  if (!res.ok) {
    throw new Error(`API error: ${res.status} ${res.statusText}`)
  }

  return res
}

export async function apiPost<T>(path: string, body: unknown): Promise<T> {
  return (await apiFetch(path, {
    method: 'POST',
    body: JSON.stringify(body),
  })).json() as Promise<T>
}

export async function apiGet<T>(path: string): Promise<T> {
  return (await apiFetch(path)).json() as Promise<T>
}

```

Global Styles

src/app.css:

```css

@tailwind base;
@tailwind components;
@tailwind utilities;

@layer base {
  :root {
    --background: 0 0% 100%;
    --foreground: 240 10% 3.9%;
    --muted: 240 4.8% 95.9%;
    --muted-foreground: 240 3.8% 46.1%;
    --popover: 0 0% 100%;
    --popover-foreground: 240 10% 3.9%;
    --card: 0 0% 100%;
    --card-foreground: 240 10% 3.9%;
    --border: 240 5.9% 90%;
    --input: 240 5.9% 90%;
    --primary: 262 83% 58%;
    --primary-foreground: 0 0% 98%;
    --secondary: 240 4.8% 95.9%;
    --secondary-foreground: 240 5.9% 10%;
    --accent: 240 4.8% 95.9%;
    --accent-foreground: 240 5.9% 10%;
    --destructive: 0 72% 51%;
    --destructive-foreground: 0 0% 98%;
    --ring: 262 83% 58%;
    --radius: 0.5rem;

    --font-sans: 'Geist Sans', 'Inter', system-ui, sans-serif;
    --font-mono: 'JetBrains Mono', 'Berkeley Mono', monospace;

    --formant-1: 0 70% 50%;
    --formant-2: 35 80% 50%;
    --formant-3: 120 50% 40%;
  }

  .dark {
    --background: 240 10% 3.9%;
    --foreground: 0 0% 98%;
    --muted: 240 3.7% 15.9%;
    --muted-foreground: 240 5% 64.9%;
    --popover: 240 10% 3.9%;
    --popover-foreground: 0 0% 98%;
    --card: 240 10% 5.5%;
    --card-foreground: 0 0% 98%;
    --border: 240 3.7% 15.9%;
    --input: 240 3.7% 15.9%;
    --primary: 263 70% 65%;
    --primary-foreground: 0 0% 98%;
    --secondary: 240 3.7% 15.9%;
    --secondary-foreground: 0 0% 98%;
    --accent: 240 3.7% 18%;
    --accent-foreground: 0 0% 98%;
    --destructive: 0 62% 45%;
    --destructive-foreground: 0 0% 98%;
    --ring: 263 70% 65%;
  }
}

@layer base {
  * {
    border-color: hsl(var(--border));
  }
  body {
    background-color: hsl(var(--background));
    color: hsl(var(--foreground));
    font-family: var(--font-sans);
    -webkit-font-smoothing: antialiased;
    -moz-osx-font-smoothing: grayscale;
  }
}

.tabular-nums {
  font-variant-numeric: tabular-nums;
}

::selection {
  background-color: hsl(var(--primary) / 0.3);
}

::-webkit-scrollbar {
  width: 8px;
  height: 8px;
}
::-webkit-scrollbar-track {
  background: transparent;
}
::-webkit-scrollbar-thumb {
  background: hsl(var(--muted-foreground) / 0.3);
  border-radius: 4px;
}
::-webkit-scrollbar-thumb:hover {
  background: hsl(var(--muted-foreground) / 0.5);
}

input[type='range'] {
  accent-color: hsl(var(--primary));
}

```

Layout

src/routes/+layout.svelte:

```html

<script lang="ts">
  import '../app.css'
  import { Toaster } from '$lib/components/ui/sonner'
  import Sidebar from '$lib/components/Sidebar.svelte'
  import type { Session } from '$lib/types'

  let { children } = $props()

  let sessions = $state<Session[]>([])
  let activeSession = $state<Session | null>(null)

  function selectSession(s: Session) {
    activeSession = s
  }
</script>

<div class="flex h-screen overflow-hidden">
  <Sidebar
    {sessions}
    {activeSession}
    onSelect={selectSession}
    onNewSession={() => {}}
  />
  <main class="flex-1 flex flex-col overflow-hidden">
    {@render children()}
  </main>
</div>

<Toaster position="bottom-right" duration={4000} />

```

Main Page

src/routes/+page.svelte:

```html

<script lang="ts">
  import WaveformViewer from '$lib/components/WaveformViewer.svelte'
  import AnnotationTiers from '$lib/components/AnnotationTiers.svelte'
  import FormantPanel from '$lib/components/FormantPanel.svelte'
  import RecordingOverlay from '$lib/components/RecordingOverlay.svelte'
  import { Button } from '$lib/components/ui/button'
  import { Card } from '$lib/components/ui/card'
  import { Skeleton } from '$lib/components/ui/skeleton'
  import MicIcon from 'lucide-svelte/icons/mic'
  import DownloadIcon from 'lucide-svelte/icons/download'
  import { formatTime } from '$lib/utils/formatters'
  import { apiPost } from '$lib/utils/api'
  import type { Session, Tier, FormantData } from '$lib/types'

  let sessions = $state<Session[]>([
    {
      id: '1',
      name: 'casa_del_sole.wav',
      audioUrl: '/sample.wav',
      duration: 12.8,
      sampleRate: 44100,
      format: 'WAV',
      createdAt: '2026-08-17T10:00:00Z',
    },
  ])

  let activeSession = $state<Session | null>(sessions[0])
  let currentTime = $state(0)
  let duration = $state(0)
  let formants = $state<FormantData[] | null>(null)
  let isAnalyzing = $state(false)
  let isRecording = $state(false)

  let tiers = $state<Tier[]>([
    {
      name: 'Phone',
      type: 'segmental',
      intervals: [
        { start: 0.2, end: 0.9, label: 'k' },
        { start: 0.9, end: 1.4, label: 'a' },
        { start: 1.4, end: 2.0, label: 's' },
        { start: 2.0, end: 2.6, label: 'a' },
      ],
    },
    {
      name: 'Word',
      type: 'lexical',
      intervals: [
        { start: 0.2, end: 2.6, label: 'casa' },
        { start: 3.0, end: 5.5, label: 'del' },
        { start: 6.0, end: 9.2, label: 'sole' },
      ],
    },
  ])

  async function analyzeRegion(start: number, end: number) {
    isAnalyzing = true
    try {
      const data = await apiPost<{ formants: FormantData[] }>('/api/formants', {
        session: activeSession?.id,
        start,
        end,
      })
      formants = data.formants
    } catch (err) {
      console.error('xkl analysis failed:', err)
    } finally {
      isAnalyzing = false
    }
  }
</script>

<div class="flex-1 flex flex-col p-6 gap-5 overflow-auto">
  <header class="flex items-center justify-between shrink-0">
    <div>
      <h1 class="text-xl font-medium tracking-tight">
        {activeSession?.name ?? 'No session'}
      </h1>
      {#if activeSession}
        <p class="text-sm text-muted-foreground font-mono mt-0.5">
          {activeSession.sampleRate.toLocaleString()} Hz ·
          {formatTime(activeSession.duration)} · {activeSession.format}
        </p>
      {/if}
    </div>
    <div class="flex gap-2">
      <Button variant="outline" size="sm" onclick={() => (isRecording = true)}>
        <MicIcon size={14} />
        Record
      </Button>
      <Button variant="outline" size="sm">
        <DownloadIcon size={14} />
        Export YAML
      </Button>
    </div>
  </header>

  {#if activeSession}
    <WaveformViewer
      audioUrl={activeSession.audioUrl}
      {currentTime}
      onRegionSelect={analyzeRegion}
      onTimeUpdate={(t) => (currentTime = t)}
      onReady={(d) => (duration = d)}
    />
  {:else}
    <div class="rounded-lg border bg-card p-12 text-center text-muted-foreground">
      Select or create a session to begin
    </div>
  {/if}

  {#if tiers.length > 0}
    <AnnotationTiers {tiers} {currentTime} {duration} />
  {/if}

  {#if isAnalyzing}
    <div class="grid grid-cols-2 gap-3">
      {#each [0, 1] as _}
        <Skeleton class="h-32 rounded-lg" />
      {/each}
    </div>
  {:else if formants}
    <FormantPanel {formants} />
  {:else}
    <div class="text-center py-8 text-muted-foreground text-sm">
      Drag on the waveform to select a region — formant analysis will run automatically
    </div>
  {/if}
</div>

<RecordingOverlay
  isRecording={isRecording}
  elapsed={0}
  livePeaks={[]}
  onStop={() => (isRecording = false)}
/>

```

Components

src/lib/components/Sidebar.svelte:

```html

<script lang="ts">
  import { Collapsible } from '$lib/components/ui/collapsible'
  import { ScrollArea } from '$lib/components/ui/scroll-area'
  import { Button } from '$lib/components/ui/button'
  import MicIcon from 'lucide-svelte/icons/mic'
  import ChevronLeft from 'lucide-svelte/icons/chevron-left'
  import SettingsIcon from 'lucide-svelte/icons/settings'
  import { formatTime } from '$lib/utils/formatters'
  import type { Session } from '$lib/types'

  let {
    sessions = [],
    activeSession = null,
    onSelect = (_s: Session) => {},
    onNewSession = () => {},
  }: {
    sessions?: Session[]
    activeSession?: Session | null
    onSelect?: (s: Session) => void
    onNewSession?: () => void
  } = $props()

  let open = $state(true)
</script>

<aside
  class="{open ? 'w-64' : 'w-14'} transition-all duration-300 border-r bg-muted/20 flex flex-col"
>
  <div class="h-14 flex items-center px-3 border-b shrink-0">
    {#if open}
      <span class="font-light text-sm tracking-wide text-muted-foreground truncate">
        Officina<span class="text-primary">·</span>della Voce
      </span>
    {/if}
    <button
      onclick={() => (open = !open)}
      class="ml-auto size-7 rounded-md flex items-center justify-center hover:bg-accent transition-colors"
    >
      <ChevronLeft
        size={16}
        class="text-muted-foreground transition-transform {open ? '' : 'rotate-180'}"
      />
    </button>
  </div>

  <ScrollArea class="flex-1">
    {#each sessions as session (session.id)}
      <button
        onclick={() => onSelect(session)}
        class="w-full text-left px-3 py-2.5 hover:bg-accent transition-colors border-l-2
               {session.id === activeSession?.id
          ? 'bg-accent/50 border-primary'
          : 'border-transparent'}"
      >
        {#if open}
          <div class="text-sm font-medium truncate">{session.name}</div>
          <div class="text-xs text-muted-foreground font-mono mt-0.5">
            {formatTime(session.duration)} · {session.sampleRate} Hz
          </div>
        {:else}
          <div
            class="size-2 rounded-full mx-auto {session.id === activeSession?.id
              ? 'bg-primary'
              : 'bg-muted-foreground/30'}"
          ></div>
        {/if}
      </button>
    {/each}
  </ScrollArea>

  <div class="p-3 border-t space-y-1 shrink-0">
    <Button variant="ghost" size="sm" class="w-full justify-start" onclick={onNewSession}>
      <MicIcon size={16} />
      {#if open}<span class="ml-2">New Session</span>{/if}
    </Button>
    {#if open}
      <Button variant="ghost" size="sm" class="w-full justify-start text-muted-foreground">
        <SettingsIcon size={16} />
        <span class="ml-2">Settings</span>
      </Button>
    {/if}
  </div>
</aside>

src/lib/components/WaveformViewer.svelte:

```html

<script lang="ts">
  import { onMount } from 'svelte'
  import WaveSurfer from 'wavesurfer.js'
  import RegionsPlugin from 'wavesurfer.js/dist/plugins/regions.js'
  import TimelinePlugin from 'wavesurfer.js/dist/plugins/timeline.js'
  import PlayIcon from 'lucide-svelte/icons/play'
  import PauseIcon from 'lucide-svelte/icons/pause'
  import Volume2Icon from 'lucide-svelte/icons/volume-2'
  import ZoomInIcon from 'lucide-svelte/icons/zoom-in'
  import { formatTime } from '$lib/utils/formatters'

  let {
    audioUrl = '',
    peaks = null,
    onRegionSelect = (_start: number, _end: number) => {},
    onTimeUpdate = (_t: number) => {},
    onReady = (_duration: number) => {},
  }: {
    audioUrl?: string
    peaks?: number[] | null
    onRegionSelect?: (start: number, end: number) => void
    onTimeUpdate?: (t: number) => void
    onReady?: (duration: number) => void
  } = $props()

  let container: HTMLDivElement
  let ws: WaveSurfer | null = null
  let isPlaying = $state(false)
  let isReady = $state(false)
  let currentTime = $state(0)
  let duration = $state(0)
  let zoomLevel = $state(50)
  let volume = $state(0.8)

  $effect(() => {
    if (ws && isReady) ws.zoom(zoomLevel)
  })

  $effect(() => {
    if (ws) ws.setVolume(volume)
  })

  onMount(() => {
    ws = WaveSurfer.create({
      container,
      waveColor: 'rgb(109 74 255 / 0.25)',
      progressColor: 'rgb(109 74 255)',
      cursorColor: 'rgb(109 74 255)',
      cursorWidth: 2,
      barWidth: 2,
      barGap: 1,
      barRadius: 2,
      height: 128,
      normalize: true,
      ...(audioUrl ? { url: audioUrl } : {}),
      ...(peaks ? { peaks } : {}),
      plugins: [
        RegionsPlugin.create({
          dragSelection: true,
          color: 'rgb(109 74 255 / 0.12)',
        }),
        TimelinePlugin.create({
          height: 22,
          timeInterval: 0.5,
          primaryLabelInterval: 1,
        }),
      ],
    })

    ws.on('ready', () => {
      isReady = true
      duration = ws!.getDuration()
      onReady(duration)
    })
    ws.on('audioprocess', () => {
      currentTime = ws!.getCurrentTime()
      onTimeUpdate(currentTime)
    })
    ws.on('interaction', (newTime: number) => {
      currentTime = newTime
      onTimeUpdate(newTime)
    })
    ws.on('play', () => (isPlaying = true))
    ws.on('pause', () => (isPlaying = false))
    ws.on('region-updated', (region) => {
      onRegionSelect(region.start, region.end)
    })
    ws.on('region-click', (region, e) => {
      e.stopPropagation()
      region.play()
    })

    return () => ws?.destroy()
  })
</script>

<div class="rounded-lg border bg-card overflow-hidden">
  <div class="flex items-center gap-3 px-4 py-2 border-b bg-muted/20">
    <button
      class="size-9 rounded-md flex items-center justify-center hover:bg-accent transition-colors disabled:opacity-40"
      onclick={() => ws?.playPause()}
      disabled={!isReady}
      aria-label={isPlaying ? 'Pause' : 'Play'}
    >
      {#if isPlaying}
        <PauseIcon size={18} />
      {:else}
        <PlayIcon size={18} />
      {/if}
    </button>

    <div class="font-mono text-xs tabular-nums text-muted-foreground">
      {formatTime(currentTime)}
    </div>
    <div class="text-muted-foreground/40 text-xs">/</div>
    <div class="font-mono text-xs tabular-nums text-muted-foreground">
      {formatTime(duration)}
    </div>

    <div class="flex-1"></div>

    <div class="flex items-center gap-2">
      <Volume2Icon size={14} class="text-muted-foreground" />
      <input
        type="range"
        min="0"
        max="1"
        step="0.01"
        bind:value={volume}
        class="w-16"
      />
    </div>

    <div class="flex items-center gap-2">
      <ZoomInIcon size={14} class="text-muted-foreground" />
      <input
        type="range"
        min="10"
        max="200"
        bind:value={zoomLevel}
        class="w-24"
      />
    </div>
  </div>

  <div bind:this={container} class="px-4 py-3"></div>

  {#if !isReady}
    <div class="px-4 pb-4 text-center text-xs text-muted-foreground">
      {audioUrl ? 'Loading...' : 'No audio loaded'}
    </div>
  {/if}
</div>

```

src/lib/components/AnnotationTiers.svelte:

```html

<script lang="ts">
  import type { Tier, Interval } from '$lib/types'

  let {
    tiers = [],
    currentTime = 0,
    duration = 1,
    onSelect = (_tier: string, _interval: Interval) => {},
  }: {
    tiers?: Tier[]
    currentTime?: number
    duration?: number
    onSelect?: (tier: string, interval: Interval) => void
  } = $props()
</script>

<div class="rounded-lg border bg-card overflow-hidden">
  <div class="px-4 py-2 border-b bg-muted/20">
    <span class="text-xs uppercase tracking-wider text-muted-foreground">
      Annotation Tiers
    </span>
  </div>

  <div class="space-y-px">
    {#each tiers as tier (tier.name)}
      <div class="flex items-stretch h-9 group">
        <div
          class="w-28 flex items-center px-3 border-r bg-muted/20 shrink-0
                 text-xs font-medium text-muted-foreground uppercase tracking-wide truncate"
        >
          {tier.name}
        </div>

        <div class="flex-1 relative bg-background">
          {#each tier.intervals as interval (interval.start)}
            {@const left = (interval.start / duration) * 100}
            {@const width = ((interval.end - interval.start) / duration) * 100}
            {@const isActive = currentTime >= interval.start && currentTime <= interval.end}

            <button
              class="absolute top-0 bottom-0 flex items-center px-2
                     border-l border-border/50
                     transition-colors cursor-pointer
                     {isActive ? 'bg-primary/15' : 'hover:bg-accent/50'}"
              style="left: {left}%; width: {width}%;"
              onclick={() => onSelect(tier.name, interval)}
            >
              <span
                class="font-mono text-xs truncate
                       {isActive ? 'text-primary font-medium' : 'text-muted-foreground'}"
              >
                {interval.label}
              </span>
            </button>
          {/each}
        </div>
      </div>
    {/each}
  </div>
</div>

```

src/lib/components/FormantPanel.svelte:

```html
<script lang="ts">
  import { Card } from '$lib/components/ui/card'
  import { fade } from 'svelte/transition'
  import type { FormantData } from '$lib/types'

  let { formants }: { formants: FormantData[] } = $props()

  let latest = $derived(formants[formants.length - 1])

  let maxPitch = $derived(
    Math.max(...formants.map((f) => f.pitch), 1)
  )

  let pitchPoints = $derived(formants.map((f) => f.pitch))

  const formantColors = [
    'hsl(var(--formant-1))',
    'hsl(var(--formant-2))',
    'hsl(var(--formant-3))',
  ]
</script>

<div in:fade={{ duration: 150 }} class="grid grid-cols-2 gap-3">
  <Card.Root class="p-4">
    <div class="text-xs uppercase tracking-wider text-muted-foreground mb-4">
      Formant Frequencies
    </div>
    {#if latest}
      <div class="space-y-3">
        {#each [['F1', latest.f1, 0], ['F2', latest.f2, 1], ['F3', latest.f3, 2]] as [label, value, idx]}
          <div class="flex items-center gap-3">
            <span class="font-mono text-xs w-6 text-muted-foreground">{label}</span>
            <div class="flex-1 h-1.5 rounded-full bg-muted overflow-hidden">
              <div
                class="h-full rounded-full transition-all duration-300"
                style="width: {Math.min(100, (value / 4000) * 100)}%; background: {formantColors[idx]};"
              ></div>
            </div>
            <span class="font-mono text-sm tabular-nums w-16 text-right">
              {value.toFixed(0)} Hz
            </span>
          </div>
        {/each}
      </div>

      <div class="mt-3 pt-3 border-t text-xs text-muted-foreground font-mono">
        t = {latest.time.toFixed(3)}s
      </div>
    {:else}
      <p class="text-sm text-muted-foreground">No data</p>
    {/if}
  </Card.Root>

  <Card.Root class="p-4">
    <div class="text-xs uppercase tracking-wider text-muted-foreground mb-4">
      Pitch
    </div>
    {#if latest}
      <div class="flex items-baseline gap-2">
        <span class="font-mono text-3xl tabular-nums font-light">
          {latest.pitch.toFixed(0)}
        </span>
        <span class="text-sm text-muted-foreground">Hz</span>
      </div>

      <div class="mt-3 h-14">
        <svg
          viewBox="0 0 200 56"
          class="w-full h-full"
          preserveAspectRatio="none"
        >
          <polyline
            points={pitchPoints
              .map((p, i) => `${(i / Math.max(pitchPoints.length - 1, 1)) * 200},${56 - (p / maxPitch) * 50}`)
              .join(' ')}
            fill="none"
            stroke="hsl(var(--primary))"
            stroke-width="1.5"
            stroke-linejoin="round"
            stroke-linecap="round"
          />
        </svg>
      </div>
    {:else}
      <p class="text-sm text-muted-foreground">No data</p>
    {/if}
  </Card.Root>
</div>

```

src/lib/components/RecordingOverlay.svelte:

```html
<script lang="ts">
  import { fade } from 'svelte/transition'
  import SquareIcon from 'lucide-svelte/icons/square'
  import { formatTime } from '$lib/utils/formatters'

  let {
    isRecording = false,
    elapsed = 0,
    livePeaks = [],
    onStop = () => {},
  }: {
    isRecording?: boolean
    elapsed?: number
    livePeaks?: number[]
    onStop?: () => void
  } = $props()
</script>

{#if isRecording}
  <div
    in:fade={{ duration: 200 }}
    class="fixed inset-0 z-50 flex items-center justify-center bg-background/95 backdrop-blur-sm"
  >
    <div class="flex flex-col items-center gap-8">
      <div class="relative">
        <div class="size-16 rounded-full bg-destructive/90"></div>
        <div
          class="absolute inset-0 rounded-full bg-destructive animate-ping opacity-25"
        ></div>
      </div>

      <div class="font-mono text-4xl font-light tabular-nums text-foreground">
        {formatTime(elapsed)}
      </div>

      <div class="h-16 flex items-center justify-center gap-0.5">
        {#each livePeaks as peak}
          <div
            class="w-1 rounded-full bg-primary/60 transition-all duration-75"
            style="height: {Math.max(2, peak * 64)}px;"
          ></div>
        {/each}
      </div>

      <button
        onclick={onStop}
        class="flex items-center gap-2 px-5 py-2.5 rounded-md border
               hover:bg-accent transition-colors text-sm font-medium"
      >
        <SquareIcon size={14} class="fill-current" />
        Stop Recording
      </button>
    </div>
  </div>
{/if}

```

Backend: Go Orchestrator

backend/main.go:

```go

package main

import (
  "embed"
  "encoding/json"
  "io/fs"
  "log"
  "net/http"
)

//go:embed all:build
var spaAssets embed.FS

type FormantRequest struct {
  Session string  `json:"session"`
  Start   float64 `json:"start"`
  End     float64 `json:"end"`
}

type FormantData struct {
  Time  float64 `json:"time"`
  F1    float64 `json:"f1"`
  F2    float64 `json:"f2"`
  F3    float64 `json:"f3"`
  Pitch float64 `json:"pitch"`
}

type FormantResponse struct {
  Formants []FormantData `json:"formants"`
}

func main() {
  mux := http.NewServeMux()

  // API routes
  mux.HandleFunc("/api/formants", handleFormants)
  mux.HandleFunc("/api/spectrogram", handleSpectrogram)
  mux.HandleFunc("/api/spectral-slice", handleSpectralSlice)
  mux.HandleFunc("/api/upload", handleUpload)
  mux.HandleFunc("/api/sessions", handleSessions)

  // Static SPA
  dist, _ := fs.Sub(spaAssets, "build")
  fileServer := http.FileServer(http.FS(dist))

  mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
    path := r.URL.Path
    if path != "/" {
      if _, err := dist.Open(path); err != nil {
        r.URL.Path = "/"
      }
    }
    fileServer.ServeHTTP(w, r)
  })

  addr := ":8080"
  log.Printf("Xkl Workshop — listening on %s", addr)
  log.Fatal(http.ListenAndServe(addr, mux))
}

```

Build Pipeline

# 1. Build SvelteKit to static assets
cd frontend
bun run build
# Output: ./build/

# 2. Copy build output into Go project
cp -r build ../backend/build

# 3. Build Go binary (embeds everything)
cd ../backend
go build -o xkl-workshop .

# 4. Run
./Officina
# → http://localhost:8080

Makefile

```make

.PHONY: all dev frontend backend clean

FRONTEND_DIR=./frontend
BACKEND_DIR=./backend

all: frontend backend

frontend:
	cd $(FRONTEND_DIR) && bun run build
	cp -r $(FRONTEND_DIR)/build $(BACKEND_DIR)/build

backend:
	cd $(BACKEND_DIR) && go build -o xkl-workshop .

dev:
	cd $(FRONTEND_DIR) && bun run dev &
	cd $(BACKEND_DIR) && go run .

clean:
	rm -rf $(FRONTEND_DIR)/build $(BACKEND_DIR)/build $(BACKEND_DIR)/xkl-workshop

```

Sample Draft REST API endpoints 

(no SSE needed — discrete computation tasks):

Endpoint	Method	Purpose
/api/formants	POST	Extract formant trajectories from waveform
/api/spectrogram	POST	Compute and return spectrogram image/data
/api/spectral-slice	POST	Time-frequency slice at specific timestamps
/api/status/{job_id}	GET	Poll long-running job status (optional)

Runs on localhost:8001. Go orchestrator proxies requests to it.

Vps Infrastructure for a Web App Deployment
	
Caddy

# Caddyfile
officinavoce.it {
    reverse_proxy localhost:8080
}

Automatic SSL. No special SSE/WebSocket config needed.

Garage S3

    Stores audio files (WAV, recordings)
    Stores spectrogram images
    Go backend generates signed URLs for browser access
    Deployed via Docker Compose in ~/garage

Sqlite

    Session metadata (name, duration, sample rate, format)
    Formant analysis results
    Annotation tier data
    
Data Flow
Browser (SPA)
  │
  │ GET /                    → Go serves index.html + JS + CSS (embedded)
  │ POST /api/formants       → Go → xkl:8001 → JSON back
  │ POST /api/spectrogram    → Go → xkl:8001 → data back
  │ POST /api/spectrogram    → Go → xkl:8001 → data back
  │ POST /api/text-tiers     → Go → xlk-text-annotations → URL back
  │ POST /api/upload         → Go → Garage S3 → URL back
  │ GET  /api/sessions       → Go → Sqlite → JSON back
  │ GET  /audio/{id}.wav     → Go → Garage S3 signed URL redirect
  │
  ▼
Go Binary (:8080)
  │
  ├── embed.FS  → static SPA assets
  ├── HTTP client → xkl Drogon (:8001)
  ├── S3 client → Garage
  └── Sqlite / PostgreSQL
  │
  ▼
Caddy (:443)
  └── reverse proxy → Go (:8080)

Design Notes

Interactions

    Space = play/pause
    ←/→ = seek
    R = record
    ⌘K = command palette (coming soon)
    Drag on waveform = create region (triggers analysis)
    Click region = play that segment
    Annotation tiers sync with playback cursor in real-time

Transitions

    150-200ms max for all transitions
    fade for panel appearances
    slide for settings panels
    scale for tooltips
    Use quintOut easing

Recording State

    Full-screen darkened or light sandy overlay with backdrop blur
    Pulsing red circle (animate-ping)
    Monospace timer
    Live waveform bars from mic input
    "Stop Recording" button

Empty States

    Thoughtful message when no audio loaded
    Skeleton loaders during analysis
    Toast notifications for errors

Polish Checklist

    Tabular nums for all numeric data
    Subtle borders (border-border/50)
    Muted backgrounds (bg-muted/20)
    Consistent radius (rounded-md = 6px)
    Focus rings only on keyboard nav
    Loading skeletons during xkl processing
    Empty states with helpful messages
    Keyboard shortcuts
    Light mode default, Dark mode available
    Smooth seek (ease playhead)
    No gratuitous gradients or shadows

Design Questions:

    
	- We want to include all the existing work completed in ~/xkl-ws for the C++  drogon/Klatt web service 
	  And also the  ~/s3-go-client for the S3 client storage web service.

    - Write Code using the coding style recommendations in zen-of-go-coding.md and 
      zen-of-javascript.md 

	- All modules should be tested independtly 
      via standard test units. Go Backend modules and services shall be tested
	  using Go and the standard testing framework. Xkl web service shall be tested using a python client. 
	  The garage endpoint at https://garage.officina.voce/ shall be tested using a python client.

    - There shall also be quick tests for web services 
    written in the Visual Studio Code Rest Client extension .http files.
    The svelte frontend shall be tested using the playwright test runner and Vitest. 

    - What is the output binary data format for the xkl web service?
    We considered arrow-ipc 

    - What is the input and ouput format of the text-tier annotation web service?
    Json seems the most straightforward or perhaps yaml. We need to support import and export 
    from Praat syntax as well, as well as input from other linguistic corpus analysis tools, e.g. TIMIT and LaMIT. 
    
    - Shall we embed the text-tier annotation web service inside the main go app?
    it uses many of the modules from the main go app (e.g. storage, db, config) 

    - The xkl-ws web service must be a standalone service that can be deployed separately from the main go app.
    It is written in C++ and can be compiled into a standalone binary.

    - Other web services shall be possible to write in Python or even JavaScript (Node)
    Or even Go, without requiring recompilation of the orchestrator main go app in xkl-worksop.

    
