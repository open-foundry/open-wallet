create table passkeys (
    id bytea primary key,
    person uuid not null references users on delete cascade,
    name text not null,
    credential jsonb not null,
    created timestamptz not null default now(),
    used timestamptz
);
create index passkey_owners on passkeys(person);
-- Single-use WebAuthn challenges between the begin and finish requests.
create table ceremonies (
    digest bytea primary key,
    person uuid references users on delete cascade,
    kind text not null check (kind in ('register', 'login')),
    session jsonb not null,
    expires timestamptz not null
);
