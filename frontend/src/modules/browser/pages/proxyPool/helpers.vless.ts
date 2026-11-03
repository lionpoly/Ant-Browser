import type { ClashProxy } from './helpers.types'

const VLESS_URI_PATTERN = /^vless:\/\//i

function firstQueryValue(params: URLSearchParams, ...keys: string[]): string {
  for (const key of keys) {
    const value = (params.get(key) || '').trim()
    if (value) return value
  }
  return ''
}

function queryBool(params: URLSearchParams, ...keys: string[]): boolean {
  return keys.some((key) => ['1', 'true', 'yes'].includes((params.get(key) || '').trim().toLowerCase()))
}

function safeDecode(value: string): string {
  try {
    return decodeURIComponent(value)
  } catch {
    return value
  }
}

export function isVlessURIList(raw: string): boolean {
  return raw.split(/\r?\n/).some((line) => VLESS_URI_PATTERN.test(line.trim()))
}

// 与后端 proxy.VlessURIToClashNode 保持一致
export function vlessURIToClashProxy(raw: string, index: number): ClashProxy {
  const label = `第 ${index + 1} 行`
  let parsed: URL
  try {
    parsed = new URL(raw.trim())
  } catch {
    throw new Error(`${label} vless 链接格式无效`)
  }
  const server = parsed.hostname.replace(/^\[(.*)\]$/, '$1')
  const port = Number(parsed.port)
  const uuid = safeDecode(parsed.username)
  if (!server || !Number.isInteger(port) || port < 1 || port > 65535 || !uuid) {
    throw new Error(`${label} vless 链接缺少地址、端口或 UUID`)
  }

  const name = safeDecode(parsed.hash.replace(/^#/, '')).trim() || `${parsed.hostname}:${port}`
  const proxy: ClashProxy = { name, type: 'vless', server, port, uuid }
  const params = parsed.searchParams
  const flow = firstQueryValue(params, 'flow')
  if (flow) proxy.flow = flow

  const security = firstQueryValue(params, 'security').toLowerCase()
  if (security === 'tls' || security === 'reality') {
    proxy.tls = true
    const sni = firstQueryValue(params, 'sni', 'peer', 'servername')
    if (sni) proxy.servername = sni
    const fingerprint = firstQueryValue(params, 'fp', 'client-fingerprint', 'fingerprint')
    if (fingerprint) proxy['client-fingerprint'] = fingerprint
    const alpn = firstQueryValue(params, 'alpn').split(',').map((item) => item.trim()).filter(Boolean)
    if (alpn.length) proxy.alpn = alpn
    if (queryBool(params, 'insecure', 'allowInsecure')) proxy['skip-cert-verify'] = true
  }
  if (security === 'reality') {
    const realityOpts: Record<string, string> = {}
    const publicKey = firstQueryValue(params, 'pbk', 'public-key', 'publicKey')
    if (publicKey) realityOpts['public-key'] = publicKey
    const shortId = firstQueryValue(params, 'sid', 'short-id', 'shortId')
    if (shortId) realityOpts['short-id'] = shortId
    proxy['reality-opts'] = realityOpts
  }

  const network = firstQueryValue(params, 'type', 'network').toLowerCase()
  if (network === 'ws') {
    proxy.network = 'ws'
    const wsOpts: Record<string, unknown> = {}
    const path = params.get('path') || ''
    if (path) wsOpts.path = path
    const host = firstQueryValue(params, 'host')
    if (host) wsOpts.headers = { Host: host }
    if (Object.keys(wsOpts).length) proxy['ws-opts'] = wsOpts
  } else if (network === 'grpc') {
    proxy.network = 'grpc'
    const serviceName = firstQueryValue(params, 'serviceName', 'service-name')
    if (serviceName) proxy['grpc-opts'] = { 'grpc-service-name': serviceName }
  } else if (network && network !== 'tcp' && network !== 'none') {
    throw new Error(`${label} 暂不支持 vless 传输方式: ${network}`)
  }
  return proxy
}

export function parseVlessURIList(raw: string): ClashProxy[] {
  const proxies: ClashProxy[] = []
  raw.split(/\r?\n/).forEach((line, index) => {
    const text = line.trim()
    if (!text) return
    if (!VLESS_URI_PATTERN.test(text)) {
      throw new Error(`第 ${index + 1} 行不是 vless:// 链接，链接与 YAML 请勿混用`)
    }
    proxies.push(vlessURIToClashProxy(text, index))
  })
  return proxies
}
