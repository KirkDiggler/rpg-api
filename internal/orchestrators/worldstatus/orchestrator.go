// Package worldstatus is the world builder's seam onto a world's list of
// statuses (rpg-project#1932): custom statuses are data staged in a world and
// shared with other worlds by export and import.
//
// It is thin on purpose. What a status's words may be is the toolkit's
// (status.CheckWorld, run on every write against the list as it would read
// with the entry); which statuses a site names is the toolkit's compile
// (dungeonspec Compiled.Statuses). The owner check and the refusal to
// overwrite on import are the store's, inside its write.
package worldstatus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	tkstatus "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/status"

	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/repositories/worldstatuses"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// pathPrefix is where a refusal sits: under the list's root `statuses:`, at
// the entry's id, as the export text writes it.
const pathPrefix = "statuses."

// wordsPath is where a put's refusal sits: relative to the status's words
// (the proto's rule), and the rules' check names no place inside them, so
// at the words themselves.
const wordsPath = ""

// idPattern is the charset a status id a request names may use, the dungeon
// key's (the proto's rule); the toolkit's CheckWorld holds the id a world
// entry may have.
var idPattern = regexp.MustCompile(`^[a-z0-9-]+$`)

// ErrInvalidID reports a status id outside [a-z0-9-], a request's or an
// imported entry's: one grammar for every id the verbs address, so nothing
// is staged that Put, Delete and Export cannot name.
var ErrInvalidID = errors.New("a status id is lowercase letters, digits and hyphens ([a-z0-9-]+)")

// ErrNotAlone refuses put words that, written under their id as an export
// writes them, do not read back as the same words (a second document, a
// document marker): the text is stored as written, so it must export too.
var ErrNotAlone = errors.New("these words do not read back the same when written under their id; write them as one YAML mapping")

// ErrNotFound reports an id not on the world's list.
var ErrNotFound = errors.New("no status by that name in this world")

// ErrOwnedByOther reports an entry another member of the world owns.
var ErrOwnedByOther = errors.New("that status belongs to another member of this world")

// ErrNamedBySites refuses a delete while a site names the status, or a site
// that might could not be read.
var ErrNamedBySites = errors.New("a site names that status")

// ErrBadText reports list text that is not a world's list: a root
// `statuses:` mapping each id to the status's words.
var ErrBadText = errors.New("the text is not a world's list of statuses")

// Config holds the dependencies for an Orchestrator.
type Config struct {
	// Statuses is each world's list. Required.
	Statuses worldstatuses.Repository
	// Sites is the content registry, read to say which sites name a status.
	// Required.
	Sites dungeons.Registry
}

// Orchestrator is a world's status list as its builders see it.
type Orchestrator struct {
	statuses worldstatuses.Repository
	sites    dungeons.Registry
}

// New constructs an Orchestrator, or an error naming a missing dependency.
func New(cfg *Config) (*Orchestrator, error) {
	if cfg == nil {
		return nil, errors.New("world status orchestrator: Config is required")
	}
	if cfg.Statuses == nil {
		return nil, errors.New("world status orchestrator: Config.Statuses is required")
	}
	if cfg.Sites == nil {
		return nil, errors.New("world status orchestrator: Config.Sites is required")
	}
	return &Orchestrator{statuses: cfg.Statuses, sites: cfg.Sites}, nil
}

// Status is one entry of a world's list as a builder reads it.
type Status struct {
	ID string
	// Name is the status's display name as the toolkit reads it from the
	// words; empty when the words do not compile.
	Name  string
	Owner string
	// Words are the status's words as YAML text, exactly as the author
	// wrote them under the id.
	Words string
	// NamedBy are the keys of the sites in the world (its store and the
	// shipped references it plays) that name the status, sorted.
	NamedBy []string
}

// ListInput names the caller.
type ListInput struct {
	Caller dungeons.Caller
}

// ListOutput is the world's list, sorted by id.
type ListOutput struct {
	Statuses []Status
}

// List returns every entry on the caller's world's list, each with the sites
// that name it.
func (o *Orchestrator) List(ctx context.Context, in *ListInput) (*ListOutput, error) {
	if in == nil || in.Caller.WorldID == "" {
		return nil, errors.New("world status list: a world is required")
	}
	listed, err := o.statuses.List(ctx, &worldstatuses.ListInput{WorldID: in.Caller.WorldID})
	if err != nil {
		return nil, err
	}
	named, err := o.namedBy(ctx, &namedByInput{caller: in.Caller})
	if err != nil {
		return nil, err
	}
	out := &ListOutput{Statuses: make([]Status, 0, len(listed.Entries))}
	for _, e := range listed.Entries {
		out.Statuses = append(out.Statuses, Status{
			ID: e.ID, Name: nameOf(e.ID, e.Words), Owner: e.Owner, Words: textOf(e), NamedBy: named.byID[e.ID],
		})
	}
	return out, nil
}

