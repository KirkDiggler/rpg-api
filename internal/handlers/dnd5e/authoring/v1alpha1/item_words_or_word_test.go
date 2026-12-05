package authoringv1alpha1_test

// TestAWordSaysItsPartner (rpg-project#1548): in a `lets entry` the words
// `use` and `give` are written one in place of the other, and each carries
// the other's name as `or_word`; a word with no partner (`name`, in the
// place `item`) carries it empty. Every word is read from the response, by
// the same lookup, never from the engine's table.
func (s *ItemWordsSuite) TestAWordSaysItsPartner() {
	words := s.words().GetWords()

	s.Equal("give", s.find(words, "lets entry", "use").GetOrWord(), "use is written in place of give")
	s.Equal("use", s.find(words, "lets entry", "give").GetOrWord(), "give is written in place of use")

	// The same reader, `find`: the word `name` of the place `item` is found
	// (so the lookup returns something) and carries no partner.
	name := s.find(words, "item", "name")
	s.Equal("name", name.GetWord(), "the lookup returned the word name")
	s.Empty(name.GetOrWord(), "a word with no partner carries or_word empty")
}
