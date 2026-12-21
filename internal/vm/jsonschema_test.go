package vm_test

import (
	"strings"
	"testing"
)

// M-STD-JSONSCHEMA (#1888): comprehensive Draft 2020-12 validation tests
// covering compile-time strictness, all core/applicator/validation keywords,
// JInt/JNumber exactness, Unicode code-point lengths, RE2 patterns, local $ref
// with RFC 6901 escaping, cycle/depth guards, and evaluator/VM parity.

const jsonSchemaCompileRejectionsSource = `module jsonschema_compile
import std/json (Json, JNull, decode)
import std/jsonschema (compile, validate, formatErrors)
import std/result (Ok, Err)
import std/list (map)
import std/string (join, startsWith, contains)

func mustDecode(s: string) -> Json =
  match decode(s) {
    Ok(j) => j,
    Err(_) => JNull
  }

func expectCompileErr(label: string, schemaStr: string, wantSubstr: string) -> string =
  match compile(mustDecode(schemaStr)) {
    Ok(_) => "${label}:UNEXPECTED_OK",
    Err(msg) => if contains(msg, wantSubstr) then "${label}:OK" else "${label}:WRONG_ERR(${msg})"
  }

func expectCompileOk(label: string, schemaStr: string) -> string =
  match compile(mustDecode(schemaStr)) {
    Ok(_) => "${label}:OK",
    Err(msg) => "${label}:UNEXPECTED_ERR(${msg})"
  }

export func main() -> string {
  let checks = [
    expectCompileErr("root_num", "42", "boolean or object"),
    expectCompileErr("root_str", "\"hi\"", "boolean or object"),
    expectCompileErr("root_arr", "[]", "boolean or object"),
    expectCompileErr("root_null", "null", "boolean or object"),
    expectCompileErr("unknown_kw", "{\"typee\":\"string\"}", "typee"),
    expectCompileErr("dyn_ref", "{\"$dynamicRef\":\"#a\"}", "$dynamicRef"),
    expectCompileErr("uneval_props", "{\"unevaluatedProperties\":false}", "unevaluatedProperties"),
    expectCompileErr("format_kw", "{\"type\":\"string\",\"format\":\"email\"}", "format"),
    expectCompileErr("remote_https", "{\"$ref\":\"https://example.com/s.json\"}", "remote $ref"),
    expectCompileErr("remote_file", "{\"$ref\":\"file:///etc/passwd\"}", "remote $ref"),
    expectCompileErr("bad_frag", "{\"$ref\":\"#foo\"}", "unsupported JSON Pointer"),
    expectCompileErr("missing_ref", "{\"$ref\":\"#/$defs/missing\"}", "unresolved local $ref"),
    expectCompileErr("bad_escape", "{\"$ref\":\"#/$defs/a~2b\"}", "escape"),
    expectCompileErr("req_str", "{\"required\":\"foo\"}", "required"),
    expectCompileErr("bad_type", "{\"type\":\"bogus\"}", "bogus"),
    expectCompileErr("empty_type_arr", "{\"type\":[]}", "non-empty"),
    expectCompileErr("dup_type_arr", "{\"type\":[\"string\",\"string\"]}", "duplicate"),
    expectCompileErr("empty_enum", "{\"enum\":[]}", "non-empty"),
    expectCompileErr("mult_zero", "{\"multipleOf\":0}", "strictly greater than 0"),
    expectCompileErr("mult_neg", "{\"multipleOf\":-2}", "strictly greater than 0"),
    expectCompileErr("min_len_neg", "{\"minLength\":-1}", "non-negative integer"),
    expectCompileErr("min_items_neg", "{\"minItems\":-1}", "non-negative integer"),
    expectCompileErr("min_props_neg", "{\"minProperties\":-1}", "non-negative integer"),
    expectCompileErr("min_contains_neg", "{\"minContains\":-1}", "non-negative integer"),
    expectCompileErr("bad_regex_backref", "{\"pattern\":\"(a)\\\\1\"}", "RE2"),
    expectCompileErr("bad_regex_lookahead", "{\"pattern\":\"(?=a)a\"}", "RE2"),
    expectCompileErr("bad_patprop_regex", "{\"patternProperties\":{\"[unclosed\":{\"type\":\"string\"}}}", "RE2"),
    expectCompileOk("annotations", "{\"$schema\":\"https://json-schema.org/draft/2020-12/schema\",\"$id\":\"urn:test\",\"$comment\":\"ok\",\"title\":\"T\",\"description\":\"D\",\"default\":null,\"examples\":[1],\"deprecated\":false,\"readOnly\":true,\"writeOnly\":false,\"type\":\"integer\"}")
  ];
  let validateErrCheck = match validate(mustDecode("{\"typee\":\"string\"}"), mustDecode("\"x\"")) {
    Ok(_) => "val_err:UNEXPECTED_OK",
    Err(errs) =>
      let formatted = formatErrors(errs) in
      if startsWith(formatted, " [$schema]:") && contains(formatted, "typee")
      then "val_err:OK"
      else "val_err:BAD(${formatted})"
  };
  join(",", checks ++ [validateErrCheck])
}
`

