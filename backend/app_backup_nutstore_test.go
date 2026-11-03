package backend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ant-chrome/backend/internal/config"
)

func TestBackupNutstoreSaveSettingsKeepsCredentialsLocal(t *testing.T) {
	app := NewApp(t.TempDir())
	app.config = config.DefaultConfig()
	defer app.stopBackupScheduler()

	settings, err := app.BackupNutstoreSaveSettings(map[string]string{
		"remotePath": "我的坚果云/ab-backups",
		"username":   "me@example.com",
		"password":   "nutstore-app-password",
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if settings["passwordConfigured"] != true || settings["username"] != "me@example.com" {
		t.Fatalf("settings = %+v", settings)
	}
	if _, leaked := settings["password"]; leaked {
		t.Fatal("password must not be returned to the frontend")
	}

	publicData, err := os.ReadFile(filepath.Join(app.appRoot, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"nutstore-app-password", "me@example.com", "nutstore:"} {
		if strings.Contains(string(publicData), value) {
			t.Fatalf("config.yaml contains %q", value)
		}
	}
	localPath := filepath.Join(app.appRoot, backupLocalConfigFileName)
	localData, err := os.ReadFile(localPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(localData), "nutstore-app-password") {
		t.Fatalf("local secrets file missing password: %s", localData)
	}
	if info, err := os.Stat(localPath); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("local secrets mode = %v, %v", info.Mode().Perm(), err)
	}

	// Empty password keeps the stored one.
	if _, err := app.BackupNutstoreSaveSettings(map[string]string{"remotePath": "我的坚果云/other", "username": "me@example.com", "password": ""}); err != nil {
		t.Fatalf("resave: %v", err)
	}
	if got := app.backupStoredNutstoreConfig(); got.Password != "nutstore-app-password" || got.RemotePath != "我的坚果云/other" {
		t.Fatalf("stored = %+v", got)
	}

	reloaded, found, err := loadBackupLocalConfig(localPath, config.DefaultConfig().Backup)
	if err != nil || !found || reloaded.Channels.Nutstore.Password != "nutstore-app-password" || reloaded.Channels.Nutstore.RemotePath != "我的坚果云/other" {
		t.Fatalf("reload = %+v found=%v err=%v", reloaded.Channels.Nutstore, found, err)
	}
}

func TestBackupNutstoreRequiresCredentials(t *testing.T) {
	if _, err := newNutstoreClient(config.NutstoreChannelConfig{Password: "x"}); err == nil {
		t.Fatal("missing username accepted")
	}
	if _, err := newNutstoreClient(config.NutstoreChannelConfig{Username: "me@example.com"}); err == nil {
		t.Fatal("missing password accepted")
	}
}

// Keeps the wording of the former hand-written switch.
func TestBackupDestinationsDoneMessage(t *testing.T) {
	cases := []struct {
		local, openList, s3, nutstore bool
		want                          string
	}{
		{true, true, true, false, "本地、OpenList 和 S3 备份完成"},
		{false, true, true, false, "OpenList 和 S3 备份完成"},
		{true, false, true, false, "本地和 S3 备份完成"},
		{false, false, true, false, "S3 备份完成"},
		{true, true, false, false, "本地和 OpenList 备份完成"},
		{true, false, false, false, "本地备份完成"},
		{false, true, false, false, "OpenList 备份完成"},
		{false, false, false, true, "坚果云备份完成"},
		{true, false, false, true, "本地和坚果云备份完成"},
		{false, false, true, true, "S3 和坚果云备份完成"},
	}
	for _, c := range cases {
		if got := backupDestinationsDoneMessage(c.local, c.openList, c.s3, c.nutstore); got != c.want {
			t.Fatalf("message(%v,%v,%v,%v) = %q, want %q", c.local, c.openList, c.s3, c.nutstore, got, c.want)
		}
	}
}
