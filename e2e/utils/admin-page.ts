import { Page } from 'patchright'

import { ADMIN_EMAIL, ADMIN_PASSWORD, sessionTokens, updateRefreshToken } from './api'

/**
 * Captures the rotated refresh cookie after a successful admin page load and
 * updates the shared session cache. Call this after waitForLoadState so the
 * next test injects a still-valid token.
 */
export async function captureRotatedToken(page: Page, baseURL: string): Promise<void> {
  if (page.url().includes('/_/signin')) return
  const cookies = await page.context().cookies()
  const refreshCookie = cookies.find(c => c.name === 'token')
  if (refreshCookie) {
    updateRefreshToken(baseURL, refreshCookie.value)
  }
}

/**
 * Hands the suite's admin session to a page, so the admin panel opens without
 * the sign-in form.
 *
 * The admin SPA uses a hybrid JWT scheme: access token in JS memory, refresh
 * token in an HttpOnly cookie scoped to /api/sign/refresh. The layout's load
 * function calls POST /api/sign/refresh on every page load to silently restore
 * the access token from the refresh cookie, so injecting the refresh cookie
 * here is enough — the SPA handles the rest automatically.
 *
 * The refresh endpoint uses token rotation, so each call invalidates the
 * injected token and replaces it with a new one. The load listener below
 * captures that rotated cookie and updates the shared session cache so the
 * next test injects a still-valid token.
 */
export async function useAdminSession(page: Page, baseURL: string): Promise<void> {
  const { refreshToken } = await sessionTokens(baseURL)
  if (refreshToken) {
    const { hostname } = new URL(baseURL)
    await page.context().addCookies([{
      name: 'token',
      value: refreshToken,
      domain: hostname,
      path: '/api/sign/refresh',
      httpOnly: true,
      sameSite: 'Strict',
    }])
  }

}

/**
 * Signs the admin panel in when the browser landed on the sign-in page.
 *
 * Used where the sign-in form is the thing under test, or where the server
 * belongs to the test rather than to the suite: the admin SPA redirects to
 * `/_/signin` whenever the session cookie is missing.
 */
export async function signInIfNeeded(page: Page, email = ADMIN_EMAIL, password = ADMIN_PASSWORD): Promise<void> {
  if (!page.url().includes('/_/signin')) {
    return
  }

  await page.locator('input[name="email"], input[type="email"]').fill(email)
  await page.locator('input[name="password"], input[type="password"]').fill(password)
  await page.locator('button[type="submit"]').click()
  await page.waitForURL('/_/**', { timeout: 10000 })
}
