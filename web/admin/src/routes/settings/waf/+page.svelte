<script lang="ts">
  import Main from '$lib/layouts/Main.svelte'
  import { Chip, ChipGroup, PageHeader } from '$lib/components'
  import { translate } from '$lib/i18n'
  import WafGeneral from './WafGeneral.svelte'
  import WafConfig from './WafConfig.svelte'
  import WafIpList from './WafIpList.svelte'

  // Reactive translation function
  let t = $derived($translate)

  type Tab = 'general' | 'config' | 'block' | 'allow'
  let tab = $state<Tab>('general')
</script>

<Main>
  <PageHeader title={t('waf.title')} />

  <ChipGroup class="mb-5">
    <Chip active={tab === 'general'} onclick={() => (tab = 'general')}>{t('waf.tabGeneral')}</Chip>
    <Chip active={tab === 'config'} onclick={() => (tab = 'config')}>{t('waf.tabConfig')}</Chip>
    <Chip active={tab === 'block'} onclick={() => (tab = 'block')}>{t('waf.tabBlock')}</Chip>
    <Chip active={tab === 'allow'} onclick={() => (tab = 'allow')}>{t('waf.tabAllow')}</Chip>
  </ChipGroup>

  {#if tab === 'general'}
    <WafGeneral />
  {:else if tab === 'config'}
    <WafConfig />
  {:else}
    {#key tab}
      <WafIpList kind={tab} />
    {/key}
  {/if}
</Main>
