package upstreamcorpus

import (
	"fmt"
	"go/ast"
	stdparser "go/parser"
	"go/token"
	"strconv"
)

// RegressionInputs extracts the input strings from a known upstream
// go/parser regression test. The extraction intentionally supports only the
// table shapes used by the covered tests; if upstream changes the shape, the
// extraction fails instead of silently treating a partial corpus as complete.
func RegressionInputs(path, testName string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := stdparser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	var body *ast.BlockStmt
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Name.Name == testName {
			body = fn.Body
			break
		}
	}
	if body == nil {
		return nil, fmt.Errorf("%s: test function %s not found", path, testName)
	}
	switch testName {
	case "TestEmptyFileHasValidStartEnd":
		return keyedStringInputs(path, testName, body, "src")
	case "TestRangePos", "TestIssue59180":
		return assignedStringSliceInputs(path, testName, body, "testcases")
	case "TestIncompleteSelection", "TestIssue9979":
		return rangeStringSliceInputs(path, testName, body)
	default:
		return nil, fmt.Errorf("%s: unsupported regression test %s", path, testName)
	}
}

func rangeStringSliceInputs(path, testName string, body *ast.BlockStmt) ([]string, error) {
	var values []string
	var extractErr error
	ast.Inspect(body, func(node ast.Node) bool {
		if len(values) != 0 || extractErr != nil {
			return false
		}
		rng, ok := node.(*ast.RangeStmt)
		if !ok {
			return true
		}
		list, ok := rng.X.(*ast.CompositeLit)
		if !ok || !isStringSliceType(list.Type) {
			return true
		}
		values, extractErr = stringSliceValues(path, testName, list)
		return false
	})
	if extractErr != nil {
		return nil, extractErr
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("%s: %s has no direct range string table", path, testName)
	}
	return values, nil
}

func assignedStringSliceInputs(path, testName string, body *ast.BlockStmt, variable string) ([]string, error) {
	var values []string
	var extractErr error
	ast.Inspect(body, func(node ast.Node) bool {
		if len(values) != 0 || extractErr != nil {
			return false
		}
		assign, ok := node.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
			return true
		}
		lhs, ok := assign.Lhs[0].(*ast.Ident)
		if !ok || lhs.Name != variable {
			return true
		}
		list, ok := assign.Rhs[0].(*ast.CompositeLit)
		if !ok || !isStringSliceType(list.Type) {
			return true
		}
		values, extractErr = stringSliceValues(path, testName, list)
		return false
	})
	if extractErr != nil {
		return nil, extractErr
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("%s: %s has no %s string table", path, testName, variable)
	}
	return values, nil
}

func stringSliceValues(path, testName string, list *ast.CompositeLit) ([]string, error) {
	var values []string
	for _, elt := range list.Elts {
		value, ok := literalString(elt)
		if !ok {
			return nil, fmt.Errorf("%s: %s contains a non-string table element", path, testName)
		}
		values = append(values, value)
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("%s: %s string table is empty", path, testName)
	}
	return values, nil
}

func keyedStringInputs(path, testName string, body *ast.BlockStmt, keyName string) ([]string, error) {
	var values []string
	var extractErr error
	ast.Inspect(body, func(node ast.Node) bool {
		if extractErr != nil {
			return false
		}
		kv, ok := node.(*ast.KeyValueExpr)
		if !ok {
			return true
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok || key.Name != keyName {
			return true
		}
		value, ok := literalString(kv.Value)
		if !ok {
			extractErr = fmt.Errorf("%s: %s has a non-string %s field", path, testName, keyName)
			return false
		}
		values = append(values, value)
		return true
	})
	if extractErr != nil {
		return nil, extractErr
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("%s: %s has no %s string fields", path, testName, keyName)
	}
	return values, nil
}

func isStringSliceType(expr ast.Expr) bool {
	array, ok := expr.(*ast.ArrayType)
	if !ok || array.Len != nil {
		return false
	}
	elt, ok := array.Elt.(*ast.Ident)
	return ok && elt.Name == "string"
}

func literalString(expr ast.Expr) (string, bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	return value, true
}
