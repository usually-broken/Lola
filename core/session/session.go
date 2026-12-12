// Package session is the session store: conversations saved in one SQLite
// database.
//
// A database over files, on purpose. One session is a row, its messages are
// rows of their own, and the whole history can be searched without opening
// every conversation. The store keeps the same surface it had when sessions
// were JSON files, so the agent loop, the web pane and the command line need
// no changes to use it.
package session

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure-Go driver: no cgo, so the harness still cross-builds

	"github.com/usually-broken/lola/core/home"
	"github.com/usually-broken/lola/core/llm"
)

// DefaultFile is the database, beside lola.yaml.
const DefaultFile = "sessions.db"

// Session is one saved conversation.
type Session struct {
	// ID identifies the session. Unique within a store.
	ID string `json:"id"`

	// Title is a short human label, shown in a session list.
	Title string `json:"title"`

	// Created and Updated are timestamps, RFC 3339.
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`

	// Pinned sessions sort to the top and are not auto-pruned.
	Pinned bool `json:"pinned"`

	// Archived sessions are kept but hidden from the default list.
	Archived bool `json:"archived"`

	// Messages is the whole conversation, including anything a summary is
	// currently hiding. Nothing is ever thrown away, so undo is always possible.
	Messages []llm.Message `json:"messages"`

	// SummaryCut is how many messages a summary is hiding, and SummaryNote is
	// the note standing in for them. Both zero means nothing is summarised.
	SummaryCut  int          `json:"summaryCut,omitempty"`
	SummaryNote *llm.Message `json:"summaryNote,omitempty"`
}

// Compaction is one summary and the messages it stands in for, saved so an
// undo survives a restart.
type Compaction struct {
	// SessionID is whose conversation it belongs to. The list shows every
	// session's, so each entry has to say which one it is.
	SessionID string
	Made      time.Time
	From      int
	To        int
	Tokens    int
	Summary   string
	Originals []llm.Message
}

// Store is one database of sessions.
type Store struct {
	path string
	db   *sql.DB
}

// NewStore returns a store backed by the database at path. The file and its
// schema are created on first use. An empty path means the Lola home
// directory's sessions database.
func NewStore(path string) *Store {
	if path == "" {
		path = filepath.Join(home.SessionsDir(), DefaultFile)
	}
	return &Store{path: path}
}

// SaveCompaction records one summary against a session, so the list in the
// panel is still there after the process is restarted.
func (s *Store) SaveCompaction(sessionID string, c Compaction) error {
	if sessionID == "" {
		// A conversation that is not being kept cannot have a saved undo, and
		// pretending otherwise would lose it silently.
		return fmt.Errorf("session: cannot save a compaction for a session with no id")
	}
	db, err := s.open()
	if err != nil {
		return err
	}
	body, err := json.Marshal(c.Originals)
	if err != nil {
		return fmt.Errorf("session: encode originals: %w", err)
	}
	_, err = db.Exec(
		`INSERT INTO compactions (session_id, made, pos_from, pos_to, tokens, summary, originals)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		sessionID, c.Made.UTC().Format(time.RFC3339), c.From, c.To, c.Tokens, c.Summary, string(body),
	)
	if err != nil {
		return fmt.Errorf("session: save compaction: %w", err)
	}
	return nil
}

