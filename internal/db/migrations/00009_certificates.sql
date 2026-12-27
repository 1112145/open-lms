-- +goose Up
-- See certificate.Design. A design never changes, so that certificates stay as they were
-- issued. Saving a template gives it a new design.
CREATE TABLE certificate_designs (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  content jsonb NOT NULL
);

CREATE TABLE certificate_templates (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  branch_id bigint NOT NULL REFERENCES branches,
  name text NOT NULL,
  design_id bigint NOT NULL REFERENCES certificate_designs
);
CREATE INDEX certificate_templates_branch ON certificate_templates (branch_id, name);
CREATE INDEX certificate_templates_design ON certificate_templates (design_id);

ALTER TABLE courses ADD COLUMN certificate_id bigint REFERENCES certificate_templates,
  -- How long the certificate is valid, or null when it does not expire.
  ADD COLUMN valid_months int CHECK (valid_months > 0),
  ADD COLUMN published_certificate_id bigint REFERENCES certificate_templates,
  ADD COLUMN published_valid_months int;
CREATE INDEX courses_certificate ON courses (certificate_id);
CREATE INDEX courses_published_certificate ON courses (published_certificate_id);

CREATE TABLE certificates (
  -- Random, because anyone who knows the code can check the certificate.
  code text PRIMARY KEY,
  user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
  course_id bigint NOT NULL REFERENCES courses ON DELETE CASCADE,
  design_id bigint NOT NULL REFERENCES certificate_designs,
  -- The names of the learner and of the course on the day of issue.
  name text NOT NULL,
  title text NOT NULL,
  -- When the learner completed the course.
  issued_at timestamptz NOT NULL,
  expires_at timestamptz,
  UNIQUE (user_id, course_id, issued_at)
);
CREATE INDEX certificates_course ON certificates (course_id);
CREATE INDEX certificates_design ON certificates (design_id);

-- +goose Down
DROP TABLE certificates;
ALTER TABLE courses DROP COLUMN certificate_id, DROP COLUMN valid_months,
  DROP COLUMN published_certificate_id, DROP COLUMN published_valid_months;
DROP TABLE certificate_templates, certificate_designs;
