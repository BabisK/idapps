CREATE SCHEMA backup;
CREATE TABLE backup.items (
    id integer PRIMARY KEY,
    name text NOT NULL
);
INSERT INTO backup.items (id, name) VALUES (10, 'copper'), (20, 'silver');
