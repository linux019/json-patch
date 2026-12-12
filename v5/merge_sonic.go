package jsonpatch

import (
	"bytes"
	"strings"

	"github.com/bytedance/sonic/ast"
)

// isJSONObject reports whether data, after leading white space, starts an object.
func isJSONObject(data []byte) bool {
	data = bytes.TrimLeft(data, " \t\r\n")
	return len(data) > 0 && data[0] == '{'
}

// sonicMergePatch merges two valid JSON objects with sonic's lazy AST. Values that are not
// changed are never decoded and are written out as their original bytes. The null rules are
// the same as mergeDocs with pruneNulls.
func sonicMergePatch(docData, patchData []byte) ([]byte, error) {
	doc := ast.NewRaw(string(docData))
	patch := ast.NewRaw(string(patchData))
	if err := sonicMergeObject(&doc, &patch); err != nil {
		return nil, err
	}
	return doc.MarshalJSON()
}

func sonicMergeObject(doc, patch *ast.Node) error {
	it, err := patch.Properties()
	if err != nil {
		return err
	}
	var pair ast.Pair
	for it.Next(&pair) {
		val := pair.Value
		if val.TypeSafe() == ast.V_NULL {
			if _, err := doc.Unset(pair.Key); err != nil {
				return err
			}
			continue
		}

		cur := doc.Get(pair.Key)
		switch {
		case !cur.Exists() || cur.TypeSafe() == ast.V_NULL || cur.TypeSafe() != ast.V_OBJECT:
			if err := sonicPruneNulls(&val); err != nil {
				return err
			}
		case val.TypeSafe() == ast.V_OBJECT:
			if err := sonicMergeObject(cur, &val); err != nil {
				return err
			}
			continue
		}
		if _, err := doc.Set(pair.Key, val); err != nil {
			return err
		}
	}
	return nil
}

func sonicPruneNulls(n *ast.Node) error {
	raw, err := n.Raw()
	if err != nil {
		return err
	}
	if !strings.Contains(raw, "null") {
		return nil
	}

	switch n.TypeSafe() {
	case ast.V_OBJECT:
		it, err := n.Properties()
		if err != nil {
			return err
		}
		pruned := ast.NewObject(nil)
		var pair ast.Pair
		for it.Next(&pair) {
			if pair.Value.TypeSafe() == ast.V_NULL {
				continue
			}
			val := pair.Value
			if err := sonicPruneNulls(&val); err != nil {
				return err
			}
			if _, err := pruned.Set(pair.Key, val); err != nil {
				return err
			}
		}
		*n = pruned
	case ast.V_ARRAY:
		it, err := n.Values()
		if err != nil {
			return err
		}
		pruned := ast.NewArray(nil)
		var val ast.Node
		for it.Next(&val) {
			elem := val
			if elem.TypeSafe() != ast.V_NULL {
				if err := sonicPruneNulls(&elem); err != nil {
					return err
				}
			}
			if err := pruned.Add(elem); err != nil {
				return err
			}
		}
		*n = pruned
	}
	return nil
}