// PutInput is one entry to write: its id and its words as the author wrote
// them (YAML text, kept as written; text that would not read back as the
// same words under its id in an export is refused, ErrNotAlone).
type PutInput struct {
	Caller       dungeons.Caller
	ID           string
	Words        []byte
	ValidateOnly bool
}

// PutOutput is the entry as written, or the refusals. A refusal is an
// answer, not an error: nothing was written.
type PutOutput struct {
	Status *Status
	Errors []dungeons.FieldError
}

// Put checks the entry with status.CheckWorld against the world's list as it
// would read with the entry, and, unless ValidateOnly or refused, writes it,
// owned by the caller. An entry another member owns is ErrOwnedByOther, for
// ValidateOnly too.
func (o *Orchestrator) Put(ctx context.Context, in *PutInput) (*PutOutput, error) {
	if in == nil || in.Caller.WorldID == "" || in.Caller.PlayerID == "" {
		return nil, errors.New("world status put: a world and a player are required")
	}
	if !idPattern.MatchString(in.ID) {
		return nil, fmt.Errorf("status %q: %w", in.ID, ErrInvalidID)
	}
	words, err := wordsOf(in.Words)
	if err != nil {
		return &PutOutput{Errors: []dungeons.FieldError{{Path: wordsPath, Message: err.Error()}}}, nil
	}
	if !standsAlone(in.ID, string(in.Words), words) {
		// The text is stored as written, so it must also export as written:
		// written under its id, it must read back as these words.
		return &PutOutput{Errors: []dungeons.FieldError{{Path: wordsPath, Message: ErrNotAlone.Error()}}}, nil
	}
	listed, err := o.statuses.List(ctx, &worldstatuses.ListInput{WorldID: in.Caller.WorldID})
	if err != nil {
		return nil, err
	}
	list := make(map[string]json.RawMessage, len(listed.Entries)+1)
	for _, e := range listed.Entries {
		if e.ID == in.ID && e.Owner != in.Caller.PlayerID {
			return nil, fmt.Errorf("status %q: %w", in.ID, ErrOwnedByOther)
		}
		list[e.ID] = e.Words
	}
	list[in.ID] = words
	if ferrs := checkEntries(list, []string{in.ID}); len(ferrs) > 0 {
		for i := range ferrs {
			ferrs[i].Path = wordsPath
		}
		return &PutOutput{Errors: ferrs}, nil
	}
	status := &Status{ID: in.ID, Name: nameOf(in.ID, words), Owner: in.Caller.PlayerID, Words: string(in.Words)}
	if in.ValidateOnly {
		return &PutOutput{Status: status}, nil
	}
	_, err = o.statuses.Put(ctx, &worldstatuses.PutInput{
		WorldID: in.Caller.WorldID, Entry: worldstatuses.Entry{ID: in.ID, Owner: in.Caller.PlayerID, Text: string(in.Words), Words: words},
	})
	if errors.Is(err, worldstatuses.ErrOwnedByOther) {
		return nil, fmt.Errorf("status %q: %w", in.ID, ErrOwnedByOther)
	}
	if err != nil {
		return nil, err
	}
	return &PutOutput{Status: status}, nil
}

// DeleteInput names the entry to delete.
type DeleteInput struct {
	Caller dungeons.Caller
	ID     string
}

// DeleteOutput reports a delete.
type DeleteOutput struct{}

