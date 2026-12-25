<script lang="ts">
  import { onMount } from 'svelte'
  import Main from '$lib/layouts/Main.svelte'
  import { FormButton, FormInput, FormToggle, PageHeader, PageState, Section } from '$lib/components'
  import { loadSettings, saveSettings } from '$lib/utils/settingsHelpers'
  import { apiGet, apiPost, showMessage } from '$lib/utils'
  import { translate } from '$lib/i18n'

  let t = $derived($translate)

  interface S3Settings {
    s3_enabled: boolean
    s3_endpoint: string
    s3_region: string
    s3_bucket: string
    s3_access_key: string
    s3_secret_key: string
    s3_public_url: string
  }

  let formData = $state<S3Settings>({
    s3_enabled: false,
    s3_endpoint: '',
    s3_region: 'us-east-1',
    s3_bucket: '',
    s3_access_key: '',
    s3_secret_key: '',
    s3_public_url: ''
  })
  let loading = $state(true)
  let testing = $state(false)

  onMount(async () => {
    formData = await loadSettings<S3Settings>('storage', formData)
    loading = false
  })

  async function handleSubmit() {
    await saveSettings('storage', formData)
  }

  async function handleTest() {
    testing = true
    const res = await apiPost('/api/_/test/storage')
    testing = false
    if (res?.success === false) {
      showMessage(res.message || t('settings.failedToSaveSettings'), 'connextError')
    } else {
      showMessage(res?.message || t('settings.s3TestConnection'), 'connextSuccess')
    }
  }

  let syncStatus = $state<{ gallery: number; description: number } | null>(null)
  let checking = $state(false)
  let syncing = $state(false)

  async function handleCheckSync() {
    checking = true
    const res = await apiGet('/api/_/image/sync/status')
    checking = false
    if (res?.success === false) {
      showMessage(res.message || t('settings.failedToSaveSettings'), 'connextError')
    } else {
      syncStatus = res?.result ?? null
    }
  }

  async function handleRunSync() {
    syncing = true
    const res = await apiPost('/api/_/image/sync')
    syncing = false
    if (res?.success === false) {
      showMessage(res.message || t('settings.failedToSaveSettings'), 'connextError')
    } else {
      showMessage(res?.message || t('settings.s3SyncResult'), 'connextSuccess')
      syncStatus = null
    }
  }
</script>

<Main>
  <PageHeader title={t('settings.s3')} />

  {#if loading}
    <PageState kind="loading" />
  {:else}
    <Section title={t('settings.s3')}>
      <form onsubmit={(e) => { e.preventDefault(); handleSubmit() }} class="max-w-2xl space-y-6">
        <div class="flex items-center justify-between gap-4">
          <div>
            <h3>{t('settings.s3Enabled')}</h3>
          </div>
          <FormToggle id="s3-enabled" bind:value={formData.s3_enabled} label={t('settings.s3Enabled')} />
        </div>

        <FormInput
          title={t('settings.s3Endpoint')}
          placeholder="https://s3.amazonaws.com"
          ico="globe-alt"
          bind:value={formData.s3_endpoint}
        />

        <FormInput
          title={t('settings.s3Region')}
          placeholder="us-east-1"
          ico="map-pin"
          bind:value={formData.s3_region}
        />

        <FormInput
          title={t('settings.s3Bucket')}
          ico="archive-box"
          bind:value={formData.s3_bucket}
        />

        <FormInput
          title={t('settings.s3AccessKey')}
          ico="key"
          bind:value={formData.s3_access_key}
        />

        <FormInput
          type="password"
          title={t('settings.s3SecretKey')}
          ico="lock-closed"
          bind:value={formData.s3_secret_key}
        />

        <FormInput
          title={t('settings.s3PublicUrl')}
          placeholder="https://my-bucket.s3.us-east-1.amazonaws.com"
          ico="link"
          bind:value={formData.s3_public_url}
        />

        <div class="flex gap-3 pt-4">
          <FormButton type="submit" name={t('common.save')} variant="primary" />
          <FormButton
            type="button"
            name={t('settings.s3TestConnection')}
            variant="secondary"
            disabled={testing}
            onclick={handleTest}
          />
        </div>
      </form>
    </Section>

    <Section title={t('settings.s3SyncTitle')}>
      <div class="max-w-2xl space-y-4">
        <p class="text-sm text-gray-500">{t('settings.s3SyncDesc')}</p>
        {#if syncStatus}
          <p class="text-sm">
            Gallery: {syncStatus.gallery} unsynced · Description: {syncStatus.description} unsynced
          </p>
        {/if}
        <div class="flex gap-3">
          <FormButton
            type="button"
            name={t('settings.s3CheckSync')}
            variant="secondary"
            disabled={checking}
            onclick={handleCheckSync}
          />
          <FormButton
            type="button"
            name={t('settings.s3RunSync')}
            variant="primary"
            disabled={syncing}
            onclick={handleRunSync}
          />
        </div>
      </div>
    </Section>
  {/if}
</Main>
