import { useCallback, useEffect, useRef, useState } from 'react'
import { toast } from '../../../../shared/components'
import { browserProxyCoreDownload, browserProxyCoreStatus } from '../../api'
import type { ProxyCoreDownloadProgress, ProxyCoreStatusResult } from '../../types'
import { Environment, EventsOff, EventsOn } from '../../../../wailsjs/runtime/runtime'
import { resolveCoreDownloadTarget } from '../coreManagement/coreDownloadRecommendation'

// navigator 在 Apple Silicon 上仍报告 MacIntel，只作同步初始值；准确值来自 Wails 运行时。
function defaultProxyCoreTarget(): { goos: string; goarch: string } {
  const target = resolveCoreDownloadTarget(null)
  return { goos: target.platform || 'windows', goarch: target.arch || 'amd64' }
}

async function detectProxyCoreTarget(): Promise<{ goos: string; goarch: string }> {
  const env = await Promise.resolve().then(() => Environment()).catch(() => null)
  const target = resolveCoreDownloadTarget(env)
  const fallback = defaultProxyCoreTarget()
  return { goos: target.platform || fallback.goos, goarch: target.arch || fallback.goarch }
}

export function useProxyCoreDownload() {
  const defaultTarget = defaultProxyCoreTarget()
  const [coreDownloadOpen, setCoreDownloadOpen] = useState(false)
  const [coreDownloadType, setCoreDownloadType] = useState('xray')
  const [coreDownloadGOOS, setCoreDownloadGOOS] = useState(defaultTarget.goos)
  const [coreDownloadGOARCH, setCoreDownloadGOARCH] = useState(defaultTarget.goarch)
  const [coreDownloadProxy, setCoreDownloadProxy] = useState('')
  const [coreDownloadProgress, setCoreDownloadProgress] = useState<ProxyCoreDownloadProgress | null>(null)
  const [currentCoreStatus, setCurrentCoreStatus] = useState<ProxyCoreStatusResult | null>(null)
  const [downloadCoreStatus, setDownloadCoreStatus] = useState<ProxyCoreStatusResult | null>(null)
  const [downloadCoreStatusLoading, setDownloadCoreStatusLoading] = useState(false)
  const downloadCoreStatusRequest = useRef(0)

  const refreshCurrentCoreStatus = useCallback(async (core: string) => {
    const target = await detectProxyCoreTarget()
    const status = await browserProxyCoreStatus(core || 'xray', target.goos, target.goarch)
    setCurrentCoreStatus(status)
    return status
  }, [])

  const refreshDownloadCoreStatus = useCallback(async (
    core = coreDownloadType,
    goos = coreDownloadGOOS,
    goarch = coreDownloadGOARCH,
  ) => {
    const request = ++downloadCoreStatusRequest.current
    setDownloadCoreStatusLoading(true)
    try {
      const status = await browserProxyCoreStatus(core, goos, goarch)
      // 识别架构后会立即重新查询，丢弃先发出但后返回的旧目标结果。
      if (request === downloadCoreStatusRequest.current) setDownloadCoreStatus(status)
      return status
    } finally {
      if (request === downloadCoreStatusRequest.current) setDownloadCoreStatusLoading(false)
    }
  }, [coreDownloadType, coreDownloadGOOS, coreDownloadGOARCH])

  const loadBrowserSettings = useCallback(async () => {
    try {
      await refreshCurrentCoreStatus('xray')
    } catch (error: any) {
      toast.error(error?.message || '读取代理内核状态失败')
    }
  }, [refreshCurrentCoreStatus])

  useEffect(() => {
    const onProgress = (data: ProxyCoreDownloadProgress) => {
      setCoreDownloadProgress(data)
      if (data.phase === 'done') {
        toast.success(data.message || '代理内核已安装')
        void refreshDownloadCoreStatus(data.core, data.goos, data.goarch)
        void refreshCurrentCoreStatus(data.core)
      }
      if (data.phase === 'error') toast.error(data.message || '代理内核下载失败')
    }
    EventsOn('proxy-core:download:progress', onProgress)
    return () => EventsOff('proxy-core:download:progress')
  }, [refreshCurrentCoreStatus, refreshDownloadCoreStatus])

  useEffect(() => {
    if (coreDownloadOpen) void refreshDownloadCoreStatus(coreDownloadType, coreDownloadGOOS, coreDownloadGOARCH)
  }, [coreDownloadOpen, coreDownloadType, coreDownloadGOOS, coreDownloadGOARCH, refreshDownloadCoreStatus])

  const handleStartCoreDownload = useCallback(async () => {
    const downloadProxy = coreDownloadProxy.trim()
    setCoreDownloadProgress({ core: coreDownloadType, goos: coreDownloadGOOS, goarch: coreDownloadGOARCH, phase: 'starting', progress: 0, message: downloadProxy ? `准备下载（指定代理：${downloadProxy}）` : '准备下载（直连）' })
    try {
      await browserProxyCoreDownload(coreDownloadType, coreDownloadGOOS, coreDownloadGOARCH, downloadProxy)
    } catch (error: any) {
      const message = error?.message || '启动下载失败'
      setCoreDownloadProgress({ core: coreDownloadType, goos: coreDownloadGOOS, goarch: coreDownloadGOARCH, phase: 'error', progress: 0, message })
      toast.error(message)
    }
  }, [coreDownloadProxy, coreDownloadType, coreDownloadGOOS, coreDownloadGOARCH])

  const openCoreDownload = useCallback(() => {
    setCoreDownloadProgress(null)
    setCoreDownloadOpen(true)
    // 状态刷新由 open/goos/goarch 变化的 effect 触发，识别完成后会按真实目标重新查询。
    void detectProxyCoreTarget().then((target) => {
      setCoreDownloadGOOS(target.goos)
      setCoreDownloadGOARCH(target.goarch)
    })
  }, [])

  const closeCoreDownload = useCallback(() => {
    setCoreDownloadOpen(false)
    setCoreDownloadProgress(null)
  }, [])

  return {
    coreDownloadOpen,
    setCoreDownloadOpen,
    coreDownloadType,
    setCoreDownloadType,
    coreDownloadGOOS,
    setCoreDownloadGOOS,
    coreDownloadGOARCH,
    setCoreDownloadGOARCH,
    coreDownloadProxy,
    setCoreDownloadProxy,
    coreDownloadProgress,
    currentCoreStatus,
    downloadCoreStatus,
    downloadCoreStatusLoading,
    loadBrowserSettings,
    handleStartCoreDownload,
    openCoreDownload,
    closeCoreDownload,
  }
}