// Delete retires one of the caller's own entries (a soft delete: a later
// put or import of the id restores it). It is refused, ErrNamedBySites,
// while a site in the world names the status, or while a site that might
// cannot be read, naming the sites. What else holds the status (a
// character, a run in flight) cannot be known from here; a holder reads the
// toolkit's own "gone" row once the entry is retired.
func (o *Orchestrator) Delete(ctx context.Context, in *DeleteInput) (*DeleteOutput, error) {
	if in == nil || in.Caller.WorldID == "" || in.Caller.PlayerID == "" {
		return nil, errors.New("world status delete: a world and a player are required")
	}
	if !idPattern.MatchString(in.ID) {
		return nil, fmt.Errorf("status %q: %w", in.ID, ErrInvalidID)
	}
	named, err := o.namedBy(ctx, &namedByInput{caller: in.Caller})
	if err != nil {
		return nil, err
	}
	if keys := named.byID[in.ID]; len(keys) > 0 {
		return nil, fmt.Errorf("status %q is named by %s: %w", in.ID, strings.Join(keys, ", "), ErrNamedBySites)
	}
	if len(named.unreadable) > 0 {
		return nil, fmt.Errorf("status %q may be named by %s, which could not be read: %w",
			in.ID, strings.Join(named.unreadable, ", "), ErrNamedBySites)
	}
	_, err = o.statuses.Retire(ctx, &worldstatuses.RetireInput{WorldID: in.Caller.WorldID, ID: in.ID, Owner: in.Caller.PlayerID})
	switch {
	case errors.Is(err, worldstatuses.ErrNotFound):
		return nil, fmt.Errorf("status %q: %w", in.ID, ErrNotFound)
	case errors.Is(err, worldstatuses.ErrOwnedByOther):
		return nil, fmt.Errorf("status %q: %w", in.ID, ErrOwnedByOther)
	case err != nil:
		return nil, err
	}
	return &DeleteOutput{}, nil
}

// ExportInput names the entries to export; none is every entry.
type ExportInput struct {
	Caller dungeons.Caller
	IDs    []string
}

// ExportOutput is the export: a world's list as text, a root `statuses:`
// mapping each id to the status's words, the text Import reads.
type ExportOutput struct {
	Text []byte
}

