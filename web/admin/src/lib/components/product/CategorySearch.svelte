<script lang="ts">
  import Fuse from 'fuse.js'
  import { locale, translate } from '$lib/i18n'

  interface AttrSuggestion { handle: string; title: string }

  interface Props {
    categoryId: string
    categoryPath: string
    onCategorySelect: (id: string, path: string, attrs: AttrSuggestion[]) => void
  }

  let { categoryId = $bindable(), categoryPath = $bindable(), onCategorySelect }: Props = $props()

  let t = $derived($translate)
  let currentLocale = $derived($locale)

  const CDN = 'https://cdn.jsdelivr.net/gh/nikescar/product-taxonomy@release/2026-08'
  const LOCALE_MAP: Record<string, string> = {
    en: '', zh: '.zh-CN', ko: '.ko', fr: '.fr', es: '.es', de: '.de', it: '.it', be: '.ru',
  }

  let index = $state.raw<any[]>([])
  let attrFuse = $state.raw<Fuse<any> | null>(null)
  let selectedItem = $state.raw<any>(null)
  let loadError = $state(false)
  let loading = $state(false)

  let loadPromise: Promise<void> | null = null
  let loadedLocale: string | null = null

  const availableCategories = $derived.by(() => {
    if (!index.length) return []
    if (!selectedItem) return index.filter((item: any) => item.category.depth === 0)
    const parentPath = selectedItem.category.fully_qualified_type
    const parentDepth = selectedItem.category.depth
    return index.filter(
      (item: any) =>
        item.category.depth === parentDepth + 1 &&
        item.category.fully_qualified_type.startsWith(parentPath + ' > ')
    )
  })

  const breadcrumbs = $derived.by(() => {
    if (!selectedItem || !index.length) return []
    const parts: string[] = selectedItem.category.fully_qualified_type.split(' > ')
    return parts
      .map((_: string, i: number) => {
        const prefix = parts.slice(0, i + 1).join(' > ')
        return index.find((item: any) => item.category.fully_qualified_type === prefix) ?? null
      })
      .filter(Boolean)
  })

  async function loadIndex(): Promise<void> {
    const loc = currentLocale
    if (loc === loadedLocale && index.length) return
    if (loc !== loadedLocale) {
      loadPromise = null
      loadedLocale = loc
      index = []
      selectedItem = null
    }
    if (!loadPromise) {
      loading = true
      loadError = false
      const suffix = LOCALE_MAP[loc] ?? ''
      loadPromise = fetch(`${CDN}/search_index${suffix}.json`)
        .then((r) => r.json())
        .then((data: any[]) => {
          index = data
          loading = false
          loadPromise = null
          // Restore selection when editing an existing product
          if (categoryId) {
            const item = data.find((it) => it.category.id === categoryId)
            if (item) selectedItem = item
          }
        })
        .catch(() => {
          loading = false
          loadError = true
          loadPromise = null
        })
    }
    return loadPromise
  }

  $effect(() => {
    const loc = currentLocale
    if (loc !== loadedLocale) loadIndex()
  })

  async function ensureAttrIndex() {
    if (attrFuse) return
    const suffix = LOCALE_MAP[currentLocale] ?? ''
    try {
      const data = await fetch(`${CDN}/attribute_search_index${suffix}.json`).then((r) => r.json())
      attrFuse = new Fuse(data, { keys: ['title', 'searchIdentifier'], threshold: 0.4, minMatchCharLength: 2 })
    } catch {
      // attribute suggestion is best-effort
    }
  }

  async function suggestAttributesForCategory(fullyQualifiedType: string): Promise<AttrSuggestion[]> {
    await ensureAttrIndex()
    if (!attrFuse) return []
    const query = fullyQualifiedType.split(' > ').pop() ?? fullyQualifiedType
    return attrFuse
      .search(query)
      .slice(0, 8)
      .map((r: any) => ({ handle: r.item?.attribute?.handle as string, title: r.item?.title as string }))
      .filter((a) => Boolean(a.handle))
  }

  async function selectItem(item: any) {
    console.debug('[CategorySearch] selectItem', item.category.id, item.category.fully_qualified_type)
    selectedItem = item
    categoryId = item.category.id
    categoryPath = item.category.fully_qualified_type
    let handles: any[] = []
    try {
      handles = await suggestAttributesForCategory(item.category.fully_qualified_type)
      console.debug('[CategorySearch] suggested attrs', handles)
    } catch (err) {
      console.error('[CategorySearch] suggestAttributesForCategory error', err)
    }
    console.debug('[CategorySearch] calling onCategorySelect')
    onCategorySelect(item.category.id, item.category.fully_qualified_type, handles)
    console.debug('[CategorySearch] onCategorySelect done')
  }

  function clearSelection() {
    selectedItem = null
    categoryId = ''
    categoryPath = ''
    onCategorySelect('', '', [])
  }
</script>

<div class="space-y-2">
  {#if selectedItem}
    <div class="flex justify-end">
      <button type="button" onclick={clearSelection} class="text-xs text-gray-400 hover:text-red-500">
        × {t('products.categoryClear')}
      </button>
    </div>
  {/if}

  {#if selectedItem}
    <nav class="flex flex-wrap items-center gap-1 text-xs">
      {#each breadcrumbs as crumb, i (crumb.category.id)}
        {#if i > 0}<span class="text-gray-400">/</span>{/if}
        <button
          type="button"
          onclick={() => selectItem(crumb)}
          class="rounded px-1.5 py-0.5"
          class:text-green-700={crumb.category.id === selectedItem?.category.id}
          class:font-semibold={crumb.category.id === selectedItem?.category.id}
          class:text-gray-500={crumb.category.id !== selectedItem?.category.id}
          class:hover:text-green-600={crumb.category.id !== selectedItem?.category.id}
        >
          {crumb.category.name}
        </button>
      {/each}
    </nav>
  {/if}

  {#if loading}
    <p class="text-xs text-gray-400">…</p>
  {:else if availableCategories.length > 0}
    <div class="flex flex-wrap gap-1.5">
      {#each availableCategories as cat (cat.category.id)}
        <button
          type="button"
          onclick={() => selectItem(cat)}
          class="rounded border px-2 py-0.5 text-xs text-gray-600 hover:border-green-600 hover:text-green-700"
          class:border-green-600={cat.category.id === selectedItem?.category.id}
          class:text-green-700={cat.category.id === selectedItem?.category.id}
          class:border-gray-200={cat.category.id !== selectedItem?.category.id}
        >
          {cat.category.name}
        </button>
      {/each}
    </div>
  {:else if selectedItem && !loading}
    <p class="text-xs italic text-gray-400">{t('products.categoryNoSubcategories')}</p>
  {/if}

  {#if loadError}
    <p class="text-xs text-red-500">{t('products.categoryLoadError')}</p>
  {/if}
</div>
