package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/josepavese/needlex/internal/platform"
)

// Explore sessions are the dialog state of an agent: the URL it is looking at,
// the map it acted on and the journey of steps that led there. They are local,
// short-lived scratch state: a new capture replaces the previous map and old
// sessions expire instead of growing without bound. The journey is both the
// trace of the dialog and the source an action rebuilds transient page state
// from, so its steps carry what a faithful rebuild needs.
const (
	ExploreSchema      = "needlex.explore.v2"
	exploreSessionTTL  = 7 * 24 * time.Hour
	exploreHistorySize = 200
)

var exploreIDPattern = regexp.MustCompile(`^exp_[a-z0-9]{6,32}$`)

var ErrExploreSessionNotFound = errors.New("explore session not found")

type ExploreElement struct {
	Ref  string `json:"ref"`
	Key  string `json:"key,omitempty"`
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"`
	Href string `json:"href,omitempty"`
}

// ExploreStep is one journey step. Steps after the last Navigated one carry
// the transient page state (open menus, toggles, typed fields) the next action
// must land in; the renderer re-applies them onto a fresh load of the session
// URL. Replay reports whether the step may be re-applied: a step whose text is
// not retained (a secret field) is recorded but never replayed.
type ExploreStep struct {
	At        time.Time `json:"at"`
	Action    string    `json:"action"`
	Ref       string    `json:"ref,omitempty"`
	Key       string    `json:"key,omitempty"`
	Kind      string    `json:"kind,omitempty"`
	Name      string    `json:"name,omitempty"`
	Text      string    `json:"text,omitempty"`
	Submit    bool      `json:"submit,omitempty"`
	ScrollDY  int       `json:"scroll_dy,omitempty"`
	ScrollY   float64   `json:"scroll_y,omitempty"`
	Replay    bool      `json:"replay"`
	FromURL   string    `json:"from_url,omitempty"`
	ToURL     string    `json:"to_url,omitempty"`
	Navigated bool      `json:"navigated"`
}