// Export writes entries of the caller's world's list as text. An id not on
// the list is ErrNotFound, naming every such id.
func (o *Orchestrator) Export(ctx context.Context, in *ExportInput) (*ExportOutput, error) {
	if in == nil || in.Caller.WorldID == "" {
		return nil, errors.New("world status export: a world is required")
	}
	listed, err := o.statuses.List(ctx, &worldstatuses.ListInput{WorldID: in.Caller.WorldID})
	if err != nil {
		return nil, err
	}
	list := make(map[string]string, len(listed.Entries))
	for _, e := range listed.Entries {
		list[e.ID] = textOf(e)
	}
	ids := sortedIDs(list)
	if len(in.IDs) > 0 {
		named := make(map[string]bool, len(in.IDs))
		for _, id := range in.IDs {
			named[id] = true
		}
		// Each id once, sorted: an id named twice is exported once, so the
		// export is text Import reads.
		ids = sortedIDs(named)
	}
	var missing []string
	for _, id := range ids {
		if !idPattern.MatchString(id) {
			return nil, fmt.Errorf("status %q: %w", id, ErrInvalidID)
		}
		if _, ok := list[id]; !ok {
			missing = append(missing, fmt.Sprintf("%q", id))
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("statuses %s: %w", strings.Join(missing, ", "), ErrNotFound)
	}
	return &ExportOutput{Text: writeList(list, ids)}, nil
}

// ImportInput is list text to import into the caller's world.
type ImportInput struct {
	Caller       dungeons.Caller
	Text         []byte
	ValidateOnly bool
}

// ImportOutput reports the import, each list sorted, and the refusals (an
// answer, not an error). With a refusal nothing was written, and Added and
// Unchanged say what would otherwise have been added or left.
type ImportOutput struct {
	Added     []string
	Unchanged []string
	Errors    []dungeons.FieldError
}

// Import adds each entry of the text the world's list lacks, owned by the
// caller, each checked with status.CheckWorld against the list as it would
// read with every new entry. An id already on the list with the same words
// (compared as JSON values) is unchanged; one written otherwise is refused
// and named, never overwritten. Any refusal writes nothing.
func (o *Orchestrator) Import(ctx context.Context, in *ImportInput) (*ImportOutput, error) {
	if in == nil || in.Caller.WorldID == "" || in.Caller.PlayerID == "" {
		return nil, errors.New("world status import: a world and a player are required")
	}
	incoming, err := readList(in.Text)
	if err != nil {
		return &ImportOutput{Errors: []dungeons.FieldError{{Path: "statuses", Message: err.Error()}}}, nil
	}
	list, err := o.statuses.GetWorldStatuses(ctx, in.Caller.WorldID)
	if err != nil {
		return nil, err
	}
	out := &ImportOutput{}
	var fresh []string
	for _, id := range sortedIDs(incoming) {
		if !idPattern.MatchString(id) {
			out.Errors = append(out.Errors, dungeons.FieldError{Path: pathPrefix + id, Message: idRefusal(id)})
			continue
		}
		have, ok := list[id]
		if !ok {
			list[id] = incoming[id].Words
			fresh = append(fresh, id)
			continue
		}
		same, cmpErr := worldstatuses.SameWords(have, incoming[id].Words)
		if cmpErr != nil {
			return nil, fmt.Errorf("status %q: %w", id, cmpErr)
		}
		if !same {
			out.Errors = append(out.Errors, dungeons.FieldError{
				Path:    pathPrefix + id,
				Message: fmt.Sprintf("this world already has a status named %q, written otherwise; it is not overwritten", id),
			})
			continue
		}
		out.Unchanged = append(out.Unchanged, id)
	}
	out.Errors = append(out.Errors, checkEntries(list, fresh)...)
	out.Added = fresh
	if len(out.Errors) > 0 || in.ValidateOnly || len(fresh) == 0 {
		return out, nil
	}
	add := make([]worldstatuses.Entry, 0, len(fresh))
	for _, id := range fresh {
		add = append(add, incoming[id])
	}
	stored, err := o.statuses.Import(ctx, &worldstatuses.ImportInput{WorldID: in.Caller.WorldID, Owner: in.Caller.PlayerID, Entries: add})
	if err != nil {
		return nil, err
	}
	// The store's answer, decided inside its transaction, is what happened:
	// an entry another write landed with the same words between the read
	// above and the write is unchanged, not added (and not the caller's).
	out.Added = stored.Added
	out.Unchanged = append(out.Unchanged, stored.Unchanged...)
	sort.Strings(out.Unchanged)
	return out, nil
}

// checkEntries is status.CheckWorld for each id against list, as field
// errors at the entry's path.
func checkEntries(list map[string]json.RawMessage, ids []string) []dungeons.FieldError {
	var out []dungeons.FieldError
	for _, id := range ids {
		for _, problem := range tkstatus.CheckWorld(list, id) {
			out = append(out, dungeons.FieldError{Path: pathPrefix + id, Message: problem.Error()})
		}
	}
	return out
}

// nameOf is the status's display name as the toolkit compiles it; empty
// when the words do not compile.
func nameOf(id string, words json.RawMessage) string {
	compiled, err := tkstatus.CompileStatus(&tkstatus.CompileInput{ID: id, Status: words})
	if err != nil {
		return ""
	}
	return compiled.Name
}

type namedByInput struct {
	caller dungeons.Caller
}

type namedByOutput struct {
	// byID is each status id to the sorted keys of the sites naming it.
	byID map[string][]string
	// unreadable are the keys of sites that could not be read, sorted.
	unreadable []string
}

// namedBy reads which sites the caller's world plays (its store, then the
// shipped references it does not shadow) name which statuses, from each
// site's compile: a shipped site's from boot, a world's site compiled from
// its stored text on each call (its cost grows with the world's sites).
func (o *Orchestrator) namedBy(ctx context.Context, in *namedByInput) (*namedByOutput, error) {
	summaries, err := o.sites.List(ctx, in.caller)
	if err != nil {
		return nil, err
	}
	out := &namedByOutput{byID: map[string][]string{}}
	for _, sum := range summaries {
		if sum.Source == dungeons.SourceShipped {
			// A shipped site was compiled once at boot; its entry is read,
			// never compiled again.
			entry, getErr := o.sites.Get(ctx, in.caller, sum.Key)
			if getErr != nil || entry.Dungeon == nil || entry.Dungeon.Spec == nil {
				out.unreadable = append(out.unreadable, sum.Key)
				continue
			}
			for _, n := range entry.Dungeon.Spec.Statuses {
				out.byID[n.ID] = append(out.byID[n.ID], sum.Key)
			}
			continue
		}
		// A world's site is compiled from its stored text with no world
		// check, so one naming a status the list no longer has still says so.
		src, srcErr := o.sites.Source(ctx, &dungeons.SourceInput{Caller: in.caller, Key: sum.Key})
		if srcErr != nil {
			out.unreadable = append(out.unreadable, sum.Key)
			continue
		}
		spec, loadErr := sessionworld.Load(src.YAML)
		if loadErr != nil {
			out.unreadable = append(out.unreadable, sum.Key)
			continue
		}
		for _, n := range spec.Statuses {
			out.byID[n.ID] = append(out.byID[n.ID], sum.Key)
		}
	}
	for id := range out.byID {
		sort.Strings(out.byID[id])
	}
	sort.Strings(out.unreadable)
	return out, nil
}

// wordsOf is one status's words from YAML text, as JSON (the form the
// toolkit reads).
func wordsOf(text []byte) (json.RawMessage, error) {
	var words any
	if err := yaml.Unmarshal(text, &words); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBadText, err)
	}
	if _, ok := words.(map[string]any); !ok {
		return nil, fmt.Errorf("%w: a status's words are a mapping", ErrBadText)
	}
	return json.Marshal(words)
}

