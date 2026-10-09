-- Listing the library one kind at a time, by id (UI-03).

CREATE INDEX media_kind_id ON media (kind, id);
