<script lang="ts">
  import { onMount } from 'svelte'
  import Main from '$lib/layouts/Main.svelte'
  import { Chip, ChipGroup, Drawer, FormToggle, PageHeader, Section } from '$lib/components'
  import { translate } from '$lib/i18n'
  import { DRAWER_CLOSE_DELAY_MS } from '$lib/constants/ui'
  import { createDelayedReset } from '$lib/utils/delayedReset'
  import { apiGet, apiUpdate, formatDate, showMessage } from '$lib/utils'
  import WafGeneral from './WafGeneral.svelte'
  import WafConfig from './WafConfig.svelte'
  import WafIpList from './WafIpList.svelte'
  import WafPathRules from './WafPathRules.svelte'
  import WafReview from './WafReview.svelte'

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
    crs_version: string
    crs_lts_version: string
    loaded_at: number
  }

  type DrawerMode = 'general' | 'config' | 'block' | 'allow' | 'pathrules'

  let drawerOpen = $state(false)
  let drawerMode = $state<DrawerMode | null>(null)
  let reloadKey = $state(0)
  let settings = $state<WafSettings | null>(null)
  let status = $state<WafStatus | null>(null)
  let loading = $state(true)

  async function loadSettings() {
    const [settingsRes, statusRes] = await Promise.all([
      apiGet<WafSettings>('/api/_/settings/waf'),
      apiGet<WafStatus>('/api/_/settings/waf/status')
    ])
    if (settingsRes.success && settingsRes.result) {
      settings = settingsRes.result
    }
    if (statusRes.success && statusRes.result) {
      status = statusRes.result
    }
    loading = false
  }

  async function toggleEnabled() {
    if (!settings) return
    const newEnabled = !settings.enabled
    const res = await apiUpdate('/api/_/settings/waf', { ...settings, enabled: newEnabled })
    // Always reload: a 422 means "saved, WAF failed to load" — the DB has the
    // new value and the toggle must reflect it, not snap back.
    await loadSettings()
    reloadKey += 1
    if (res.success) {
      showMessage(t('waf.statusUpdated'), 'connextSuccess')
    } else {
      showMessage(res.message || t('waf.loadError'), 'connextError')
    }
  }

  function openDrawer(mode: DrawerMode) {
    drawerMode = mode
    drawerOpen = true
  }

  const resetDrawer = createDelayedReset(DRAWER_CLOSE_DELAY_MS)

  function closeDrawer() {
    drawerOpen = false
    reloadKey += 1
    resetDrawer(() => {
      drawerMode = null
    })
  }

  onMount(loadSettings)

</script>

<Main>
  <PageHeader title={t('waf.title')} />

  <Section title={t('waf.reviewStatus')}>
    {#if loading}
      <p class="text-sm text-gray-500">{t('common.loading')}</p>
    {:else if settings && status}
      <div class="max-w-2xl space-y-6">
        <div class="flex items-center justify-between gap-4">
          <div>
            <h3>{t('waf.enabled')}</h3>
            <p class="text-sm text-gray-600">{t('waf.enabledToggleDesc')}</p>
          </div>
          <FormToggle id="waf-enabled-toggle" value={status.active} onchange={toggleEnabled} />
        </div>
        {#if status.error}
          <p class="text-sm text-red-600">{status.error}</p>
        {/if}
        <div class="space-y-1 text-sm">
          <p><span class="text-gray-500">{t('waf.status')}:</span> {status.active ? t('waf.statusEnabled') : t('waf.statusDisabled')}</p>
          <p><span class="text-gray-500">{t('waf.mode')}:</span> {settings.mode === 'block' ? t('waf.modeBlock') : t('waf.modeDetection')}</p>
          <p><span class="text-gray-500">{t('waf.ruleset')}:</span> {settings.crs === 'lts' ? `${t('waf.crsLts')} (${status.crs_lts_version})` : `${t('waf.crsLatest')} (${status.crs_version})`}</p>
          <p><span class="text-gray-500">{t('waf.paranoiaLevel')}:</span> {settings.paranoia}</p>
          <p><span class="text-gray-500">{t('waf.refreshInterval')}:</span> {settings.refresh_hours}h</p>
          <p><span class="text-gray-500">{t('waf.loadedAt')}:</span> {status.loaded_at ? formatDate(status.loaded_at) : '—'}</p>
        </div>
      </div>
    {/if}
  </Section>

  <Section title={t('waf.editSettings')}>
    <p class="mb-4 text-sm text-gray-600">
      {t('waf.settingsDesc')}
      <a href="https://github.com/corazawaf/coraza-coreruleset" target="_blank" rel="noopener noreferrer" class="text-green-600 hover:underline">
        Coraza CoreRuleSet
      </a>
    </p>
    <ChipGroup>
      <Chip onclick={() => openDrawer('general')}>{t('waf.tabGeneral')}</Chip>
      <Chip onclick={() => openDrawer('config')}>{t('waf.tabCustomRules')}</Chip>
      <Chip onclick={() => openDrawer('block')}>{t('waf.tabBlock')}</Chip>
      <Chip onclick={() => openDrawer('allow')}>{t('waf.tabAllow')}</Chip>
      <Chip onclick={() => openDrawer('pathrules')}>{t('waf.pathRulesTitle')}</Chip>
    </ChipGroup>
  </Section>

  <WafReview {reloadKey} />
</Main>

{#if drawerOpen}
  <Drawer isOpen={drawerOpen} onclose={closeDrawer} maxWidth="710px">
    {#if drawerMode === 'general'}
      <WafGeneral onclose={closeDrawer} />
    {:else if drawerMode === 'config'}
      <WafConfig onclose={closeDrawer} />
    {:else if drawerMode === 'block'}
      <WafIpList kind="block" onclose={closeDrawer} />
    {:else if drawerMode === 'allow'}
      <WafIpList kind="allow" onclose={closeDrawer} />
    {:else if drawerMode === 'pathrules'}
      <WafPathRules onclose={closeDrawer} />
    {/if}
  </Drawer>
{/if}
