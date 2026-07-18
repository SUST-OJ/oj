-- +goose Up
-- +goose StatementBegin
CREATE SCHEMA IF NOT EXISTS "sustoj";

CREATE TYPE "sustoj"."user_type" AS ENUM ('student', 'admin', 'problem_setter');
CREATE TYPE "sustoj"."prog_language" AS ENUM ('c', 'cpp', 'java', 'python', 'go', 'rust');
CREATE TYPE "sustoj"."verdict_type" AS ENUM ('PENDING', 'AC', 'WA', 'TLE', 'MLE', 'RE', 'CE', 'SE');
CREATE TYPE "sustoj"."prob_status" AS ENUM ('draft', 'pending', 'published');

CREATE TABLE "sustoj"."Users" (
                                  "id" uuid NOT NULL,
                                  "type" "sustoj"."user_type" NOT NULL,
                                  "full_name" varchar NOT NULL,
                                  "username" varchar NOT NULL UNIQUE,
                                  "password" text NOT NULL,
                                  "student_email" varchar UNIQUE,
                                  "email" varchar NOT NULL UNIQUE,
                                  "verified" boolean NOT NULL DEFAULT false,
                                  "created_at" timestamptz NOT NULL DEFAULT now(),
                                  "updated_at" timestamptz NOT NULL DEFAULT now(),
                                  PRIMARY KEY ("id")
);

CREATE TABLE "sustoj"."Submissions" (
                                        "id" uuid NOT NULL,
                                        "problem_id" uuid NOT NULL,
                                        "source_code" text NOT NULL,
                                        "language" "sustoj"."prog_language" NOT NULL,
                                        "verdict" "sustoj"."verdict_type" NOT NULL,
                                        "status" varchar,
                                        "time_spent" int,
                                        "average_memory_usage" int,
                                        "created_at" timestamptz NOT NULL DEFAULT now(),
                                        "author_id" uuid NOT NULL,
                                        PRIMARY KEY ("id")
);

CREATE TABLE "sustoj"."Testcases" (
                                      "id" uuid NOT NULL,
                                      "problem_id" uuid NOT NULL,
                                      "label" varchar,
                                      "serial" int NOT NULL,
                                      "has_output" boolean NOT NULL DEFAULT false,
                                      "is_sample" boolean NOT NULL DEFAULT false,
                                      "created_at" timestamptz NOT NULL DEFAULT now(),
                                      "updated_at" timestamptz NOT NULL DEFAULT now(),
                                      PRIMARY KEY ("id")
);

CREATE TABLE "sustoj"."Checker" (
                                    "id" uuid NOT NULL,
                                    "name" varchar NOT NULL,
                                    "source_code" text NOT NULL,
                                    "language" "sustoj"."prog_language" NOT NULL,
                                    "is_default" boolean NOT NULL DEFAULT false,
                                    PRIMARY KEY ("id")
);

CREATE TABLE "sustoj"."ProblemSetters" (
                                           "id" uuid NOT NULL,
                                           "problem_id" uuid NOT NULL,
                                           "user_id" uuid NOT NULL,
                                           "lead" boolean NOT NULL DEFAULT false,
                                           PRIMARY KEY ("id"),
                                           CONSTRAINT "uq_problemsetters_problem_id_user_id" UNIQUE ("problem_id", "user_id")
);

CREATE TABLE "sustoj"."SubmissionTestcase" (
                                               "id" uuid NOT NULL,
                                               "submission_id" uuid NOT NULL,
                                               "testcase_id" uuid NOT NULL,
                                               "verdict" "sustoj"."verdict_type" NOT NULL,
                                               "checker_output" text NOT NULL,
                                               "time_spent" int NOT NULL,
                                               "memory_usage" int NOT NULL,
                                               "serial" int NOT NULL,
                                               PRIMARY KEY ("id")
);

CREATE TABLE "sustoj"."Problems" (
                                     "id" uuid NOT NULL,
                                     "title" varchar NOT NULL,
                                     "statement" text NOT NULL,
                                     "note" text,
                                     "editorial" text,
                                     "example_input" text,
                                     "example_output" text,
                                     "memory_limit" double precision NOT NULL,
                                     "time_limit" double precision NOT NULL,
                                     "tags" text[] NOT NULL DEFAULT '{}',
                                     "checker_id" uuid,
                                     "status" "sustoj"."prob_status" NOT NULL,
                                     "created_at" timestamptz NOT NULL DEFAULT now(),
                                     "updated_at" timestamptz NOT NULL DEFAULT now(),
                                     "submitted_at" timestamptz,
                                     "published_at" timestamptz,
                                     PRIMARY KEY ("id")
);

ALTER TABLE "sustoj"."Problems" ADD CONSTRAINT "fk_problems_checker" FOREIGN KEY("checker_id") REFERENCES "sustoj"."Checker"("id") ON DELETE SET NULL;

ALTER TABLE "sustoj"."ProblemSetters" ADD CONSTRAINT "fk_problemsetters_user" FOREIGN KEY("user_id") REFERENCES "sustoj"."Users"("id") ON DELETE CASCADE;
ALTER TABLE "sustoj"."ProblemSetters" ADD CONSTRAINT "fk_problemsetters_problem" FOREIGN KEY("problem_id") REFERENCES "sustoj"."Problems"("id") ON DELETE CASCADE;

ALTER TABLE "sustoj"."Submissions" ADD CONSTRAINT "fk_submissions_author" FOREIGN KEY("author_id") REFERENCES "sustoj"."Users"("id");
ALTER TABLE "sustoj"."Submissions" ADD CONSTRAINT "fk_submissions_problem" FOREIGN KEY("problem_id") REFERENCES "sustoj"."Problems"("id") ON DELETE CASCADE;

