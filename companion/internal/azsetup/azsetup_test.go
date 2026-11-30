package azsetup

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const sample = `[Data%20Storage]
use_custom_storage=false
use_custom_storage\default=true

[Debugging]
record_frame_times=false
enable_rpc_server=false
enable_rpc_server\default=true

[UI]
Paths\recentFiles="C:\\Jeux\\Pokemon, Y.3ds", /tmp/absent.3ds
firstStart=false
`

func TestIniEnable(t *testing.T) {
	f := parseIni(sample)
	f.set("Debugging", "enable_rpc_server", "true")
	f.set("Debugging", `enable_rpc_server\default`, "false")
	f.set("System", "plugin_loader", "true")
	out := f.String()
	g := parseIni(out)
	if g.get("Debugging", "enable_rpc_server") != "true" || g.get("System", "plugin_loader") != "true" || g.get("Debugging", "record_frame_times") != "false" {
		t.Fatalf("réglages :\n%s", out)
	}
	if strings.Count(out, "enable_rpc_server=") != 1 || !strings.Contains(out, "[UI]\nPaths") {
		t.Fatalf("lignes dupliquées ou déplacées :\n%s", out)
	}
	if got := qtList(g.get("UI", `Paths\recentFiles`)); !reflect.DeepEqual(got, []string{`C:\Jeux\Pokemon, Y.3ds`, "/tmp/absent.3ds"}) {
		t.Fatalf("fichiers récents : %q", got)
	}
	if qtList("@Invalid()") != nil || len(qtList(`/a/Pok\xe9mon.3ds`)) != 1 || qtList(`/a/Pok\xe9mon.3ds`)[0] != "/a/Pokémon.3ds" {
		t.Fatal("liste Qt mal lue")
	}
}

func TestFindInstallRecent(t *testing.T) {
	d := t.TempDir()
	t.Setenv("COOP_AZAHAR_DIR", d)
	for _, v := range []string{"HOME", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "APPDATA"} {
		t.Setenv(v, filepath.Join(d, "vide"))
	}
	if _, err := Find(); err != ErrNotFound {
		t.Fatalf("Azahar jamais lancé : %v", err)
	}
	os.MkdirAll(filepath.Join(d, "config"), 0o755)
	game := filepath.Join(d, "Pokemon Y.3ds")
	os.WriteFile(game, []byte("x"), 0o644)
	os.WriteFile(filepath.Join(d, "config", "qt-config.ini"), []byte(sample+"\n[UI]\n"), 0o644)
	ini := parseIni(sample)
	ini.set("UI", `Paths\recentFiles`, `"`+strings.ReplaceAll(game, `\`, `\\`)+`", /absent.3ds`)
	os.WriteFile(filepath.Join(d, "config", "qt-config.ini"), []byte(ini.String()), 0o644)
	a, err := Find()
	if err != nil || a.SDMC != filepath.Join(d, "sdmc") {
		t.Fatalf("%+v %v", a, err)
	}
	if r := a.RecentGames(); len(r) != 1 || r[0] != game {
		t.Fatalf("jeux récents : %q", r)
	}
	if rpc, pl, _ := a.Settings(); rpc || pl {
		t.Fatal("réglages déjà cochés ?")
	}
	if !Running() {
		if err := a.EnableSettings(); err != nil {
			t.Fatal(err)
		}
		if rpc, pl, _ := a.Settings(); !rpc || !pl {
			t.Fatal("réglages non cochés")
		}
		if _, err := os.Stat(a.ConfigFile + ".avant-coop"); err != nil {
			t.Fatal("pas de copie de l'ancien fichier")
		}
	}
	src := filepath.Join(d, "kit", "plugin-optionnel", "luma", "plugins")
	for _, tid := range PluginTitles {
		os.MkdirAll(filepath.Join(src, tid), 0o755)
		os.WriteFile(filepath.Join(src, tid, "coop.3gx"), []byte("3GX"), 0o644)
	}
	if a.PluginInstalled() {
		t.Fatal("plugin déjà là ?")
	}
	if n, err := a.InstallPlugin(src); err != nil || n != 2 || !a.PluginInstalled() {
		t.Fatalf("installation : %d %v", n, err)
	}
	// Carte SD déplacée dans les réglages d'Azahar.
	ini.set("Data%20Storage", "use_custom_storage", "true")
	ini.set("Data%20Storage", "sdmc_directory", filepath.Join(d, "ailleurs"))
	os.WriteFile(a.ConfigFile, []byte(ini.String()), 0o644)
	if a, _ := Find(); a.SDMC != filepath.Join(d, "ailleurs") {
		t.Fatalf("carte SD : %s", a.SDMC)
	}
}
