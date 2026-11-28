## Required Program Structure

```ailang
module myproject/mymodule

export func main() -> () ! {IO} {
  println(show(42))  -- println is in prelude, no import needed!
}
```

**Rules:**
1. First line MUST be `module path/name` matching the file path
2. Use `println(show(value))` for numbers, `println(str)` for strings. **Prefer `show` over `intToStr`/`floatToStr`** — `show` works on ALL types
3. **Pick ONE function-body style per function and stick to it:**
   - **Block body** `func f() ! {IO} { ... }` — one `let` per line, NO `in`. Statements are separated by newlines (canonical, what `ailang fmt` writes) or by `;` (also accepted)
   - **Expression body** `func f() ! {IO} = let x = a in let y = b in finalExpr` — `in` keyword, NO semicolons
   - **The `= {` trap**: `func f() = { a; b }` mixes both styles. `=` means expression body (no `;`); for multiple statements DROP the `=` → `func f() { a; b }`. (Error: `PAR017: ';' is only valid inside { } block bodies`.)
4. No loops — use recursion
5. **Output raw AILANG code only** — no markdown fences (`` ``` ``), no prose, no JSON wrappers. The first line must be `module ...`.

## What AILANG Does NOT Have

| Invalid | Use Instead |
|-----------|----------------|
| `for`/`while` loops | Recursion |
| `[x*2 for x in xs]` | `map(\x. x*2, xs)` or recursion |
| `range(n)` | `range(0, n)`: two args, end exclusive |
| `acc ++ [x]` / `A.set` / `M.insert` once per loop step | O(n²): build in one pass, see "Cost Model" |
| `var`/`let mut` | Immutable `let` bindings |
| `list.map()` | `map(f, list)` |
| `import "std/io"` | `import std/io (println)` |
| `{"key": "val"}` | `jo([kv("key", js("val"))])` |
| `f(a)(b)` for multi-arg func | `f(a, b)` - multi-arg funcs use commas |
| `if x { ... }` | `if x then ... else ...` - NO braces! |
| mixing `let x = e in` with `;` | Use ONE style consistently |
| `let (x, y) = tuple` | Use `match tuple { (x, y) => ... }` |
| `\(a, b). body` or `\a, b. body` | Inline: `\a b. body` (space-separated, called `f(a, b)`). Named: `func(a: T, b: U) -> R { body }` |
| nested `func f(...) =` | Use `let f = \x. body` for nested functions |
| `!condition` | Both `!x` and `not x` work — prefer `not` for readability |
| `concat(a, b)` for strings | `"${a}${b}"` interpolation — `++` is list-only in v0.13.0+ |
| `concat(a, b)` for lists | `a ++ b` |

## Syntax Reference

| Construct | Syntax |
|-----------|--------|
| Module | `module path/name` |
| Import | `import std/io (println)` |
| Import alias | `import std/list as L` |
| Function | `export func name(x: int) -> int ! {IO} { body }` |
| Lambda | `\x. x * 2` |
| Recursive lambda | `letrec f = \x. ... f(x) ...` |
| Pattern match | `match x { 0 => a, n => b }` (use `=>`, commas between arms) |
| ADT | `type Tree = Leaf(int) \| Node(Tree, int, Tree)` |
| ADT with Eq | `type Color = Red \| Green \| Blue deriving (Eq)` |
| Record with Eq | `type Point = {x: int, y: int} deriving (Eq)` (anonymous records have no `==`) |
| `==` / `!=` support | int, float, string, bool, and any list, `Option`, `Result` or tuple whose parts support it (`xs == []`, `o == Some(3)`, `(a, b) == (1, "x")`), plus types declared `deriving (Eq)`. Functions have no `==`. Float `==` is IEEE: NaN is never equal to anything, itself included; test with `isNaN(x)` from `std/math`. Float `<` `<=` `>` `>=` are IEEE too: false whenever either side is NaN, so `if x > hi` does not catch a NaN |
| Record | `{name: "A", age: 30}` |
| Record update | `{base \| field: val}` |
| Open record type | `{name: string \| r}` or `{name: string, ...}` |
| List cons | `x :: xs` or `::(x, xs)` |
| Array literal | `#[1, 2, 3]` |
| Effect | `! {IO, FS, Net}` after return type |

## Standard Library

**Auto-imported (no import needed):**
- `println` (entry modules only) — `print` (no newline) is NOT auto-imported: `import std/io (print)`
- `show(x)` - convert to string
- Comparison operators: `<`, `>`, `<=`, `>=`, `==`, `!=`
- **`Option`/`Some`/`None` and `Result`/`Ok`/`Err`** (entry modules only, v0.30.0+) —
  the types AND their constructors resolve without `import std/option` / `import std/result`.
  You can construct and pattern-match them directly. (Their helper functions — `map`,
  `getOrElse`, etc. — still need an explicit import, e.g. `import std/option (map)`.
  Library modules with no exported `main` still require the explicit import.)

**Common imports:**
```ailang
import std/io (println, readLine)
import std/fs (readFile, writeFile, fileExists, listDir, walk, glob, mkdir, mkdirAll, isDir, isFile, removeFile)
-- walk(root) -> [string] ! {FS}: every file under root, recursively, sorted, paths prefixed with root.
-- glob(root, ".ail") -> [string] ! {FS}: walk filtered by suffix. Never hand-roll a recursive listDir/isDir walker.
import std/env (getArgs, getEnv, getEnvOr)
import std/net (httpGet, httpPost, httpRequest)
import std/json (encode, decode, get, getString, getNumber, getInt, getBool, getArray, getObject, asString, asNumber, asArray)
import std/json (filterStrings, filterNumbers, allStrings, allNumbers, getStringArrayOrEmpty, decodeFloatArray)
import std/list (map, filter, foldl, length, concat, sortBy, take, drop, range, nth, last, any, findIndex, flatMap, zipWith, mapAccumL, mapE, filterE, foldlE, flatMapE, forEachE)
-- range(start, end): TWO args, end exclusive. range(n) is an arity error.
import std/map as M    -- O(1) lookup, O(n) insert: see "Cost Model"
import std/set as S    -- Set[a], e.g. a visited Set[(int, int)]: empty, fromList, insert, remove, member, size, toList, union, intersect, difference
import std/set (Set)   -- needed to WRITE the type Set[a] in a signature (`S.Set[...]` does not parse)
import std/regex as R  -- compile, isMatch, findFirst, findAll, replaceAll, split (qualified: split clashes with std/string)
-- [float] vector math, native loops (never foldl(zipWith(...)) for a dot product):
import std/embedding (dot, cosine, magnitude, normalize, scale, add_vectors, axpy, euclidean_distance)
-- Array[float] when memory or bulk updates matter: unboxed (8 B/element), strict-length kernels, one-copy batched writes.
-- Its dot/axpy/scale clash with std/embedding's: import one module qualified (import std/array as A).
import std/array (make, fromList, toList, get, getOpt, set, length, dot, axpy, scale, add, sub, mul, sum, argmax, updateMany, scatterAdd, encodeF64LE, decodeF64LE)
```

## Standard Library Signatures

### std/result
```text
map[a, b, e]((a -> b), Result[a, e]) -> Result[b, e]
mapErr[a, e1, e2]((e1 -> e2), Result[a, e1]) -> Result[a, e2]
flatMap[a, b, e]((a -> Result[b, e]), Result[a, e]) -> Result[b, e]
isOk[a, e](Result[a, e]) -> bool
isErr[a, e](Result[a, e]) -> bool
unwrap[a, e](Result[a, e]) -> a
```

### std/list
```text
length[a](list[a]) -> int
head[a](list[a]) -> Option[a]
tail[a](list[a]) -> list[a]
reverse[a](list[a]) -> list[a]
concat[a](list[a], list[a]) -> list[a]
zip[a, b](list[a], list[b]) -> list[(a, b)]
map[a, b]((a -> b), list[a]) -> list[b]
filter[a]((a -> bool), list[a]) -> list[a]
foldl[a, b](((b, a) -> b), b, list[a]) -> b
foldr[a, b](((a, b) -> b), b, list[a]) -> b
mapAccumL[a, b, s](((s, a) -> (b, s)), s, list[a]) -> (list[b], s)
sortBy[a](((a, a) -> int), list[a]) -> list[a]
take[a](int, list[a]) -> list[a]
range(int, int) -> list[int]
drop[a](int, list[a]) -> list[a]
contains[a](list[a], a) -> bool
nth[a](list[a], int) -> Option[a]
last[a](list[a]) -> Option[a]
nth_or[a](list[a], int, a) -> a
head_or[a](list[a], a) -> a
last_or[a](list[a], a) -> a
any[a]((a -> bool), list[a]) -> bool
findIndex[a]((a -> bool), list[a]) -> Option[int]
zipWith[a, b, c](((a, b) -> c), list[a], list[b]) -> list[c]
flatMap[a, b]((a -> list[b]), list[a]) -> list[b]
takeFlatMap[a, b](int, (a -> list[b]), list[a]) -> list[b]
takeMap[a, b](int, (a -> b), list[a]) -> list[b]
mapE[a, b, e]((a -> b ! {e}), list[a]) -> list[b] ! {e}
filterE[a, e]((a -> bool ! {e}), list[a]) -> list[a] ! {e}
foldlE[a, b, e](((b, a) -> b ! {e}), b, list[a]) -> b ! {e}
flatMapE[a, b, e]((a -> list[b] ! {e}), list[a]) -> list[b] ! {e}
forEachE[a, e]((a -> () ! {e}), list[a]) -> () ! {e}
maximumInt(list[int]) -> Option[int]
minimumInt(list[int]) -> Option[int]
maximumFloat(list[float]) -> Option[float]
minimumFloat(list[float]) -> Option[float]
maximumString(list[string]) -> Option[string]
minimumString(list[string]) -> Option[string]
member[a](a, list[a]) -> bool
dedup[a](list[a]) -> list[a]
intersect[a](list[a], list[a]) -> list[a]
union[a](list[a], list[a]) -> list[a]
difference[a](list[a], list[a]) -> list[a]
```

### std/string
```text
length(string) -> int
substring(string, int, int) -> string
toUpper(string) -> string
toLower(string) -> string
trim(string) -> string
compare(string, string) -> int
find(string, string) -> int
contains(string, string) -> bool
replace(string, string, string) -> string
startsWith(string, string) -> bool
endsWith(string, string) -> bool
stringToInt(string) -> Option[int]
stringToFloat(string) -> Option[float]
split(string, string) -> list[string]
chars(string) -> list[string]
floatToStr(float) -> string
formatFixed(float, int) -> string
intToStr(int) -> string
join(string, list[string]) -> string
concat(list[string]) -> string
repeat(string, int) -> string
words(string) -> list[string]
splitAny(string, list[string]) -> list[string]
foldChars(((a, string) -> a), a, string) -> a
charAt(string, int) -> string
charAtOpt(string, int) -> Option[string]
charAt_or(string, int, string) -> string
charCode(string) -> int
foldSlices(string, string, a, ((a, string) -> a)) -> a
mapSlicesJoin(string, string, (string -> string)) -> string
replaceMany(string, list[(string, string)]) -> string
decodeQuotedPrintable(string) -> string
startsWithIgnoreCase(string, string) -> bool
```

### std/option
```text
map[a, b]((a -> b), Option[a]) -> Option[b]
flatMap[a, b]((a -> Option[b]), Option[a]) -> Option[b]
getOrElse[a](Option[a], a) -> a
isSome[a](Option[a]) -> bool
isNone[a](Option[a]) -> bool
filter[a]((a -> bool), Option[a]) -> Option[a]
```

### std/io
```text
print(string) -> () ! {IO}
println(string) -> () ! {IO}
readLine(()) -> string ! {IO}
readLineOpt(()) -> Option[string] ! {IO}
writeBytes(bytes) -> () ! {IO}
flush(()) -> () ! {IO}
printErr(string) -> () ! {IO}
eprintln(string) -> () ! {IO}
exit(int) -> () ! {IO}
```

### std/json
```text
encode(Json) -> string
decode(string) -> Result[Json, string]
repair(string) -> Result[string, string]
jn(()) -> Json
jb(bool) -> Json
jnum(float) -> Json
jint(int) -> Json
js(string) -> Json
ja(list[Json]) -> Json
jo(list[{ key: string, value: Json }]) -> Json
kv(string, Json) -> { key: string, value: Json }
get(Json, string) -> Option[Json]
has(Json, string) -> bool
getOr(Json, string, Json) -> Json
asString(Json) -> Option[string]
asNumber(Json) -> Option[float]
asBool(Json) -> Option[bool]
asBoolLoose(Json) -> Option[bool]
asArray(Json) -> Option[list[Json]]
asObject(Json) -> Option[list[{ key: string, value: Json }]]
keys(Json) -> list[string]
values(Json) -> list[Json]
getString(Json, string) -> Option[string]
getNumber(Json, string) -> Option[float]
getInt(Json, string) -> Option[int]
getBool(Json, string) -> Option[bool]
getArray(Json, string) -> Option[list[Json]]
getObject(Json, string) -> Option[Json]
filterStrings(list[Json]) -> list[string]
filterNumbers(list[Json]) -> list[float]
allStrings(list[Json]) -> Option[list[string]]
allNumbers(list[Json]) -> Option[list[float]]
getStringArray(Json, string) -> Option[list[string]]
getStringArrayStrict(Json, string) -> Option[list[string]]
getStringArrayOrEmpty(Json, string) -> list[string]
getNumberArray(Json, string) -> Option[list[float]]
getNumberArrayStrict(Json, string) -> Option[list[float]]
getNumberArrayOrEmpty(Json, string) -> list[float]
decodeFloatArray(string) -> Result[Array[float], string]
```

### std/math
```text
sin(float) -> float
cos(float) -> float
tan(float) -> float
asin(float) -> float
acos(float) -> float
atan(float) -> float
atan2(float, float) -> float
sqrt(float) -> float
pow(float, float) -> float
exp(float) -> float
log(float) -> float
log10(float) -> float
floor(float) -> float
ceil(float) -> float
round(float) -> float
floatToInt(float) -> int
intToFloat(int) -> float
abs_Float(float) -> float
abs_Int(int) -> int
PI(()) -> float
E(()) -> float
isNaN(float) -> bool
bitwiseOr(int, int) -> int
shiftRightLogical(int, int) -> int
```

### std/fs
```text
readFile(string) -> string ! {FS}
readFileBytes(string) -> Result[string, string] ! {FS}
writeFile(string, string) -> () ! {FS}
writeFileBytes(string, bytes) -> () ! {FS}
appendFile(string, string) -> () ! {FS}
appendFileBytes(string, bytes) -> () ! {FS}
fileExists(string) -> bool ! {FS}
listDir(string) -> list[string] ! {FS}
mkdir(string) -> () ! {FS}
mkdirAll(string) -> () ! {FS}
isDir(string) -> bool ! {FS}
isFile(string) -> bool ! {FS}
removeFile(string) -> () ! {FS}
renameFile(string, string) -> () ! {FS}
readFileResult(string) -> Result[string, string] ! {FS}
writeFileResult(string, string) -> Result[(), string] ! {FS}
appendFileResult(string, string) -> Result[(), string] ! {FS}
removeFileResult(string) -> Result[(), string] ! {FS}
mkdirAllResult(string) -> Result[(), string] ! {FS}
mkdirResult(string) -> Result[(), string] ! {FS}
removeDirResult(string) -> Result[(), string] ! {FS}
readFileRaw(string) -> Result[bytes, string] ! {FS}
writeFileBytesResult(string, bytes) -> Result[(), string] ! {FS}
renameFileResult(string, string) -> Result[(), string] ! {FS}
walk(string) -> list[string] ! {FS}
glob(string, string) -> list[string] ! {FS}
```
