export async function downloadBlob(
  url: string,
  filename: string,
  token: string | null
): Promise<void> {
  const headers: Record<string, string> = token
    ? { Authorization: `Bearer ${token}` }
    : {}
  const res = await fetch(url, { headers })
  if (!res.ok) throw new Error(`${res.status}`)
  const blob = await res.blob()
  const objectUrl = window.URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = objectUrl
  a.download = filename
  document.body.appendChild(a)
  a.click()
  window.URL.revokeObjectURL(objectUrl)
  document.body.removeChild(a)
}
