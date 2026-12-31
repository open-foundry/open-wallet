create table news_aliases (
    space uuid references spaces,
    symbol text,
    keywords text not null,
    primary key (space, symbol)
);
