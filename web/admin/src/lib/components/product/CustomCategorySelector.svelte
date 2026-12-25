<script lang="ts">
  import { translate } from '$lib/i18n'
  import { loadData } from '$lib/utils/apiHelpers'
  import { apiPost, apiDelete } from '$lib/utils/api'
  import type { Category } from '$lib/types/models'

  interface Props {
    systemId: string
    value: string | null
  }

  let { systemId, value = $bindable() }: Props = $props()

  let t = $derived($translate)

  // stack of drill levels: each entry is an array of categories at that depth
  let stack = $state<{ cats: Category[]; parentId: string | null }[]>([])
  let newName = $state('')
  let loading = $state(false)

  // current level = last in stack
  let currentLevel = $derived(stack.at(-1) ?? null)

  // breadcrumbs: one selected cat per level (the one that led us deeper)
  let breadcrumbIds = $state<string[]>([])

  // find the name of a selected category by ID
  function catName(id: string | null): string {
    if (!id) return ''
    for (const level of stack) {
      const c = level.cats.find((c) => c.id === id)
      if (c) return c.name
    }
    return id
  }

  async function fetchLevel(parentId: string | null): Promise<Category[]> {
    if (parentId == null) {
      const data = await loadData<{ categories: Category[] }>(`/api/_/category-systems/${systemId}/categories`)
      return data?.categories ?? []
    }
    const data = await loadData<{ categories: Category[] }>(`/api/_/categories/${parentId}/subcategories`)
    return data?.categories ?? []
  }

  async function init() {
    loading = true
    const cats = await fetchLevel(null)
    stack = [{ cats, parentId: null }]
    // If there's a saved value, drill into it to restore breadcrumbs
    if (value) {
      await restoreSelection(cats, value)
    }
    loading = false
  }

  async function restoreSelection(topCats: Category[], targetId: string) {
    // BFS through levels to find the ancestor path
    async function drill(cats: Category[], parentId: string | null): Promise<boolean> {
      for (const cat of cats) {
        if (cat.id === targetId) return true
        const subs = await fetchLevel(cat.id)
        if (subs.length > 0) {
          if (await drill(subs, cat.id)) {
            // insert after root level so root→leaf order is preserved
            stack = [stack[0], { cats: subs, parentId: cat.id }, ...stack.slice(1)]
            breadcrumbIds = [cat.id, ...breadcrumbIds]
            return true
          }
        }
      }
      return false
    }
    await drill(topCats, null)
  }

  $effect(() => {
    // reset when systemId changes
    systemId
    stack = []
    breadcrumbIds = []
    newName = ''
    init()
  })

  async function drillInto(cat: Category) {
    loading = true
    const subs = await fetchLevel(cat.id)
    stack = [...stack, { cats: subs, parentId: cat.id }]
    breadcrumbIds = [...breadcrumbIds, cat.id]
    value = cat.id
    newName = ''
    loading = false
  }

  function navigateTo(levelIndex: number) {
    // pop stack back to levelIndex + 1
    stack = stack.slice(0, levelIndex + 1)
    breadcrumbIds = breadcrumbIds.slice(0, levelIndex)
    value = levelIndex === 0 ? null : (breadcrumbIds[levelIndex - 1] ?? null)
  }

  function clearSelection() {
    stack = stack.slice(0, 1)
    breadcrumbIds = []
    value = null
  }

  async function selectLeaf(cat: Category) {
    value = cat.id
  }

  async function addCategory() {
    const name = newName.trim()
    if (!name || !systemId) return
    const parentId = currentLevel?.parentId ?? null
    await apiPost(`/api/_/category-systems/${systemId}/categories`, parentId ? { name, parent_id: parentId } : { name })
    newName = ''
    // reload current level
    if (currentLevel) {
      currentLevel.cats = await fetchLevel(parentId)
    }
  }

  async function deleteCategory(cat: Category) {
    await apiDelete(`/api/_/categories/${cat.id}`)
    if (value === cat.id) value = currentLevel?.parentId ?? null
    if (breadcrumbIds.includes(cat.id)) {
      // was an ancestor — navigate up
      const idx = breadcrumbIds.indexOf(cat.id)
      navigateTo(idx)
    } else if (currentLevel) {
      currentLevel.cats = currentLevel.cats.filter((c) => c.id !== cat.id)
    }
  }
</script>

<div class="space-y-2">
  <!-- clear button -->
  {#if value}
    <div class="flex justify-end">
      <button type="button" onclick={clearSelection} class="text-xs text-gray-400 hover:text-red-500">
        × {t('products.categoryClear')}
      </button>
    </div>
  {/if}

  <!-- breadcrumb trail -->
  {#if breadcrumbIds.length > 0}
    <nav class="flex flex-wrap items-center gap-1 text-xs">
      <button type="button" onclick={() => navigateTo(0)} class="text-gray-400 hover:text-green-600">
        {t('products.categoryHeading')}
      </button>
      {#each breadcrumbIds as id, i (id)}
        <span class="text-gray-400">/</span>
        <button
          type="button"
          onclick={() => navigateTo(i + 1)}
          class="rounded px-1.5 py-0.5"
          class:text-green-700={value === id}
          class:font-semibold={value === id}
          class:text-gray-500={value !== id}
          class:hover:text-green-600={value !== id}
        >
          {catName(id)}
        </button>
      {/each}
    </nav>
  {/if}

  {#if loading}
    <p class="text-xs text-gray-400">…</p>
  {:else if currentLevel}
    <!-- category chips at current drill level -->
    <div class="flex flex-wrap items-start gap-1.5">
      {#each currentLevel.cats as cat (cat.id)}
        <span class="relative inline-block rounded border px-2 py-0.5 pr-5 text-xs transition-colors
          {value === cat.id ? 'border-green-600 text-green-700 dark:text-green-400' : 'border-gray-200 dark:border-zinc-600 text-gray-600 dark:text-zinc-300 hover:border-green-600 hover:text-green-700'}
        ">
          <button type="button" onclick={() => drillInto(cat)} class="hover:underline">{cat.name}</button>
          <button
            type="button"
            onclick={() => deleteCategory(cat)}
            class="absolute right-0.5 top-0 bottom-0 text-gray-300 hover:text-red-500 dark:text-zinc-500 dark:hover:text-red-400 leading-none"
            aria-label="delete"
          >×</button>
        </span>
      {/each}

      <!-- add new chip -->
      <span class="inline-flex items-center gap-1 rounded border border-dashed border-zinc-300 dark:border-zinc-600 px-1.5 py-0.5">
        <input
          type="text"
          bind:value={newName}
          placeholder={t('settings.catCategoryName')}
          class="w-20 !px-0 !py-0 !border-0 !shadow-none !rounded-none text-xs bg-transparent outline-none placeholder:text-zinc-400"
          onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addCategory() } }}
        />
        <button type="button" onclick={addCategory} class="text-xs text-zinc-400 hover:text-green-600">+</button>
      </span>
    </div>

    {#if currentLevel.cats.length === 0 && breadcrumbIds.length > 0}
      <p class="text-xs italic text-gray-400">{t('products.categoryNoSubcategories')}</p>
    {/if}
  {/if}
</div>
