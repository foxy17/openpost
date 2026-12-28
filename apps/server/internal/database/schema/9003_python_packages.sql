-- Fork migration. Packages that workflow Python steps can import. The files are
-- the pinned wheels with their hashes, so a lost installation can be repeated.
CREATE TABLE python_packages (
    name text NOT NULL,
    version text NOT NULL,
    files jsonb NOT NULL,
    active boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (name, version)
);
CREATE UNIQUE INDEX python_packages_active ON python_packages (name) WHERE active;
