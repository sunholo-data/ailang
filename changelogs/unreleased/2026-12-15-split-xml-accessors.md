### Changed — `internal/builtins/xml.go` split (file-size gate)

- Moved the XML accessor builtins (`getText`, `getAttr`, `getChildren`, `getTag`) into the new `internal/builtins/xml_access.go`. `xml.go` was over the 800-line limit (810) after the namespace-declaration fix. No behaviour change.
