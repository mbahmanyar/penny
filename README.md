# Penny

A small link shortener that you host yourself: one Go program and Postgres, run with Docker Compose.

Penny is being built step by step. So far you can install it and create the first admin account. See
[docs/prd.md](docs/prd.md) for what is planned.

## First run

You need Docker with Compose.

1. Create your settings file:

   ```sh
   cp .env.example .env
   ```

2. In `.env`, set `POSTGRES_PASSWORD` to a long value of letters and digits. For a first try on your own computer, keep
   `BASE_URL` as it is.

3. Start Penny:

   ```sh
   docker compose up -d --wait
   ```

4. Find the setup token in the log:

   ```sh
   docker compose logs app
   ```

5. Open the address you set as `BASE_URL`, enter the token and create your admin account.

The token changes each time Penny starts, and stops working once an admin exists.

If port 8080 is taken, set both `PUBLISH_ADDR` and `BASE_URL` to another port.

## Development

You need Go 1.27 and Docker.

```sh
docker compose -f compose.test.yaml up -d --wait
export TEST_DATABASE_URL='postgres://postgres:postgres@127.0.0.1:55432/postgres?sslmode=disable'
go test ./...
```

After changing a file in `internal/db/queries` or `internal/db/migrations`, generate the database code again:

```sh
docker run --rm -v "$PWD:/src" -w /src sqlc/sqlc:1.31.1 generate
```

## Licence

[MIT](LICENSE)
