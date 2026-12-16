-- +goose Up

create table movies(
    id bigint generated always as identity primary key,
    title text not null,
    year int not null,

    constraint movie_title_unique
                   unique (title),

    constraint movie_title_valid
                   check (char_length(title) between 1 and 255 and btrim(title) != ''),

    constraint movie_year_valid
                    check( year between 1888 and 2100)

);

-- +goose Down

drop table movies;