const jsonSchemaKeywordsSource = `module jsonschema_keywords
import std/json (Json, JNull, decode, JInt, JNumber, JArray, JObject)
import std/jsonschema (compile, validateCompiled, validate, isValid, formatErrors)
import std/result (Ok, Err)
import std/string (join, contains)

func mustDecode(s: string) -> Json =
  match decode(s) {
    Ok(j) => j,
    Err(_) => JNull
  }

func checkBool(label: string, schemaStr: string, instStr: string, want: bool) -> string =
  let got = isValid(mustDecode(schemaStr), mustDecode(instStr)) in
  if got == want then "${label}:OK" else "${label}:FAIL(got=${show(got)})"

func checkJson(label: string, schema: Json, inst: Json, want: bool) -> string =
  let got = isValid(schema, inst) in
  if got == want then "${label}:OK" else "${label}:FAIL(got=${show(got)})"

func checkErrHas(label: string, schemaStr: string, instStr: string, wantPath: string, wantKw: string) -> string =
  match validate(mustDecode(schemaStr), mustDecode(instStr)) {
    Ok(_) => "${label}:UNEXPECTED_OK",
    Err(errs) =>
      let ok = match errs {
        [e, ..._] => e.path == wantPath && e.keyword == wantKw,
        [] => false
      } in
      if ok then "${label}:OK" else "${label}:BAD(${formatErrors(errs)})"
  }

export func main() -> string {
  let checks = [
    -- Boolean schemas
    checkBool("bool_true", "true", "123", true),
    checkErrHas("bool_false", "false", "123", "", "false"),

    -- Types + JInt/JNumber
    checkBool("type_null_ok", "{\"type\":\"null\"}", "null", true),
    checkBool("type_null_no", "{\"type\":\"null\"}", "false", false),
    checkBool("type_bool_ok", "{\"type\":\"boolean\"}", "true", true),
    checkBool("type_int_ok", "{\"type\":\"integer\"}", "42", true),
    checkJson("type_int_jnum_whole", mustDecode("{\"type\":\"integer\"}"), JNumber(3.0), true),
    checkJson("type_int_jnum_frac", mustDecode("{\"type\":\"integer\"}"), JNumber(3.5), false),
    checkBool("type_num_int", "{\"type\":\"number\"}", "42", true),
    checkBool("type_num_float", "{\"type\":\"number\"}", "3.5", true),
    checkBool("type_num_str", "{\"type\":\"number\"}", "\"42\"", false),
    checkBool("type_arr_multi_ok", "{\"type\":[\"string\",\"null\"]}", "null", true),
    checkBool("type_arr_multi_no", "{\"type\":[\"string\",\"null\"]}", "5", false),
    checkJson("type_nan_not_num", mustDecode("{\"type\":\"number\"}"), JNumber(0.0 / 0.0), false),
    checkJson("type_inf_not_num", mustDecode("{\"type\":\"number\"}"), JNumber(1.0 / 0.0), false),

    -- enum & const with JInt/JNumber equality & large int64 precision
    checkJson("const_int_float", mustDecode("{\"const\":3}"), JNumber(3.0), true),
    checkJson("const_float_int", JObject([{ key: "const", value: JNumber(3.0) }]), JInt(3), true),
    checkJson("const_big_int_neq", JObject([{ key: "const", value: JInt(9007199254740993) }]), JNumber(9007199254740992.0), false),
    checkJson("const_big_int_eq", JObject([{ key: "const", value: JInt(9007199254740993) }]), JInt(9007199254740993), true),
    checkBool("const_obj_order", "{\"const\":{\"a\":1,\"b\":2}}", "{\"b\":2,\"a\":1}", true),
    checkJson("enum_int_float", mustDecode("{\"enum\":[1,2,3]}"), JNumber(2.0), true),
    checkBool("enum_no", "{\"enum\":[\"a\",\"b\"]}", "\"c\"", false),

    -- Numeric bounds & exact decimal multipleOf
    checkBool("min_eq", "{\"minimum\":5}", "5", true),
    checkBool("min_lt", "{\"minimum\":5}", "4", false),
    checkBool("max_eq", "{\"maximum\":5}", "5", true),
    checkBool("max_gt", "{\"maximum\":5}", "6", false),
    checkBool("exmin_eq", "{\"exclusiveMinimum\":5}", "5", false),
    checkBool("exmin_gt", "{\"exclusiveMinimum\":5}", "5.01", true),
    checkBool("exmax_eq", "{\"exclusiveMaximum\":5}", "5", false),
    checkBool("exmax_lt", "{\"exclusiveMaximum\":5}", "4.99", true),
    checkBool("num_non_num_pass", "{\"minimum\":5}", "\"hi\"", true),
    checkBool("mult_int_ok", "{\"multipleOf\":3}", "9", true),
    checkBool("mult_int_no", "{\"multipleOf\":3}", "10", false),
    checkBool("mult_dec_03_01", "{\"multipleOf\":0.1}", "0.3", true),
    checkBool("mult_dec_035_01", "{\"multipleOf\":0.1}", "0.35", false),
    checkBool("mult_dec_15_025", "{\"multipleOf\":0.25}", "1.5", true),
    checkBool("mult_dec_neg", "{\"multipleOf\":0.5}", "-2.5", true),
    checkBool("mult_dec_zero", "{\"multipleOf\":0.1}", "0", true),
    checkBool("mult_dec_small_div", "{\"multipleOf\":0.0001}", "0.0075", true),
    checkJson("mult_big_int_ok", JObject([{ key: "multipleOf", value: JInt(3) }]), JInt(9007199254740993), true),

    -- String: Unicode code points & RE2 unanchored pattern
    checkBool("str_min_rune_ok", "{\"minLength\":1}", "\"é\"", true),
    checkBool("str_max_rune_ok", "{\"maxLength\":1}", "\"🚀\"", true),
    checkBool("str_min_emoji_no", "{\"minLength\":2}", "\"🚀\"", false),
    checkBool("str_max_emoji_ok", "{\"maxLength\":3}", "\"a🚀b\"", true),
    checkBool("str_pat_unanchored", "{\"pattern\":\"[0-9]+\"}", "\"abc123def\"", true),
    checkBool("str_pat_no", "{\"pattern\":\"^[0-9]+$\"}", "\"abc123\"", false),

    -- Array: prefixItems + items (Draft 2020-12), minItems/maxItems, uniqueItems, contains/minContains/maxContains
    checkBool("arr_prefix_ok", "{\"prefixItems\":[{\"type\":\"integer\"},{\"type\":\"string\"}],\"items\":{\"type\":\"boolean\"}}", "[1,\"a\",true,false]", true),
    checkErrHas("arr_prefix_bad_tail", "{\"prefixItems\":[{\"type\":\"integer\"}],\"items\":{\"type\":\"string\"}}", "[1,42]", "/1", "type"),
    checkBool("arr_min_no", "{\"minItems\":2}", "[1]", false),
    checkBool("arr_max_no", "{\"maxItems\":2}", "[1,2,3]", false),
    checkJson("arr_unique_int_float_dup", mustDecode("{\"uniqueItems\":true}"), JArray([JInt(3), JNumber(3.0)]), false),
    checkBool("arr_unique_ok", "{\"uniqueItems\":true}", "[1,2,3]", true),
    checkBool("arr_contains_ok", "{\"contains\":{\"type\":\"integer\"}}", "[\"a\",1,\"b\"]", true),
    checkBool("arr_contains_no", "{\"contains\":{\"type\":\"integer\"}}", "[\"a\",\"b\"]", false),
    checkBool("arr_min_contains_zero", "{\"contains\":{\"type\":\"integer\"},\"minContains\":0}", "[\"a\"]", true),
    checkBool("arr_max_contains_ok", "{\"contains\":{\"type\":\"integer\"},\"minContains\":1,\"maxContains\":2}", "[1,\"a\",2]", true),
    checkBool("arr_max_contains_no", "{\"contains\":{\"type\":\"integer\"},\"maxContains\":1}", "[1,2]", false),

    -- Object: properties, patternProperties, additionalProperties, required, min/maxProperties, propertyNames, dependent*
    checkBool("obj_props_ok", "{\"type\":\"object\",\"properties\":{\"a\":{\"type\":\"integer\"}},\"required\":[\"a\"],\"additionalProperties\":false}", "{\"a\":1}", true),
    checkErrHas("obj_req_missing", "{\"required\":[\"name\"]}", "{}", "", "required"),
    checkErrHas("obj_addl_false", "{\"properties\":{\"a\":{\"type\":\"integer\"}},\"additionalProperties\":false}", "{\"a\":1,\"b\":2}", "/b", "additionalProperties"),
    checkBool("obj_addl_schema", "{\"properties\":{\"a\":{\"type\":\"integer\"}},\"additionalProperties\":{\"type\":\"string\"}}", "{\"a\":1,\"b\":\"ok\"}", true),
    checkBool("obj_patprop_addl", "{\"patternProperties\":{\"^x-\":{\"type\":\"integer\"}},\"additionalProperties\":false}", "{\"x-id\":7}", true),
    checkBool("obj_patprop_no", "{\"patternProperties\":{\"^x-\":{\"type\":\"integer\"}},\"additionalProperties\":false}", "{\"x-id\":\"bad\"}", false),
    checkBool("obj_min_props", "{\"minProperties\":2}", "{\"a\":1}", false),
    checkBool("obj_max_props", "{\"maxProperties\":1}", "{\"a\":1,\"b\":2}", false),
    checkBool("obj_propnames_ok", "{\"propertyNames\":{\"pattern\":\"^[a-z]+$\"}}", "{\"abc\":1}", true),
    checkBool("obj_propnames_no", "{\"propertyNames\":{\"pattern\":\"^[a-z]+$\"}}", "{\"ABC\":1}", false),
    checkBool("obj_dep_req_ok", "{\"dependentRequired\":{\"a\":[\"b\"]}}", "{\"a\":1,\"b\":2}", true),
    checkErrHas("obj_dep_req_no", "{\"dependentRequired\":{\"a\":[\"b\"]}}", "{\"a\":1}", "", "dependentRequired"),
    checkBool("obj_dep_req_untrig", "{\"dependentRequired\":{\"a\":[\"b\"]}}", "{\"c\":1}", true),
    checkBool("obj_dep_schema_ok", "{\"dependentSchemas\":{\"a\":{\"required\":[\"b\"]}}}", "{\"a\":1,\"b\":2}", true),
    checkBool("obj_dep_schema_no", "{\"dependentSchemas\":{\"a\":{\"required\":[\"b\"]}}}", "{\"a\":1}", false),

    -- Applicators: allOf, anyOf, oneOf, not, if/then/else
    checkBool("allof_ok", "{\"allOf\":[{\"type\":\"integer\"},{\"minimum\":0}]}", "5", true),
    checkBool("allof_no", "{\"allOf\":[{\"type\":\"integer\"},{\"minimum\":10}]}", "5", false),
    checkBool("anyof_ok", "{\"anyOf\":[{\"type\":\"string\"},{\"type\":\"integer\"}]}", "5", true),
    checkBool("anyof_no", "{\"anyOf\":[{\"type\":\"string\"},{\"type\":\"integer\"}]}", "true", false),
    checkBool("oneof_one", "{\"oneOf\":[{\"multipleOf\":3},{\"multipleOf\":5}]}", "9", true),
    checkBool("oneof_two", "{\"oneOf\":[{\"multipleOf\":3},{\"multipleOf\":5}]}", "15", false),
    checkBool("oneof_zero", "{\"oneOf\":[{\"multipleOf\":3},{\"multipleOf\":5}]}", "7", false),
    checkBool("not_ok", "{\"not\":{\"type\":\"string\"}}", "5", true),
    checkBool("not_no", "{\"not\":{\"type\":\"string\"}}", "\"hi\"", false),
    checkBool("if_then_ok", "{\"if\":{\"type\":\"integer\"},\"then\":{\"minimum\":0},\"else\":{\"type\":\"string\"}}", "5", true),
    checkBool("if_then_no", "{\"if\":{\"type\":\"integer\"},\"then\":{\"minimum\":0},\"else\":{\"type\":\"string\"}}", "-1", false),
    checkBool("if_else_ok", "{\"if\":{\"type\":\"integer\"},\"then\":{\"minimum\":0},\"else\":{\"type\":\"string\"}}", "\"ok\"", true),
    checkBool("if_else_no", "{\"if\":{\"type\":\"integer\"},\"then\":{\"minimum\":0},\"else\":{\"type\":\"string\"}}", "true", false),
    checkBool("then_no_if", "{\"then\":{\"type\":\"integer\"}}", "\"str\"", true),

    -- RFC 6901 error path escaping
    checkErrHas("err_escape_path", "{\"properties\":{\"a/b\":{\"properties\":{\"c~d\":{\"type\":\"integer\"}}}}}", "{\"a/b\":{\"c~d\":\"bad\"}}", "/a~1b/c~0d", "type")
  ];
  join(",", checks)
}
`

