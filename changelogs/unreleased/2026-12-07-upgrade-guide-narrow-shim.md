### Fixed — the 1.0 upgrade guide lists the narrow `[bin]` shim refusal as a break

`docs/docs/guides/upgrading-to-1-0.md` said `[bin]` shims "still" refuse a grant
narrower than their entry's declared effects. 0.64.1 started such a shim and failed
only at the first ungranted call, so an installed command that never made that call
worked; 1.0 refuses it with `E_CAPS_MISSING` before any code runs. The guide's
table of new refusals now has the row and the fix (grant the full row, or point the
`[bin]` entry at a narrower entry function). Found moving ailang-packages' crew-lab
to rc.5: its installed `crew-watch` no longer started.
