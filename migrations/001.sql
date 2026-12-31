create table users (
 id uuid primary key default gen_random_uuid(),
 username text unique not null, salt bytea not null, hash bytea not null,
 admin boolean not null default false
);
create table spaces (
 id uuid primary key default gen_random_uuid(), name text not null,
 private boolean not null, zone text not null default 'Europe/Berlin'
);
create table members (
 space uuid references spaces, person uuid references users,
 role text not null check(role in ('owner','editor','viewer')), primary key(space,person)
);
create table grants (
 id uuid primary key default gen_random_uuid(), digest bytea unique not null,
 person uuid references users, kind text not null check(kind in ('web','invite','bootstrap','device','pair','mcp')),
 space uuid references spaces, details boolean not null default false, expires timestamptz not null,
 check(kind in ('invite','bootstrap') or person is not null),
 check((kind='mcp')=(space is not null))
);
create table accounts(
 id uuid primary key default gen_random_uuid(), space uuid not null references spaces,
 name text not null, currency text not null, kind text not null check(kind in ('cash','brokerage','asset','debt')),
 opened date not null, opening numeric not null, unique(space,name)
);
create table splits(
 account uuid references accounts, effective date not null, person uuid references users,
 percent numeric not null check(percent>0 and percent<=100), primary key(account,effective,person)
);
create table batches(
 id uuid primary key default gen_random_uuid(), account uuid not null references accounts,
 digest bytea not null, provider text not null, created timestamptz default now(), unique(account,digest)
);
create table entries(
 id uuid primary key, account uuid not null references accounts, booked date not null,
 kind text not null, amount numeric not null, category text not null, note text not null,
 symbol text not null, quantity numeric not null, euro numeric,
 transfer uuid, batch uuid references batches, reference text not null default '',
 unique(account,transfer)
);
create unique index external_ids on entries(account,reference) where reference<>'';
create index account_dates on entries(account,booked);
create table budgets(
 space uuid references spaces, month date, category text, amount numeric not null,
 primary key(space,month,category)
);
create table goals(
 space uuid references spaces, name text, target numeric not null, saved numeric not null, due date,
 primary key(space,name)
);
create table instruments(
 space uuid references spaces, symbol text, ticker text not null, currency text not null,
 primary key(space,symbol)
);
create table prices(
 space uuid references spaces, symbol text not null, day date not null, price numeric not null check(price>0),
 currency text not null, source text not null,
 unique nulls not distinct(space,symbol,day,source)
);
create index observations on prices(symbol,day desc);
