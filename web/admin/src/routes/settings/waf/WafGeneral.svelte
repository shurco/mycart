<script lang="ts">
  import { onMount } from 'svelte'
  import { FormButton, FormInput, FormSelect, FormToggle, PageState } from '$lib/components'
  import { apiGet, loadSettings, saveSettings } from '$lib/utils'
  import { translate } from '$lib/i18n'

  // Reactive translation function
  let t = $derived($translate)

  interface WafSettings {
    enabled: boolean
    mode: string
    crs: string
    paranoia: number
    refresh_hours: number
  }

  interface WafStatus {
    active: boolean
    error?: string
    loaded_at: number
    crs_version: string
    crs_lts_version: string
    disabled_by_env: boolean
  }

  // Selects and inputs bind strings; the numbers are converted on save.
  let enabled = $state(false)
  let mode = $state('detection')
  let crs = $state('latest')
  let paranoia = $state('1')
  let refreshHours = $state('24')
  let status = $state<WafStatus | null>(null)
  let formErrors = $state<Record<string, string>>({})
  let loading = $state(true)

  let modeOptions = $derived({ detection: t('waf.modeDetection'), block: t('waf.modeBlock') })
  let crsOptions = $derived({
    latest: `${t('waf.crsLatest')} (${status?.crs_version ?? ''})`,
    lts: `${t('waf.crsLts')} (${status?.crs_lts_version ?? ''})`
  })
  const paranoiaOptions = { '1': '1', '2': '2', '3': '3', '4': '4' }

  async function loadStatus() {
    const res = await apiGet<WafStatus>('/api/_/settings/waf/status')
    status = res.success ? (res.result ?? null) : null
  }

  onMount(async () => {
    const s = await loadSettings<Partial<WafSettings>>('waf', {})
    enabled = !!s.enabled
    mode = s.mode || 'detection'
    crs = s.crs || 'latest'
    paranoia = String(s.paranoia || 1)
    refreshHours = String(s.refresh_hours || 24)
    await loadStatus()
    loading = false
  })

  async function handleSubmit() {
    formErrors = {}
    const hours = Number(refreshHours)
    if (!Number.isInteger(hours) || hours < 1 || hours > 720) {
      formErrors.refresh = t('waf.refreshInvalid')
      return
    }

    await saveSettings<WafSettings>('waf', {
      enabled,
      mode,
      crs,
      paranoia: Number(paranoia),
      refresh_hours: hours
    })
    await loadStatus()
  }
</script>

{#if loading}
  <PageState kind="loading" />
{:else}
  <form
    onsubmit={(e) => {
      e.preventDefault()
      handleSubmit()
    }}
    class="max-w-2xl space-y-4"
  >
    {#if status?.disabled_by_env}
      <div class="notice notice-warning">{t('waf.disabledByEnv')}</div>
    {:else if status?.error}
      <div class="notice notice-danger">{t('waf.loadError')}: {status.error}</div>
    {:else if status?.active}
      <div class="notice notice-info">{t('waf.active')}</div>
    {/if}

    <div class="flex items-center justify-between gap-4">
      <div>
        <h3>{t('waf.enabled')}</h3>
        <p class="text-gray-500">{t('waf.enabledDesc')}</p>
      </div>
      <FormToggle id="waf-enabled" bind:value={enabled} />
    </div>

    <FormSelect id="waf-mode" title={t('waf.mode')} options={modeOptions} bind:value={mode} />
    {#if mode === 'block'}
      <div class="notice notice-warning">{t('waf.blockWarning')}</div>
    {:else}
      <p class="text-gray-500">{t('waf.modeDetectionDesc')}</p>
    {/if}

    <FormSelect id="waf-crs" title={t('waf.crs')} options={crsOptions} bind:value={crs} />
    <FormSelect id="waf-paranoia" title={t('waf.paranoia')} options={paranoiaOptions} bind:value={paranoia} />
    <p class="text-gray-500">{t('waf.paranoiaDesc')}</p>

    <FormInput
      id="waf-refresh"
      type="number"
      title={t('waf.refreshHours')}
      bind:value={refreshHours}
      error={formErrors.refresh}
      min={1}
      max={720}
    />

    <div class="pt-4">
      <FormButton type="submit" name={t('common.save')} variant="primary" />
    </div>
  </form>
{/if}
