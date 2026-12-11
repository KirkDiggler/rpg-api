package authoringv1alpha1_test

import (
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/status"

	authoringpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/authoring/v1alpha1"
)

// TestTheHeldBackWordsAreNotListed (rules v0.298.0, the gate): GetStatusWords does
// not list a word the rules hold back from sites, nor a held-back value of a word.
func (s *StatusWordsSuite) TestTheHeldBackWordsAreNotListed() {
	resp, err := s.handler.GetStatusWords(worldCtx("alice"), &authoringpb.GetStatusWordsRequest{})
	s.Require().NoError(err)
	words := map[string]bool{}
	values := map[string]bool{}
	for _, w := range resp.GetWords() {
		words[w.GetPlace()+"/"+w.GetWord()] = true
		for _, v := range w.GetValues() {
			values[w.GetPlace()+"/"+w.GetWord()+"="+v.GetWord()] = true
		}
	}
	s.True(words[string(status.PlaceMaintenance)+"/ends_on"], "positive first: a released word is listed")
	held := status.HeldBackWords()
	s.Require().NotEmpty(held, "positive first: the rules hold something back")
	for _, h := range held {
		key := string(h.Place) + "/" + h.Word
		if h.Value == "" {
			s.False(words[key], "%s is held back and not listed", key)
		} else {
			s.False(values[key+"="+h.Value], "%s=%s is held back and not listed", key, h.Value)
		}
	}
}

// TestAHeldBackWordIsRefusedWithTheGatesReason: a status written with a word the
// rules hold back from sites is refused at the server with the gate's own reason,
// at its own path; the same status with a released word is said.
func (s *StatusWordsSuite) TestAHeldBackWordIsRefusedWithTheGatesReason() {
	released := `{"name":"Held","changes":[{"disadvantage":"saves"}],"maintenance":[{"ends_on":"rest"}],"again":"ignored"}`
	ok, err := s.handler.SayStatus(worldCtx("alice"), &authoringpb.SayStatusRequest{Id: "held", StatusJson: released})
	s.Require().NoError(err)
	s.Require().Empty(ok.GetErrors(), "positive first: a released word is said")
	s.NotEmpty(ok.GetSentence())

	// turns_halve_when_given is an example held-back word; it moves to another held-back word when it is released.
	held := `{"name":"Held","changes":[{"disadvantage":"saves"}],"maintenance":[{"turns_halve_when_given":"other"}],"again":"ignored"}`
	resp, err := s.handler.SayStatus(worldCtx("alice"), &authoringpb.SayStatusRequest{Id: "held", StatusJson: held})
	s.Require().NoError(err)
	s.Empty(resp.GetSentence())
	s.Require().Len(resp.GetErrors(), 1)
	s.Equal(`maintenance[0].turns_halve_when_given: "turns_halve_when_given" is built in the rules and not yet released to sites`, resp.GetErrors()[0].GetPath()+": "+resp.GetErrors()[0].GetMessage())
}
