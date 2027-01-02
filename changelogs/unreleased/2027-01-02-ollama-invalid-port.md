### Fixed — an invalid port in `OLLAMA_HOST` silently reached a different server (2027-01-02)

`OLLAMA_HOST=http://10.0.0.5:99999` used to connect to port 80, and `10.0.0.5:99999` to port 11434. A port that is not a number from 0 to 65535 is now an error that names the port, for AI calls and for embeddings, whether it comes from `OLLAMA_HOST` or a configured endpoint. An address with no port still gets the default. Refs [#2215](https://github.com/sunholo-data/ailang/issues/2215)