// textOf is an entry's words as YAML text: the author's text as kept, or,
// for an entry kept before the text was (only JSON), the JSON written as
// YAML.
func textOf(e worldstatuses.Entry) string {
	if e.Text != "" {
		return e.Text
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(e.Words, &doc); err != nil || len(doc.Content) == 0 {
		return string(e.Words)
	}
	blockStyle(doc.Content[0])
	b, err := yaml.Marshal(doc.Content[0])
	if err != nil {
		return string(e.Words)
	}
	return string(b)
}

// idRefusal is an imported id's refusal, in words an author who wrote the
// rulebook's own snake_case reads the rule from.
func idRefusal(id string) string {
	hint := strings.NewReplacer("_", "-", " ", "-").Replace(strings.ToLower(id))
	msg := fmt.Sprintf("status id %q: %s", id, ErrInvalidID.Error())
	if idPattern.MatchString(hint) {
		msg += fmt.Sprintf(", such as %q", hint)
	}
	return msg
}

// readList reads list text, a root `statuses:` mapping and nothing else,
// into id to entry: each entry's words as JSON, and as the author wrote them
// (Text): the comment block above its id, then the lines under its id,
// dedented. Text that does not read back on its own as the same words (a
// flow mapping across lines, an anchor or tag on the id's line, a merge of
// another entry's anchor, a flow list of entries) is replaced by the words
// written as YAML, so every stored entry exports as text Import reads.
func readList(text []byte) (map[string]worldstatuses.Entry, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(text, &doc); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBadText, err)
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode ||
		len(doc.Content[0].Content) != 2 || doc.Content[0].Content[0].Value != "statuses" {
		return nil, fmt.Errorf("%w: write a root `statuses:` and nothing else", ErrBadText)
	}
	statuses := doc.Content[0].Content[1]
	if statuses.Tag == "!!null" {
		return map[string]worldstatuses.Entry{}, nil
	}
	if statuses.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%w: `statuses:` maps each id to its words", ErrBadText)
	}
	lines := strings.Split(string(text), "\n")
	out := make(map[string]worldstatuses.Entry, len(statuses.Content)/2)
	for i := 0; i < len(statuses.Content); i += 2 {
		key, value := statuses.Content[i], statuses.Content[i+1]
		id := key.Value
		if value.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%w: status %q: its words are a mapping", ErrBadText, id)
		}
		if _, dup := out[id]; dup {
			return nil, fmt.Errorf("%w: status %q is written twice", ErrBadText, id)
		}
		var words any
		if err := value.Decode(&words); err != nil {
			return nil, fmt.Errorf("%w: status %q: %w", ErrBadText, id, err)
		}
		b, err := json.Marshal(words)
		if err != nil {
			return nil, fmt.Errorf("%w: status %q: %w", ErrBadText, id, err)
		}
		end := len(lines)
		if i+2 < len(statuses.Content) {
			end = statuses.Content[i+2].Line - 1
		}
		entryText := cut(&cutInput{lines: lines, key: key, value: value, end: end})
		if !standsAlone(id, entryText, b) {
			entryText = textOf(worldstatuses.Entry{Words: b})
		}
		out[id] = worldstatuses.Entry{ID: id, Text: entryText, Words: b}
	}
	return out, nil
}

// standsAlone reports whether text, written under id as an export writes
// it, reads back as the same words: the entry's text is a status on its own,
// and an export of it is text Import reads.
func standsAlone(id, text string, words json.RawMessage) bool {
	var back struct {
		Statuses map[string]any `yaml:"statuses"`
	}
	if err := yaml.Unmarshal(writeList(map[string]string{id: text}, []string{id}), &back); err != nil {
		return false
	}
	alone, ok := back.Statuses[id]
	if !ok || len(back.Statuses) != 1 {
		return false
	}
	b, err := json.Marshal(alone)
	if err != nil {
		return false
	}
	same, err := worldstatuses.SameWords(b, words)
	return err == nil && same
}

