-- +goose Up
CREATE TABLE announcements (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  branch_id bigint NOT NULL REFERENCES branches,
  title text NOT NULL,
  body text NOT NULL,
  -- The groups that it is for. Empty means everybody. IDs of deleted groups stay, so that an
  -- announcement never reaches more people than intended.
  group_ids bigint[] NOT NULL DEFAULT '{}',
  created_at timestamptz NOT NULL DEFAULT now(),
  -- Until when it is on the first page.
  ends_at timestamptz NOT NULL
);
CREATE INDEX announcements_branch ON announcements (branch_id, id);
CREATE INDEX announcements_current ON announcements (branch_id, ends_at);

-- Who has closed an announcement, so that the first page does not show it anymore.
CREATE TABLE closed_announcements (
  user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
  announcement_id bigint NOT NULL REFERENCES announcements ON DELETE CASCADE,
  PRIMARY KEY (user_id, announcement_id)
);
CREATE INDEX closed_announcements_announcement ON closed_announcements (announcement_id);

-- +goose Down
DROP TABLE closed_announcements, announcements;