ALTER TABLE "sustoj"."SubmissionTestcase" ADD CONSTRAINT "fk_submissiontestcase_submission" FOREIGN KEY("submission_id") REFERENCES "sustoj"."Submissions"("id") ON DELETE CASCADE;
ALTER TABLE "sustoj"."SubmissionTestcase" ADD CONSTRAINT "fk_submissiontestcase_testcase" FOREIGN KEY("testcase_id") REFERENCES "sustoj"."Testcases"("id") ON DELETE CASCADE;

ALTER TABLE "sustoj"."Testcases" ADD CONSTRAINT "fk_testcases_problem" FOREIGN KEY("problem_id") REFERENCES "sustoj"."Problems"("id") ON DELETE CASCADE;
ALTER TABLE "sustoj"."Testcases" ADD CONSTRAINT "uq_testcases_problem_id_serial" UNIQUE ("problem_id", "serial") DEFERRABLE INITIALLY DEFERRED;

CREATE INDEX "idx_problems_tags" ON "sustoj"."Problems" USING GIN ("tags");
CREATE INDEX "idx_submissions_problem_id" ON "sustoj"."Submissions"("problem_id");
CREATE INDEX "idx_submissions_author_id" ON "sustoj"."Submissions"("author_id");

CREATE TABLE "sustoj"."PasswordResets" (
                                           "id" uuid NOT NULL,
                                           "email" varchar NOT NULL,
                                           "otp" varchar NOT NULL,
                                           "expires_at" timestamptz NOT NULL,
                                           "used" boolean NOT NULL DEFAULT false,
                                           "attempts" int NOT NULL DEFAULT 0,
                                           "created_at" timestamptz NOT NULL DEFAULT now(),
                                           PRIMARY KEY ("id")
);

CREATE TABLE "sustoj"."Sessions" (
                                     "id" uuid NOT NULL,
                                     "user_id" uuid NOT NULL,
                                     "token" varchar NOT NULL UNIQUE,
                                     "user_agent" varchar,
                                     "ip_address" varchar,
                                     "expires_at" timestamptz NOT NULL,
                                     "created_at" timestamptz NOT NULL DEFAULT now(),
                                     "last_active_at" timestamptz NOT NULL DEFAULT now(),
                                     PRIMARY KEY ("id")
);

ALTER TABLE "sustoj"."Sessions" ADD CONSTRAINT "fk_sessions_user" FOREIGN KEY("user_id") REFERENCES "sustoj"."Users"("id") ON DELETE CASCADE;

CREATE TABLE "sustoj"."EmailVerifications" (
                                               "id" uuid NOT NULL,
                                               "user_id" uuid,
                                               "email" varchar NOT NULL,
                                               "otp" varchar NOT NULL,
                                               "purpose" varchar NOT NULL,
                                               "expires_at" timestamptz NOT NULL,
                                               "used" boolean NOT NULL DEFAULT false,
                                               "attempts" int NOT NULL DEFAULT 0,
                                               "created_at" timestamptz NOT NULL DEFAULT now(),
                                               PRIMARY KEY ("id")
);

CREATE TABLE "sustoj"."ManualVerifications" (
                                                "id" uuid NOT NULL,
                                                "user_id" uuid NOT NULL,
                                                "student_id" varchar NOT NULL,
                                                "id_card_photo_url" varchar NOT NULL,
                                                "status" varchar NOT NULL DEFAULT 'pending',
                                                "created_at" timestamptz NOT NULL DEFAULT now(),
                                                "updated_at" timestamptz NOT NULL DEFAULT now(),
                                                PRIMARY KEY ("id")
);

ALTER TABLE "sustoj"."ManualVerifications" ADD CONSTRAINT "fk_manual_verifications_user" FOREIGN KEY("user_id") REFERENCES "sustoj"."Users"("id") ON DELETE CASCADE;
ALTER TABLE "sustoj"."EmailVerifications" ADD CONSTRAINT "fk_email_verifications_user" FOREIGN KEY("user_id") REFERENCES "sustoj"."Users"("id") ON DELETE CASCADE;

-- Insert Ghost User to inherit orphaned submissions
INSERT INTO "sustoj"."Users" (id, type, full_name, username, password, student_email, email, verified, created_at, updated_at)
VALUES ('de1e7ed0-0000-0000-0000-000000000000', 'student', 'Deleted User', 'deleted_user', '', NULL, 'deleted@sustoj.org', true, now(), now());
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS "sustoj"."ManualVerifications";
DROP TABLE IF EXISTS "sustoj"."EmailVerifications";
DROP TABLE IF EXISTS "sustoj"."Sessions";
DROP TABLE IF EXISTS "sustoj"."PasswordResets";
DROP TABLE IF EXISTS "sustoj"."SubmissionTestcase";
DROP TABLE IF EXISTS "sustoj"."ProblemSetters";
DROP TABLE IF EXISTS "sustoj"."Submissions";
DROP TABLE IF EXISTS "sustoj"."Testcases";

-- Problems must be dropped before Checker (because Problems references Checker)
DROP TABLE IF EXISTS "sustoj"."Problems";

DROP TABLE IF EXISTS "sustoj"."Checker";
DROP TABLE IF EXISTS "sustoj"."Users";

DROP TYPE IF EXISTS "sustoj"."user_type";
DROP TYPE IF EXISTS "sustoj"."prog_language";
DROP TYPE IF EXISTS "sustoj"."verdict_type";
DROP TYPE IF EXISTS "sustoj"."prob_status";

DROP SCHEMA IF EXISTS "sustoj" CASCADE;
-- +goose StatementEnd
