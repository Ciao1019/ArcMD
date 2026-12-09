package app

import (
	"errors"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/plugin"
	"github.com/egoist/mygo/ui"
)

func TestPluginSettingsKeepsPendingSecretOnFailure(t *testing.T) {
	a, tt := newTestApp(t)
	manifest, _, _ := buildMockPluginZip(t, testCloudSyncManifestJSON)
	a.installed = []*plugin.Installed{{Manifest: manifest, Enabled: true}}
	a.pluginsUI.startInstance = func(*plugin.Installed) (plugin.Instance, error) {
		t.Fatal("command started before settings could be saved")
		return nil, errors.New("unexpected start")
	}
	a.qa.secrets = failingSecrets{}
	a.openPluginSettings(manifest.ID)
	a.modelChanged()
	settle(tt)
	ss := &a.pluginsUI.settings
	*ss.secretBufs["webdavPassword"] = "new-password"
	if err := tt.Click("测试连接"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if !ss.open || ss.err != "locked" || *ss.secretBufs["webdavPassword"] != "new-password" {
		t.Fatalf("failed secret save must keep the dialog, error and input (open=%t, err=%q)", ss.open, ss.err)
	}
	a.qa.secrets = memSecrets{}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	key, _ := plugin.SecretKey(manifest.ID, "webdavPassword")
	got, err := a.qa.secrets.Get(key)
	if ss.open || err != nil || string(got) != "new-password" {
		t.Fatalf("retry failed to save the pending secret (open=%t, err=%v)", ss.open, err)
	}
}

func TestCloudPullRollsBackOnPluginStartupFailure(t *testing.T) {
	a, tt := newTestApp(t)
	installCloudSyncViaUI(t, a, tt)
	p := a.findInstalledPlugin(cloudSyncPluginID)
	p.Manifest.Contributes.Commands = append(p.Manifest.Contributes.Commands, plugin.Command{ID: "list-remote-spaces", Hidden: true})
	item := remoteSpaceItem{Folder: "Remote", Name: "Remote"}
	a.setCloudSyncRemoteSpaces([]remoteSpaceItem{item})
	a.closePluginInstance(p.Manifest.ID)
	a.pluginsUI.startInstance = func(*plugin.Installed) (plugin.Instance, error) {
		return nil, errors.New("cannot start plugin")
	}
	count := len(a.state.Spaces)
	a.pullRemoteSpace(item, "")
	st := a.pluginRunState(p.Manifest.ID)
	if len(a.state.Spaces) != count || len(a.pluginsUI.pendingPulls) != 0 || len(a.pluginsUI.settings.pullingFolders) != 0 || st.err == "" {
		t.Fatalf("failed startup left %d spaces, %d pending pulls and status %q", len(a.state.Spaces), len(a.pluginsUI.pendingPulls), st.err)
	}
}
