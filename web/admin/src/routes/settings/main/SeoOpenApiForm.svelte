<script lang="ts">
  import { DrawerHeader, DrawerFooter, FormToggle, FormTextarea } from '$lib/components'
  import { translate } from '$lib/i18n'
  import { apiGet } from '$lib/utils/api'

  let t = $derived($translate)

  let { settings = $bindable(), onsubmit, onclose }: {
    settings: any
    onsubmit: () => void
    onclose: () => void
  } = $props()

  async function resetDefault() {
    const res = await apiGet('/api/_/seo/defaults')
    const defaults = res.result ?? {}
    settings.openapi_include = ''
    settings.openapi_exclude = defaults.openapi_exclude || ''
  }
</script>

<DrawerHeader title="OpenAPI / Swagger" />
<form onsubmit={(e) => { e.preventDefault(); onsubmit() }} class="space-y-4">
  <FormToggle id="openapi-enabled" label={t('settings.enableOpenAPI')} bind:value={settings.openapi_enabled} />
  <p class="text-xs text-gray-600 dark:text-gray-400 -mt-2">
    {t('settings.viewSwaggerUI')}: <a href="/_/swagger/" target="_blank" class="text-blue-600 dark:text-blue-400 hover:underline">/_/swagger/</a><br/>
    OpenAPI spec: <a href="/swagger.json" target="_blank" class="text-blue-600 dark:text-blue-400 hover:underline">/swagger.json</a>
  </p>
  <FormTextarea id="openapi-include" title={t('settings.openAPIInclude')} rows={4} bind:value={settings.openapi_include} placeholder="" />
  <FormTextarea id="openapi-exclude" title={t('settings.openAPIExclude')} rows={6} bind:value={settings.openapi_exclude} placeholder="/api/_/*&#10;/api/install*&#10;/api/customer/*" />

  <DrawerFooter {onclose} submitLabel={t('common.save')} ondelete={resetDefault} deleteLabel={t('settings.resetToDefault')} actionVariant="default" />
</form>
