# Testing helpers

Build configuration in tests without touching the filesystem. Use [`source.NewMap`](https://pkg.go.dev/gopherly.dev/synthra/source#NewMap) for a plain Go map, and [`synthratest.Config`](https://pkg.go.dev/gopherly.dev/synthra/synthratest#Config) for a `*synthra.Synthra` that fails the test on construction errors.

## Run the tests

```bash
cd examples/testing && go test -v
```

`go run .` prints a short pointer to the tests -- the real content is in `main_test.go`.

## Example

```go
cfg := synthratest.Config(t,
    synthra.WithSource(source.NewMap(map[string]any{
        "server": map[string]any{"port": 8080, "host": "127.0.0.1"},
    })),
)
require.NoError(t, cfg.Load(t.Context()))
port, err := cfg.Get[int]("server.port")
```

## Key ideas

1. `source.NewMap` keeps tests off the filesystem.
2. `synthratest.Config` calls `t.Fatal` on a construction error.
3. The returned `*synthra.Synthra` uses the same `Get` and `GetOr` API as production.
