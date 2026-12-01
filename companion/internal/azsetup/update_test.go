package azsetup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpdateInstalled(t *testing.T) {
	sd := t.TempDir()
	a := Azahar{SDMC: sd}
	if a.UpdateInstalled(0x0004000000055D00) {
		t.Fatal("carte vide")
	}
	d := filepath.Join(sd, "Nintendo 3DS", "00000000000000000000000000000000", "00000000000000000000000000000000", "title", "0004000e", "00055d00", "content")
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(d, "00000000.app"), []byte{1}, 0o644)
	if !a.UpdateInstalled(0x0004000000055D00) || a.UpdateInstalled(0x0004000000055E00) {
		t.Fatal("mise à jour de X : détectée pour X seulement")
	}
}
