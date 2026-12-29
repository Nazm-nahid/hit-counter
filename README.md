# hit-counter

One endpoint, `GET /hits`. Each call adds 1 to a counter in Postgres and returns it.

```sh
docker compose up --build -d
curl localhost:8080/hits      # {"hits":1}
docker compose down           # add -v to also delete the stored count
```

Optional settings (environment or `.env`): `API_PORT`, `POSTGRES_USER`,
`POSTGRES_PASSWORD`, `POSTGRES_DB`. The default credentials are for local use only.

View the stored count:

```sh
docker compose exec db psql -U hits -c 'SELECT * FROM hit_counter'
```
