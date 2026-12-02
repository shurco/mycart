<script lang="ts">
  import { onMount } from 'svelte'
  import { ActionLink, Badge, FormButton, FormInput, IconButton, PageState } from '$lib/components'
  import { apiGet, apiPost, confirmAction, deleteData, formatDate, handleApiCall, showMessage } from '$lib/utils'
  import { translate } from '$lib/i18n'

  let t = $derived($translate)

  interface PathRule {
    id: string
    path: string
    url: string
    entries: number
    last_ok: number
    last_try: number
    last_error?: string
    rule_id: number
    msg?: string
  }

  interface Lists {
    allow: any[]
    block: any[]
    path_rules: PathRule[]
  }

  interface Props {
    onclose?: () => void
  }

  let { onclose }: Props = $props()

  const base = '/api/_/settings/waf/pathrules'

  let rules = $state<PathRule[]>([])
  let path = $state('')
  let url = $state('')
  let msg = $state('')
  let pathError = $state('')
  let urlError = $state('')
  let loading = $state(true)
  let busy = $state(false)

  async function load() {
    const res = await apiGet<Lists>(base)
    if (res.success && res.result) {
      rules = res.result.path_rules ?? []
    } else {
      showMessage(res.message || t('common.failedToLoadData'), 'connextError')
    }
  }

  onMount(async () => {
    await load()
    loading = false
  })

  async function add() {
    pathError = ''
    urlError = ''
    if (!path.trim() || !path.startsWith('/')) {
      pathError = t('waf.pathLabel')
      return
    }
    if (!/^https?:\/\/[^\s]+$/.test(url.trim())) {
      urlError = t('settings.validUrlRequired')
      return
    }
    busy = true
    const added = await handleApiCall(
      () => apiPost(base, { path: path.trim(), url: url.trim(), msg: msg.trim() || undefined }),
      t('waf.pathRuleAdded')
    )
    busy = false
    if (added) {
      path = ''
      url = ''
      msg = ''
      await load()
    }
  }

  async function remove(rule: PathRule) {
    if (!confirmAction(t('waf.removeConfirm'))) return
    if (await deleteData(`${base}/${rule.id}`, t('waf.pathRuleRemoved'), t('common.failedToDelete'))) {
      await load()
    }
  }

  async function refresh() {
    busy = true
    await handleApiCall(() => apiPost(`${base}/refresh`), t('waf.pathRulesRefreshed'))
    busy = false
    await load()
  }
</script>

{#if loading}
  <PageState kind="loading" />
{:else}
  <div class="max-w-4xl space-y-4">
    <p class="text-gray-500">{t('waf.pathDesc')}</p>

    <form
      onsubmit={(e) => {
        e.preventDefault()
        add()
      }}
      class="space-y-4"
    >
      <FormInput
        id="waf-path-rule-path"
        type="text"
        title={t('waf.pathLabel')}
        bind:value={path}
        error={pathError}
        ico="link"
        placeholder="/admin"
      />
      <FormInput
        id="waf-path-rule-url"
        type="url"
        title={t('waf.listUrl')}
        bind:value={url}
        error={urlError}
        ico="link"
        placeholder="https://example.com/list.txt"
      />
      <FormInput
        id="waf-path-rule-msg"
        type="text"
        title={t('common.message')}
        bind:value={msg}
        placeholder={t('waf.pathRuleAdded')}
      />
      <FormButton type="submit" ico="plus" name={t('common.add')} variant="primary" disabled={busy} />
    </form>

    {#if rules.length === 0}
      <PageState kind="empty" message={t('waf.pathRulesNoRules')} />
    {:else}
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>{t('waf.pathLabel')}</th>
              <th>{t('waf.listUrl')}</th>
              <th>{t('waf.entries')}</th>
              <th>{t('waf.lastUpdate')}</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {#each rules as rule (rule.id)}
              <tr>
                <td>{rule.path}</td>
                <td class="break-all">
                  {rule.url}
                  {#if rule.last_error}
                    <div class="mt-1"><Badge variant="danger">{rule.last_error}</Badge></div>
                  {/if}
                </td>
                <td>{rule.entries}</td>
                <td>{rule.last_ok ? formatDate(rule.last_ok) : t('waf.never')}</td>
                <td>
                  <IconButton ico="trash" label={t('common.delete')} variant="danger" onclick={() => remove(rule)} />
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
