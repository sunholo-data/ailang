### Fixed — IFC labels on fields of imported types were not enforced (2026-12-02)

A label declared on a field of a record, alias or ADT was a source label only
when the type was declared in the same module. For an imported
`type Doc = {body: string<pii>, title: string}`, `piisink(d.body)` with
`piisink(s: string{not pii})` passed `ailang check`; the same program with
`Doc` declared locally was refused. Reported by docparse on v0.60.4.

The IFC pass read declared labels only from the module's own type
declarations, and the interface could not supply an imported one's: each
alias body in it is the elaborator's, which drops labels because those bodies
feed type checking. A module whose types reach a label (directly or through a
type they name) now publishes its declarations, labelled and unexpanded, in a
new interface field `IFCTypes`. The importer resolves an imported type name
through its type scope into those declarations, and reads them with the same
code as local ones. Interfaces of modules with no labelled types, including
the whole stdlib, are unchanged.

Covered: record fields, non-record aliases, ADT constructor fields, generic
types, types re-exported by a facade, local or imported aliases of an
imported type, `Alias.T`, private types named by an exported one, labels
reached through a module that writes none itself, and a label on a function
type's PARAMETER (`type Handler = (string<sqlsafe>) -> string`: calling an
imported `h: Handler` with a `string<arg>` now fails Check C). This holds in
the CLI (cold and cache-warm) and in the REPL/WASM loader, which decide what
a module publishes through one function. The compile cache key moves to v17,
and adding a label to a dependency's type re-checks its cache-warm importers.

**Previously accepted programs are now rejected — exactly those an importer
would be refused for if the imported type were declared in the importer
itself.** Concretely:

- a labelled field of an imported type reaching a sink that forbids the label;
- an argument not covered by a label on an imported function type's parameter;
- an UNLABELLED field of an imported generic record whose other fields are
  labelled (`b: Box[string]` with `Box[a] = {v: a, tag: string<pii>}`:
  `piisink(b.v)` is rejected, because a generic record is not field-precise);
- the arm of an unlabelled constructor of an imported ADT that has a labelled
  one (`match w { W(s) => …, Plain(s) => piisink(s) }` with
  `Wrap = W(string<pii>) | Plain(string)` is rejected, because match
  destructuring gives every binding the scrutinee's full label).

The last two are the existing same-module imprecision, now applied to imported
types too. Still open: a `{not ℓ}` refinement written inside an imported type
(a field, or a function type's parameter) does not bind a value the importer
declares with that type.
