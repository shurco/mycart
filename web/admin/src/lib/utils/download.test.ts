import { describe, it, expect, vi, beforeEach } from 'vitest'
import { downloadBlob } from './download'

const mockObjectUrl = 'blob:mock-url'

beforeEach(() => {
  vi.stubGlobal('URL', {
    createObjectURL: vi.fn(() => mockObjectUrl),
    revokeObjectURL: vi.fn()
  })

  const mockAnchor = {
    href: '',
    download: '',
    click: vi.fn()
  }
  vi.spyOn(document, 'createElement').mockReturnValue(mockAnchor as unknown as HTMLElement)
  vi.spyOn(document.body, 'appendChild').mockImplementation(() => mockAnchor as unknown as Node)
  vi.spyOn(document.body, 'removeChild').mockImplementation(() => mockAnchor as unknown as Node)
})

describe('downloadBlob', () => {
  it('fetches with Bearer token and triggers download', async () => {
    const mockBlob = new Blob(['data'], { type: 'application/octet-stream' })
    global.fetch = vi.fn().mockResolvedValue({
      ok: true,
      blob: () => Promise.resolve(mockBlob)
    })

    await downloadBlob('/api/_/products/p1/digital/f1/download', 'asset.zip', 'tok123')

    expect(fetch).toHaveBeenCalledWith('/api/_/products/p1/digital/f1/download', {
      headers: { Authorization: 'Bearer tok123' }
    })
    expect(URL.createObjectURL).toHaveBeenCalledWith(mockBlob)
    const anchor = document.createElement('a') as any
    expect(anchor.click).toHaveBeenCalled()
    expect(URL.revokeObjectURL).toHaveBeenCalledWith(mockObjectUrl)
  })

  it('fetches without Authorization when token is null', async () => {
    global.fetch = vi.fn().mockResolvedValue({
      ok: true,
      blob: () => Promise.resolve(new Blob())
    })

    await downloadBlob('/api/_/products/p1/digital/f1/download', 'asset.zip', null)

    expect(fetch).toHaveBeenCalledWith('/api/_/products/p1/digital/f1/download', {
      headers: {}
    })
  })

  it('throws on non-ok response', async () => {
    global.fetch = vi.fn().mockResolvedValue({ ok: false, status: 401 })

    await expect(
      downloadBlob('/api/_/products/p1/digital/f1/download', 'asset.zip', 'tok')
    ).rejects.toThrow('401')
  })

  it('propagates network errors', async () => {
    global.fetch = vi.fn().mockRejectedValue(new Error('Network error'))

    await expect(
      downloadBlob('/api/_/products/p1/digital/f1/download', 'asset.zip', 'tok')
    ).rejects.toThrow('Network error')
  })
})
