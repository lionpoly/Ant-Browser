package backend

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// BrowserUACoreMismatchMarker 出现在启动错误中，前端据此弹出“下载内核 / 改写 UA”的选择。
const BrowserUACoreMismatchMarker = "[UA内核不匹配]"

var browserUAChromeVersionPattern = regexp.MustCompile(`(Chrome|CriOS|Edg)/(\d+)(\.\d+)*`)

// browserUAChromeMajor 返回 UA 中的 Chromium 主版本；非 Chromium 系 UA 返回 0。
func browserUAChromeMajor(ua string) int {
	match := browserUAChromeVersionPattern.FindStringSubmatch(ua)
	if len(match) < 3 {
		return 0
	}
	major, err := strconv.Atoi(match[2])
	if err != nil {
		return 0
	}
	return major
}

// alignBrowserUAChromeMajor 把 UA 中的 Chrome/CriOS/Edg 版本改为 <major>.0.0.0（与 Chrome 精简 UA 格式一致）。
func alignBrowserUAChromeMajor(ua string, major int) string {
	return browserUAChromeVersionPattern.ReplaceAllStringFunc(ua, func(token string) string {
		name := token[:strings.Index(token, "/")]
		return fmt.Sprintf("%s/%d.0.0.0", name, major)
	})
}

func browserProfileUserAgent(launchArgs []string) (string, int) {
	for i := len(launchArgs) - 1; i >= 0; i-- {
		arg := strings.TrimSpace(launchArgs[i])
		if value, ok := strings.CutPrefix(arg, "--user-agent="); ok {
			return value, i
		}
	}
	return "", -1
}

// browserProfileCoreMajor 返回实例实际使用的内核（未指定时为默认内核）的名称与 Chromium 主版本。
func (a *App) browserProfileCoreMajor(profile *BrowserProfile) (string, int) {
	core, ok := a.resolveBrowserCoreForFingerprintReport(profile.CoreId)
	if !ok {
		return "", 0
	}
	return core.CoreName, parseChromeMajor(a.browserMgr.GetChromeVersion(core.CorePath))
}

// Called with browserMgr.Mutex held, before any proxy bridge or browser process starts.
func (a *App) checkBrowserStartUACore(profile *BrowserProfile) error {
	if a.config == nil || !a.config.Browser.CheckUACoreOnStart || profile == nil {
		return nil
	}
	ua, _ := browserProfileUserAgent(profile.LaunchArgs)
	uaMajor := browserUAChromeMajor(ua)
	if uaMajor == 0 {
		return nil
	}
	coreName, coreMajor := a.browserProfileCoreMajor(profile)
	if coreMajor == 0 || coreMajor == uaMajor {
		return nil
	}
	return fmt.Errorf("%s实例启动已阻止：UA 声明的浏览器版本为 Chrome %d，但实例内核「%s」是 Chrome %d。请下载 Chrome %d 内核并为实例选择它，或将本实例 UA 的浏览器版本改为 %d；也可在基础配置中关闭“启动前检查 UA 浏览器内核”。",
		BrowserUACoreMismatchMarker, uaMajor, coreName, coreMajor, uaMajor, coreMajor)
}

// BrowserProfileAlignUAToCore 将实例 UA 中的浏览器版本改为实例所用内核的版本，返回更新后的实例。
func (a *App) BrowserProfileAlignUAToCore(profileId string) (*BrowserProfile, error) {
	a.browserMgr.Mutex.Lock()
	defer a.browserMgr.Mutex.Unlock()
	profile, ok := a.browserMgr.Profiles[strings.TrimSpace(profileId)]
	if !ok || profile == nil {
		return nil, fmt.Errorf("实例不存在")
	}
	if profile.Running {
		return nil, fmt.Errorf("实例正在运行，请先停止后再修改 UA")
	}
	ua, index := browserProfileUserAgent(profile.LaunchArgs)
	if browserUAChromeMajor(ua) == 0 {
		return nil, fmt.Errorf("实例未设置 Chromium 系 UA，无需调整")
	}
	_, coreMajor := a.browserProfileCoreMajor(profile)
	if coreMajor == 0 {
		return nil, fmt.Errorf("无法读取实例内核版本，请在内核管理中检查内核")
	}
	previousLaunch, previousUpdated := profile.LaunchArgs, profile.UpdatedAt
	nextLaunch := append([]string{}, profile.LaunchArgs...)
	nextLaunch[index] = "--user-agent=" + alignBrowserUAChromeMajor(ua, coreMajor)
	profile.LaunchArgs = nextLaunch
	profile.UpdatedAt = time.Now().Format(time.RFC3339)
	var saveErr error
	if a.browserMgr.ProfileDAO != nil {
		saveErr = a.browserMgr.ProfileDAO.Upsert(profile)
	} else {
		saveErr = a.browserMgr.SaveProfiles()
	}
	if saveErr != nil {
		profile.LaunchArgs, profile.UpdatedAt = previousLaunch, previousUpdated
		return nil, fmt.Errorf("保存实例 UA 失败：%w", saveErr)
	}
	return profile, nil
}
