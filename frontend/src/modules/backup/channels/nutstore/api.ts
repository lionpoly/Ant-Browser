import { normalizeBackupPackageInfo, type BackupPackageInfo } from '../../packageInfo'

export interface NutstoreConnection {
  remotePath: string
  username: string
  uploadRateLimitMBps: number
  password?: string
}

export interface NutstoreDraft extends NutstoreConnection {
  password: string
}

export interface NutstoreSettings extends NutstoreConnection {
  passwordConfigured: boolean
}

export interface NutstoreBackupFile extends BackupPackageInfo {
  name: string
  size: number
  modifiedAt: string
}

export const NUTSTORE_WEBDAV_URL = 'https://dav.jianguoyun.com/dav/'

export const defaultNutstoreSettings: NutstoreSettings = {
  remotePath: '我的坚果云/ant-browser-backups',
  username: '',
  uploadRateLimitMBps: 0,
  passwordConfigured: false,
}

const getBindings = async () => {
  try {
    return await import('../../../../wailsjs/go/main/App')
  } catch {
    return null
  }
}

// password 为空时不提交，后端沿用已保存的应用密码
function toPayload(value: Partial<NutstoreDraft> | undefined): Record<string, string> {
  const payload: Record<string, string> = {
    remotePath: value?.remotePath?.trim() || '',
    username: value?.username?.trim() || '',
    uploadRateLimitMBps: String(Math.max(0, Number(value?.uploadRateLimitMBps) || 0)),
  }
  if (typeof value?.password === 'string' && value.password.trim()) {
    payload.password = value.password.trim()
  }
  return payload
}

function normalizeNutstoreSettings(raw: any): NutstoreSettings {
  return {
    remotePath: typeof raw?.remotePath === 'string' && raw.remotePath ? raw.remotePath : defaultNutstoreSettings.remotePath,
    username: typeof raw?.username === 'string' ? raw.username : '',
    uploadRateLimitMBps: Number.isFinite(raw?.uploadRateLimitMBps) ? Math.max(0, Number(raw.uploadRateLimitMBps)) : 0,
    passwordConfigured: raw?.passwordConfigured === true,
  }
}

export async function fetchNutstoreSettings(): Promise<NutstoreSettings> {
  const bindings: any = await getBindings()
  if (!bindings?.BackupNutstoreGetSettings) {
    return defaultNutstoreSettings
  }
  return normalizeNutstoreSettings(await bindings.BackupNutstoreGetSettings())
}

export async function saveNutstoreSettings(draft: NutstoreDraft): Promise<NutstoreSettings> {
  const bindings: any = await getBindings()
  if (!bindings?.BackupNutstoreSaveSettings) {
    throw new Error('当前环境不支持坚果云配置保存')
  }
  return normalizeNutstoreSettings(await bindings.BackupNutstoreSaveSettings(toPayload(draft)))
}

export async function testNutstoreConnection(draft: Partial<NutstoreDraft>): Promise<void> {
  const bindings: any = await getBindings()
  if (!bindings?.BackupNutstoreTest) {
    throw new Error('当前环境不支持坚果云连接测试')
  }
  await bindings.BackupNutstoreTest(toPayload(draft))
}

export async function listNutstoreBackups(connection?: NutstoreConnection): Promise<NutstoreBackupFile[]> {
  const bindings: any = await getBindings()
  if (!bindings?.BackupNutstoreList) {
    throw new Error('当前环境不支持坚果云备份列表')
  }
  const raw = await bindings.BackupNutstoreList(toPayload(connection))
  if (!Array.isArray(raw)) return []
  return raw
    .map(item => ({
      name: typeof item?.name === 'string' ? item.name : '',
      size: Number.isFinite(item?.size) ? Math.max(0, Number(item.size)) : 0,
      modifiedAt: typeof item?.modifiedAt === 'string' ? item.modifiedAt : '',
      ...normalizeBackupPackageInfo(item),
    }))
    .filter(item => item.name)
}

export async function restoreNutstoreBackup(fileName: string, connection?: NutstoreConnection): Promise<Record<string, any>> {
  const bindings: any = await getBindings()
  if (!bindings?.BackupNutstoreRestore) {
    throw new Error('当前环境不支持坚果云备份恢复')
  }
  return (await bindings.BackupNutstoreRestore(toPayload(connection), fileName)) || {}
}

export async function downloadNutstoreBackup(fileName: string, connection?: NutstoreConnection): Promise<Record<string, any>> {
  const bindings: any = await getBindings()
  if (!bindings?.BackupNutstoreDownload) {
    throw new Error('当前环境不支持坚果云备份下载')
  }
  return (await bindings.BackupNutstoreDownload(toPayload(connection), fileName)) || {}
}
