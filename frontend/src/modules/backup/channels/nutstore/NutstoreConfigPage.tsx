import { useEffect, useMemo, useState } from 'react'
import { ArrowLeft, CheckCircle2, UploadCloud, Eye, EyeOff, Plug, Save, XCircle } from 'lucide-react'
import { useLocation, useNavigate } from 'react-router-dom'

import { Button, Card, FormItem, Input, toast } from '../../../../shared/components'
import { NotificationMessage } from '../../../../shared/notifications/NotificationMessage'
import {
  NUTSTORE_WEBDAV_URL,
  defaultNutstoreSettings,
  fetchNutstoreSettings,
  saveNutstoreSettings,
  testNutstoreConnection,
} from './api'
import type { NutstoreDraft, NutstoreSettings } from './api'
import type { BackupRouteState } from '../../flow'

type NutstoreField = keyof NutstoreDraft
type NutstoreFieldErrors = Partial<Record<NutstoreField, string>>
type NutstoreTestResult = { status: 'success' | 'error'; message: string }
type NutstoreBusy = 'none' | 'load' | 'test' | 'save'

function errorMessage(error: unknown, fallback: string) {
  if (error && typeof error === 'object' && 'message' in error && typeof error.message === 'string') {
    return error.message
  }
  return fallback
}

function validateDraft(draft: NutstoreDraft, settings: NutstoreSettings): NutstoreFieldErrors {
  const errors: NutstoreFieldErrors = {}
  if (!draft.username.trim()) {
    errors.username = '请输入坚果云账号（登录邮箱）'
  }
  if (!draft.password.trim() && !settings.passwordConfigured) {
    errors.password = '请输入应用密码'
  }
  const remotePath = draft.remotePath.trim()
  if (!remotePath) {
    errors.remotePath = '请输入远程目录'
  } else if (remotePath.split('/').some(segment => segment.trim() === '..')) {
    errors.remotePath = '远程目录不能包含 ..'
  }
  if (!Number.isFinite(draft.uploadRateLimitMBps) || draft.uploadRateLimitMBps < 0) {
    errors.uploadRateLimitMBps = '限速必须是不小于 0 的数字'
  }
  return errors
}

