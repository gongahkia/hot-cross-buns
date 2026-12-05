package worksession

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type HistoryQuery struct {
	Chat      string
	Before    uint64
	At        time.Time
	Limit     int
	Uncovered bool
	Tasks     bool
}
type HistoryPage struct {
	Turns      []ContextTurn
	Total      int
	Incomplete bool
}

// HistoryWithinScope checks a conversation and its retained task/branch origins
// against the calling goal's exclusions.
func (s Store) HistoryWithinScope(id string, denied map[string]bool) (bool, error) {
	seen := map[string]bool{}
	for depth := 0; id != "" && depth < 16; depth++ {
		if denied[id] || seen[id] {
			return false, nil
		}
		seen[id] = true
		origin, err := s.DialogueTask(id)
		if err != nil {
			return false, err
		}
		if origin != nil {
			id = origin.ParentConversationID
			continue
		}
		branch, err := s.Branch(id)
		if err != nil {
			return false, err
		}
		if branch == nil {
			return true, nil
		}
		id = branch.ParentConversationID
	}
	return false, nil
}

func historyBounds(q HistoryQuery) (int64, uint64) {
	at := int64(math.MaxInt64)
	if !q.At.IsZero() {
		at = q.At.UnixNano()
	}
	before := q.Before
	if before == 0 {
		before = math.MaxInt64
	}
	return at, before
}

const historyScopeSQL = `WITH RECURSIVE ancestry(key) AS (SELECT 'work:'||? WHERE ?<>'' UNION SELECT 'work:'||s.parent FROM history_sources s JOIN ancestry a ON s.key=a.key WHERE s.chat=? AND s.parent<>''), selected AS (SELECT s.* FROM history_sources s WHERE s.chat=? AND ((s.seq>0 AND s.seq<? AND s.at<=?) OR(s.seq=0 AND s.key IN(SELECT key FROM ancestry) AND s.at<?))) `

// ReadHistory is a bounded, canonical-checked window over the complete index.
// Its result does not depend on a conversation's total length or byte size.
func (s Store) ReadHistory(ctx context.Context, q HistoryQuery) (HistoryPage, error) {
	var result HistoryPage
	if q.Limit < 1 || q.Limit > 128 {
		return result, errors.New("invalid indexed history page")
	}
	c, err := s.Load(q.Chat)
	if err != nil {
		return result, err
	}
	at, before := historyBounds(q)
	var raw []ContextTurn
	err = s.HistoryCache(ctx, func(db *sql.DB) error {
		args := []any{c.HeadRevision, c.HeadRevision, q.Chat, q.Chat, before, at, at}
		if err := db.QueryRowContext(ctx, historyScopeSQL+`SELECT count(*) FROM selected`, args...).Scan(&result.Total); err != nil {
			return err
		}
		where, order := "", ` ORDER BY at DESC,seq DESC,key DESC`
		if q.Uncovered {
			where = ` WHERE NOT EXISTS(SELECT 1 FROM history_dependencies d JOIN history_nodes n ON n.chat=d.chat AND n.id=d.node WHERE d.chat=selected.chat AND d.kind='source' AND d.key=selected.key AND d.digest=selected.digest AND n.level=0 AND n.dirty=0 AND n.maxseq<? AND n.source_updated<=? AND(n.anchor='' OR 'work:'||n.anchor IN(SELECT key FROM ancestry)))`
			args = append(args, before, at)
			order = ` ORDER BY at,seq,key`
		}
		if q.Tasks {
			where = ` WHERE json_extract(body,'$.task_chat') IS NOT NULL AND json_extract(body,'$.task_chat')<>''`
		}
		rows, err := db.QueryContext(ctx, historyScopeSQL+`SELECT body,updated FROM selected`+where+order+` LIMIT ?`, append(args, q.Limit)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var data string
			var updated int64
			var t ContextTurn
			if err := rows.Scan(&data, &updated); err != nil {
				return err
			}
			if err := json.Unmarshal([]byte(data), &t); err != nil {
				return err
			}
			raw = append(raw, t)
		}
		return rows.Err()
	})
	if err != nil {
		return result, err
	}
	for _, candidate := range raw {
		t, _, err := s.ReadHistoryTurn(ctx, q.Chat, candidate.ID)
		if err != nil {
			result.Incomplete = true
			continue
		}
		if t.Sequence > 0 && t.Sequence >= before || t.At.UnixNano() > at || t.Sequence == 0 && t.At.UnixNano() == at {
			continue
		}
		if !q.At.IsZero() && t.Sequence > 0 {
			turn, err := s.ReadDialogue(q.Chat, strings.TrimPrefix(t.ID, "dialogue:"))
			if err != nil {
				result.Incomplete = true
				continue
			}
			if turn.UpdatedAt.After(q.At) {
				t.Assistant, t.State, t.TaskChat = "", "unconfirmed_at_admission", ""
			}
		}
		result.Turns = append(result.Turns, t)
	}
	if !q.Uncovered {
		for i, j := 0, len(result.Turns)-1; i < j; i, j = i+1, j-1 {
			result.Turns[i], result.Turns[j] = result.Turns[j], result.Turns[i]
		}
	}
	return result, nil
}

