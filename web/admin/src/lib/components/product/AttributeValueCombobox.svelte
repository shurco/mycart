<script module lang="ts">
  const CDN = 'https://cdn.jsdelivr.net/gh/nikescar/product-taxonomy@release/2026-08'
  const LOCALE_MAP: Record<string, string> = {
    en: '', zh: '.zh-CN', ko: '.ko', fr: '.fr', es: '.es', de: '.de', it: '.it', be: '.ru',
  }

  // locale → attributeHandle → [{id: valueHandle, name: translatedName}]
  const indexCache = new Map<string, Map<string, Array<{ id: string; name: string }>>>()
  const indexPending = new Map<string, Promise<void>>()

  export async function ensureValueIndex(loc: string): Promise<void> {
    if (indexCache.has(loc)) return
    if (!indexPending.has(loc)) {
      const suffix = LOCALE_MAP[loc] ?? ''
      const url = `${CDN}/value_search_index${suffix}.json`
      console.log('[AttrValueCombobox] loading value index', url)
      const p = fetch(url)
        .then((r) => r.json())
        .then((entries: Array<{ value: { handle: string; name: string; attribute_handle: string } }>) => {
          const byAttr = new Map<string, Array<{ id: string; name: string }>>()
          for (const entry of entries) {
            const ah = entry.value.attribute_handle
            if (!byAttr.has(ah)) byAttr.set(ah, [])
            byAttr.get(ah)!.push({ id: entry.value.handle, name: entry.value.name })
          }
          indexCache.set(loc, byAttr)
          console.log('[AttrValueCombobox] value index ready', loc, byAttr.size, 'attrs')
        })
        .catch((err) => {
          console.error('[AttrValueCombobox] value index error', loc, err)
          indexCache.set(loc, new Map())
        })
        .finally(() => { indexPending.delete(loc) })
      indexPending.set(loc, p)
    }
    await indexPending.get(loc)
  }

  export function getAttrValues(loc: string, handle: string): Array<{ id: string; name: string }> {
    return indexCache.get(loc)?.get(handle) ?? []
  }
</script>

<script lang="ts">
  import { Combobox } from 'bits-ui'
  import { locale } from '$lib/i18n'

  interface Props { attributeHandle: string; value: string; id?: string }
  let { attributeHandle, value = $bindable(''), id = '' }: Props = $props()

  let currentLocale = $derived($locale)
  let attrValues = $state<Array<{ id: string; name: string }>>([])
  let loading = $state(!!attributeHandle)
  let searchText = $state('')

  const allItems = $derived(attrValues.map((v) => ({ value: v.name, label: v.name })))
  const filteredValues = $derived.by(() => {
    if (!searchText) return attrValues
    const q = searchText.toLowerCase()
    return attrValues.filter((v) => v.name.toLowerCase().includes(q))
  })

  $effect(() => {
    const h = attributeHandle
    const loc = currentLocale
    console.log('[AttrValueCombobox] effect handle=', h, 'locale=', loc)
    if (!h) { attrValues = []; return }
    loading = true
    ensureValueIndex(loc).then(() => {
      const vals = getAttrValues(loc, h)
      console.log('[AttrValueCombobox] setting attrValues', h, vals.length)
      attrValues = vals
      loading = false
    })
  })
</script>

<div>
  <label for={id || 'attr-value'} class="input-shell">
    <span class="title">Value</span>
    <Combobox.Root
      type="single"
      bind:value={value}
      items={allItems}
      onOpenChangeComplete={(open) => {
        if (!open) {
          if (searchText && searchText !== value) value = searchText
          searchText = ''
        }
      }}
    >
      <Combobox.Input
        id={id || 'attr-value'}
        defaultValue={value}
        class="form-input field"
        placeholder="Enter value"
        oninput={(e) => { searchText = e.currentTarget.value }}
      />
      <Combobox.Trigger
        class="ico cursor-pointer text-gray-400 hover:text-gray-600"
        aria-label="Show suggestions"
      >
        <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="currentColor" class="size-4">
          <path fill-rule="evenodd" d="M5.22 8.22a.75.75 0 0 1 1.06 0L10 11.94l3.72-3.72a.75.75 0 1 1 1.06 1.06l-4.25 4.25a.75.75 0 0 1-1.06 0L5.22 9.28a.75.75 0 0 1 0-1.06Z" clip-rule="evenodd" />
        </svg>
      </Combobox.Trigger>
      <Combobox.Portal>
        <Combobox.Content
          class="z-[1000] max-h-60 w-[var(--bits-combobox-anchor-width)] min-w-[8rem] overflow-hidden rounded border border-gray-200 bg-white py-1 shadow-lg"
          sideOffset={4}
        >
          <Combobox.Viewport class="max-h-56 overflow-y-auto">
            {#if loading}
              <div class="px-3 py-2 text-xs text-gray-400">Loading…</div>
            {:else}
              {#each filteredValues as item (item.id)}
                <Combobox.Item
                  value={item.name}
                  label={item.name}
                  class="flex cursor-pointer items-center justify-between px-3 py-1.5 text-sm text-gray-700 outline-none data-highlighted:bg-green-50 data-highlighted:text-green-900"
                >
                  {#snippet children({ selected })}
                    {item.name}
                    {#if selected}
                      <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="currentColor" class="ml-auto size-4 text-green-600">
                        <path fill-rule="evenodd" d="M16.704 4.153a.75.75 0 0 1 .143 1.052l-8 10.5a.75.75 0 0 1-1.127.075l-4.5-4.5a.75.75 0 0 1 1.06-1.06l3.894 3.893 7.48-9.817a.75.75 0 0 1 1.05-.143Z" clip-rule="evenodd" />
                      </svg>
                    {/if}
                  {/snippet}
                </Combobox.Item>
              {:else}
                <div class="px-3 py-2 text-xs italic text-gray-400">
                  {attrValues.length === 0 ? 'No preset values' : 'No results'}
                </div>
              {/each}
            {/if}
          </Combobox.Viewport>
        </Combobox.Content>
      </Combobox.Portal>
    </Combobox.Root>
  </label>
</div>
