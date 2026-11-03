package backend

import (
	"ant-chrome/backend/internal/backup/channels"
	"ant-chrome/backend/internal/backup/channels/openlist"
	"ant-chrome/backend/internal/config"
	"fmt"
	"strconv"
	"strings"
)

// 坚果云 WebDAV 服务地址固定；账号为登录邮箱，密码为「账户信息 → 安全选项 → 第三方应用管理」生成的应用密码。
const nutstoreWebDAVBaseURL = "https://dav.jianguoyun.com/dav/"

func newNutstoreClient(settings config.NutstoreChannelConfig) (*openlist.Client, error) {
	if strings.TrimSpace(settings.Username) == "" {
		return nil, fmt.Errorf("请填写坚果云账号（登录邮箱）")
	}
	if strings.TrimSpace(settings.Password) == "" {
		return nil, fmt.Errorf("请填写坚果云应用密码")
	}
	return openlist.NewClient(openlist.Config{
		BaseURL:                  nutstoreWebDAVBaseURL,
		RemotePath:               settings.RemotePath,
		Username:                 settings.Username,
		Password:                 settings.Password,
		UploadRateLimitMBps:      settings.UploadRateLimitMBps,
		ChannelID:                channels.Nutstore,
		CreateMissingDirectories: true,
	})
}

func backupNutstoreSettingsResult(settings config.NutstoreChannelConfig) map[string]interface{} {
	return map[string]interface{}{
		"remotePath":          settings.RemotePath,
		"username":            settings.Username,
		"uploadRateLimitMBps": settings.UploadRateLimitMBps,
		"passwordConfigured":  strings.TrimSpace(settings.Password) != "",
	}
}

// applyNutstoreInput 合并前端输入；password 为空表示保留已保存的应用密码。
func applyNutstoreInput(settings *config.NutstoreChannelConfig, input map[string]string) error {
	if settings == nil {
		return nil
	}
	if value, ok := backupS3InputValueWithPresence(input, "remotePath"); ok {
		settings.RemotePath = value
	}
	if value, ok := backupS3InputValueWithPresence(input, "username"); ok {
		settings.Username = value
	}
	if value := backupS3InputValue(input, "password"); value != "" {
		settings.Password = value
	}
	if value, ok := backupS3InputValueWithPresence(input, "uploadRateLimitMBps"); ok && value != "" {
		limit, err := strconv.Atoi(value)
		if err != nil || limit < 0 {
			return fmt.Errorf("坚果云上传限速设置无效")
		}
		settings.UploadRateLimitMBps = limit
	}
	backupConfig := config.BackupConfig{}
	backupConfig.Channels.Nutstore = *settings
	*settings = normalizeBackupSettings(backupConfig).Channels.Nutstore
	return nil
}

func (a *App) backupStoredNutstoreConfig() config.NutstoreChannelConfig {
	if a != nil && a.backupScheduler != nil {
		a.backupScheduler.mu.RLock()
		defer a.backupScheduler.mu.RUnlock()
		return a.backupScheduler.settings.Channels.Nutstore
	}
	if a != nil && a.config != nil {
		return a.config.Backup.Channels.Nutstore
	}
	return config.DefaultConfig().Backup.Channels.Nutstore
}

func (a *App) backupNutstoreClientWithConfig(input map[string]string) (config.NutstoreChannelConfig, *openlist.Client, error) {
	settings := a.backupStoredNutstoreConfig()
	if err := applyNutstoreInput(&settings, input); err != nil {
		return settings, nil, err
	}
	client, err := newNutstoreClient(settings)
	return settings, client, err
}

func (a *App) BackupNutstoreGetSettings() (map[string]interface{}, error) {
	scheduler, err := a.ensureBackupScheduler()
	if err != nil {
		return nil, err
	}
	scheduler.mu.RLock()
	defer scheduler.mu.RUnlock()
	return backupNutstoreSettingsResult(scheduler.settings.Channels.Nutstore), nil
}

func (a *App) BackupNutstoreSaveSettings(input map[string]string) (map[string]interface{}, error) {
	scheduler, err := a.ensureBackupScheduler()
	if err != nil {
		return nil, err
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	if scheduler.app == nil || scheduler.app.config == nil {
		return nil, fmt.Errorf("应用配置未初始化")
	}
	next := normalizeBackupSettings(scheduler.settings)
	if err := applyNutstoreInput(&next.Channels.Nutstore, input); err != nil {
		return nil, err
	}
	if _, err := newNutstoreClient(next.Channels.Nutstore); err != nil {
		return nil, fmt.Errorf("坚果云配置无效：%w", err)
	}
	if _, err := scheduler.commitSettingsLocked(next); err != nil {
		return nil, err
	}
	return backupNutstoreSettingsResult(scheduler.settings.Channels.Nutstore), nil
}

func (a *App) BackupNutstoreTest(input map[string]string) (map[string]interface{}, error) {
	_, client, err := a.backupNutstoreClientWithConfig(input)
	if err != nil {
		return nil, err
	}
	ctx, cancel := a.backupS3Context(openlist.ControlTimeout)
	defer cancel()
	if err := client.Test(ctx); err != nil {
		return nil, fmt.Errorf("坚果云连接测试失败：%w", describeNutstoreError(err))
	}
	return map[string]interface{}{"ok": true, "message": "坚果云连接测试成功"}, nil
}

func (a *App) BackupNutstoreList(input map[string]string) ([]map[string]interface{}, error) {
	_, client, err := a.backupNutstoreClientWithConfig(input)
	if err != nil {
		return nil, err
	}
	ctx, cancel := a.backupS3Context(openlist.ControlTimeout)
	defer cancel()
	items, err := client.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("坚果云备份列表读取失败：%w", describeNutstoreError(err))
	}
	return a.backupRemoteHistoryEntries(client, items, openlist.ControlTimeout), nil
}

func (a *App) BackupNutstoreRestore(input map[string]string, fileName string) (map[string]interface{}, error) {
	if err := a.lockBackupImportMaintenance(); err != nil {
		a.backupEmitImportProgress("error", 100, fmt.Sprintf("坚果云备份恢复失败: %v", err))
		return nil, err
	}
	defer a.maintenanceMu.Unlock()
	_, client, err := a.backupNutstoreClientWithConfig(input)
	if err != nil {
		return nil, err
	}
	return a.backupRestoreRemoteLocked(client, "坚果云", openlist.TransferTimeout, fileName, "ant-chrome-nutstore-restore-")
}

func (a *App) BackupNutstoreDownload(input map[string]string, fileName string) (map[string]interface{}, error) {
	_, client, err := a.backupNutstoreClientWithConfig(input)
	if err != nil {
		return nil, err
	}
	return a.backupDownloadRemoteFile(client, "坚果云", openlist.TransferTimeout, fileName)
}

// 坚果云对错误的应用密码返回 401，最常见原因是填了登录密码。
func describeNutstoreError(err error) error {
	if err == nil {
		return nil
	}
	message := err.Error()
	if strings.Contains(message, "401") {
		return fmt.Errorf("%w（请确认使用的是坚果云「第三方应用管理」中生成的应用密码，而不是登录密码）", err)
	}
	return err
}
