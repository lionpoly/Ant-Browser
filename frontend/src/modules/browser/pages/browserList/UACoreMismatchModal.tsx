import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { AlertTriangle } from 'lucide-react'
import { Button, Modal, toast } from '../../../../shared/components'
import { alignBrowserProfileUAToCore } from '../../api'
import { resolveActionErrorMessage } from '../../utils/actionErrors'

export interface UACoreMismatchState {
  profileId: string
  message: string
}

interface UACoreMismatchModalProps {
  state: UACoreMismatchState | null
  onClose: () => void
  // UA 改写成功后重新启动实例
  onRetryStart: (profileId: string) => void
}

export function UACoreMismatchModal({ state, onClose, onRetryStart }: UACoreMismatchModalProps) {
  const navigate = useNavigate()
  const [aligning, setAligning] = useState(false)

  const handleAlign = async () => {
    if (!state) return
    setAligning(true)
    try {
      await alignBrowserProfileUAToCore(state.profileId)
      toast.success('已将 UA 的浏览器版本改为实例内核版本')
      onClose()
      onRetryStart(state.profileId)
    } catch (error: any) {
      toast.error(resolveActionErrorMessage(error, '修改 UA 失败'))
    } finally {
      setAligning(false)
    }
  }

  return (
    <Modal
      open={!!state}
      onClose={onClose}
      title="UA 与浏览器内核版本不一致"
      width="480px"
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={aligning}>取消</Button>
          <Button variant="secondary" onClick={() => { onClose(); navigate('/browser/cores') }} disabled={aligning}>去下载内核</Button>
          <Button onClick={() => void handleAlign()} loading={aligning}>改为内核版本并启动</Button>
        </>
      }
    >
      <div className="flex items-start gap-3 p-3 rounded-lg bg-[var(--color-bg-secondary)]">
        <AlertTriangle className="w-5 h-5 text-[var(--color-warning)] shrink-0 mt-0.5" />
        <div className="space-y-2 text-sm text-[var(--color-text-primary)]">
          <p>{state?.message}</p>
          <p className="text-xs text-[var(--color-text-muted)]">
            改为内核版本只修改本实例 UA 中的版本号，其余内容不变。下载对应内核后，需在实例编辑页把内核改成它。
          </p>
        </div>
      </div>
    </Modal>
  )
}
