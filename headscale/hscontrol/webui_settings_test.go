package hscontrol

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tempPanelSettingsPath 把设置文件指到临时目录，测试结束后还原。
func tempPanelSettingsPath(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	old := panelSettingsPath
	panelSettingsPath = filepath.Join(dir, "panel_settings.yaml")

	t.Cleanup(func() { panelSettingsPath = old })

	return panelSettingsPath
}

func TestPanelSettingsYAMLRoundTrip(t *testing.T) {
	settingsPath := tempPanelSettingsPath(t)

	want := map[string]string{
		"DEFAULT_REG_DAYS": "30",
		"OPEN_USER_REG":    "on",
		"SMTP_PASSWORD":    "p@ss: *word",
	}
	if err := writePanelSettings(want); err != nil {
		t.Fatalf("writePanelSettings: %v", err)
	}

	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read settings file: %v", err)
	}

	text := string(raw)
	if !strings.HasPrefix(text, "#") {
		t.Errorf("settings file should start with a comment header, got %q", text)
	}
	if strings.Contains(text, "{") {
		t.Errorf("settings file should be YAML, got %q", text)
	}

	got := readPanelSettings()
	if len(got) != len(want) {
		t.Fatalf("read %d settings, want %d", len(got), len(want))
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("setting %s = %q, want %q", key, got[key], value)
		}
	}
}

func TestPanelSettingsMissingFile(t *testing.T) {
	tempPanelSettingsPath(t)

	if got := readPanelSettings(); len(got) != 0 {
		t.Fatalf("missing settings file should read as empty, got %#v", got)
	}
}

func TestEnsurePanelSettingsWritesDefaults(t *testing.T) {
	settingsPath := tempPanelSettingsPath(t)

	if err := ensurePanelSettings(); err != nil {
		t.Fatalf("ensurePanelSettings: %v", err)
	}
	if _, err := os.Stat(settingsPath); err != nil {
		t.Fatalf("settings file not created: %v", err)
	}

	got := readPanelSettings()
	want := map[string]string{
		"OPEN_USER_REG":      "on",
		"DEFAULT_REG_DAYS":   "7",
		"DEFAULT_NODE_COUNT": "3",
		"EMAIL_VERIFY_REG":   "off",
		"IP_LOG_ENABLED":     "on",
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("default %s = %q, want %q", key, got[key], value)
		}
	}
}
