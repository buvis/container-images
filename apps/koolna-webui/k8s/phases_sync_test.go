package k8s

import (
	"flag"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const (
	operatorTypesPath = "../../koolna-operator/api/v1alpha1/koolna_types.go"
	phasesTSPath      = "../frontend/src/api/phases.gen.ts"
	phaseMark         = "KoolnaPhase"
)

var update = flag.Bool("update", false, "rewrite phases.gen.ts")

func TestKoolnaPhaseUnionMatchesOperator(t *testing.T) {
	want := renderPhasesTS(operatorPhases(t))

	if *update {
		if err := os.WriteFile(phasesTSPath, []byte(want), 0o644); err != nil {
			t.Fatalf("write %s: %v", phasesTSPath, err)
		}
		return
	}

	got, err := os.ReadFile(phasesTSPath)
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("read %s: %v", phasesTSPath, err)
	}
	if err != nil || string(got) != want {
		t.Errorf("%s differs from the operator phases, expected content:\n%s", phasesTSPath, want)
	}
}

// operatorPhases returns the values of the KoolnaPhase constants of the
// operator, in file order.
func operatorPhases(t *testing.T) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), operatorTypesPath, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", operatorTypesPath, err)
	}
	var phases []string
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			if phase, ok := phaseValue(t, spec.(*ast.ValueSpec)); ok {
				phases = append(phases, phase)
			}
		}
	}
	if len(phases) == 0 {
		t.Fatalf("no %s constants in %s", phaseMark, operatorTypesPath)
	}
	return phases
}

// phaseValue reports whether spec is a phase constant and returns its value.
// A spec that looks only partly like one stops the test, so no phase is lost.
func phaseValue(t *testing.T, spec *ast.ValueSpec) (string, bool) {
	t.Helper()
	ident, ok := spec.Type.(*ast.Ident)
	typed := ok && ident.Name == phaseMark
	prefixed := slices.ContainsFunc(spec.Names, func(name *ast.Ident) bool {
		return strings.HasPrefix(name.Name, phaseMark)
	})
	if !typed && !prefixed {
		return "", false
	}

	var names []string
	for _, name := range spec.Names {
		names = append(names, name.Name)
	}
	label := strings.Join(names, ", ")
	if !typed || !prefixed {
		t.Fatalf("constant %s needs both the type and the name prefix %s", label, phaseMark)
	}
	if len(spec.Names) != 1 || len(spec.Values) != 1 {
		t.Fatalf("constant %s must be one name with one string literal", label)
	}
	lit, ok := spec.Values[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		t.Fatalf("constant %s is not a string literal", label)
	}
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		t.Fatalf("constant %s: unquote %s: %v", label, lit.Value, err)
	}
	return value, true
}

func renderPhasesTS(phases []string) string {
	quoted := make([]string, len(phases))
	for i, phase := range phases {
		quoted[i] = "'" + phase + "'"
	}
	return "// Code generated from apps/koolna-operator/api/v1alpha1/koolna_types.go. DO NOT EDIT.\n" +
		"// Refresh in apps/koolna-webui: go test -count=1 ./k8s/ -run TestKoolnaPhaseUnionMatchesOperator -update\n" +
		"export const KNOWN_KOOLNA_PHASES = [" + strings.Join(quoted, ", ") + "] as const\n" +
		"export type KnownKoolnaPhase = (typeof KNOWN_KOOLNA_PHASES)[number]\n"
}
