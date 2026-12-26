<script lang="ts">
  import { onMount } from 'svelte'
  import { page } from '$app/state'
  import { apiGet } from '$lib/utils/api'
  import type { Product, ProductFilterDef, CategorySystemGroup, SiteCategory } from '$lib/types/models'
  import ProductCard from '$lib/components/ProductCard.svelte'
  import Pagination from '$lib/components/Pagination.svelte'
  import { translate, locale } from '$lib/i18n'

  let t = $derived($translate)

  interface ProductsResponse {
    products: Product[]
    currency: string
    total: number
  }

  let products = $state<Product[]>([])
  let load = $state(false)
  let loadError = $state(false)
  let currentPage = $state(1)
  let limit = $state(20)
  let total = $state(0)
  let latestRequest = 0

  // Category state
  let categoryFilter = $state('')
  let selectedItem = $state<any>(null)
  let index = $state.raw<any[]>([])
  let availableIds = $state.raw<Set<string>>(new Set())
  let availableIdsLoaded = $state(false)

  // Attribute filter state
  let attrFilters = $state<Record<string, string>>({})
  let filters = $state<ProductFilterDef[]>([])

  // Custom category filter state
  let customCatGroups = $state<CategorySystemGroup[]>([])
  // breadcrumb path of selected IDs, root → leaf
  let customCatPath = $state<string[]>([])
  let customCatFilter = $derived(customCatPath.at(-1) ?? null)

  const CDN = 'https://cdn.jsdelivr.net/gh/nikescar/product-taxonomy@release/2026-08'
  const LOCALE_MAP: Record<string, string> = {
    en: '', zh: '.zh-CN', ko: '.ko', fr: '.fr', es: '.es', de: '.de', it: '.it', be: '.ru',
  }

  // Precomputed set of category paths (and all their ancestors) that have products.
  const validCategoryPaths = $derived.by(() => {
    if (!availableIds.size || !index.length) return new Set<string>()
    const paths = new Set<string>()
    for (const item of index) {
      if (availableIds.has(item.category.id)) {
        const parts: string[] = item.category.fully_qualified_type.split(' > ')
        for (let i = 1; i <= parts.length; i++) {
          paths.add(parts.slice(0, i).join(' > '))
        }
      }
    }
    return paths
  })

  const availableCategories = $derived.by(() => {
    if (!index.length) return []
    const candidates = selectedItem
      ? index.filter(
          (item: any) =>
            item.category.depth === selectedItem.category.depth + 1 &&
            item.category.fully_qualified_type.startsWith(
              selectedItem.category.fully_qualified_type + ' > '
            )
        )
      : index.filter((item: any) => item.category.depth === 0)
    if (!availableIdsLoaded) return candidates  // show all until API responds
    if (!validCategoryPaths.size) return []  // loaded but no products with categories
    return candidates.filter((item: any) =>
      validCategoryPaths.has(item.category.fully_qualified_type)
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

  // Dedup concurrent index loads per locale
  let loadPromise: Promise<void> | null = null
  let loadedLocale: string | null = null

  async function loadCategoryIndex(): Promise<void> {
    const loc = $locale
    if (loc === loadedLocale && index.length) return
    if (loc !== loadedLocale) {
      loadPromise = null
      loadedLocale = loc
      index = []
      selectedItem = null
      categoryFilter = ''
    }
    if (!loadPromise) {
      const suffix = LOCALE_MAP[loc] ?? ''
      loadPromise = fetch(`${CDN}/search_index${suffix}.json`)
        .then((r) => r.json())
        .then((data) => { index = data; loadPromise = null })
        .catch(() => { loadPromise = null })
    }
    return loadPromise
  }

  // Reload index when locale changes
  $effect(() => {
    const loc = $locale  // reactive dependency
    if (loc !== loadedLocale) loadCategoryIndex()
  })

  function selectCategory(item: any) {
    selectedItem = item
    categoryFilter = item.category.fully_qualified_type
    loadProducts(1, item.category.fully_qualified_type)
  }

  function clearCategory() {
    selectedItem = null
    categoryFilter = ''
    loadProducts(1, '')
  }

  function setAttrFilter(handle: string, value: string) {
    if (attrFilters[handle] === value) {
      delete attrFilters[handle]
    } else {
      attrFilters[handle] = value
    }
    loadProducts(1)
  }

  function clearAttrFilters() {
    attrFilters = {}
    loadProducts(1)
  }

  function findInTree(cats: SiteCategory[] | null | undefined, id: string): SiteCategory | null {
    for (const c of (cats ?? [])) {
      if (c.id === id) return c
      const found = findInTree(c.children ?? [], id)
      if (found) return found
    }
    return null
  }

  function drillIntoCustomCat(cat: SiteCategory) {
    customCatPath = [...customCatPath, cat.id]
    loadProducts(1)
  }

  function navToCustomCatLevel(levelIndex: number) {
    customCatPath = customCatPath.slice(0, levelIndex + 1)
    loadProducts(1)
  }

  function clearCustomCatFilter() {
    customCatPath = []
    loadProducts(1)
  }

  async function loadProducts(pg = currentPage, catId = categoryFilter) {
    const requestId = ++latestRequest
    load = false
    loadError = false
    currentPage = pg
    const catParam = catId ? `&category_path=${encodeURIComponent(catId)}` : ''
    const customCatParam = customCatFilter ? `&custom_cat_id=${customCatFilter}` : ''
    const attrParams = Object.entries(attrFilters)
      .filter(([, v]) => v)
      .map(([k, v]) => `&attr[${encodeURIComponent(k)}]=${encodeURIComponent(v)}`)
      .join('')
    try {
      const res = await apiGet<ProductsResponse>(`/api/products?page=${pg}&limit=${limit}${catParam}${customCatParam}${attrParams}`)
      if (requestId !== latestRequest) return
      if (res.success && res.result) {
        products = res.result.products || []
        total = res.result.total || 0
        load = true
      } else {
        loadError = true
      }
    } catch {
      if (requestId === latestRequest) loadError = true
    }
  }

  function handlePageChange(pg: number) {
    loadProducts(pg)
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  onMount(async () => {
    // Load available category IDs, taxonomy index, filters, and custom category groups in parallel
    const [catRes, filtersRes, customCatRes] = await Promise.all([
      apiGet<{ category_ids: string[] }>('/api/categories'),
      apiGet<ProductFilterDef[]>('/api/products/filters'),
      apiGet<{ groups: CategorySystemGroup[] }>('/api/category-systems'),
      loadCategoryIndex(),
    ])
    if (catRes.success && catRes.result?.category_ids) {
      availableIds = new Set(catRes.result.category_ids)
    }
    if (filtersRes.success && Array.isArray(filtersRes.result)) {
      filters = filtersRes.result
    }
    console.debug('[cat] customCatRes raw', customCatRes)
    if (customCatRes.success && Array.isArray(customCatRes.result?.groups)) {
      customCatGroups = customCatRes.result.groups
      console.debug('[cat] groups loaded', customCatGroups.length, JSON.stringify(customCatGroups.map(g => ({id:g.id,name:g.name,cats:g.categories?.length}))))
    } else {
      console.debug('[cat] groups load failed or empty', customCatRes)
    }
    availableIdsLoaded = true

    const urlCategoryPath = page.url?.searchParams?.get('category_path') ?? ''
    if (urlCategoryPath) {
      categoryFilter = urlCategoryPath
      const item = index.find((i: any) => i.category.fully_qualified_type === urlCategoryPath)
      if (item) selectedItem = item
      await loadProducts(1, urlCategoryPath)
    } else {
      await loadProducts()
    }
  })
</script>

<section class="min-h-screen bg-white px-4 py-12 sm:px-6 lg:px-8">
  <div class="mx-auto max-w-screen-xl">
    <!-- Category navigation -->
    <div class="mb-8">
      {#if selectedItem}
        <nav class="mb-3 flex flex-wrap items-center gap-1 text-xs font-black uppercase tracking-wider">
          <button
            onclick={clearCategory}
            class="border-2 border-black px-2 py-0.5 hover:bg-black hover:text-white"
          >
            ✕ All
          </button>
          {#each breadcrumbs as crumb (crumb.category.id)}
            <span class="text-gray-400">/</span>
            <button
              onclick={() => selectCategory(crumb)}
              class="border-2 px-2 py-0.5"
              class:border-black={crumb.category.id !== selectedItem?.category.id}
              class:hover:bg-yellow-300={crumb.category.id !== selectedItem?.category.id}
              class:bg-black={crumb.category.id === selectedItem?.category.id}
              class:text-white={crumb.category.id === selectedItem?.category.id}
              class:border-transparent={crumb.category.id === selectedItem?.category.id}
            >
              {crumb.category.name}
            </button>
          {/each}
        </nav>
      {/if}

      {#if availableCategories.length > 0}
        <div class="flex flex-wrap gap-2">
          {#each availableCategories as cat (cat.category.id)}
            <button
              onclick={() => selectCategory(cat)}
              class="border-2 border-black px-3 py-1 text-xs font-black uppercase tracking-wide hover:bg-yellow-300"
            >
              {cat.category.name}
            </button>
          {/each}
        </div>
      {/if}
    </div>

    {#each customCatGroups as group (group.id)}
      {@const groupCats = group.categories ?? []}
      {@const ownsPath = customCatPath.length === 0 || findInTree(groupCats, customCatPath[0]) !== null}
      {@const currentCats = customCatPath.length > 0 && ownsPath
        ? (findInTree(groupCats, customCatPath[customCatPath.length - 1])?.children ?? [])
        : groupCats}
      {#if customCatPath.length > 0 && ownsPath}
        <nav class="mb-4 flex flex-wrap items-center gap-1 text-xs font-black uppercase tracking-wider">
          <button onclick={clearCustomCatFilter} class="border-2 border-black px-2 py-0.5 hover:bg-black hover:text-white">✕ All</button>
          {#each customCatPath as pathId, i (pathId)}
            {@const cat = findInTree(groupCats, pathId)}
            {#if cat}
              <span class="text-gray-400">/</span>
              <button
                onclick={() => navToCustomCatLevel(i)}
                class="border-2 px-2 py-0.5 {i === customCatPath.length - 1 ? 'bg-black text-white border-transparent' : 'border-black hover:bg-yellow-300'}"
              >{cat.name}</button>
            {/if}
          {/each}
        </nav>
      {/if}
      {#if currentCats.length > 0}
        <div class="mb-4 flex flex-wrap gap-2">
          {#each currentCats as cat (cat.id)}
            <button
              onclick={() => drillIntoCustomCat(cat)}
              class="border-2 border-black px-3 py-1 text-xs font-black uppercase tracking-wide hover:bg-yellow-300"
            >{cat.name}</button>
          {/each}
        </div>
      {/if}
    {/each}

    {#if filters.length > 0}
      <div class="mb-6 flex flex-wrap items-center gap-3">
        {#each filters as filterDef (filterDef.handle)}
          <div class="flex flex-wrap items-center gap-1">
            <span class="text-xs font-black uppercase tracking-wider text-zinc-500">{filterDef.title}:</span>
            {#each filterDef.values as val (val)}
              <button
                onclick={() => setAttrFilter(filterDef.handle, val)}
                class="border-2 px-2 py-0.5 text-xs font-bold uppercase tracking-wide transition-colors {attrFilters[filterDef.handle] === val ? 'border-black bg-black text-white' : 'border-zinc-300 hover:border-black'}"
              >{val}</button>
            {/each}
          </div>
        {/each}
        {#if Object.keys(attrFilters).length > 0}
          <button onclick={clearAttrFilters} class="text-xs font-bold text-zinc-400 underline hover:text-black">{t('home.clearFilters')}</button>
        {/if}
      </div>
    {/if}

    {#if load && products.length > 0}
      <div class="mb-12 text-center">
        <h2 class="mb-4 text-4xl font-black tracking-tighter text-black uppercase sm:text-5xl">{t('home.products')}</h2>
        <div class="mx-auto h-1 w-32 bg-black"></div>
      </div>

      <ul class="grid gap-8 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
        {#each products as product, i (product.id)}
          <ProductCard {product} index={i} />
        {/each}
      </ul>

      {#if total > 0}
        <Pagination {currentPage} totalPages={Math.ceil(total / limit)} onPageChange={handlePageChange} />
      {/if}
    {:else if load}
      <div class="py-20 text-center">
        <div class="inline-block border-4 border-black bg-white px-8 py-6">
          <p class="text-2xl font-black tracking-wider text-black uppercase">{t('home.noProductsFound')}</p>
        </div>
      </div>
    {:else if loadError}
      <div class="py-20 text-center">
        <div class="inline-block border-4 border-black bg-red-100 px-8 py-6">
          <p class="text-xl font-black tracking-wider text-black uppercase">{t('common.error') || 'Failed to load products'}</p>
        </div>
      </div>
    {:else}
      <div class="py-20 text-center">
        <div class="inline-block border-4 border-black bg-yellow-300 px-8 py-6">
          <p class="text-xl font-black tracking-wider text-black uppercase">{t('home.loading')}</p>
        </div>
      </div>
    {/if}
  </div>
</section>
