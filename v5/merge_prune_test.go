package jsonpatch

import (
	"bytes"
	stdjson "encoding/json"
	"reflect"
	"testing"
)

// refMergePatch is MergePatch's behaviour on generic values: object members set to null are
// removed from new values, nulls inside arrays are kept, and a non-object patch value
// replaces an object as it is.
func refMergePatch(doc, patch any) any {
	docObj, docIsObj := doc.(map[string]any)
	patchObj, patchIsObj := patch.(map[string]any)
	if !docIsObj {
		return refPrune(patch)
	}
	if !patchIsObj {
		return patch
	}
	for k, v := range patchObj {
		if v == nil {
			delete(docObj, k)
			continue
		}
		cur, ok := docObj[k]
		if !ok || cur == nil {
			docObj[k] = refPrune(v)
			continue
		}
		docObj[k] = refMergePatch(cur, v)
	}
	return docObj
}

func refPrune(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			if e == nil {
				delete(t, k)
			} else {
				t[k] = refPrune(e)
			}
		}
	case []any:
		for i, e := range t {
			if e != nil {
				t[i] = refPrune(e)
			}
		}
	}
	return v
}

func decodeGeneric(t *testing.T, data []byte) any {
	t.Helper()
	d := stdjson.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		t.Fatalf("decode %q: %v", data, err)
	}
	return v
}

func checkMergeMatchesReference(t *testing.T, doc, patch []byte) {
	t.Helper()
	if !stdjson.Valid(doc) || !stdjson.Valid(patch) {
		return
	}
	docV := decodeGeneric(t, doc)
	patchV := decodeGeneric(t, patch)
	if _, ok := docV.(map[string]any); !ok {
		return
	}
	if _, ok := patchV.(map[string]any); !ok {
		return
	}

	got, err := MergePatch(doc, patch)
	if err != nil {
		t.Fatalf("MergePatch(%s, %s): %v", doc, patch, err)
	}
	want := refMergePatch(docV, patchV)
	if gotV := decodeGeneric(t, got); !reflect.DeepEqual(gotV, want) {
		t.Fatalf("MergePatch(%s, %s)\n got: %s\nwant: %v", doc, patch, got, want)
	}
}

var pruneCases = []struct{ doc, patch string }{
	{`{"a":1}`, `{"b":{"c":2,"d":[1,2,{"e":"x"}]}}`},
	{`{"a":1}`, `{"b":{"c":null,"d":2}}`},
	{`{"a":1}`, `{"b":[null,{"c":null,"d":1}]}`},
	{`{"a":{"x":1}}`, `{"a":{"y":{"z":null,"w":"null"}}}`},
	{`{"a":{"x":1}}`, `{"a":[{"z":null}]}`},
	{`{"a":null}`, `{"a":{"b":null,"c":"nullable"}}`},
	{`{"a":1}`, `{"b":"null","c":{"d":"null"}}`},
	{`{"a":1}`, `{"b" : { "c" : [ 1 , { "d" : true } ] } }`},
	{`{"a":1}`, `{"b":{"c":null}, "e":{"f":1}}`},
	{`{}`, `{"imp":[{"id":"1","banner":{"w":300,"h":250},"ext":{"prebid":{"bidder":{"a":{"p":null}}}}}]}`},
}

func TestMergePatchPrunesLikeReference(t *testing.T) {
	for _, c := range pruneCases {
		checkMergeMatchesReference(t, []byte(c.doc), []byte(c.patch))
	}
}

func FuzzMergePatchPrune(f *testing.F) {
	for _, c := range pruneCases {
		f.Add([]byte(c.doc), []byte(c.patch))
	}
	f.Fuzz(func(t *testing.T, doc, patch []byte) {
		checkMergeMatchesReference(t, doc, patch)
	})
}