func (s Store) HistoryIsPast(ctx context.Context, q HistoryQuery) (bool, error) {
	if q.Before == 0 || q.At.IsZero() {
		return false, nil
	}
	var past bool
	err := s.HistoryCache(ctx, func(db *sql.DB) error {
		return db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM history_sources WHERE chat=? AND(seq>? OR(seq=0 AND at>?)))`, q.Chat, q.Before, q.At.UnixNano()).Scan(&past)
	})
	return past, err
}

func (s Store) ReadHistoryTurn(ctx context.Context, chat, key string) (ContextTurn, string, error) {
	return s.ReadHistorySource(ctx, chat, key, time.Time{})
}

// ReadHistorySource reads canonical public text inside an optional admission boundary.
func (s Store) ReadHistorySource(ctx context.Context, chat, key string, before time.Time) (ContextTurn, string, error) {
	if _, err := s.Load(chat); err != nil {
		return ContextTurn{}, "", err
	}
	kind, id, ok := strings.Cut(key, ":")
	if !ok {
		return ContextTurn{}, "", errors.New("invalid public history key")
	}
	var t ContextTurn
	var path, parent string
	var updated time.Time
	switch kind {
	case "dialogue":
		if len(id) != 64 {
			return t, "", errors.New("invalid dialogue history key")
		}
		r, err := s.ReadDialogue(chat, id)
		if err != nil {
			return t, "", s.dropMissingHistory(ctx, chat, key, err)
		}
		t = ContextTurn{ID: key, Sequence: r.Sequence, User: r.Text, Assistant: r.Response, State: r.State, TaskChat: r.TaskChat, At: r.CreatedAt}
		path = filepath.Join(chat, "dialogue", dialogueFilename(r))
		updated = r.UpdatedAt
	case "work":
		r, err := s.LoadRevision(chat, id)
		if err != nil {
			return t, "", s.dropMissingHistory(ctx, chat, key, err)
		}
		t = ContextTurn{ID: key, User: r.Objective, Assistant: r.FinalText, State: r.Status, At: r.CreatedAt}
		path = filepath.Join(chat, "revisions", id+".json")
		parent = r.ParentRevisionID
		updated = r.CreatedAt
	default:
		return t, "", errors.New("unknown public history kind")
	}
	if !before.IsZero() && (!t.At.Before(before) || !updated.Before(before)) {
		return ContextTurn{}, "", errors.New("history source is outside the admitted time range")
	}
	if err := s.indexContextTurn(ctx, t, parent, path, updated); err != nil {
		return t, "", err
	}
	return t, ContextDigest([]ContextTurn{t}), nil
}

func (s Store) dropMissingHistory(ctx context.Context, chat, key string, cause error) error {
	if !errors.Is(cause, os.ErrNotExist) {
		return cause
	}
	_ = s.HistoryCache(ctx, func(db *sql.DB) error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err = invalidateHistory(ctx, tx, chat, "source", key); err != nil {
			return err
		}
		for _, statement := range []string{`DELETE FROM semantic_vectors WHERE id IN(SELECT id FROM history_chunks WHERE chat=? AND key=?)`, `DELETE FROM history_fts WHERE id IN(SELECT id FROM history_chunks WHERE chat=? AND key=?)`, `DELETE FROM history_chunks WHERE chat=? AND key=?`, `DELETE FROM history_sources WHERE chat=? AND key=?`} {
			if _, err = tx.ExecContext(ctx, statement, chat, key); err != nil {
				return err
			}
		}
		return tx.Commit()
	})
	return cause
}

type HistoryMatch struct {
	ID, Chat, Key, Text, Digest string
	Part                        int
	Score                       float64
}

// SearchHistory searches all indexed chats, using bound FTS expressions. Owning
// scope/privacy checks and canonical rereads remain mandatory before disclosure.
func (s Store) SearchHistory(ctx context.Context, words []string, limit int) ([]HistoryMatch, error) {
	return s.SearchScopedHistory(ctx, words, limit, HistorySearchScope{})
}

// HistorySearchScope narrows the index lookup. Callers still authorize and
// reread each matching source before using its content.
type HistorySearchScope struct {
	Chat       string
	Denied     []string
	Before     time.Time
	Kind       string
	Substrings []string
}

func (s Store) SearchScopedHistory(ctx context.Context, words []string, limit int, scope HistorySearchScope) ([]HistoryMatch, error) {
	if len(words) == 0 || len(words) > 24 || limit < 1 || limit > 128 || len(scope.Substrings) > 24 {
		return nil, errors.New("invalid history search")
	}
	var quoted []string
	for _, word := range words {
		quoted = append(quoted, `"`+strings.ReplaceAll(word, `"`, `""`)+`"`)
	}
	var result []HistoryMatch
	var conditions string
	var filters []any
	if scope.Chat != "" {
		conditions += ` AND c.chat=?`
		filters = append(filters, scope.Chat)
	}
	if len(scope.Denied) > 0 {
		denied, err := json.Marshal(scope.Denied)
		if err != nil {
			return nil, err
		}
		conditions += ` AND c.chat NOT IN (SELECT value FROM json_each(?))`
		filters = append(filters, string(denied))
	}
	if !scope.Before.IsZero() {
		conditions += ` AND EXISTS (SELECT 1 FROM history_sources s WHERE s.chat=c.chat AND s.key=c.key AND s.at<? AND s.updated<?)`
		filters = append(filters, scope.Before.UnixNano(), scope.Before.UnixNano())
	}
	if scope.Kind != "" {
		conditions += ` AND substr(c.key,1,?)=?`
		filters = append(filters, len(scope.Kind)+1, scope.Kind+":")
	}
	err := s.HistoryCache(ctx, func(db *sql.DB) error {
		const fields = `SELECT c.id,c.chat,c.key,c.part,c.text,c.digest,`
		fts := fields + `bm25(history_fts) FROM history_fts JOIN history_chunks c ON c.id=history_fts.id WHERE history_fts MATCH ?`
		args := append(append([]any{strings.Join(quoted, " OR ")}, filters...), limit)
		if err := collectHistoryMatches(ctx, db, &result, fts+conditions+` ORDER BY bm25(history_fts),c.id LIMIT ?`, args); err != nil {
			return err
		}
		if len(scope.Substrings) == 0 || len(result) == limit {
			return nil
		}
		// unicode61 does not segment unspaced East Asian words. Check the
		// already indexed chunks for those literal terms within the same scope.
		substrings := make([]string, 0, len(scope.Substrings))
		args = make([]any, 0, len(scope.Substrings)+len(filters)+1)
		for _, word := range scope.Substrings {
			substrings = append(substrings, `instr(c.text,?)>0`)
			args = append(args, word)
		}
		bounded, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		query := fields + `0.0 FROM history_chunks c WHERE (` + strings.Join(substrings, " OR ") + `)`
		return collectHistoryMatches(bounded, db, &result, query+conditions+` LIMIT ?`, append(append(args, filters...), limit-len(result)))
	})
	return result, err
}