type ExploreSession struct {
	Schema string `json:"schema"`
	ID     string `json:"id"`
	URL    string `json:"url"`
	Title  string `json:"title,omitempty"`
	// ViewportWidth and ViewportHeight retain the CSS viewport the dialog has
	// been rendering in, read back from the capture that created or last
	// continued the session. Later actions default to it so a responsive
	// comparison survives beyond the first read.
	ViewportWidth  int              `json:"viewport_width,omitempty"`
	ViewportHeight int              `json:"viewport_height,omitempty"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
	Elements       []ExploreElement `json:"elements"`
	Steps          []ExploreStep    `json:"steps,omitempty"`
	// JourneyTruncated records that the live state chain lost its oldest steps
	// to the history bound, so a state rebuild for this chain can only be
	// partial. It clears when a navigation milestone starts a new chain.
	JourneyTruncated bool `json:"journey_truncated,omitempty"`
}

// ExploreStore persists explore sessions under the state root. It owns both
// the file layout and the lifetime rule so callers never touch the paths.
type ExploreStore struct {
	root string
	now  func() time.Time
}

func NewExploreStore(stateRoot string) *ExploreStore {
	return &ExploreStore{root: strings.TrimSpace(stateRoot), now: time.Now}
}

func (s *ExploreStore) dir() string {
	return filepath.Join(platform.NewStateLayout(s.root).Root, "explore")
}

func (s *ExploreStore) path(id string) (string, error) {
	if !exploreIDPattern.MatchString(strings.TrimSpace(id)) {
		return "", fmt.Errorf("invalid explore session id %q", id)
	}
	return filepath.Join(s.dir(), id+".json"), nil
}

// NewExploreID returns a random, path-safe session id.
func NewExploreID(now time.Time) string {
	var suffix [4]byte
	_, _ = rand.Read(suffix[:])
	return fmt.Sprintf("exp_%s%s", now.UTC().Format("060102150405"), hex.EncodeToString(suffix[:]))
}

func (s *ExploreStore) Save(session ExploreSession) (ExploreSession, error) {
	if session.ID == "" {
		session.ID = NewExploreID(s.now().UTC())
	}
	path, err := s.path(session.ID)
	if err != nil {
		return ExploreSession{}, err
	}
	session.Schema = ExploreSchema
	session.UpdatedAt = s.now().UTC()
	if session.CreatedAt.IsZero() {
		session.CreatedAt = session.UpdatedAt
	}
	session.Steps, session.JourneyTruncated = trimJourneySteps(session.Steps, session.JourneyTruncated)
	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return ExploreSession{}, fmt.Errorf("encode explore session: %w", err)
	}
	if err := os.MkdirAll(s.dir(), 0o700); err != nil {
		return ExploreSession{}, fmt.Errorf("create explore directory: %w", err)
	}
	temp, err := os.CreateTemp(s.dir(), ".session-*.tmp")
	if err != nil {
		return ExploreSession{}, fmt.Errorf("create explore session file: %w", err)
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath) //nolint:errcheck
	if _, err := temp.Write(append(data, '\n')); err != nil {
		temp.Close() //nolint:errcheck
		return ExploreSession{}, fmt.Errorf("write explore session: %w", err)
	}
	if err := temp.Chmod(0o600); err != nil {
		temp.Close() //nolint:errcheck
		return ExploreSession{}, fmt.Errorf("protect explore session: %w", err)
	}
	if err := temp.Close(); err != nil {
		return ExploreSession{}, fmt.Errorf("close explore session: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return ExploreSession{}, fmt.Errorf("publish explore session: %w", err)
	}
	s.prune()
	return session, nil
}

func (s *ExploreStore) Load(id string) (ExploreSession, error) {
	path, err := s.path(id)
	if err != nil {
		return ExploreSession{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return ExploreSession{}, fmt.Errorf("%w: %s", ErrExploreSessionNotFound, id)
	}
	if err != nil {
		return ExploreSession{}, fmt.Errorf("read explore session: %w", err)
	}
	var session ExploreSession
	if err := json.Unmarshal(data, &session); err != nil {
		return ExploreSession{}, fmt.Errorf("decode explore session %s: %w", id, err)
	}
	if session.Schema != ExploreSchema {
		return ExploreSession{}, fmt.Errorf("explore session %s uses schema %q; start a new session", id, session.Schema)
	}
	if !session.UpdatedAt.IsZero() && s.now().UTC().Sub(session.UpdatedAt) > exploreSessionTTL {
		_ = os.Remove(path)
		return ExploreSession{}, fmt.Errorf("%w: %s has expired", ErrExploreSessionNotFound, id)
	}
	return session, nil
}

// prune retires sessions past their lifetime. A session is scratch state: the
// map it holds is reproducible from the URL with a new read.
func (s *ExploreStore) prune() {
	entries, err := os.ReadDir(s.dir())
	if err != nil {
		return
	}
	cutoff := s.now().UTC().Add(-exploreSessionTTL)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.Remove(filepath.Join(s.dir(), entry.Name()))
	}
}

// JourneyChain returns the steps that carry the session's transient page
// state: everything after the last navigation milestone. A navigation lands on
// a URL a fresh load reproduces, so only the steps after it need re-applying
// to rebuild open menus, toggles and typed fields.
func JourneyChain(steps []ExploreStep) []ExploreStep {
	start := 0
	for i, step := range steps {
		if step.Navigated {
			start = i + 1
		}
	}
	return steps[start:]
}

// trimJourneySteps bounds the journal at exploreHistorySize by dropping the
// oldest steps first. History loss is the bounded trace working as designed;
// only a cut that reaches the live state chain is reported, because that one
// makes the chain's rebuild partial.
func trimJourneySteps(steps []ExploreStep, truncated bool) ([]ExploreStep, bool) {
	if len(steps) <= exploreHistorySize {
		return steps, truncated
	}
	drop := len(steps) - exploreHistorySize
	chainStart := len(steps) - len(JourneyChain(steps))
	if drop > chainStart {
		truncated = true
	}
	return steps[drop:], truncated
}