export function NutstoreConfigPage() {
  const location = useLocation()
  const navigate = useNavigate()
  const [draft, setDraft] = useState<NutstoreDraft>({ ...defaultNutstoreSettings, password: '' })
  const [settings, setSettings] = useState<NutstoreSettings>(defaultNutstoreSettings)
  const [busy, setBusy] = useState<NutstoreBusy>('load')
  const [fieldErrors, setFieldErrors] = useState<NutstoreFieldErrors>({})
  const [error, setError] = useState('')
  const [testResult, setTestResult] = useState<NutstoreTestResult | null>(null)
  const [passwordVisible, setPasswordVisible] = useState(false)

  useEffect(() => {
    let active = true
    void fetchNutstoreSettings()
      .then(next => {
        if (!active) return
        setSettings(next)
        setDraft({ remotePath: next.remotePath, username: next.username, uploadRateLimitMBps: next.uploadRateLimitMBps, password: '' })
      })
      .catch(loadError => {
        if (active) setError(errorMessage(loadError, '读取坚果云配置失败'))
      })
      .finally(() => {
        if (active) setBusy('none')
      })
    return () => {
      active = false
    }
  }, [])

  const normalizedDraft = useMemo(() => ({
    ...draft,
    remotePath: draft.remotePath.trim(),
    username: draft.username.trim(),
    password: draft.password.trim(),
  }), [draft])

  const updateDraft = <K extends NutstoreField>(key: K, value: NutstoreDraft[K]) => {
    setDraft(previous => ({ ...previous, [key]: value }))
    setFieldErrors(previous => ({ ...previous, [key]: undefined }))
    setError('')
    setTestResult(null)
  }

  const validate = () => {
    const nextErrors = validateDraft(normalizedDraft, settings)
    setFieldErrors(nextErrors)
    return !Object.values(nextErrors).some(Boolean)
  }

  const handleTest = async () => {
    if (!validate()) return
    setBusy('test')
    setError('')
    setTestResult(null)
    try {
      await testNutstoreConnection(normalizedDraft)
      setTestResult({ status: 'success', message: '坚果云连接测试成功，远程目录可用' })
      toast.success('坚果云连接测试成功')
    } catch (testError) {
      const message = errorMessage(testError, '坚果云连接测试失败')
      setTestResult({ status: 'error', message })
      toast.error(message)
    } finally {
      setBusy('none')
    }
  }

  const handleSave = async () => {
    if (!validate()) return
    setBusy('save')
    setError('')
    try {
      const next = await saveNutstoreSettings(normalizedDraft)
      setSettings(next)
      toast.success('坚果云配置已保存')
      const resume = (location.state as BackupRouteState | null)?.backupResume
      if (resume) {
        navigate('/system/backup', {
          state: {
            backupResume: {
              ...resume,
              nutstoreConnection: { remotePath: next.remotePath, username: next.username, uploadRateLimitMBps: next.uploadRateLimitMBps },
            },
          },
        })
      } else {
        navigate('/system/backup')
      }
    } catch (saveError) {
      const message = errorMessage(saveError, '坚果云配置保存失败')
      setError(message)
      toast.error(message)
    } finally {
      setBusy('none')
    }
  }

  const loading = busy === 'load'
  const submitting = busy === 'test' || busy === 'save'

  return (
    <div className="mx-auto w-full max-w-3xl space-y-4 animate-fade-in">
      <Card padding="none" className="shadow-[var(--shadow-sm)]">
        <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
          <div className="flex items-center gap-2 text-sm font-semibold text-[var(--color-text-primary)]">
            <UploadCloud className="h-4 w-4" />
            坚果云 WebDAV 配置
          </div>
          <Button variant="ghost" onClick={() => navigate('/system/backup')} disabled={submitting}>
            <ArrowLeft className="h-4 w-4" />
            返回备份
          </Button>
        </div>
      </Card>

      {loading ? (
        <Card>
          <div className="flex h-40 items-center justify-center text-sm text-[var(--color-text-muted)]">读取坚果云配置中...</div>
        </Card>
      ) : (
        <form
          className="space-y-4"
          onSubmit={event => {
            event.preventDefault()
            void handleSave()
          }}
        >
          <Card title="账号">
            <div className="grid gap-3 md:grid-cols-2">
              <FormItem label="服务地址" className="md:col-span-2">
                <Input value={NUTSTORE_WEBDAV_URL} readOnly disabled />
              </FormItem>
              <FormItem label="账号" required hint="坚果云登录邮箱" error={fieldErrors.username}>
                <Input
                  value={draft.username}
                  onChange={event => updateDraft('username', event.target.value)}
                  placeholder="you@example.com"
                  type="email"
                  autoComplete="username"
                  error={Boolean(fieldErrors.username)}
                  autoFocus
                  disabled={submitting}
                />
              </FormItem>
              <FormItem
                label="应用密码"
                required={!settings.passwordConfigured}
                hint={settings.passwordConfigured ? '留空沿用已保存的应用密码' : '不是登录密码，在坚果云网页版「账户信息 → 安全选项 → 第三方应用管理」中添加应用后生成'}
                error={fieldErrors.password}
              >
                <div className="relative">
                  <Input
                    type={passwordVisible ? 'text' : 'password'}
                    value={draft.password}
                    placeholder={settings.passwordConfigured ? '****' : undefined}
                    onChange={event => updateDraft('password', event.target.value)}
                    autoComplete="new-password"
                    error={Boolean(fieldErrors.password)}
                    className="pr-10"
                    disabled={submitting}
                  />
                  <button
                    type="button"
                    className="absolute inset-y-0 right-0 inline-flex w-10 items-center justify-center text-[var(--color-text-muted)] transition-colors hover:text-[var(--color-text-primary)] disabled:cursor-not-allowed disabled:opacity-50"
                    onClick={() => setPasswordVisible(previous => !previous)}
                    disabled={submitting}
                    aria-label={passwordVisible ? '隐藏应用密码' : '显示应用密码'}
                    title={passwordVisible ? '隐藏应用密码' : '显示应用密码'}
                  >
                    {passwordVisible ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                  </button>
                </div>
              </FormItem>
            </div>
          </Card>

          <Card title="存储">
            <div className="grid gap-3 md:grid-cols-2">
              <FormItem label="远程目录" required hint="位于坚果云同步文件夹内，不存在时自动创建" error={fieldErrors.remotePath} className="md:col-span-2">
                <Input
                  value={draft.remotePath}
                  onChange={event => updateDraft('remotePath', event.target.value)}
                  placeholder={defaultNutstoreSettings.remotePath}
                  autoComplete="off"
                  error={Boolean(fieldErrors.remotePath)}
                  disabled={submitting}
                />
              </FormItem>
              <FormItem label="上传限速（MB/s）" hint="0 表示不限速" error={fieldErrors.uploadRateLimitMBps}>
                <Input
                  type="number"
                  min={0}
                  value={draft.uploadRateLimitMBps}
                  onChange={event => updateDraft('uploadRateLimitMBps', Number(event.target.value))}
                  error={Boolean(fieldErrors.uploadRateLimitMBps)}
                  disabled={submitting}
                />
              </FormItem>
            </div>
          </Card>

          {testResult && (
            <div
              role={testResult.status === 'error' ? 'alert' : 'status'}
              className={testResult.status === 'error'
                ? 'flex items-start gap-2 text-sm text-[var(--color-error)]'
                : 'flex items-start gap-2 text-sm text-[var(--color-success)]'}
            >
              {testResult.status === 'error'
                ? <XCircle className="mt-0.5 h-4 w-4 shrink-0" />
                : <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" />}
              <NotificationMessage message={testResult.message} context="backup" className="min-w-0 flex-1" compact />
            </div>
          )}
          {error && <p role="alert" className="text-sm text-[var(--color-error)]">{error}</p>}

          <div className="flex flex-wrap justify-end gap-2">
            <Button type="button" variant="secondary" onClick={() => { void handleTest() }} loading={busy === 'test'} disabled={submitting}>
              <Plug className="h-4 w-4" />
              测试连接
            </Button>
            <Button type="submit" loading={busy === 'save'} disabled={submitting}>
              <Save className="h-4 w-4" />
              保存配置
            </Button>
          </div>
        </form>
      )}
    </div>
  )
}
