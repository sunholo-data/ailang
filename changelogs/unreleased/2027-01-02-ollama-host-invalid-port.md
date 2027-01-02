### Fixed — an invalid port in `OLLAMA_HOST` is an error (2027-01-02)

A port that was not a number from 0 to 65535 was silently replaced by the default, so `OLLAMA_HOST=http://10.0.0.5:99999` sent requests to port 80 of that host. Ollama calls and embeddings now fail with an error that names the port. The same applies to an endpoint set in configuration. Leaving the port out still uses the default. Refs [#2215](https://github.com/sunholo-data/ailang/issues/2215)
