# CLARA

Connections, Life events, Activities, Relationships Archive

CLARA helps you show up for every person who matters in your life. It keeps track of your interactions, important moments, and everything in between — so no one ever slips through the cracks.

## PostgreSQL upgrades

The `pgdata` volume mounts at `/var/lib/postgresql`, not `.../data`. Since PostgreSQL 18 the image keeps data in a per-major subdirectory (`18/docker`, `19/docker`). Two things follow:

- Mounting at `/var/lib/postgresql/data` makes the 18+ image refuse to start.
- Changing the image tag to a new major never upgrades data. The new container finds no cluster in its own subdirectory and starts an empty database, while the old data stays in the old subdirectory.

Renovate therefore holds postgres majors (`renovate.json`). To move to a new major, dump and restore:

1. Back up: `docker compose exec postgres pg_dump -U clara clara > clara.sql`
2. Stop the stack and remove the volume: `docker compose down -v`
3. Set the new `postgres:<major>@sha256:...` image in `docker-compose.yml`.
4. Start only the database: `docker compose up -d postgres`
5. Restore: `docker compose exec -T postgres psql -U clara clara < clara.sql`
6. Start the rest: `docker compose up -d`

Do the move on a copy of the data first when it matters. The 18 to 19 path was tested with a seeded dump, and `alembic upgrade head` creates all 38 tables on 19.0.

Upgrading from a pre-18 volume mounted at `/var/lib/postgresql/data` needs the same dump/restore; take the dump with the old image before changing anything.
