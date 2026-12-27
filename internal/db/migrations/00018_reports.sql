-- +goose Up
-- Reports that people put together, to download again or to send by email. A report shows what
-- its owner may see on the day when it is made, and it is not made anymore once the owner may
-- see no reports.
CREATE TABLE reports (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  branch_id bigint NOT NULL REFERENCES branches,
  owner_id bigint NOT NULL REFERENCES users,
  name text NOT NULL,
  content text NOT NULL CHECK (content IN ('progress', 'certificates')),
  -- What it is about. Null means everything. When a group is deleted, its reports go too, so
  -- that they never show more people than intended.
  course_id bigint REFERENCES courses ON DELETE CASCADE,
  path_id bigint REFERENCES paths ON DELETE CASCADE,
  group_id bigint REFERENCES groups ON DELETE CASCADE,
  -- Everyone who reports to this person, directly or through others.
  manager_id bigint REFERENCES users ON DELETE CASCADE,
  status text NOT NULL,
  -- How many days back for completed courses, and how many days ahead for expiring certificates.
  days int CHECK (days > 0),
  format text NOT NULL CHECK (format IN ('xlsx', 'csv')),
  -- How often it is sent. on_day is 1 to 7 from Monday on, or a day of the month.
  every text NOT NULL CHECK (every IN ('never', 'day', 'week', 'month')),
  on_day int NOT NULL,
  next_on date,
  recipient_ids bigint[] NOT NULL,
  CHECK ((every = 'never') = (next_on IS NULL))
);
CREATE INDEX reports_branch ON reports (branch_id, name);
CREATE INDEX reports_due ON reports (next_on) WHERE next_on IS NOT NULL;

-- +goose Down
DROP TABLE reports;
