package browser

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// GetChromeVersion 从 manifest.json 读取 Chrome 版本号
func (m *Manager) GetChromeVersion(corePath string) string {
	corePath = strings.TrimSpace(corePath)
	if corePath == "" {
		return ""
	}

	baseDir := m.ResolveRelativePath(corePath)
	var release struct {
		Version string `json:"version"`
	}
	if f, err := os.Open(filepath.Join(baseDir, ".ant-core-version.json")); err == nil {
		b, readErr := io.ReadAll(io.LimitReader(f, 1025))
		f.Close()
		if readErr == nil && len(b) <= 1024 && json.Unmarshal(b, &release) == nil && cloakBrowserVersion.MatchString("chromium-v"+release.Version) {
			return release.Version
		}
	}

	// 尝试读取 manifest.json 或 *.manifest 文件
	manifestPath := filepath.Join(baseDir, "manifest.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		// 尝试查找 *.manifest 文件
		matches, _ := filepath.Glob(filepath.Join(baseDir, "*.manifest"))
		if len(matches) > 0 {
			// 从文件名提取版本号，如 "142.0.7444.175.manifest"
			baseName := filepath.Base(matches[0])
			version := strings.TrimSuffix(baseName, ".manifest")
			if version != "" {
				return version
			}
		}
		// macOS 内核只在 *.app/Contents/Info.plist 中记录版本
		if version := chromeVersionFromAppBundle(baseDir); version != "" {
			return version
		}
		return ""
	}

	// 解析 JSON
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return ""
	}

	return manifest.Version
}

// CountInstancesByCore 统计使用指定内核的实例数量
func (m *Manager) CountInstancesByCore(coreId string) int {
	coreId = strings.TrimSpace(coreId)
	count := 0
	countByCoreID := func(profileCoreId string) {
		// 如果实例的 CoreId 为空，则使用默认内核
		if profileCoreId == "" {
			defaultCore, found := m.GetDefaultCore()
			if found && strings.EqualFold(defaultCore.CoreId, coreId) {
				count++
			}
		} else if strings.EqualFold(profileCoreId, coreId) {
			count++
		}
	}

	if len(m.Profiles) > 0 {
		for _, profile := range m.Profiles {
			countByCoreID(normalizeProfileCoreID(profile.CoreId))
		}
		return count
	}

	for _, profile := range m.Config.Browser.Profiles {
		countByCoreID(normalizeProfileCoreID(profile.CoreId))
	}
	return count
}

// GetCoresExtendedInfo 获取所有内核的扩展信息
func (m *Manager) GetCoresExtendedInfo() []CoreExtendedInfo {
	cores := m.ListCores()
	result := make([]CoreExtendedInfo, 0, len(cores))
	for _, core := range cores {
		info := CoreExtendedInfo{
			CoreId:        core.CoreId,
			ChromeVersion: m.GetChromeVersion(core.CorePath),
			InstanceCount: m.CountInstancesByCore(core.CoreId),
		}
		result = append(result, info)
	}
	return result
}

var appBundleShortVersionPattern = regexp.MustCompile(`<key>CFBundleShortVersionString</key>\s*<string>\s*([0-9][0-9.]*)\s*</string>`)

// chromeVersionFromAppBundle 读取 baseDir 下 *.app 的 Info.plist（XML 格式）中的 CFBundleShortVersionString。
func chromeVersionFromAppBundle(baseDir string) string {
	matches, _ := filepath.Glob(filepath.Join(baseDir, "*.app", "Contents", "Info.plist"))
	for _, plistPath := range matches {
		f, err := os.Open(plistPath)
		if err != nil {
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(f, 1<<20))
		f.Close()
		if readErr != nil {
			continue
		}
		if match := appBundleShortVersionPattern.FindSubmatch(data); len(match) == 2 {
			return string(match[1])
		}
	}
	return ""
}