type cutInput struct {
	lines      []string
	key, value *yaml.Node
	// end is the 0-based index one past the entry's last line: the next
	// key's line, or the end of the text.
	end int
}

// cut is the text of one entry as its author wrote it: the comment block
// above its key (the comments and blank lines between the previous entry
// and this key, at or left of the key's indent, dedented to the key; above
// the first key the block stops at `statuses:`, so a file's header is no
// entry's), then
// its words: on the key's own line (a flow mapping) the rest of that line,
// otherwise the lines after the key up to end, less the block above the
// next key (which is the next entry's), dedented.
func cut(in *cutInput) string {
	keyIndent := in.key.Column - 1
	var b strings.Builder
	for _, line := range commentsAbove(in.lines, in.key.Line-1, keyIndent) {
		b.WriteString(trimIndent(line, keyIndent))
		b.WriteString("\n")
	}
	if in.value.Line == in.key.Line {
		b.WriteString(strings.TrimSpace(in.lines[in.value.Line-1][in.value.Column-1:]))
		b.WriteString("\n")
		return b.String()
	}
	start := in.key.Line // 0-based index of the line after the key
	end := in.end
	end -= len(commentsAbove(in.lines[:end], end, keyIndent))
	for end > start && strings.TrimSpace(in.lines[end-1]) == "" {
		end--
	}
	body := in.lines[start:end]
	least := -1
	for _, line := range body {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if n := indentOf(line); least < 0 || n < least {
			least = n
		}
	}
	for _, line := range body {
		b.WriteString(strings.TrimRight(trimIndent(line, least), " \t"))
		b.WriteString("\n")
	}
	return b.String()
}

// commentsAbove is the comment block just above lines[at] (at is a 0-based
// index): the run of comment lines at or left of indent, and the blank lines
// among them, with blank lines at either end left out.
func commentsAbove(lines []string, at, indent int) []string {
	from := at
	for from > 0 {
		line := lines[from-1]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || (strings.HasPrefix(trimmed, "#") && indentOf(line) <= indent) {
			from--
			continue
		}
		break
	}
	block := lines[from:at]
	for len(block) > 0 && strings.TrimSpace(block[0]) == "" {
		block = block[1:]
	}
	for len(block) > 0 && strings.TrimSpace(block[len(block)-1]) == "" {
		block = block[:len(block)-1]
	}
	return block
}

// trimIndent drops up to n leading spaces.
func trimIndent(line string, n int) string {
	if n <= 0 {
		return line
	}
	if lead := indentOf(line); lead < n {
		n = lead
	}
	return line[n:]
}

// indentOf counts a line's leading spaces.
func indentOf(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}

// writeList writes ids of list (id to words as YAML text) as list text: a
// root `statuses:`, each id under it with its text's leading comment block
// above the id and the rest beneath it, indented, as readList cuts it.
func writeList(list map[string]string, ids []string) []byte {
	if len(ids) == 0 {
		return []byte("statuses: {}\n")
	}
	var b strings.Builder
	b.WriteString("statuses:\n")
	for _, id := range ids {
		lines := strings.Split(strings.TrimRight(list[id], "\n"), "\n")
		lead := 0
		for lead < len(lines) && (strings.HasPrefix(strings.TrimSpace(lines[lead]), "#") || strings.TrimSpace(lines[lead]) == "") {
			lead++
		}
		writeIndented(&b, lines[:lead], "  ")
		b.WriteString("  " + id + ":\n")
		writeIndented(&b, lines[lead:], "    ")
	}
	return []byte(b.String())
}

// writeIndented writes each line under prefix; a blank line stays blank.
func writeIndented(b *strings.Builder, lines []string, prefix string) {
	for _, line := range lines {
		if line == "" {
			b.WriteString("\n")
			continue
		}
		b.WriteString(prefix + line + "\n")
	}
}

// blockStyle clears the flow and quoting style JSON gave a node and its
// children, so the text reads as an author writes it.
func blockStyle(n *yaml.Node) {
	n.Style = 0
	for _, c := range n.Content {
		blockStyle(c)
	}
}

func sortedIDs[V any](list map[string]V) []string {
	ids := make([]string, 0, len(list))
	for id := range list {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