func collectHistoryMatches(ctx context.Context, db *sql.DB, result *[]HistoryMatch, query string, args []any) error {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var m HistoryMatch
		if err := rows.Scan(&m.ID, &m.Chat, &m.Key, &m.Part, &m.Text, &m.Digest, &m.Score); err != nil {
			return err
		}
		*result = append(*result, m)
	}
	return rows.Err()
}

// HistoryNeighbors returns only source keys. The caller applies the same
// authorization, timestamp and canonical read checks as for the anchor.
func (s Store) HistoryNeighbors(ctx context.Context, chat string, anchor ContextTurn, count int) ([]string, error) {
	if count < 1 || count > 2 {
		return nil, errors.New("invalid history neighbor count")
	}
	var keys []string
	err := s.HistoryCache(ctx, func(db *sql.DB) error {
		for _, order := range []struct{ comparison, order string }{{"<", "DESC"}, {">", "ASC"}} {
			query := `SELECT key FROM history_sources WHERE chat=? AND (at,seq,key) ` + order.comparison +
				` (?,?,?) ORDER BY at ` + order.order + `,seq ` + order.order + `,key ` + order.order + ` LIMIT ?`
			rows, err := db.QueryContext(ctx, query, chat, anchor.At.UnixNano(), anchor.Sequence, anchor.ID, count)
			if err != nil {
				return err
			}
			for rows.Next() {
				var key string
				if err := rows.Scan(&key); err != nil {
					rows.Close()
					return err
				}
				keys = append(keys, key)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		return nil
	})
	return keys, err
}

// HistoryOnHead checks a Work source against the selected revision chain.
func (s Store) HistoryOnHead(ctx context.Context, c Conversation, key string) (bool, error) {
	if !strings.HasPrefix(key, "work:") {
		return true, nil
	}
	var active bool
	err := s.HistoryCache(ctx, func(db *sql.DB) error {
		return db.QueryRowContext(ctx, `WITH RECURSIVE ancestry(key) AS (
			SELECT 'work:'||? WHERE ?<>'' UNION
			SELECT 'work:'||s.parent FROM history_sources s JOIN ancestry a ON a.key=s.key WHERE s.chat=? AND s.parent<>''
		) SELECT EXISTS(SELECT 1 FROM ancestry WHERE key=?)`, c.HeadRevision, c.HeadRevision, c.ID, key).Scan(&active)
	})
	return active, err
}

func (s Store) ReadHistoryMatch(ctx context.Context, m HistoryMatch) (ContextTurn, error) {
	t, err := s.ReadHistoryMatchSource(ctx, m, time.Time{})
	if err != nil {
		return t, err
	}
	text := []rune(t.User + "\n" + t.Assistant)
	start := m.Part * 1200
	if start < 0 || start >= len(text) {
		return t, errors.New("invalid history chunk boundary")
	}
	m.Text = string(text[start:min(start+1500, len(text))])
	t.User = m.Text
	t.Assistant = ""
	return t, nil
}

func (s Store) ReadHistoryMatchSource(ctx context.Context, match HistoryMatch, before time.Time) (ContextTurn, error) {
	t, digest, err := s.ReadHistorySource(ctx, match.Chat, match.Key, before)
	if err != nil {
		return t, err
	}
	if digest != match.Digest {
		return ContextTurn{}, errors.New("indexed history changed; candidate was not returned")
	}
	return t, nil
}
