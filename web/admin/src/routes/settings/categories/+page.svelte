<script lang="ts">
  import Main from '$lib/layouts/Main.svelte'
  import { FormButton, FormInput, PageHeader, PageState, Section } from '$lib/components'
  import { translate } from '$lib/i18n'
  import { loadData } from '$lib/utils/apiHelpers'
  import { apiPost, apiDelete } from '$lib/utils/api'
  import type { CategorySystem, Category } from '$lib/types/models'

  let t = $derived($translate)

  // ── systems ──────────────────────────────────────────────────────────────
  let systems = $state<CategorySystem[]>([])
  let loading = $state(true)
  let newSystemName = $state('')
  let selectedSystem = $state<CategorySystem | null>(null)

  // ── root categories with their subcategory lists ──────────────────────────
  interface RootEntry {
    cat: Category
    subs: Category[]
    newSubName: string
    subExpanded: boolean
  }
  let rootEntries = $state<RootEntry[]>([])
  let newCategoryName = $state('')

  async function loadSystems() {
    loading = true
    const data = await loadData<{ systems: CategorySystem[] }>('/api/_/category-systems')
    systems = data?.systems ?? []
    loading = false
  }

  async function loadRootCategories(sysId: number) {
    const data = await loadData<{ categories: Category[] }>(`/api/_/category-systems/${sysId}/categories`)
    const cats = data?.categories ?? []
    // keep existing sub-state for categories that were already loaded
    rootEntries = cats.map((c) => {
      const existing = rootEntries.find((e) => e.cat.id === c.id)
      return existing ? { ...existing, cat: c } : { cat: c, subs: [], newSubName: '', subExpanded: false }
    })
  }

  async function loadSubs(entry: RootEntry) {
    const data = await loadData<{ categories: Category[] }>(`/api/_/categories/${entry.cat.id}/subcategories`)
    entry.subs = data?.categories ?? []
  }

  async function toggleExpand(entry: RootEntry) {
    entry.subExpanded = !entry.subExpanded
    if (entry.subExpanded && entry.subs.length === 0) await loadSubs(entry)
  }

  async function selectSystem(sys: CategorySystem) {
    selectedSystem = sys
    newCategoryName = ''
    await loadRootCategories(sys.id)
    // auto-expand if few root categories
    for (const e of rootEntries) {
      if (!e.subExpanded) await toggleExpand(e)
    }
  }

  async function addSystem() {
    const name = newSystemName.trim()
    if (!name) return
    await apiPost('/api/_/category-systems', { name })
    newSystemName = ''
    await loadSystems()
  }

  async function deleteSystem(id: number) {
    await apiDelete(`/api/_/category-systems/${id}`)
    if (selectedSystem?.id === id) { selectedSystem = null; rootEntries = [] }
    await loadSystems()
  }

  async function addCategory() {
    if (!selectedSystem) return
    const name = newCategoryName.trim()
    if (!name) return
    await apiPost(`/api/_/category-systems/${selectedSystem.id}/categories`, { name })
    newCategoryName = ''
    await loadRootCategories(selectedSystem.id)
  }

  async function deleteCategory(entry: RootEntry) {
    await apiDelete(`/api/_/categories/${entry.cat.id}`)
    rootEntries = rootEntries.filter((e) => e.cat.id !== entry.cat.id)
  }

  async function addSubcategory(entry: RootEntry) {
    if (!selectedSystem) return
    const name = entry.newSubName.trim()
    if (!name) return
    await apiPost(`/api/_/category-systems/${selectedSystem.id}/categories`, { name, parent_id: entry.cat.id })
    entry.newSubName = ''
    await loadSubs(entry)
  }

  async function deleteSubcategory(entry: RootEntry, subId: number) {
    await apiDelete(`/api/_/categories/${subId}`)
    entry.subs = entry.subs.filter((s) => s.id !== subId)
  }

  loadSystems()
</script>

