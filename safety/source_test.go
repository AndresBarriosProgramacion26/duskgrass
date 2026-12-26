package safety

import (
	"go/ast"
	"testing"
)

// What an AI from outside does is marked as its own wherever it is kept, so plugs.go never runs an action the way the
// person's click does.
func TestOutsideActionsKeepTheirSource(t *testing.T) {
	ast.Inspect(file(t, "plugs.go"), func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		s, ok := c.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if x, ok := s.X.(*ast.Ident); ok {
			if x.Name == "h" && (s.Sel.Name == "do" || s.Sel.Name == "remind" || s.Sel.Name == "session" || s.Sel.Name == "ask") {
				t.Errorf("plugs.go calls h.%s, which forgets that an outside AI asked", s.Sel.Name)
			}
			if x.Name == "a" && s.Sel.Name == "log" {
				t.Error("plugs.go writes down what was done without saying an outside AI did it")
			}
		}
		return true
	})
}
