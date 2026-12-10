package server

import (
	"database/sql"
	"fmt"
)

// migrations change the schema after the baseline in schema.sql. Each one runs
// once, in order, on every database: an old one catches up, a new one gets all
// of them right after the baseline. The database file remembers how many have
// run in SQLite's user_version, so a migration is never run twice.
//
// Never edit or reorder an entry that has shipped: add a new one at the end.
var migrations = []string{
	// M3: the address the server saw the agent connect from (D-29).
	`ALTER TABLE agents ADD COLUMN wan_addr TEXT NOT NULL DEFAULT ''`,

	// M4: files uploaded to the server, to be sent to hosts. The bytes are on
	// disk under data/files/<sha256>; this table is the list of names. The id is
	// what a transfer refers to. No foreign key on uploaded_by: the record of who
	// uploaded something must outlive that user.
	`CREATE TABLE files (
		id          TEXT PRIMARY KEY,
		name        TEXT NOT NULL,
		size        INTEGER NOT NULL,
		sha256      TEXT NOT NULL,
		uploaded_by INTEGER NOT NULL,
		created_at  INTEGER NOT NULL
	)`,

	// M11: accounts (D-69). A name for the sidebar (the username, which the audit
	// log shows, never changes), and "disabled" instead of deleting a user, so every
	// audit line still points at a real row.
	`ALTER TABLE users ADD COLUMN display_name TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE users ADD COLUMN disabled INTEGER NOT NULL DEFAULT 0`,
	// What the Profile page shows about each login: when it was last used, which
	// kind of client it is ('browser' or 'cli', that is hnctl), and where it came
	// from. 0 and '' are what a session from before this change has.
	`ALTER TABLE web_sessions ADD COLUMN last_used_at INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE web_sessions ADD COLUMN client TEXT NOT NULL DEFAULT 'browser'`,
	`ALTER TABLE web_sessions ADD COLUMN ip TEXT NOT NULL DEFAULT ''`,

	// Indexes for hot lookups and foreign-key cascades.
	`CREATE INDEX IF NOT EXISTS idx_web_sessions_user_id ON web_sessions(user_id);
	 CREATE INDEX IF NOT EXISTS idx_web_sessions_expires_at ON web_sessions(expires_at);
	 CREATE INDEX IF NOT EXISTS idx_agents_group_id ON agents(group_id);
	 CREATE INDEX IF NOT EXISTS idx_group_members_group_id ON group_members(group_id);
	 CREATE INDEX IF NOT EXISTS idx_files_sha256 ON files(sha256);
	 CREATE INDEX IF NOT EXISTS idx_audit_log_at ON audit_log(at);`,

	// Mandatory TOTP two-factor authentication (D-71). Every user enrolls on
	// their next login; totp_last_step blocks reusing a code in the same 30 s step.
	`ALTER TABLE users ADD COLUMN totp_secret TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE users ADD COLUMN totp_enabled INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE users ADD COLUMN totp_last_step INTEGER NOT NULL DEFAULT 0`,

	// M14: tunnels between two hosts (D-77). No foreign keys, like audit_log: a tunnel whose
	// creator or host is gone must stay as a row, set to 'disabled' with the reason, instead
	// of vanishing with it. expires_at is NULL for "never".
	`CREATE TABLE tunnels (
		id           INTEGER PRIMARY KEY AUTOINCREMENT,
		created_by   INTEGER NOT NULL,
		src_agent_id TEXT NOT NULL,
		src_port     INTEGER NOT NULL,
		dst_agent_id TEXT NOT NULL,
		dst_port     INTEGER NOT NULL,
		state        TEXT NOT NULL CHECK (state IN ('enabled', 'stopped_at_host', 'disabled')),
		reason       TEXT NOT NULL DEFAULT '',
		note         TEXT NOT NULL DEFAULT '',
		expires_at   INTEGER,
		created_at   INTEGER NOT NULL
	)`,

	// M15: alerts, mutes and settings (D-80). No foreign keys, like audit_log: an alert is a
	// record, and the person or host it names may be gone. The partial index is what makes
	// "one open alert per rule, host and subject" true even if two looks run at once; a
	// resolved alert is not in it, so the same condition can open a new one later.
	// `notified` says that the "opened" message was sent, so a "resolved" one is never sent
	// for an alert nobody was told about.
	`CREATE TABLE alerts (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		rule        TEXT NOT NULL,
		agent_id    TEXT NOT NULL,
		subject     TEXT NOT NULL DEFAULT '',
		severity    TEXT NOT NULL CHECK (severity IN ('critical', 'warning', 'info')),
		detail      TEXT NOT NULL DEFAULT '',
		opened_at   INTEGER NOT NULL,
		resolved_at INTEGER,
		acked_by    INTEGER,
		acked_at    INTEGER,
		notified    INTEGER NOT NULL DEFAULT 0
	);
	CREATE UNIQUE INDEX idx_alerts_open ON alerts(rule, agent_id, subject) WHERE resolved_at IS NULL;
	CREATE TABLE host_mutes (
		agent_id TEXT PRIMARY KEY,
		until    INTEGER NOT NULL,
		muted_by INTEGER NOT NULL
	);
	CREATE TABLE settings (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);`,

	// M15 Part 2: Telegram (D-80, D-88). A user has at most one linked chat and a chat belongs
	// to at most one user. A link code is stored only as a hash, like every other secret, and
	// a user has at most one at a time: asking for a new one replaces the old.
	`CREATE TABLE telegram_links (
		user_id   INTEGER PRIMARY KEY,
		chat_id   INTEGER NOT NULL UNIQUE,
		linked_at INTEGER NOT NULL
	);
	CREATE TABLE telegram_codes (
		code_hash  TEXT PRIMARY KEY,
		user_id    INTEGER NOT NULL UNIQUE,
		expires_at INTEGER NOT NULL
	);`,
	// M15 Part 3 (D-81, D-89): each person's links to the other dashboards. Empty = none.
	`ALTER TABLE users ADD COLUMN infra_url TEXT NOT NULL DEFAULT '';
	ALTER TABLE users ADD COLUMN orchestra_url TEXT NOT NULL DEFAULT '';`,
	// M15 Part 3b (D-90): the two addresses are the same for everybody and live in `settings`,
	// not per user, so the two columns above go. (The entry above stays: a database that
	// already ran it must still count the same.)
	`ALTER TABLE users DROP COLUMN infra_url;
	ALTER TABLE users DROP COLUMN orchestra_url;`,
	// M16 (D-82): the services a host's owner wants watched. Unlike an alert, this is a setting
	// of the host and has no meaning without it, so it goes when the host does.
	`CREATE TABLE watched_services (
		agent_id TEXT NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
		unit     TEXT NOT NULL,
		PRIMARY KEY (agent_id, unit)
	)`,
	// M18 Part 6 (D-103): what an admin calls a port of a host ("8085 = orchestra-node"). The agent
	// cannot know it (it may not read other accounts' processes, D-48), so the name is kept here. Like
	// watched_services it belongs to the host and goes with it; it is not tied to the port being open,
	// so a label waits for the app to come back. The CHECKs are a second line behind the handler: a bad
	// row is refused by the database itself. updated_by is whoever last wrote it, and is cleared (not
	// the label) if that user is ever removed.
	`CREATE TABLE port_labels (
		agent_id   TEXT    NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
		proto      TEXT    NOT NULL CHECK (proto IN ('tcp', 'udp')),
		port       INTEGER NOT NULL CHECK (port BETWEEN 1 AND 65535),
		label      TEXT    NOT NULL CHECK (length(label) BETWEEN 1 AND 40),
		updated_at INTEGER NOT NULL,
		updated_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
		PRIMARY KEY (agent_id, proto, port)
	)`,

	// M19 (D-107): a link that makes one upload downloadable without a login. The token is
	// kept as it is, not hashed (unlike a session): the page has to show the link again later.
	// file_id and created_by have no FOREIGN KEY, like uploaded_by in files: deleting an
	// upload removes its publishes by hand, and a deleted user's publishes stay and can be
	// revoked by an admin. expires_at NULL means "never".
	`CREATE TABLE published_files (
		id         TEXT PRIMARY KEY,
		file_id    TEXT NOT NULL,
		token      TEXT NOT NULL UNIQUE,
		name       TEXT NOT NULL,
		note       TEXT NOT NULL DEFAULT '',
		created_by INTEGER NOT NULL,
		created_at INTEGER NOT NULL,
		expires_at INTEGER,
		revoked_at INTEGER,
		downloads  INTEGER NOT NULL DEFAULT 0
	);
	CREATE INDEX idx_published_files_file_id ON published_files(file_id);
	CREATE INDEX idx_published_files_created_by ON published_files(created_by)`,
}

// migrate brings the database up to date. It runs every time the server (or a
// command like `token create`) opens the database, and does nothing when there
// is nothing new.
func migrate(db *sql.DB) error {
	var applied int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&applied); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if applied > len(migrations) {
		// Going back would run old code against columns it does not know.
		return fmt.Errorf("the database is at schema version %d, but this headnode only knows %d: it was made by a newer version", applied, len(migrations))
	}

	for i := applied; i < len(migrations); i++ {
		// One transaction per migration: the change and the new version number
		// land together, or neither does.
		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", i+1, err)
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		// PRAGMA takes no ? parameters. The number comes from our own loop,
		// not from input.
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, i+1)); err != nil {
			tx.Rollback()
			return fmt.Errorf("record migration %d: %w", i+1, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", i+1, err)
		}
	}
	return nil
}
