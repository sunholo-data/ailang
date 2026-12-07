### Fixed — `ailang verify --package` shows the counterexample

Package-mode verify named a violated function (`inc: counterexample`) but not the input that breaks its contract. File-mode verify printed that input, so an agent had to re-run verify file by file to find it. Each counterexample result now carries its values: in the JSON report as `counterexample: [{name, sort, value}]`, an optional field that leaves the schema at v1, and in the human output under the function, as file mode prints them.
