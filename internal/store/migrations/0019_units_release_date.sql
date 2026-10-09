-- The calendar reads the units by the day they come out (EF-40).

CREATE INDEX units_release_date ON units (release_date, id);
