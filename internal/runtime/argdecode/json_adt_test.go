package argdecode

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/sunholo-data/ailang/internal/eval"
	"github.com/sunholo-data/ailang/internal/types"
)

func stdJsonType() *types.TCon {
	return &types.TCon{Module: "std/json", Name: "Json"}
}

func assertJsonTagged(t *testing.T, v eval.Value, wantCtor string) *eval.TaggedValue {
	t.Helper()
	tv, ok := v.(*eval.TaggedValue)
	require.True(t, ok, "expected *eval.TaggedValue, got %T (%v)", v, v)
	assert.Equal(t, "std/json", tv.ModulePath)
	assert.Equal(t, "Json", tv.TypeName)
	assert.Equal(t, wantCtor, tv.CtorName)
	return tv
}

func TestDecodeJSON_StdJsonTopLevel(t *testing.T) {
	for _, typ := range []*types.TCon{stdJsonType(), {Name: "Json"}} {
		name := typ.Module
		if name == "" {
			name = "unqualified"
		}
		t.Run(name, func(t *testing.T) {
			t.Run("null", func(t *testing.T) {
				v, err := DecodeJSON("null", typ)
				require.NoError(t, err)
				tv := assertJsonTagged(t, v, "JNull")
				assert.Empty(t, tv.Fields)
			})

			t.Run("bool", func(t *testing.T) {
				v, err := DecodeJSON("true", typ)
				require.NoError(t, err)
				tv := assertJsonTagged(t, v, "JBool")
				require.Len(t, tv.Fields, 1)
				assert.Equal(t, true, tv.Fields[0].(*eval.BoolValue).Value)
			})

			t.Run("JInt vs JNumber", func(t *testing.T) {
				vInt, err := DecodeJSON("42", typ)
				require.NoError(t, err)
				tvInt := assertJsonTagged(t, vInt, "JInt")
				require.Len(t, tvInt.Fields, 1)
				assert.Equal(t, 42, tvInt.Fields[0].(*eval.IntValue).Value)

				vFloat, err := DecodeJSON("42.0", typ)
				require.NoError(t, err)
				tvFloat := assertJsonTagged(t, vFloat, "JNumber")
				require.Len(t, tvFloat.Fields, 1)
				assert.Equal(t, 42.0, tvFloat.Fields[0].(*eval.FloatValue).Value)
			})

			t.Run("string", func(t *testing.T) {
				v, err := DecodeJSON(`"hello"`, typ)
				require.NoError(t, err)
				tv := assertJsonTagged(t, v, "JString")
				require.Len(t, tv.Fields, 1)
				assert.Equal(t, "hello", tv.Fields[0].(*eval.StringValue).Value)
			})

			t.Run("array", func(t *testing.T) {
				v, err := DecodeJSON(`[1, 2.5, "x", null, false]`, typ)
				require.NoError(t, err)
				tv := assertJsonTagged(t, v, "JArray")
				require.Len(t, tv.Fields, 1)
				elems := tv.Fields[0].(*eval.ListValue).Elements
				require.Len(t, elems, 5)
				assertJsonTagged(t, elems[0], "JInt")
				assertJsonTagged(t, elems[1], "JNumber")
				assertJsonTagged(t, elems[2], "JString")
				assertJsonTagged(t, elems[3], "JNull")
				assertJsonTagged(t, elems[4], "JBool")
			})

			t.Run("object preserves key order and empty-string key", func(t *testing.T) {
				v, err := DecodeJSON(`{"z": 1, "": 2, "a": 3}`, typ)
				require.NoError(t, err)
				tv := assertJsonTagged(t, v, "JObject")
				require.Len(t, tv.Fields, 1)
				pairs := tv.Fields[0].(*eval.ListValue).Elements
				require.Len(t, pairs, 3)

				gotKeys := make([]string, 3)
				gotVals := make([]int, 3)
				for i, p := range pairs {
					rec := p.(*eval.RecordValue)
					gotKeys[i] = rec.Fields["key"].(*eval.StringValue).Value
					valTV := assertJsonTagged(t, rec.Fields["value"], "JInt")
					gotVals[i] = valTV.Fields[0].(*eval.IntValue).Value
				}
				assert.Equal(t, []string{"z", "", "a"}, gotKeys)
				assert.Equal(t, []int{1, 2, 3}, gotVals)
			})

			t.Run("rejects trailing data and overflow", func(t *testing.T) {
				_, err := DecodeJSON(`{"x":1} trailing`, typ)
				assert.Error(t, err)

				_, err = DecodeJSON(`1e400`, typ)
				assert.Error(t, err)
			})
		})
	}
}