<Main>
  <PageHeader title={t('settings.catSystemsTitle')} />

  {#if loading}
    <PageState kind="loading" />
  {:else}
    <div class="space-y-6 max-w-3xl">

      <!-- ── Systems list ─────────────────────────────────────────────────── -->
      <Section title={t('settings.catSystemsTitle')}>
        <div class="space-y-2">
          {#each systems as sys (sys.id)}
            <div class="flex items-center gap-2">
              <button
                type="button"
                class="flex-1 text-left px-3 py-2 rounded border text-sm transition-colors {selectedSystem?.id === sys.id ? 'bg-black text-white dark:bg-white dark:text-black border-black dark:border-white' : 'border-zinc-200 dark:border-zinc-700 hover:border-zinc-400'}"
                onclick={() => selectSystem(sys)}
              >
                {sys.name}
                {#if sys.is_shopify}
                  <span class="ml-2 text-xs opacity-50">(Shopify)</span>
                {/if}
              </button>
              {#if !sys.is_shopify}
                <button
                  type="button"
                  class="px-3 py-2 text-sm text-red-600 dark:text-red-400 hover:text-red-700 border border-transparent hover:border-red-300 rounded"
                  onclick={() => deleteSystem(sys.id)}
                >{t('settings.catSystemDelete')}</button>
              {/if}
            </div>
          {/each}

          <div class="flex gap-2 pt-2">
            <div class="flex-1">
              <FormInput id="new-system-name" title={t('settings.catSystemNameLabel')} bind:value={newSystemName} />
            </div>
            <div class="flex items-end">
              <FormButton type="button" name={t('settings.catSystemAdd')} variant="secondary" onclick={addSystem} />
            </div>
          </div>
        </div>
      </Section>

      <!-- ── Categories for selected system ──────────────────────────────── -->
      {#if selectedSystem}
        <Section title={`${t('settings.catRootTitle')} — ${selectedSystem.name}`}>
          <div class="space-y-3">

            {#each rootEntries as entry (entry.cat.id)}
              <div class="rounded border border-zinc-200 dark:border-zinc-700 overflow-hidden">
                <!-- root category row -->
                <div class="flex items-center gap-2 px-3 py-2 bg-zinc-50 dark:bg-zinc-800">
                  <button
                    type="button"
                    class="text-xs text-zinc-400 hover:text-zinc-600 w-4 shrink-0"
                    onclick={() => toggleExpand(entry)}
                  >
                    {entry.subExpanded ? '▾' : '▸'}
                  </button>
                  <span class="flex-1 text-sm font-medium">{entry.cat.name}</span>
                  <button
                    type="button"
                    class="text-xs text-red-500 hover:text-red-700 px-2 py-1 rounded hover:bg-red-50 dark:hover:bg-red-900/20"
                    onclick={() => deleteCategory(entry)}
                  >×</button>
                </div>

                <!-- subcategories (shown when expanded) -->
                {#if entry.subExpanded}
                  <div class="px-3 py-2 space-y-1 border-t border-zinc-100 dark:border-zinc-700">
                    {#each entry.subs as sub (sub.id)}
                      <div class="flex items-center gap-2 pl-4">
                        <span class="flex-1 text-sm text-zinc-600 dark:text-zinc-300">{sub.name}</span>
                        <button
                          type="button"
                          class="text-xs text-red-500 hover:text-red-700 px-2 py-1 rounded hover:bg-red-50 dark:hover:bg-red-900/20"
                          onclick={() => deleteSubcategory(entry, sub.id)}
                        >×</button>
                      </div>
                    {/each}

                    <!-- add subcategory row -->
                    <div class="flex gap-2 pl-4 pt-1">
                      <input
                        type="text"
                        placeholder={t('settings.catCategoryName')}
                        bind:value={entry.newSubName}
                        class="flex-1 rounded border border-zinc-300 dark:border-zinc-600 bg-white dark:bg-zinc-900 px-2 py-1 text-xs"
                        onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addSubcategory(entry) } }}
                      />
                      <button
                        type="button"
                        class="px-3 py-1 text-xs rounded border border-zinc-300 dark:border-zinc-600 hover:border-zinc-500 bg-white dark:bg-zinc-900"
                        onclick={() => addSubcategory(entry)}
                      >+ {t('settings.catCategoryAdd')}</button>
                    </div>
                  </div>
                {/if}
              </div>
            {/each}

            <!-- add root category -->
            <div class="flex gap-2 pt-1">
              <div class="flex-1">
                <FormInput id="new-category-name" title={t('settings.catCategoryName')} bind:value={newCategoryName} />
              </div>
              <div class="flex items-end">
                <FormButton type="button" name={t('settings.catCategoryAdd')} variant="secondary" onclick={addCategory} />
              </div>
            </div>
          </div>
        </Section>
      {/if}

    </div>
  {/if}
</Main>
