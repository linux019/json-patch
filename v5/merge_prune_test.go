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

// hasDuplicateKeys reports whether any object in data repeats a key. Such JSON is ambiguous:
// the reference keeps the last value, while the sonic path updates the first.
func hasDuplicateKeys(data []byte) bool {
	d := stdjson.NewDecoder(bytes.NewReader(data))
	type frame struct {
		keys    map[string]bool
		wantKey bool
	}
	var stack []*frame
	for {
		tok, err := d.Token()
		if err != nil {
			return false
		}
		var top *frame
		if len(stack) > 0 {
			top = stack[len(stack)-1]
		}
		switch v := tok.(type) {
		case stdjson.Delim:
			switch v {
			case '{':
				if top != nil && top.keys != nil {
					top.wantKey = true
				}
				stack = append(stack, &frame{keys: map[string]bool{}, wantKey: true})
			case '[':
				if top != nil && top.keys != nil {
					top.wantKey = true
				}
				stack = append(stack, &frame{})
			default:
				stack = stack[:len(stack)-1]
			}
		case string:
			if top != nil && top.keys != nil && top.wantKey {
				if top.keys[v] {
					return true
				}
				top.keys[v] = true
				top.wantKey = false
				continue
			}
			if top != nil && top.keys != nil {
				top.wantKey = true
			}
		default:
			if top != nil && top.keys != nil {
				top.wantKey = true
			}
		}
	}
}

func checkMergeMatchesReference(t *testing.T, doc, patch []byte) {
	t.Helper()
	if !stdjson.Valid(doc) || !stdjson.Valid(patch) {
		return
	}
	if hasDuplicateKeys(doc) || hasDuplicateKeys(patch) {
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
	{`{"a":1}`, `{"b":"null","c":{"d":"\u006eull"}}`},
	{`{"a":1}`, `{"b" : { "c" : [ 1 , { "d" : true } ] } }`},
	{`{"a":1}`, `{"b":{"c":null}, "e":{"f":1}}`},
	{`{"a":1,"b":{"x":1}}`, `{"a":null,"b":{"x":null,"y":2}}`},
	{`{"a":{"x":1}}`, `{"a":"s","b":[{"c":{"d":null}}]}`},
	{`{"a":"s"}`, `{"a":{"b":null,"c":1}}`},
	{"{\n \"a\" : 1 }", "{ \"b\" :\t{ \"c\" : null } }"},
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

func TestHasDuplicateKeys(t *testing.T) {
	cases := map[string]bool{
		`{"a":1,"b":2}`:             false,
		`{"a":1,"a":2}`:             true,
		`{"a":{"b":1},"c":{"b":2}}`: false,
		`{"a":{"b":1,"b":2}}`:       true,
		`{"a":[{"b":1},{"b":2}]}`:   false,
		`{"a":"a","b":"a"}`:         false,
		`[{"a":1},{"a":1,"a":2}]`:   true,
	}
	for in, want := range cases {
		if got := hasDuplicateKeys([]byte(in)); got != want {
			t.Errorf("hasDuplicateKeys(%s) = %v, want %v", in, got, want)
		}
	}
}

func TestMergePatchKeepsPatchKeyOrder(t *testing.T) {
	got, err := MergePatch([]byte(`{"z":1,"a":{"m":1}}`), []byte(`{"y":2,"a":{"b":1,"n":2},"c":3,"b":4}`))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"z":1,"a":{"m":1,"b":1,"n":2},"y":2,"c":3,"b":4}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}