func TestDecodeJSON_StdJsonNestedAndAlias(t *testing.T) {
	t.Run("top-level alias to Json", func(t *testing.T) {
		aliasType := &types.TCon{Module: "app/main", Name: "MyCfg"}
		aliases := func(con *types.TCon) (types.Type, bool) {
			if con.Name == "MyCfg" {
				return stdJsonType(), true
			}
			return nil, false
		}
		v, err := DecodeJSONWithAliases(`{"z": 1, "a": 2}`, aliasType, aliases)
		require.NoError(t, err)
		tv := assertJsonTagged(t, v, "JObject")
		pairs := tv.Fields[0].(*eval.ListValue).Elements
		require.Len(t, pairs, 2)
		// Top-level fast path preserves source key order.
		assert.Equal(t, "z", pairs[0].(*eval.RecordValue).Fields["key"].(*eval.StringValue).Value)
		assert.Equal(t, "a", pairs[1].(*eval.RecordValue).Fields["key"].(*eval.StringValue).Value)
	})

	t.Run("nested in record", func(t *testing.T) {
		recType := &types.TRecord{
			Fields: map[string]types.Type{
				"cfg":   stdJsonType(),
				"count": &types.TCon{Name: "int"},
			},
		}
		v, err := DecodeJSON(`{"cfg": {"b": [42, 42.0, null, true, "hi"], "": 0, "a": "x"}, "count": 7}`, recType)
		require.NoError(t, err)
		rec := v.(*eval.RecordValue)
		assert.Equal(t, 7, rec.Fields["count"].(*eval.IntValue).Value)

		cfgTV := assertJsonTagged(t, rec.Fields["cfg"], "JObject")
		pairs := cfgTV.Fields[0].(*eval.ListValue).Elements
		require.Len(t, pairs, 3)

		// Nested object keys are sorted lexicographically for deterministic evaluation.
		assert.Equal(t, "", pairs[0].(*eval.RecordValue).Fields["key"].(*eval.StringValue).Value)
		assert.Equal(t, "a", pairs[1].(*eval.RecordValue).Fields["key"].(*eval.StringValue).Value)
		assert.Equal(t, "b", pairs[2].(*eval.RecordValue).Fields["key"].(*eval.StringValue).Value)

		bArr := assertJsonTagged(t, pairs[2].(*eval.RecordValue).Fields["value"], "JArray")
		bElems := bArr.Fields[0].(*eval.ListValue).Elements
		require.Len(t, bElems, 5)
		assert.Equal(t, 42, assertJsonTagged(t, bElems[0], "JInt").Fields[0].(*eval.IntValue).Value)
		assert.Equal(t, 42.0, assertJsonTagged(t, bElems[1], "JNumber").Fields[0].(*eval.FloatValue).Value)
		assertJsonTagged(t, bElems[2], "JNull")
		assert.Equal(t, true, assertJsonTagged(t, bElems[3], "JBool").Fields[0].(*eval.BoolValue).Value)
		assert.Equal(t, "hi", assertJsonTagged(t, bElems[4], "JString").Fields[0].(*eval.StringValue).Value)
	})

	t.Run("nested in list (TApp)", func(t *testing.T) {
		listType := &types.TApp{
			Constructor: &types.TCon{Name: "list"},
			Args:        []types.Type{stdJsonType()},
		}
		v, err := DecodeJSON(`[1, 1.0, "s", {"k": true}]`, listType)
		require.NoError(t, err)
		list := v.(*eval.ListValue)
		require.Len(t, list.Elements, 4)
		assertJsonTagged(t, list.Elements[0], "JInt")
		assertJsonTagged(t, list.Elements[1], "JNumber")
		assertJsonTagged(t, list.Elements[2], "JString")
		assertJsonTagged(t, list.Elements[3], "JObject")
	})

	t.Run("nested overflow number errors", func(t *testing.T) {
		recType := &types.TRecord{
			Fields: map[string]types.Type{"cfg": stdJsonType()},
		}
		_, err := DecodeJSON(`{"cfg": 1e400}`, recType)
		assert.Error(t, err)
	})
}

func TestDecodeJSON_RejectsForeignJsonNominalIdentity(t *testing.T) {
	foreignJson := &types.TCon{Module: "my/pkg", Name: "Json"}

	t.Run("top-level foreign Json rejected", func(t *testing.T) {
		_, err := DecodeJSON(`{"x": 1}`, foreignJson)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsupported type constructor: Json")
		assert.Contains(t, err.Error(), "supported: scalars, Json, list[T]")
	})

	t.Run("nested foreign Json rejected", func(t *testing.T) {
		recType := &types.TRecord{
			Fields: map[string]types.Type{"cfg": foreignJson},
		}
		_, err := DecodeJSON(`{"cfg": {"x": 1}}`, recType)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsupported type constructor: Json")
	})
}
