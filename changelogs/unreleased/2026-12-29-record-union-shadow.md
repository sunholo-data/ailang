### Fixed — local record fields rejected after a function import (2026-12-29)

Field access now checks the defining module when counting union constructors. A dependency exporting a same-named union can no longer block access to a local record's fields (#3123).