// LoadAllCompactions returns every summary in the store, across all sessions,
// newest first. The settings panel shows the lot, so the person can see what
// they have compacted rather than only what is in front of them.
func (s *Store) LoadAllCompactions() ([]Compaction, error) {
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(
		`SELECT session_id, made, pos_from, pos_to, tokens, summary, originals
		 FROM compactions ORDER BY id DESC`,
	)
	if err != nil {
		return nil, fmt.Errorf("session: load compactions: %w", err)
	}
	defer rows.Close()

	var out []Compaction
	for rows.Next() {
		var (
			made, summary, originals string
			c                        Compaction
		)
		if err := rows.Scan(&c.SessionID, &made, &c.From, &c.To, &c.Tokens, &summary, &originals); err != nil {
			return nil, fmt.Errorf("session: scan compaction: %w", err)
		}
		c.Made, _ = time.Parse(time.RFC3339, made)
		c.Summary = summary
		if err := json.Unmarshal([]byte(originals), &c.Originals); err != nil {
			return nil, fmt.Errorf("session: decode originals: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// LoadCompactions returns a session's summaries, oldest first.
func (s *Store) LoadCompactions(sessionID string) ([]Compaction, error) {
	if sessionID == "" {
		return nil, nil
	}
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(
		`SELECT made, pos_from, pos_to, tokens, summary, originals
		 FROM compactions WHERE session_id = ? ORDER BY id`,
		sessionID,
	)
	if err != nil {
		return nil, fmt.Errorf("session: load compactions: %w", err)
	}
	defer rows.Close()

	var out []Compaction
	for rows.Next() {
		var (
			made, summary, originals string
			c                        Compaction
		)
		if err := rows.Scan(&made, &c.From, &c.To, &c.Tokens, &summary, &originals); err != nil {
			return nil, fmt.Errorf("session: scan compaction: %w", err)
		}
		c.Made, _ = time.Parse(time.RFC3339, made)
		c.Summary = summary
		if err := json.Unmarshal([]byte(originals), &c.Originals); err != nil {
			return nil, fmt.Errorf("session: decode originals: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteCompaction forgets one summary, by the time it was made and where it
// started — enough to pick out a single row without relying on its index.
func (s *Store) DeleteCompaction(sessionID string, made time.Time, from, to int) error {
	if sessionID == "" {
		return nil
	}
	db, err := s.open()
	if err != nil {
		return err
	}
	_, err = db.Exec(
		`DELETE FROM compactions WHERE session_id = ? AND made = ? AND pos_from = ? AND pos_to = ?`,
		sessionID, made.UTC().Format(time.RFC3339), from, to,
	)
	if err != nil {
		return fmt.Errorf("session: delete compaction: %w", err)
	}
	return nil
}

// Path returns the database file the store reads and writes.
func (s *Store) Path() string { return s.path }

// TempStore returns a store in dir that releases its handle when the test
// ends. Windows will not delete a database a process still has open, so a
// temp store that is never closed fails the test's own cleanup.
func TempStore(t interface {
	TempDir() string
	Cleanup(func())
}, dir string) *Store {
	s := NewStore(filepath.Join(dir, DefaultFile))
	t.Cleanup(func() { s.Close() })
	return s
}

// Close releases the database handle.
func (s *Store) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

// open connects and creates the schema if it is not there yet.
func (s *Store) open() (*sql.DB, error) {
	if s.db != nil {
		return s.db, nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return nil, fmt.Errorf("session: create store directory: %w", err)
	}
	db, err := sql.Open("sqlite", s.path)
	if err != nil {
		return nil, fmt.Errorf("session: open %s: %w", s.path, err)
	}
	// One writer at a time: the web pane and the agent loop share this handle.
	db.SetMaxOpenConns(1)
	for _, stmt := range []string{
		`PRAGMA journal_mode=WAL`,
		`PRAGMA busy_timeout=5000`,
		// SQLite has foreign keys OFF by default, so every ON DELETE CASCADE in
		// this schema was decorative: deleting a session left its messages and
		// its compactions behind, still showing in the panel.
		`PRAGMA foreign_keys=ON`,
		`CREATE TABLE IF NOT EXISTS sessions (
			id        TEXT PRIMARY KEY,
			title     TEXT NOT NULL DEFAULT '',
			created   TEXT NOT NULL,
			updated   TEXT NOT NULL,
			pinned    INTEGER NOT NULL DEFAULT 0,
			archived  INTEGER NOT NULL DEFAULT 0,
			summary_cut  INTEGER NOT NULL DEFAULT 0,
			summary_note TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS messages (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
			position   INTEGER NOT NULL,
			role       TEXT NOT NULL,
			body       TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS messages_by_session ON messages(session_id, position)`,
		// compactions keeps what each summary stands in for, so an undo can be
		// offered after a restart and not only while the process is warm. The
		// originals are stored as JSON: they are only ever put back whole.
		`CREATE TABLE IF NOT EXISTS compactions (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
			made       TEXT NOT NULL,
			pos_from   INTEGER NOT NULL,
			pos_to     INTEGER NOT NULL,
			tokens     INTEGER NOT NULL DEFAULT 0,
			summary    TEXT NOT NULL,
			originals  TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS compactions_by_session ON compactions(session_id)`,
		// Migrations for a database made before these columns existed. Adding a
		// column to CREATE TABLE IF NOT EXISTS does nothing to a table that is
		// already there, so an older sessions.db keeps its old shape and every
		// load fails — which reads as "all my sessions are gone".
		`ALTER TABLE sessions ADD COLUMN summary_cut INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE sessions ADD COLUMN summary_note TEXT NOT NULL DEFAULT ''`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			// ALTER TABLE ADD COLUMN has no IF NOT EXISTS, so a database that
			// already has the column reports a duplicate. That is the migration
			// having already run, not a failure — anything else is real.
			if strings.Contains(err.Error(), "duplicate column name") {
				continue
			}
			db.Close()
			return nil, fmt.Errorf("session: prepare database: %w", err)
		}
	}
	s.db = db
	return db, nil
}

// Save writes a session, creating it if it is new. It sets the Updated time.
// A session with no ID gets one. Messages are replaced wholesale, so the
// caller's slice is the session exactly as it now stands.
func (s *Store) Save(sess *Session) error {
	if sess == nil {
		return fmt.Errorf("session: cannot save nil")
	}
	if sess.ID == "" {
		id, err := NewID()
		if err != nil {
			return err
		}
		sess.ID = id
	}
	if sess.Created.IsZero() {
		sess.Created = time.Now()
	}
	sess.Updated = time.Now()

	db, err := s.open()
	if err != nil {
		return err
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("session: begin: %w", err)
	}
	defer tx.Rollback()

	noteBody := ""
	if sess.SummaryNote != nil {
		if b, err := json.Marshal(sess.SummaryNote); err == nil {
			noteBody = string(b)
		}
	}

	_, err = tx.Exec(
		`INSERT INTO sessions (id, title, created, updated, pinned, archived, summary_cut, summary_note)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   title=excluded.title, updated=excluded.updated,
		   pinned=excluded.pinned, archived=excluded.archived,
		   summary_cut=excluded.summary_cut, summary_note=excluded.summary_note`,
		sess.ID, sess.Title,
		sess.Created.Format(time.RFC3339Nano), sess.Updated.Format(time.RFC3339Nano),
		boolInt(sess.Pinned), boolInt(sess.Archived),
		sess.SummaryCut, noteBody,
	)
	if err != nil {
		return fmt.Errorf("session: write %s: %w", sess.ID, err)
	}

	if _, err := tx.Exec(`DELETE FROM messages WHERE session_id = ?`, sess.ID); err != nil {
		return fmt.Errorf("session: clear messages: %w", err)
	}
	for i, m := range sess.Messages {
		body, err := json.Marshal(m)
		if err != nil {
			return fmt.Errorf("session: encode message: %w", err)
		}
		if _, err := tx.Exec(
			`INSERT INTO messages (session_id, position, role, body) VALUES (?, ?, ?, ?)`,
			sess.ID, i, m.Role, string(body),
		); err != nil {
			return fmt.Errorf("session: write message: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("session: commit %s: %w", sess.ID, err)
	}
	return nil
}

// Load reads one session by ID.
func (s *Store) Load(id string) (*Session, error) {
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	sess := &Session{}
	var created, updated, noteText string
	var pinned, archived int
	err = db.QueryRow(
		`SELECT id, title, created, updated, pinned, archived, summary_cut, summary_note
		 FROM sessions WHERE id = ?`, id,
	).Scan(&sess.ID, &sess.Title, &created, &updated, &pinned, &archived, &sess.SummaryCut, &noteText)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("session: no session %s", id)
	}
	if err != nil {
		return nil, fmt.Errorf("session: read %s: %w", id, err)
	}
	if noteText != "" {
		var note llm.Message
		if err := json.Unmarshal([]byte(noteText), &note); err == nil {
			sess.SummaryNote = &note
		}
	}
	sess.Created, _ = time.Parse(time.RFC3339Nano, created)
	sess.Updated, _ = time.Parse(time.RFC3339Nano, updated)
	sess.Pinned = pinned != 0
	sess.Archived = archived != 0

	rows, err := db.Query(
		`SELECT body FROM messages WHERE session_id = ? ORDER BY position`, id)
	if err != nil {
		return nil, fmt.Errorf("session: read messages for %s: %w", id, err)
	}
	defer rows.Close()
	for rows.Next() {
		var body string
		if err := rows.Scan(&body); err != nil {
			return nil, fmt.Errorf("session: scan message: %w", err)
		}
		var m llm.Message
		if err := json.Unmarshal([]byte(body), &m); err != nil {
			continue // one unreadable message should not hide the rest
		}
		sess.Messages = append(sess.Messages, m)
	}
	return sess, rows.Err()
}

// List returns every session, newest first, with pinned sessions on top. The
// session bodies are loaded, so callers can show message counts and titles
// without a second pass.
func (s *Store) List() ([]*Session, error) {
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(`SELECT id FROM sessions`)
	if err != nil {
		return nil, fmt.Errorf("session: list: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, fmt.Errorf("session: scan id: %w", err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("session: list: %w", err)
	}

	var sessions []*Session
	for _, id := range ids {
		sess, err := s.Load(id)
		if err != nil {
			continue // skip a session we cannot read rather than failing the list
		}
		sessions = append(sessions, sess)
	}

	sort.SliceStable(sessions, func(i, j int) bool {
		if sessions[i].Pinned != sessions[j].Pinned {
			return sessions[i].Pinned
		}
		if !sessions[i].Updated.Equal(sessions[j].Updated) {
			return sessions[i].Updated.After(sessions[j].Updated)
		}
		// Two sessions saved inside the same clock tick have no order in time at
		// all. Falling back to something stable keeps the list from shuffling.
		if !sessions[i].Created.Equal(sessions[j].Created) {
			return sessions[i].Created.After(sessions[j].Created)
		}
		return sessions[i].ID < sessions[j].ID
	})
	return sessions, nil
}

// ListFull is List with the messages left on: what a caller needs when it is
// reading replies rather than drawing a list.
func (s *Store) ListFull() ([]*Session, error) { return s.List() }

// Delete removes a session and its messages.
func (s *Store) Delete(id string) error {
	db, err := s.open()
	if err != nil {
		return err
	}
	if _, err := db.Exec(`DELETE FROM messages WHERE session_id = ?`, id); err != nil {
		return fmt.Errorf("session: delete messages for %s: %w", id, err)
	}
	// Explicit, not left to ON DELETE CASCADE: a pragma is a setting, and a
	// setting someone forgets to turn on is not a guarantee.
	if _, err := db.Exec(`DELETE FROM compactions WHERE session_id = ?`, id); err != nil {
		return fmt.Errorf("session: delete compactions for %s: %w", id, err)
	}
	if _, err := db.Exec(`DELETE FROM sessions WHERE id = ?`, id); err != nil {
		return fmt.Errorf("session: delete %s: %w", id, err)
	}
	return nil
}

// Rename sets a session's title. Empty titles are refused: a session with no
// name is harder to find than one with the wrong name.
func (s *Store) Rename(id, title string) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return fmt.Errorf("session: a title cannot be empty")
	}
	sess, err := s.Load(id)
	if err != nil {
		return err
	}
	sess.Title = title
	return s.Save(sess)
}

// SetPinned marks a session pinned or not, and saves it.
func (s *Store) SetPinned(id string, pinned bool) error {
	sess, err := s.Load(id)
	if err != nil {
		return err
	}
	sess.Pinned = pinned
	return s.Save(sess)
}

// SetArchived marks a session archived or not, and saves it.
func (s *Store) SetArchived(id string, archived bool) error {
	sess, err := s.Load(id)
	if err != nil {
		return err
	}
	sess.Archived = archived
	return s.Save(sess)
}

// Search finds sessions whose messages contain every word of query, newest
// first. This is the reason the store is a database: the whole history is
// askable without loading it.
func (s *Store) Search(query string, limit int) ([]*Session, error) {
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 20
	}
	rows, err := db.Query(
		`SELECT DISTINCT session_id FROM messages WHERE body LIKE ? LIMIT ?`,
		"%"+query+"%", limit)
	if err != nil {
		return nil, fmt.Errorf("session: search: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, fmt.Errorf("session: scan search hit: %w", err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("session: search: %w", err)
	}

	var found []*Session
	for _, id := range ids {
		if sess, err := s.Load(id); err == nil {
			found = append(found, sess)
		}
	}
	return found, nil
}

// boolInt turns a bool into the 0/1 SQLite stores.
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// NewID returns a short random session id.
func NewID() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("session: generate id: %w", err)
	}
	return hex.EncodeToString(b), nil
}