const jsonSchemaRefsAndCyclesSource = `module jsonschema_refs
import std/json (Json, JNull, decode)
import std/jsonschema (compile, validateCompiled, validate, isValid, formatErrors)
import std/result (Ok, Err)
import std/string (join, contains)

func mustDecode(s: string) -> Json =
  match decode(s) {
    Ok(j) => j,
    Err(_) => JNull
  }

func deepList(n: int) -> string =
  if n <= 0 then "{\"val\":0}"
  else "{\"val\":${show(n)},\"next\":${deepList(n - 1)}}"

export func main() -> string {
  -- Local $defs + $ref with Draft 2020-12 sibling keyword
  let refSchema = "{\"$defs\":{\"posInt\":{\"type\":\"integer\",\"minimum\":1}},\"$ref\":\"#/$defs/posInt\",\"maximum\":10}";
  let r1 = match compile(mustDecode(refSchema)) {
    Ok(s) =>
      let ok = match validateCompiled(s, mustDecode("5")) { Ok(_) => true, Err(_) => false } in
      let badMin = match validateCompiled(s, mustDecode("0")) { Ok(_) => false, Err(_) => true } in
      let badMax = match validateCompiled(s, mustDecode("11")) { Ok(_) => false, Err(_) => true } in
      if ok && badMin && badMax then "ref_sibling:OK" else "ref_sibling:FAIL",
    Err(m) => "ref_sibling:ERR(${m})"
  };

  -- RFC 6901 ~0 and ~1 unescaping (~01 -> ~1, a~1b -> a/b)
  let escSchema = "{\"$defs\":{\"a/b\":{\"properties\":{\"~1\":{\"type\":\"string\"}}}},\"$ref\":\"#/$defs/a~1b/properties/~01\"}";
  let r2 = if isValid(mustDecode(escSchema), mustDecode("\"hi\"")) && not isValid(mustDecode(escSchema), mustDecode("9"))
           then "ref_escape:OK" else "ref_escape:FAIL";

  -- Valid finite recursive schema (linked list)
  let listSchema = "{\"$defs\":{\"node\":{\"type\":\"object\",\"properties\":{\"val\":{\"type\":\"integer\"},\"next\":{\"$ref\":\"#/$defs/node\"}},\"required\":[\"val\"]}},\"$ref\":\"#/$defs/node\"}";
  let r3 = if isValid(mustDecode(listSchema), mustDecode("{\"val\":1,\"next\":{\"val\":2}}")) &&
              not isValid(mustDecode(listSchema), mustDecode("{\"val\":1,\"next\":{\"val\":\"bad\"}}"))
           then "ref_recursive_ok:OK" else "ref_recursive_ok:FAIL";

  -- Direct cycle refused cleanly
  let directCycle = "{\"$defs\":{\"a\":{\"$ref\":\"#/$defs/a\"}},\"$ref\":\"#/$defs/a\"}";
  let r4 = match validate(mustDecode(directCycle), mustDecode("1")) {
    Ok(_) => "direct_cycle:UNEXPECTED_OK",
    Err(errs) =>
      let txt = formatErrors(errs) in
      if contains(txt, "[$ref]") && contains(txt, "cyclic") then "direct_cycle:OK" else "direct_cycle:BAD(${txt})"
  };

  -- Mutual cycle refused cleanly
  let mutualCycle = "{\"$defs\":{\"a\":{\"$ref\":\"#/$defs/b\"},\"b\":{\"$ref\":\"#/$defs/a\"}},\"$ref\":\"#/$defs/a\"}";
  let r5 = match validate(mustDecode(mutualCycle), mustDecode("1")) {
    Ok(_) => "mutual_cycle:UNEXPECTED_OK",
    Err(errs) =>
      let txt = formatErrors(errs) in
      if contains(txt, "[$ref]") && contains(txt, "cyclic") then "mutual_cycle:OK" else "mutual_cycle:BAD(${txt})"
  };

  -- Depth ceiling (> 64) refused cleanly
  let r6 = match validate(mustDecode(listSchema), mustDecode(deepList(70))) {
    Ok(_) => "depth_cap:UNEXPECTED_OK",
    Err(errs) =>
      let txt = formatErrors(errs) in
      if contains(txt, "[$ref]") && contains(txt, "maximum validation depth") then "depth_cap:OK" else "depth_cap:BAD(${txt})"
  };

  -- Self-reference "#"
  let selfRef = "{\"type\":\"object\",\"properties\":{\"child\":{\"$ref\":\"#\"}}}";
  let r7 = if isValid(mustDecode(selfRef), mustDecode("{\"child\":{}}")) &&
              not isValid(mustDecode(selfRef), mustDecode("{\"child\":42}"))
           then "ref_self:OK" else "ref_self:FAIL";

  join(",", [r1, r2, r3, r4, r5, r6, r7])
}
`

