create table scalable_snapshots (
    account uuid not null references accounts,
    day date not null,
    fetched timestamptz not null,
    valuation_time timestamptz,
    invested numeric not null,
    cash numeric not null,
    holdings jsonb not null,
    primary key (account, day)
);
