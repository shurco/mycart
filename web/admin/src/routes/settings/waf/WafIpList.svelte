<script lang="ts">
  import { onMount } from 'svelte'
  import { ActionLink, Badge, FormButton, FormInput, IconButton, PageState } from '$lib/components'
  import { apiGet, apiPost, confirmAction, deleteData, formatDate, handleApiCall, showMessage } from '$lib/utils'
  import { translate } from '$lib/i18n'

  // Reactive translation function
  let t = $derived($translate)

  interface Source {
    id: string
    url: string
    entries: number
    last_ok: number
    last_try: number
    last_error?: string
  }

  interface Lists {
    allow: Source[]
    block: Source[]
  }

  interface Props {
    kind: 'allow' | 'block'
    onclose?: () => void
  }

  let { kind }: Props = $props()

  const base = '/api/_/settings/waf/iplists'

  let sources = $state<Source[]>([])
  let url = $state('')
  let urlError = $state('')
  let loading = $state(true)
  let busy = $state(false)

  async function load() {
    const res = await apiGet<Lists>(base)
    if (res.success && res.result) {
      sources = res.result[kind] ?? []
    } else {
      showMessage(res.message || t('common.failedToLoadData'), 'connextError')
    }
  }

  onMount(async () => {
    await load()
    loading = false
  })

  async function add() {
    urlError = ''
    if (!/^https?:\/\/[^\s]+$/.test(url.trim())) {
      urlError = t('settings.validUrlRequired')
      return
    }
    busy = true
    const added = await handleApiCall(() => apiPost(`${base}/${kind}`, { url: url.trim() }), t('waf.listAdded'))
    busy = false
    if (added) {
      url = ''
      await load()
    }
  }

  async function remove(source: Source) {
    if (!confirmAction(t('waf.removeConfirm'))) return
    if (await deleteData(`${base}/${kind}/${source.id}`, t('waf.listRemoved'), t('common.failedToDelete'))) {
      await load()
    }
  }

  async function refresh() {
    busy = true
    await handleApiCall(() => apiPost(`${base}/refresh?kind=${kind}`), t('waf.listRefreshed'))
    busy = false
    await load()
  }
</script>

{#if loading}
  <PageState kind="loading" />
{:else}
  <div class="max-w-4xl space-y-4">
    <p class="text-gray-500">{kind === 'block' ? t('waf.blockDesc') : t('waf.allowDesc')}</p>
    <div class="notice notice-info">{t('waf.allowWins')}</div>

    <form
      onsubmit={(e) => {
        e.preventDefault()
        add()
      }}
      class="flex items-start gap-4"
    >
      <div class="flex-1">
        <FormInput
          id="waf-list-url"
          type="url"
          title={t('waf.listUrl')}
          bind:value={url}
          error={urlError}
          ico="link"
          placeholder="https://example.com/list.txt"
        />
      </div>
      <FormButton type="submit" ico="plus" name={t('common.add')} variant="primary" disabled={busy} />
    </form>

    {#if sources.length === 0}
      <PageState kind="empty" message={t('waf.noLists')} />
    {:else}
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>{t('waf.listUrl')}</th>
              <th>{t('waf.entries')}</th>
              <th>{t('waf.lastUpdate')}</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {#each sources as source (source.id)}
              <tr>
                <td class="break-all">
                  {source.url}
                  {#if source.last_error}
                    <div class="mt-1"><Badge variant="danger">{source.last_error}</Badge></div>
                  {/if}
                </td>
                <td>{source.entries}</td>
                <td>{source.last_ok ? formatDate(source.last_ok) : t('waf.never')}</td>
                <td>
                  <IconButton ico="trash" label={t('common.delete')} variant="danger" onclick={() => remove(source)} />
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div>
        <ActionLink onclick={refresh}>{t('waf.refreshNow')}</ActionLink>
      </div>
    {/if}
  </div>
{/if}
