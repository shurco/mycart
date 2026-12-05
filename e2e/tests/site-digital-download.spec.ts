import { test, expect } from '../fixtures/test.fixture'

/**
 * E2E: Admin uploads a digital file → customer buys → customer downloads
 *
 * Rate-limit note: customer sign-in shares the ten-requests-per-minute limit
 * with admin sign-in and payment. This test uses one sign-in call; keep the
 * total across the whole suite below 10.
 */
test.describe('Site - Digital File Download', () => {
  test('customer can download a purchased digital file', async ({
    page,
    adminApi,
    productList,
    checkout,
  }) => {
    // ── ARRANGE ──────────────────────────────────────────────────────────────

    // The cabinet is off on a fresh install; enable it for this test.
    await adminApi.enableCustomerAccount()

    // Create a free product with a digital file attached.
    const token = Math.random().toString(36).slice(2, 8)
    const product = await adminApi.createProduct({
      name: `E2E Digital ${token}`,
      slug: `e2e-dl-${token}`,
      brief: 'E2E download test product',
      amount: 0,
      digital: { type: 'file' },
    })

    const fileContent = `e2e-payload-${token}`
    const fileName = `e2e-${token}.txt`
    await adminApi.uploadDigital(product.id, fileName, fileContent)

    // Buy the product as a guest using a unique address so the purchase
    // list belongs to this test alone.
    const buyerEmail = `e2e-dl-${token}@example.com`
    const buyerPassword = 'E2ePass1!'

    await productList.goto()
    await productList.waitForProducts()
    await productList.addToCartByName(product.name)
    await checkout.goto()
    await checkout.verifyPageLoaded()
    await checkout.completeCheckout(buyerEmail)

    // Create the customer account with the same address so the purchase
    // shows up in the cabinet.
    await adminApi.signUpCustomer(buyerEmail, buyerPassword)

    // ── ACT ──────────────────────────────────────────────────────────────────

    // Sign in through the storefront form (rate-limited — one call).
    await page.goto('/signin')
    await page.getByLabel(/email/i).fill(buyerEmail)
    await page.getByLabel(/password/i).fill(buyerPassword)
    await page.getByRole('button', { name: /sign in/i }).click()
    await page.waitForURL('/account', { timeout: 10000 })

    // The account page fetches purchases; wait for the product name.
    await expect(page.getByText(product.name)).toBeVisible({ timeout: 10000 })

    // Click the download button and capture the blob download.
    const downloadPromise = page.waitForEvent('download', { timeout: 15000 })
    await page.getByRole('button', { name: 'DOWNLOAD' }).first().click()
    const download = await downloadPromise

    // ── ASSERT ────────────────────────────────────────────────────────────────

    // The file should arrive with the original filename.
    expect(download.suggestedFilename()).toBe(fileName)

    // The download must not be an error page — save and read its first bytes.
    const path = await download.path()
    if (path) {
      const { readFileSync } = await import('node:fs')
      const body = readFileSync(path, 'utf-8').trim()
      expect(body).toBe(fileContent)
    }
  })
})
