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
imported type, `Alias.T`, private types named by an exported one, and labels
reached through a module that writes none itself, in the CLI (cold and
cache-warm) and the REPL/WASM loader. The compile cache key moves to v17.
**Previously accepted programs that pass such a labelled field to a sink that
forbids its label are now rejected** — that is the fix. Still open: a
`{not ℓ}` refinement written on a field of an imported type does not bind a
parameter the importer declares with that type.
