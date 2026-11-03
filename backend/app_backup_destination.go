package backend

import (
	"ant-chrome/backend/internal/backup/channels"
	"ant-chrome/backend/internal/backup/channels/openlist"
	"ant-chrome/backend/internal/backup/channels/s3"
	"ant-chrome/backend/internal/config"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// BackupCreatePackage 创建一份备份包，并按目的地选择保存到本地和/或上传到远程渠道。
func (a *App) BackupCreatePackage(input map[string]string) (map[string]interface{}, error) {
	if err := a.lockBackupMaintenance(); err != nil {
		a.backupEmitExportProgress("error", 100, fmt.Sprintf("备份失败: %v", err))
		return nil, err
	}
	defer a.maintenanceMu.Unlock()

	localEnabled := backupDestinationFlag(input, "local", "localEnabled")
	openListEnabled := backupDestinationFlag(input, "openList", "openlist", "openListEnabled")
	s3Enabled := backupDestinationFlag(input, "s3", "s3Enabled")
	nutstoreEnabled := backupDestinationFlag(input, "nutstore", "nutstoreEnabled")
	if !localEnabled && !openListEnabled && !s3Enabled && !nutstoreEnabled {
		err := fmt.Errorf("至少选择一个备份位置")
		a.backupEmitExportProgress("error", 100, fmt.Sprintf("备份失败: %v", err))
		return nil, err
	}
	profileIDs, err := backupProfileIDsFromInput(input)
	if err != nil {
		a.backupEmitExportProgress("error", 100, fmt.Sprintf("备份失败: %v", err))
		return nil, err
	}
	profileNames := []string(nil)
	if len(profileIDs) > 0 {
		profiles, collectErr := a.collectProfilesForPackage(profileIDs)
		if collectErr != nil {
			return nil, collectErr
		}
		profileNames = profilePackageProfileNames(profiles)
	}
	if localEnabled && a.ctx == nil {
		err := fmt.Errorf("应用上下文未初始化")
		a.backupEmitExportProgress("error", 100, fmt.Sprintf("备份失败: %v", err))
		return nil, err
	}

	var openListClient channels.Client
	var openListConfig config.OpenListChannelConfig
	var s3Client channels.Client
	var nutstoreClient channels.Client
	var nutstoreConfig config.NutstoreChannelConfig
	if openListEnabled {
		openListConfig, openListClient, err = a.backupOpenListClientWithConfig(input)
		if err != nil {
			a.backupEmitExportProgress("error", 100, fmt.Sprintf("备份失败: %v", err))
			return nil, err
		}
	}
	if s3Enabled {
		s3Client, err = a.backupS3Client(input)
		if err != nil {
			a.backupEmitExportProgress("error", 100, fmt.Sprintf("备份失败: %v", err))
			return nil, err
		}
	}
	if nutstoreEnabled {
		nutstoreConfig, nutstoreClient, err = a.backupNutstoreClientWithConfig(input)
		if err != nil {
			a.backupEmitExportProgress("error", 100, fmt.Sprintf("备份失败: %v", err))
			return nil, err
		}
	}

	var packagePath string
	var temporaryRoot string
	if localEnabled {
		a.backupEmitExportProgress("starting", 0, "等待选择本地备份路径...")
		defaultName := backupPackageDefaultName(len(profileIDs) > 0, profileNames, time.Now())
		var cancelled bool
		packagePath, cancelled, err = a.backupResolveLocalPackagePath(defaultName, "保存本地备份")
		if err != nil {
			a.backupEmitExportProgress("error", 100, fmt.Sprintf("打开保存对话框失败: %v", err))
			return nil, fmt.Errorf("打开保存对话框失败: %w", err)
		}
		if cancelled || strings.TrimSpace(packagePath) == "" {
			a.backupEmitExportProgress("cancelled", 0, "已取消备份")
			return map[string]interface{}{
				"cancelled": true,
				"message":   "已取消备份",
			}, nil
		}
	} else {
		temporaryRoot, err = os.MkdirTemp("", "ant-chrome-backup-")
		if err != nil {
			a.backupEmitExportProgress("error", 100, fmt.Sprintf("创建临时备份目录失败: %v", err))
			return nil, fmt.Errorf("创建临时备份目录失败: %w", err)
		}
		defer os.RemoveAll(temporaryRoot)
		packagePath = filepath.Join(temporaryRoot, backupTemporaryPackageName(len(profileIDs) > 0, profileNames, time.Now()))
	}

	var result map[string]interface{}
	if len(profileIDs) > 0 {
		result, err = a.backupExportProfilePackageToPath(packagePath, profileIDs)
	} else {
		result, err = a.backupExportPackageToPath(packagePath)
	}
	if err != nil {
		return nil, err
	}
	result["localSaved"] = localEnabled
	result["remoteUploaded"] = false

	remoteTargets := make([]backupRemoteUploadTarget, 0, 3)
	if openListEnabled {
		remoteTargets = append(remoteTargets, backupRemoteUploadTarget{
			label:               "OpenList",
			client:              openListClient,
			timeout:             openlist.TransferTimeout,
			uploadRateLimitMBps: openListConfig.UploadRateLimitMBps,
			skipMetadata:        false,
		})
	}
	if s3Enabled {
		remoteTargets = append(remoteTargets, backupRemoteUploadTarget{
			label:        "S3",
			client:       s3Client,
			timeout:      s3.TransferTimeout,
			skipMetadata: false,
		})
	}
	if nutstoreEnabled {
		remoteTargets = append(remoteTargets, backupRemoteUploadTarget{
			label:               "坚果云",
			client:              nutstoreClient,
			timeout:             openlist.TransferTimeout,
			uploadRateLimitMBps: nutstoreConfig.UploadRateLimitMBps,
			skipMetadata:        false,
		})
	}
	remoteErrors := make([]string, 0, len(remoteTargets))
	remoteWarnings := make([]string, 0, len(remoteTargets))
	remoteNames := make([]string, 0, len(remoteTargets))
	remoteFileName := filepath.Base(packagePath)
	if len(profileIDs) > 0 {
		remoteFileName = backupProfilePackageFileName(profileNames, time.Now(), true)
	}
	for _, target := range remoteTargets {
		outcome, uploadErr := a.backupUploadRemoteArtifacts(target, packagePath, remoteFileName)
		if uploadErr != nil {
			remoteErrors = append(remoteErrors, fmt.Sprintf("%s: %v", target.label, uploadErr))
			continue
		}
		remoteFile := outcome.File
		result["remoteUploaded"] = true
		if strings.TrimSpace(outcome.Warning) != "" {
			remoteWarnings = append(remoteWarnings, fmt.Sprintf("%s: %s", target.label, strings.TrimSpace(outcome.Warning)))
		}
		remoteNames = append(remoteNames, fmt.Sprintf("%s:%s", target.label, remoteFile.Name))
		if _, exists := result["remoteName"]; !exists {
			result["remoteName"] = remoteFile.Name
			result["remoteSize"] = remoteFile.Size
		}
	}
	if len(remoteWarnings) > 0 {
		result["remoteWarning"] = strings.Join(remoteWarnings, "; ")
	}
	if len(remoteErrors) > 0 {
		result["partial"] = true
		result["remoteError"] = strings.Join(remoteErrors, "; ")
		if len(remoteNames) > 0 {
			result["remoteNames"] = remoteNames
		}
		if len(remoteNames) == 0 && !localEnabled {
			a.backupEmitExportProgress("error", 100, result["remoteError"].(string))
			return nil, fmt.Errorf("远程备份失败: %s", result["remoteError"].(string))
		}
		if !localEnabled {
			delete(result, "zipPath")
		}
		result["message"] = fmt.Sprintf("备份已完成，但部分远程渠道失败: %s", result["remoteError"].(string))
		a.backupEmitExportProgress("error", 100, result["message"].(string))
		return result, nil
	}
	if !localEnabled {
		delete(result, "zipPath")
	}
	result["message"] = backupDestinationsDoneMessage(localEnabled, openListEnabled, s3Enabled, nutstoreEnabled)
	a.backupEmitExportProgress("done", 100, result["message"].(string))
	return result, nil
}

const backupMaintenanceWaitTimeout = time.Minute

func (a *App) lockBackupMaintenance() error {
	return a.lockMaintenanceWithNotice(func() {
		a.backupEmitExportProgress("preparing", 0, "等待其他维护任务完成...")
	})
}

func (a *App) lockBackupImportMaintenance() error {
	return a.lockMaintenanceWithNotice(func() {
		a.backupEmitImportProgress("preparing", 0, "等待其他维护任务完成...")
	})
}

func (a *App) lockMaintenanceWithNotice(notice func()) error {
	if a == nil {
		return fmt.Errorf("应用未初始化")
	}
	startedAt := time.Now()
	waitingNotified := false
	for {
		if a.maintenanceMu.TryLock() {
			return nil
		}
		if !waitingNotified && notice != nil {
			notice()
			waitingNotified = true
		}
		if time.Since(startedAt) >= backupMaintenanceWaitTimeout {
			return fmt.Errorf("已有维护任务正在执行，请稍后重试")
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func backupProfileIDsFromInput(input map[string]string) ([]string, error) {
	raw := strings.TrimSpace(input["profileIds"])
	if raw == "" {
		return nil, nil
	}

	var profileIDs []string
	if err := json.Unmarshal([]byte(raw), &profileIDs); err != nil {
		return nil, fmt.Errorf("实例 ID 参数无效: %w", err)
	}
	profileIDs = normalizeProfilePackageIDs(profileIDs)
	if len(profileIDs) == 0 {
		return nil, fmt.Errorf("请选择要备份的实例")
	}
	return profileIDs, nil
}

func backupPackageDefaultName(profileOnly bool, profileNames []string, now time.Time) string {
	if profileOnly {
		return backupProfilePackageFileName(profileNames, now, false)
	}
	prefix := "ant-chrome-backup"
	return fmt.Sprintf("%s-%s.zip", prefix, now.Format("20060102-150405"))
}

func backupTemporaryPackageName(profileOnly bool, profileNames []string, now time.Time) string {
	if profileOnly {
		return backupProfilePackageFileName(profileNames, now, true)
	}
	prefix := "ant-chrome-backup"
	return fmt.Sprintf("%s-%s.zip", prefix, now.Format("20060102-150405.000000000"))
}

func backupDestinationFlag(input map[string]string, keys ...string) bool {
	for _, key := range keys {
		switch strings.ToLower(strings.TrimSpace(input[key])) {
		case "1", "true", "yes", "on":
			return true
		}
	}
	return false
}

// backupDestinationsDoneMessage 生成如「本地、OpenList 和 S3 备份完成」的提示；中英文相邻处补空格。
func backupDestinationsDoneMessage(local, openList, s3Enabled, nutstore bool) string {
	labels := make([]string, 0, 4)
	for _, item := range []struct {
		enabled bool
		label   string
	}{{local, "本地"}, {openList, "OpenList"}, {s3Enabled, "S3"}, {nutstore, "坚果云"}} {
		if item.enabled {
			labels = append(labels, item.label)
		}
	}
	joined := ""
	switch len(labels) {
	case 0:
		joined = "OpenList"
	case 1:
		joined = labels[0]
	default:
		joined = strings.Join(labels[:len(labels)-1], "、") + "和" + labels[len(labels)-1]
	}
	return spaceMixedScript(joined + "备份完成")
}

func spaceMixedScript(value string) string {
	runes := []rune(value)
	var builder strings.Builder
	for index, current := range runes {
		if index > 0 && isASCIIWordRune(runes[index-1]) != isASCIIWordRune(current) && runes[index-1] != '、' && current != '、' {
			builder.WriteRune(' ')
		}
		builder.WriteRune(current)
	}
	return builder.String()
}

func isASCIIWordRune(value rune) bool {
	return value < 128 && (value >= '0' && value <= '9' || value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z')
}
