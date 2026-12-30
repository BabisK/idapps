CREATE SCHEMA reference;
CREATE TABLE reference.items (
    id integer PRIMARY KEY,
    name text NOT NULL
);
INSERT INTO reference.items (id, name) VALUES (2, 'pear'), (1, 'apple');
