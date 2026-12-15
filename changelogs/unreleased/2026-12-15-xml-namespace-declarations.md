### Fixed — std/xml keeps namespace declarations as attributes (#2715)

`parse` now reports a namespace declaration in an Element's attrs as `xmlns` (default) or `xmlns:<prefix>`, in document order.

Before this change:
- `xmlns:a="urn:a"` arrived as an attribute named `a`, indistinguishable from an ordinary unprefixed one;
- a default `xmlns="…"` was dropped entirely;
- `serialize(parse(x))` therefore wrote `w="urn:w"` where the source had `xmlns:w="urn:w"`, producing a document whose prefixes were undeclared.

Code that lists every attribute now also sees the declarations; filter on the `xmlns` / `xmlns:` prefix to drop them. `getAttr(n, "xmlns:a")` now finds the declaration, and `getAttr(n, "a")` no longer returns its URI.
