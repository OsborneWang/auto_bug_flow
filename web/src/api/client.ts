export class ApiError extends Error {
  status: number
  code: string
  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

interface RequestOptions {
  method?: string
  body?: any
  signal?: AbortSignal
}

export async function api<T = any>(path: string, opts: RequestOptions = {}): Promise<T> {
  const method = (opts.method || 'GET').toUpperCase()
  const headers: Record<string, string> = { Accept: 'application/json' }
  let body: BodyInit | undefined
  if (opts.body !== undefined) {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(opts.body)
  } else if (method !== 'GET' && method !== 'HEAD') {
    headers['Content-Type'] = 'application/json'
    body = '{}'
  }
  let res: Response
  try {
    res = await fetch('/api/v1' + path, { method, headers, body, credentials: 'same-origin', signal: opts.signal })
  } catch (e: any) {
    if (e?.name === 'AbortError') throw e
    throw new ApiError(0, 'network_error', '无法连接服务器，请检查网络或服务状态')
  }
  const text = await res.text()
  let data: any = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = null
    }
  }
  if (!res.ok) {
    if (res.status === 401 && !path.startsWith('/auth/login')) {
      window.dispatchEvent(new CustomEvent('bugflow:unauthorized'))
    }
    const err = data?.error
    throw new ApiError(res.status, err?.code || 'error', err?.message || `请求失败（HTTP ${res.status}）`)
  }
  return data as T
}

export function assetUrl(path: string): string {
  return `/api/v1${path}`
}
