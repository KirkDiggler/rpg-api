package notedwords_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/KirkDiggler/rpg-api/internal/notedwords"
)

// oldWords is a few lines written in the words retired in rpg-project#1005,
// the smallest file that has each kind of change in it. It is not a castle.
const oldWords = "testdata/old-words.yaml"

// shippedCastle is the castle as this repository ships it now.
var shippedCastle = filepath.Join("..", "..", "content", "the-mad-king.yaml")

// convertBase is what the suites share: the fixtures, read once, and the
// helpers.
type convertBase struct {
	suite.Suite

	oldWords []byte
	shipped  []byte
}

// ConvertSuite holds the converter's own tests.
type ConvertSuite struct{ convertBase }

func TestConvertSuite(t *testing.T) {
	suite.Run(t, new(ConvertSuite))
}

// shared is what no test mutates, read once for the package. Every test is
// handed a copy of it, so a test that changed what it was given could not
// change what another reads.
var shared struct {
	once     sync.Once
	oldWords []byte
	shipped  []byte
}

func (s *convertBase) SetupTest() {
	shared.once.Do(func() {
		var err error
		shared.oldWords, err = os.ReadFile(oldWords)
		s.Require().NoError(err)
		shared.shipped, err = os.ReadFile(shippedCastle) //nolint:gosec // the repository's own content
		s.Require().NoError(err)
	})
	s.Require().NotNil(shared.oldWords, "the shared fixtures failed to load")
	s.oldWords = bytes.Clone(shared.oldWords)
	s.shipped = bytes.Clone(shared.shipped)
}

func (s *convertBase) convert(raw []byte) *notedwords.ConvertOutput {
	s.T().Helper()
	out, err := notedwords.Convert(&notedwords.ConvertInput{Source: raw})
	s.Require().NoError(err)
	return out
}

// TestTheNewCastleIsANoOp: the castle this repository ships converts to
// itself, and a converted file converts to itself, so running twice is safe.
func (s *ConvertSuite) TestTheNewCastleIsANoOp() {
	out := s.convert(s.shipped)
	s.Empty(out.Changes)
	s.Empty(out.Ambiguous)
	s.Equal(s.shipped, out.Out)

	once := s.convert(s.oldWords)
	s.NotEmpty(once.Changes, "the old-words file has words to convert")
	twice := s.convert(once.Out)
	s.Empty(twice.Changes, "a second run over a converted file is a no-op")
}

// TestDialogueIsNeverTouched: the old words inside a line's say are text,
// not keys, and stay as written; the requirement beside them converts.
func (s *ConvertSuite) TestDialogueIsNeverTouched() {
	const src = `room:
  monsterBindings:
    guard:
      options:
        - id: hi
          say: "recognized: you are. recognize: me. holds: purse"
          requires: { recognized: admitted }
          success:
            - say: 'I recognized you, recognize: this'
              recognize: { topic: admitted, holder: spoken_to, about: speaker }
`
	out := s.convert([]byte(src))
	want := strings.NewReplacer(
		"requires: { recognized: admitted }", "requires: { noted: admitted }",
		"recognize: { topic: admitted, holder: spoken_to, about: speaker }",
		"give: { topic: admitted, to: spoken_to, about: speaker }",
	).Replace(src)
	s.Equal(want, string(out.Out))
	s.Len(out.Changes, 3)
}

// TestAHoldsIsNeverGuessed: `holds: <id>` becomes carries only for a prop;
// an id that is both a prop and a topic, or neither, is left and reported.
// A list of records under holds is never touched.
func (s *ConvertSuite) TestAHoldsIsNeverGuessed() {
	const src = `room:
  objects:
    - id: table
      kind: prop
    - id: purse
      kind: prop
  monsterBindings:
    guard:
      holds: [captains-orders]
      options:
        - id: hi
          say: Hi.
          success: [{ say: Fine., recognize: { topic: table, holder: spoken_to } }]
        - id: again
          say: Again.
          requires: { holds: table }
        - id: pay
          say: Pay.
          requires: { holds: purse }
        - id: what
          say: What?
          requires: { holds: nothing-here }
`
	out := s.convert([]byte(src))
	s.Require().Len(out.Ambiguous, 2)
	s.Equal(16, out.Ambiguous[0].Line)
	s.Contains(out.Ambiguous[0].Reason, `"table" is both a prop and a topic`)
	s.Equal(22, out.Ambiguous[1].Line)
	s.Contains(out.Ambiguous[1].Reason, `"nothing-here" is neither a prop nor a topic`)
	got := string(out.Out)
	s.Contains(got, "requires: { holds: table }", "left as written")
	s.Contains(got, "requires: { holds: nothing-here }", "left as written")
	s.Contains(got, "requires: { carries: purse }")
	s.Contains(got, "holds: [captains-orders]", "records are not carrying")
	s.Contains(got, "give: { topic: table, to: spoken_to }")
}

// TestAStatesPostAndAQuotedGuard: a state's holds with a door is a post;
// a guard fact quoted in a flow mapping converts inside its quotes; the beat
// named topic is unchanged.
func (s *ConvertSuite) TestAStatesPostAndAQuotedGuard() {
	const src = `room:
  monsterBindings:
    goblin-1:
      states:
        initial: posted
        posted:
          holds: { door: front-door, against: entering }
behaviorDefinitions:
  patrol:
    body:
      - {on: time, when: {fact: {name: "topic:welcome", op: eq, value: true}}, do: [{pick: move}]}
      - {on: topic, do: [{pick: move}]}
`
	out := s.convert([]byte(src))
	s.Contains(string(out.Out), "post: { door: front-door, against: entering }")
	s.Contains(string(out.Out), `name: "noted.anyone:welcome"`)
	s.Contains(string(out.Out), "{on: topic, do:", "the beat named topic is unchanged")
	s.Len(out.Changes, 2)
}

// TestTheWithdrawnWordsConvertToo: a file written in the words that lived in
// encounter v0.221.0 and v0.222.0 converts to the final ones.
func (s *ConvertSuite) TestTheWithdrawnWordsConvertToo() {
	const src = `room:
  monsterBindings:
    guard:
      options:
        - id: hi
          say: Hi.
          success: [{ say: Fine., give: { holding: admitted, to: spoken_to } }]
        - id: again
          say: Again.
          requires: { holds: admitted }
behaviorDefinitions:
  captain:
    body:
      - {on: time, when: {fact: {name: holds.anyone:admitted, op: eq, value: true}}, do: [{pick: move}]}
      - {on: time, when: {fact: {name: holds:admitted, op: eq, value: true}}, do: [{pick: move}]}
`
	out := s.convert([]byte(src))
	got := string(out.Out)
	s.Contains(got, "give: { topic: admitted, to: spoken_to }")
	s.Contains(got, "requires: { noted: admitted }")
	s.Contains(got, "name: noted.anyone:admitted")
	s.Contains(got, "name: noted:admitted")
	s.Empty(out.Ambiguous)
	s.Len(out.Changes, 4)
	s.Empty(s.convert(out.Out).Changes, "and converts nothing the second time")
}
