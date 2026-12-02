package azsetup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVersionFromLog(t *testing.T) {
	d := t.TempDir()
	a := Azahar{UserDir: d}
	if v := a.Version(); v != "" {
		t.Fatalf("sans journal : %q", v)
	}
	os.MkdirAll(filepath.Join(d, "log"), 0o755)
	log := "[   0.235647] Input <Info> x\n[   0.393754] Frontend <Info> citra_qt\\citra_qt.cpp:GMainWindow::GMainWindow:472: Azahar Version: 2127.1 | HEAD-abc\n"
	os.WriteFile(filepath.Join(d, "log", "azahar_log.txt"), []byte(log), 0o644)
	if v := a.Version(); v != "2127.1" {
		t.Fatalf("version lue : %q", v)
	}
}
