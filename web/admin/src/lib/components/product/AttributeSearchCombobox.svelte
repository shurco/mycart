<script module lang="ts">
  import Fuse from 'fuse.js'

  const indexCache = new Map<string, any[]>()
  const fuseCache = new Map<string, Fuse<any>>()
  const pending = new Map<string, Promise<void>>()

  const CDN = 'https://cdn.jsdelivr.net/gh/nikescar/product-taxonomy@release/2026-08'
  const LOCALE_MAP: Record<string, string> = {
    en: '', zh: '.zh-CN', ko: '.ko', fr: '.fr', es: '.es', de: '.de', it: '.it', be: '.ru',
  }

  export async function ensureAttrIndex(loc: string): Promise<void> {
    if (fuseCache.has(loc)) return
    if (pending.has(loc)) return pending.get(loc)
    const p = fetch(`${CDN}/attribute_search_index${LOCALE_MAP[loc] ?? ''}.json`)
      .then((r) => r.json())
      .then((data: any[]) => {
        indexCache.set(loc, data)
        fuseCache.set(loc, new Fuse(data, { keys: ['title', 'searchIdentifier'], threshold: 0.4, minMatchCharLength: 2 }))
      })
      .finally(() => { pending.delete(loc) })
    pending.set(loc, p)
    return p
  }

  export function searchAttrs(loc: string, q: string): any[] {
    if (!q) return indexCache.get(loc) ?? []
    return (fuseCache.get(loc)?.search(q) ?? []).map((r: any) => r.item)
  }
</script>

<script lang="ts">
  import { Combobox } from 'bits-ui'
  import { locale } from '$lib/i18n'

  interface Props { handle: string; title: string; id?: string }
  let { handle = $bindable(''), title = $bindable(''), id = '' }: Props = $props()

  let currentLocale = $derived($locale)
  let searchText = $state('')
  let loading = $state(false)
  let ready = $state(false)

  // All items for bits-ui keyboard nav and label lookup
  const allItems = $derived(
    (indexCache.get(currentLocale) ?? []).map((i: any) => ({ value: i.attribute?.handle ?? '', label: i.title ?? '' }))
  )
  // Filtered items for the visible list
  const displayItems = $derived(
    ready ? searchAttrs(currentLocale, searchText) : []
  )
  // Localized title drives inputValue — only changes when index loads or locale changes
  const localizedTitle = $derived.by(() => {
    if (!handle) return ''
    const item = (indexCache.get(currentLocale) ?? []).find((i: any) => i.attribute?.handle === handle)
    return item?.title ?? title ?? handle
  })

  // Sync title prop when handle or locale resolves a new localized name
  $effect(() => {
    const t = localizedTitle
    if (t && t !== title) title = t
  })

  $effect(() => {
    const loc = currentLocale
    loading = true
    ensureAttrIndex(loc).then(() => { loading = false; ready = true })
  })
</script>

<div>
  <label for={id || 'attr-handle'} class="input-shell">
    <span class="title">Attribute</span>
    <Combobox.Root
      type="single"
      bind:value={handle}
      items={allItems}
      inputValue={localizedTitle}
      onOpenChangeComplete={(open) => { if (!open) searchText = '' }}
    >
      <Combobox.Input
        id={id || 'attr-handle'}
        class="form-input field"
        placeholder="Search attribute…"
        oninput={(e) => {
          searchText = e.currentTarget.value
          if (!e.currentTarget.value) { handle = ''; title = '' }
        }}
      />
      <Combobox.Trigger
        class="ico cursor-pointer text-gray-400 hover:text-gray-600"
        aria-label="Show attributes"
      >
        <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="currentColor" class="size-4">
          <path fill-rule="evenodd" d="M5.22 8.22a.75.75 0 0 1 1.06 0L10 11.94l3.72-3.72a.75.75 0 1 1 1.06 1.06l-4.25 4.25a.75.75 0 0 1-1.06 0L5.22 9.28a.75.75 0 0 1 0-1.06Z" clip-rule="evenodd" />
        </svg>
      </Combobox.Trigger>
      <Combobox.Portal>
        <Combobox.Content
          class="z-[1000] max-h-64 w-[var(--bits-combobox-anchor-width)] min-w-[12rem] overflow-hidden rounded border border-gray-200 bg-white py-1 shadow-lg"
          sideOffset={4}
        >
          <Combobox.Viewport class="max-h-60 overflow-y-auto">
            {#if loading}
              <div class="px-3 py-2 text-xs text-gray-400">Loading…</div>
            {:else}
              {#each displayItems.slice(0, 50) as item (item.attribute?.handle ?? item.searchIdentifier)}
                <Combobox.Item
                  value={item.attribute?.handle ?? item.searchIdentifier}
                  label={item.title}
                  class="flex cursor-pointer items-center justify-between px-3 py-1.5 text-sm text-gray-700 outline-none data-highlighted:bg-green-50 data-highlighted:text-green-900"
                >
                  {#snippet children({ selected })}
                    <span>{item.title}</span>
                    {#if selected}
                      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="currentColor" class="ml-2 size-4 shrink-0 text-green-600">
                        <path fill-rule="evenodd" d="M16.704 4.153a.75.75 0 0 1 .143 1.052l-8 10.5a.75.75 0 0 1-1.127.075l-4.5-4.5a.75.75 0 0 1 1.06-1.06l3.894 3.893 7.48-9.817a.75.75 0 0 1 1.05-.143Z" clip-rule="evenodd" />
                      </svg>
                    {/if}
                  {/snippet}
                </Combobox.Item>
              {:else}
                <div class="px-3 py-2 text-xs italic text-gray-400">No results</div>
              {/each}
            {/if}
          </Combobox.Viewport>
        </Combobox.Content>
      </Combobox.Portal>
    </Combobox.Root>
  </label>
</div>
