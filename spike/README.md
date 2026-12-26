# Speed test prototype

For measurement only, not product code. The API has no sign-in, so run it only on your own machine. `schema.sql` drops and recreates the sample tables, so use an empty database.

```sh
cd spike/server
export DATABASE_URL='postgres://postgres@127.0.0.1:5432/spike?pool_max_conns=16'
psql "${DATABASE_URL%%\?*}" -f schema.sql
CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o bin/spike . && ./bin/spike

# in another terminal, from the same folder
wrk -t2 -c50 -d10s --latency -s dashboard.lua http://127.0.0.1:8080
wrk -t2 -c50 -d10s --latency -s complete.lua http://127.0.0.1:8080
```

Frontend: `cd spike/web && npm ci && npm run build`.
