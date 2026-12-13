import { redirect } from '@sveltejs/kit'
import { browser } from '$app/environment'
import { base } from '$app/paths'
import { get } from 'svelte/store'
import { accessToken } from '$lib/stores/auth'
import type { LayoutLoad } from './$types'

export const load: LayoutLoad = async ({ url, fetch }) => {
  const pathname = url.pathname

  if (pathname.endsWith('/signin') || pathname.endsWith('/install')) {
    return {}
  }

  if (!browser) {
    return {}
  }

  // Check install status before auth.
  try {
    const statusResponse = await fetch('/api/install/status', {
      method: 'GET',
      credentials: 'include'
    })
    if (statusResponse.ok) {
      const statusData = await statusResponse.json()
      if (!statusData?.result?.installed) {
        throw redirect(302, `${base}/install`)
      }
    }
  } catch (error) {
    if (error && typeof error === 'object' && 'status' in error && (error as any).status === 302) {
      throw error
    }
  }

  // If the in-memory access token is still present (same-tab navigation),
  // skip the round-trip to the refresh endpoint.
  if (get(accessToken)) {
    return {}
  }

  // Page reload or first visit: attempt a silent token refresh. The browser
  // attaches the HttpOnly refresh cookie automatically (credentials: include).
  try {
    const res = await fetch('/api/sign/refresh', {
      method: 'POST',
      credentials: 'include'
    })
    if (res.ok) {
      const data = await res.json()
      if (data?.success && data?.result?.access_token) {
        accessToken.set(data.result.access_token)
        return {}
      }
    }
  } catch {}

  throw redirect(302, `${base}/signin`)
}