func assertAllChecksOk(t *testing.T, name, source string) {
	t.Helper()
	var first string
	for run := 0; run < 2; run++ {
		e, eerr, v, verr := runBothEngines(t, name, source)
		if eerr != nil || verr != nil {
			t.Fatalf("%s run %d: eval err %v, vm err %v", name, run, eerr, verr)
		}
		if e != v {
			t.Fatalf("%s run %d: engines differ:\n eval: %s\n   vm: %s", name, run, e, v)
		}
		for _, part := range strings.Split(e, ",") {
			if !strings.HasSuffix(part, ":OK") {
				t.Errorf("%s run %d: check failed: %s (full: %s)", name, run, part, e)
			}
		}
		if run == 0 {
			first = e
		} else if e != first {
			t.Fatalf("%s nondeterministic:\n run 0: %s\n run 1: %s", name, first, e)
		}
	}
}

func TestJsonSchemaCompileRejectionsBothEngines(t *testing.T) {
	assertAllChecksOk(t, "jsonschema_compile", jsonSchemaCompileRejectionsSource)
}

func TestJsonSchemaKeywordsBothEngines(t *testing.T) {
	assertAllChecksOk(t, "jsonschema_keywords", jsonSchemaKeywordsSource)
}

func TestJsonSchemaRefsAndCyclesBothEngines(t *testing.T) {
	assertAllChecksOk(t, "jsonschema_refs", jsonSchemaRefsAndCyclesSource)
}
