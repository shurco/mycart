<script lang="ts">
  import { onMount } from 'svelte'
  import { FormButton, FormTextarea, PageState } from '$lib/components'
  import { apiPut, loadData, showMessage } from '$lib/utils'
  import { translate } from '$lib/i18n'

  // Reactive translation function
  let t = $derived($translate)

  interface Props {
    onclose?: () => void
  }
  let { onclose }: Props = $props()

  let config = $state('')
  let loading = $state(true)

  onMount(async () => {
    const res = await loadData<{ config: string }>('/api/_/settings/waf/config')
    config = res?.config ?? ''
    loading = false
  })

  async function handleSubmit() {
    // A rejected file is reported by the API with the engine's own message and
    // nothing is saved, so the text stays in the box to be fixed.
    const res = await apiPut('/api/_/settings/waf/config', { config })
    if (res.success) {
      showMessage(t('waf.configSaved'), 'connextSuccess')
      onclose?.()
    } else {
      showMessage(res.message || t('common.failedToSaveData'), 'connextError')
    }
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
    class="max-w-4xl space-y-4"
  >
    <p class="text-gray-500">{t('waf.configDesc')}</p>
    <FormTextarea id="waf-config" title={t('waf.configTitle')} bind:value={config} rows={24} />
    <div class="pt-4">
      <FormButton type="submit" name={t('common.save')} variant="primary" />
    </div>
  </form>
{/if}
