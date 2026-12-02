package proc

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoBareExec : aucun lancement de programme hors de ce paquet, sinon une invite de commandes
// s'ouvre sous Windows quand coop tourne sans console. Les fichiers _test.go ne comptent pas.
func TestNoBareExec(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", ".."))
	self, _ := filepath.Abs(".")
	var bad []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p == self || d.Name() == "node_modules" || d.Name() == "frontend" || (p != root && strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, src, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if x, ok := sel.X.(*ast.Ident); ok && x.Name == "exec" &&
					(sel.Sel.Name == "Command" || sel.Sel.Name == "CommandContext") {
					bad = append(bad, p+": exec."+sel.Sel.Name)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bad {
		t.Errorf("%s : utiliser proc.Command / proc.CommandContext (pas d'invite de commandes sous Windows)", b)
	}
}

func TestRunningUnknown(t *testing.T) {
	if Running("pas-un-programme-coop-xyz.exe") {
		t.Fatal("programme imaginaire trouvé")
	}
}
