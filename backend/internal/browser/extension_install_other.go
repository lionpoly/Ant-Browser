//go:build !windows
// +build !windows

package browser

// Chromium 不支持 --install-extension，macOS/Linux 也没有 Windows 的外部插件注册表。
// 插件代码直接写入实例目录，启动实例时再通过 --load-extension 加载。
const extensionLoadFromLaunchArgs = true

func installCRXIntoProfile(userDataDir string, _ string, packagePath string, extension Extension, _ []string) (string, error) {
	return installExtensionPackageIntoProfile(userDataDir, packagePath, extension)
}

func browserExtensionInstallerExitHint(_ string) string {
	return ""
}

func (m *Manager) cleanupManagedExternalExtensionRegistry() error {
	return nil
}

func ensurePersistentExternalExtensionRegistry(runtimeID string, packagePath string, version string) error {
	return nil
}
