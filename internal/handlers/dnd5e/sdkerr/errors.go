// Package sdkerr is the one place a rulebooks/dnd5e/session sentinel becomes a
// gRPC status code.
//
// Design rule 7 asks for ONE tested translation table for the SDK's error
// vocabulary. It sits in its own package rather than inside a handler because
// it has more than one caller: the session handler and the character handler's
// advancement verbs both speak to the same SDK, and two copies of this table
// would be two opinions about what one sentinel means.
package sdkerr

import (
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	tkstatus "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/status"

	sessionorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/session"
)

// StatusError is THE ONE error-translation table design rule 7 requires:
// every exported sentinel in rulebooks/dnd5e/session/errors.go maps to a
// gRPC code here, and nowhere else. See errors_test.go for the
// sentinel-by-sentinel proof and the count that pins this table to the SDK's
// actual vocabulary.
//
// IT LIVES IN ITS OWN PACKAGE because it has more than one caller. It was
// born inside the session handler, whose own doc said "and nowhere else in
// THIS SERVICE" -- true while that handler was the only thing speaking to
// the SDK. The character handler's advancement verbs made it a second
// caller (design R6.1), and the choice then was to copy the table or to move
// it. A copy is two tables free to disagree about what one sentinel means,
// which is the exact failure the original doc existed to prevent, so it
// moved and both callers share it. Its test moved with it.
//
// sdk.ErrNotFound is deliberately handled by the default case rather than
// its own: it is the SDK's REPOSITORY-facing contract sentinel (what a
// SessionRepository/EncounterRepository/CharacterRepository implementation
// returns for a missing id), and the Manager translates it into a
// caller-facing sentinel (ErrNoSession, ErrNoEncounter, ErrNoCharacter, ...)
// before any verb returns (session.ErrNotFound's own doc: "translated from a
// repository's ErrNotFound so hosts match on one vocabulary rather than
// two"). It should never reach a handler; if it somehow does, reporting it
// as Internal is correct -- it signals a storage-layer bug, not a caller
// mistake -- and matches the same-bucket sentinels below rather than
// requiring a distinct case that implies it is expected here.
func StatusError(err error) error {
	return StatusErrorFor(err, "")
}

// StatusErrorFor is [StatusError] for a verb a member makes: viewer is the
// member acting, so a refusal the session words for whoever is shown it
// is worded for them -- in the second person when it is their own character
// it names. An empty viewer is the third-person form.
func StatusErrorFor(err error, viewer string) error {
	if err == nil {
		return nil
	}

	// HELD BY AN EFFECT (rpg-project#990): a member a status holds trying to
	// move by their own will. The session's sentence names what holds them
	// ("You are Held; you cannot move.") and is the whole message, with no
	// verb prefix. The bare sentinel has its case below.
	var stuck *sdk.CannotMoveError
	if errors.As(err, &stuck) {
		return status.Error(codes.FailedPrecondition, stuck.Error())
	}

	// A status can also stop a member from acting or speaking, or stop the
	// creature they addressed from answering (rpg-project#1766). The session
	// supplies the whole sentence, including who is held.
	var cannotAct *sdk.CannotActError
	if errors.As(err, &cannotAct) {
		return status.Error(codes.FailedPrecondition, cannotAct.Error())
	}
	var cannotSpeak *sdk.CannotSpeakError
	if errors.As(err, &cannotSpeak) {
		return status.Error(codes.FailedPrecondition, cannotSpeak.Error())
	}
	var cannotAnswer *sdk.CannotAnswerError
	if errors.As(err, &cannotAnswer) {
		return status.Error(codes.FailedPrecondition, cannotAnswer.Error())
	}

	// SAVED BY AN OLDER VERSION (rpg-project#1036): a stored game the engine
	// refuses because an older version wrote it. Its sentence tells the
	// player what happened and what to do, and is the whole message. The type
	// also matches ErrInvalidWorld, so it is asked before that case below or
	// the player would be told their request was malformed.
	var old *sdk.SavedByOlderVersionError
	if errors.As(err, &old) {
		return status.Error(codes.FailedPrecondition, old.Error())
	}

	// SOMETHING DONE TO A THING, REFUSED (rpg-project#959): the session words
	// the refusal for the player (ThingRefusal.Sentence) and keeps the
	// sentinel it stands for. The sentence is the whole message, with no verb
	// prefix; the CODE is the one that sentinel already maps to -- a stale
	// offer ABORTED, an unknown thing NOT_FOUND, out of reach, not offered
	// or reserved their own -- so a client branches on the code as it does
	// for every other verb and shows the sentence as written.
	var thing *sdk.ThingRefusal
	if errors.As(err, &thing) {
		return status.Error(status.Code(StatusErrorFor(thing.Err, viewer)), thing.Sentence)
	}

	// A held door's refusal (rpg-project#852, R7) is a sentence for the
	// player: the session wraps it with its verb ("opendoor: ..."), and the
	// client shows the message as written, so the detail's own reason is the
	// whole message. The bare sentinel still has its case below.
	var held *sdk.DoorHeldError
	if errors.As(err, &held) {
		return status.Error(codes.FailedPrecondition, held.Error())
	}

	switch {
	// ErrSavedByOlderVersion (rpg-project#1036) without its detail: the
	// session's sentence for a game it can no longer load. Asked ahead of the
	// ErrInvalidWorld case below, as the detail type above is.
	case errors.Is(err, sdk.ErrSavedByOlderVersion):
		return status.Error(codes.FailedPrecondition, (&sdk.SavedByOlderVersionError{}).Error())

	// FAILED_PRECONDITION, AHEAD OF EVERY OTHER CASE (rpg-project#879 S5): a
	// stored world names a compiled site that neither this process's site
	// provider nor the stored site pieces hold. The SDK wraps it beside
	// ErrInvalidWorld so a host matching on that still catches it, which is
	// why it is checked before the INVALID_ARGUMENT bucket below: the caller's
	// request is well formed and names a session that exists, so it is not
	// INVALID_ARGUMENT and not NOT_FOUND (a client told "no such session"
	// would drop a seat that is still real). It is this server's stored state
	// refusing the verb until the piece is restored, which is the
	// FAILED_PRECONDITION contract: do not retry as is.
	case errors.Is(err, sdk.ErrUnknownSite):
		return status.Error(codes.FailedPrecondition, err.Error())

	// FAILED_PRECONDITION for the same reason (rpg-project#897 legs c and
	// b): a checkpoint saved under an earlier store shape, found only under
	// its old key. It is this server's own sentinel, not the SDK's: the Redis
	// repository refuses it by name rather than load a store shape nothing
	// writes any more, and the session must be relaunched.
	case errors.Is(err, sessionorch.ErrCheckpointBeforePieces):
		return status.Error(codes.FailedPrecondition, err.Error())

	// FAILED_PRECONDITION, and ahead of the INTERNAL bucket its
	// sdk.ErrBadRepository wrap would land in (rpg-project#897 leg b): a
	// stored checkpoint whose keys disagree (a piece missing or undecodable,
	// a record short of its floor). Like the two above, the request is well
	// formed and the session exists; the stored state refuses every verb
	// until the session is relaunched, so a retry as is cannot help. The
	// message names the piece.
	case errors.Is(err, sessionorch.ErrCheckpointMismatch):
		return status.Error(codes.FailedPrecondition, err.Error())

	// A world status whose entry is on the world's list and does not compile
	// (tkstatus.ErrBroken): the verb that gives it fails in the compiler's
	// own words. It is not the caller's input (that is ErrNotOnWorldList,
	// INVALID_ARGUMENT, below): the world's list is not in a state to give
	// it, and a retry as is cannot help.
	case errors.Is(err, tkstatus.ErrBroken):
		return status.Error(codes.FailedPrecondition, err.Error())

	// NOT_FOUND -- the caller named something that does not exist.
	case errors.Is(err, sdk.ErrNoSession),
		errors.Is(err, sdk.ErrNoEncounter),
		errors.Is(err, sdk.ErrNoCharacter),
		errors.Is(err, sdk.ErrNoMember),
		// ErrNoSeat: the character holds no live seat (rpg-project#548).
		errors.Is(err, sdk.ErrNoSeat),
		errors.Is(err, sdk.ErrNoEnding),
		errors.Is(err, sdk.ErrUnknownContent),
		errors.Is(err, sdk.ErrNoLoader),
		errors.Is(err, sdk.ErrNoSheet),
		// ErrNoConnection rejoined the caller-facing set with the door verbs
		// (rpg-project#268): GetDoors/OpenDoor/Unlock name a door, so a door
		// the dungeon does not have is a caller's NotFound again -- see the
		// INTERNAL bucket's note for the years it spent there.
		errors.Is(err, sdk.ErrNoConnection),
		// ErrNoProp (rpg-project#368, Hold) is ErrNoConnection's shape one
		// placement kind over -- a caller naming a thing the dungeon does
		// not have -- and it is ALSO the probe-law collapse sentinel, which
		// is what makes NOT_FOUND the right answer rather than an accident:
		// for a prop standing in space the member cannot see, the
		// composition returns THIS sentinel for every refusal it could have
		// made (no such prop, not holdable, already held, out of range), so
		// all four arrive here as one sentinel and leave as one code
		// carrying one sentence. A guessed id cannot map a room nobody has
		// found, because the answer is byte-identical to the one a
		// nonexistent id gets.
		//
		// The other three sentinels below it in FAILED_PRECONDITION are
		// reachable only for a prop the member CAN see, where refusing by
		// name costs nothing: there is no secret in a pillar.
		errors.Is(err, sdk.ErrNoProp),
		// ErrNoTable (rpg-project#1458) -- a move or a read names a game
		// table the run does not have; an empty id is the same answer. The
		// caller named something that is not there, as ErrNoProp and
		// ErrNoConnection are: a table is no secret, so there is nothing to
		// collapse.
		errors.Is(err, sdk.ErrNoTable):
		return status.Error(codes.NotFound, err.Error())

	// INVALID_ARGUMENT -- the request itself is malformed: bad shape, bad
	// geometry, an omitted opaque selector, or a required field left empty.
	//
	// ErrNoCrossing was here until session/v0.18.0 DELETED it. On one canvas
	// the composition no longer distinguishes a walled crossing from a missing
	// cell, so nothing could still produce it. A walk stopped by a wall now
	// arrives as ErrBadPosition, which is in this same bucket -- so the code a
	// client sees does not change, only the sentence. The locked-door half of
	// that collapse is repaired: a walk into a locked or shut door arrives on
	// its own sentinel now (rpg-toolkit#1135) and lands in
	// FAILED_PRECONDITION below, so the tomb's most player-visible beat no
	// longer reads as a client bug.
	case errors.Is(err, sdk.ErrNilInput),
		errors.Is(err, sdk.ErrEmptyPath),
		errors.Is(err, sdk.ErrBrokenPath),
		errors.Is(err, sdk.ErrBadPosition),
		errors.Is(err, sdk.ErrNoRef),
		errors.Is(err, sdk.ErrBadRef),
		errors.Is(err, sdk.ErrNoMemberID),
		errors.Is(err, sdk.ErrNoSessionID),
		errors.Is(err, sdk.ErrNoEncounterID),
		errors.Is(err, sdk.ErrInvalidWorld),
		// ErrShadowedRef (rpg-project#555 R2) is ErrInvalidWorld's family: a
		// dungeon whose authored template takes a rulebook monster's id, so
		// one ref names two stat blocks. Authoring refuses it first as a
		// field error; launch refuses it again for a compiled dungeon that
		// reached it another way, and the remedy is the author's.
		errors.Is(err, sdk.ErrShadowedRef),
		// ErrNotOnWorldList is the same family: a site naming a status on
		// neither the rulebook nor the world's list. A site writes no status
		// words (rpg-project#1932), so the remedy is the author's: name a
		// status the world has.
		errors.Is(err, sdk.ErrNotOnWorldList),
		errors.Is(err, sdk.ErrNoCause),
		errors.Is(err, sdk.ErrNoDeclarationID),
		// ErrBadActivation joins at session/v0.34.0 (rpg-project#300), and it
		// is here rather than in Internal because a CALLER can produce it: an
		// activation naming a target for an ability that takes none. The SDK
		// refuses that rather than ignoring it, precisely so a client that
		// believes it aimed Dodge at somebody is told, and a value quietly
		// dropped never becomes a disagreement nobody finds.
		errors.Is(err, sdk.ErrBadActivation),
		// ErrInvalidUnpackRequest (Unpack, rpg-toolkit#1544) is an empty
		// ItemID or a nonpositive Quantity -- the wire's own UnpackRequest
		// doc states this bucket explicitly, INVALID_ARGUMENT, DIFFERENT
		// from Trade's analogous ErrInvalidTradeOffer (FAILED_PRECONDITION
		// below): a caller defect in the request's own shape, the same
		// family ErrNoMemberID/ErrBadPosition above already sit in, not a
		// well-formed call the world refuses.
		errors.Is(err, sdk.ErrInvalidUnpackRequest),
		// ErrBadCast (rpg-project#405) is ErrBadActivation's shape one verb
		// over, and it belongs in the same bucket for the same reason: a
		// CALLER produces it, by naming a target for a self-cast or omitting
		// one for a cast that lands on somebody. The SDK refuses both rather
		// than ignoring the extra value, precisely so a client that believes
		// it aimed True Strike at a skeleton is told.
		//
		// A target that merely drifted out of range is NOT this: the offer
		// that named it went stale, so it arrives as ErrStaleDeclaration,
		// ABORTED below (rpg-project#925). The split is what lets a client tell a
		// request it built wrong from a world that moved.
		errors.Is(err, sdk.ErrBadCast),
		// A malformed level-up submission: a choice id the level never
		// asked for, a count that does not match, an option that is not on
		// the list. The request itself is wrong, which is what separates it
		// from ErrCannotAdvance above -- rebuilding this request can succeed
		// where waiting cannot.
		errors.Is(err, sdk.ErrBadLevelRequest),
		// ErrBadReach (rpg-project#539) -- a negative range forwarded on
		// Interact, Hold, Loot or a believed aim. The request itself carries
		// a reach no world could honor, so rebuilding it is the remedy; that
		// is what separates it from ErrOutOfRange in FAILED_PRECONDITION
		// below, where a well-formed reach simply does not get there.
		errors.Is(err, sdk.ErrBadReach),
		// ErrBadEquip, ErrBadRest, ErrDuplicateMember (rpg-project#542) --
		// the request names a change the sheet cannot make (an item not
		// carried, a slot it cannot occupy), more hit dice than remain, or
		// one member twice. Rebuilding the request is the remedy.
		errors.Is(err, sdk.ErrBadEquip),
		errors.Is(err, sdk.ErrBadRest),
		errors.Is(err, sdk.ErrDuplicateMember),
		// ErrBadRecordID (rpg-project#628) -- a record read's after_id that
		// is not a record id. Refused rather than read as "caught up".
		errors.Is(err, sdk.ErrBadRecordID),
		// ErrBadTableMove (rpg-project#1458) -- a move at a game table the
		// request built wrong: a pick that is not a die of the roll, fewer
		// kept than the game asks, a kind that is not one of the seven,
		// picks on a move that takes none. Rebuilding the request is the
		// remedy, as for ErrBadCast and ErrBadEquip.
		errors.Is(err, sdk.ErrBadTableMove):
		return status.Error(codes.InvalidArgument, err.Error())

	// FAILED_PRECONDITION -- the request is well-formed but the world's
	// current state refuses it (wrong clock, wrong actor, wrong equipment).
	//
	// Three arrive with session v0.15.0-v0.17.0 and all three are this bucket
	// by the SDK's own description of them:
	//
	//   ErrDowned -- "the world is fine, the member is there, and this
	//   particular member cannot do this particular thing." Explicitly NOT
	//   no-such-member: a downed member stays on the map, in the roster, and
	//   readable. NotFound would be a lie about where they are.
	//
	//   ErrLocked -- a locked door refusing. World state, not a malformed
	//   request, and reachable two ways now: OpenDoor's own refusal, and a
	//   walk into one (rpg-toolkit#1135 landed with the door verbs,
	//   rpg-project#268). The message names the DC -- the refusal is the
	//   fiction beat.
	//
	//   ErrDoorShut -- the other half of the #1135 split: a walk into a door
	//   that is merely closed. The remedy is OpenDoor, not new coordinates.
	//
	//   ErrCannotAfford -- a second swing in a turn that bought one. The SDK
	//   is emphatic that this is A FACT ABOUT THE GAME rather than about the
	//   code, split from ErrBadCost precisely so a player who has run out of
	//   actions hears a different sentence from the one a developer needs. Its
	//   message names the currency that ran out; a host may show it or match
	//   the sentinel and say it in its own words.
	//
	//   Two more join with the combat-turn contract (rpg-project#249), and both
	//   are the same shape as the three above -- a well-formed swing the
	//   current world state refuses, never a caller defect:
	//
	//   ErrNotYourTurn -- Attack, Move and EndTurn all refuse it the same way:
	//   the fight is real, the member is real, it simply is not their turn yet.
	//   Afford's one declaration with candidate rows announces this before a
	//   client ever sends the swing that would hit it
	//   (Declaration.why.reason NOT_YOUR_TURN).
	//
	//   ErrOutOfReach (rpg-toolkit#1010) -- the final defensive resolution
	//   check found the selected target beyond the compiled attack's reach.
	//   Afford reports each ruled candidate's own availability and why before
	//   execution; the API copies those rows without recomputing reach.
	//
	//   ErrStaleDeclaration LEFT this bucket for ABORTED (rpg-project#925),
	//   beside ErrStaleOption: an echoed selector that no longer names the
	//   regenerated offer is a re-read-and-retry, not a sentence to show.
	//
	//   ErrConflictingOffers (rpg-toolkit#1965 R5) -- two of the attacker's
	//   conditions each offer a replacement for the same swing and none was
	//   picked. The sheet is readable and the call well-formed; the player
	//   owes a pick, so this is neither Internal nor ErrBadAttack.
	//
	//   ErrOutOfRange / ErrNotVisible (rpg-toolkit#1404, Interact) -- the
	//   host-seam twins of encounter's ErrOutOfRange/ErrNotVisible: the named
	//   world NPC exists and the actor is real, the reach or the sightline
	//   just doesn't hold right now. Speak returns ErrOutOfRange too, for a
	//   creature beyond its three-hex reach (rpg-project#753 R4), and
	//   ErrStaleDeclaration (ABORTED, below) for a prop no longer on the speaker's menu. Same shape as ErrOutOfReach above -- a
	//   well-formed call the current world state refuses, not a caller
	//   naming something that doesn't exist.
	//
	//   ErrSeen (rpg-project#768 R11) -- a sneak refused in plain view: the
	//   member and the call are real, somebody can see them right now.
	case errors.Is(err, sdk.ErrInBubble),
		errors.Is(err, sdk.ErrSeen),
		errors.Is(err, sdk.ErrNotInFight),
		errors.Is(err, sdk.ErrClosed),
		errors.Is(err, sdk.ErrNotACharacter),
		errors.Is(err, sdk.ErrConflictingOffers),
		errors.Is(err, sdk.ErrBadAttack),
		errors.Is(err, sdk.ErrDowned),
		errors.Is(err, sdk.ErrLocked),
		errors.Is(err, sdk.ErrDoorShut),
		errors.Is(err, sdk.ErrCannotAfford),
		errors.Is(err, sdk.ErrNotYourTurn),
		errors.Is(err, sdk.ErrOutOfReach),
		errors.Is(err, sdk.ErrOutOfRange),
		errors.Is(err, sdk.ErrNotVisible),
		// ErrUnwitnessed (rpg-project#454, now Speak) -- the threatened
		// member cannot see who is threatening them, so there is nobody to
		// threaten. Same family as every row above it: a well-formed call
		// naming real members that the world's present state refuses.
		//
		// NOT ErrOutOfReach, AND THE DISTINCTION IS THE VERB'S WHOLE SHAPE.
		// Reach is a distance, and a client that mapped this to the reach
		// refusal would tell the player to get closer -- which is exactly
		// the wrong instruction. Within Speak's reach (three hexes,
		// rpg-project#753 R4; beyond it the line is refused ErrOutOfRange,
		// above) a threat carries as far as the threatened can see who is
		// making it, so the remedy for THIS refusal is a SIGHTLINE (step out
		// from behind the pillar, open the door, put down the light) and
		// never a step. The toolkit split this
		// off its own sentinel for that reason rather than reusing
		// ErrOutOfReach, and collapsing them here would undo the split one
		// seam out.
		errors.Is(err, sdk.ErrUnwitnessed),
		// ErrNoOption (rpg-project#569, which replaced rpg-project#494's
		// ErrNoSocialEntry) -- the target is real and in plain sight, but it
		// offers this speaker no line by that id: its binding authored no
		// such option, or the option's `requires` does not hold for this
		// speaker. The offer comes from the NPC: a line the World Builder did
		// not write cannot be said by a caller.
		//
		// THE SAME FAMILY AS EVERY ROW ABOVE IT, and for the plainest reason:
		// the call is well-formed, it names real members, and what refuses it
		// is a fact about the world. Afford already withholds that creature
		// from the row's candidates, so the only caller who reaches this is a
		// stale one echoing a row from before the world changed -- which is
		// close to the case ErrStaleDeclaration covers (ABORTED, below), but
		// the line is simply not offered, so it stays a sentence here.
		//
		// NOT NOT_FOUND, and the distinction is the probe law's. The target
		// is not hidden: the member can see it, its id is on the roster, and
		// collapsing this to "no such member" would tell a client the
		// creature is not there when the player is looking straight at it.
		//
		// NOT ErrUnwitnessed EITHER, one row up. That one means make yourself
		// seen -- step out, open the door -- and the remedy is a sightline.
		// This one has no remedy a sightline reaches: the line was never
		// written, or is not this speaker's to say yet, and telling them to
		// move would be the wrong instruction twice over.
		errors.Is(err, sdk.ErrNoOption),
		// ErrUnlandedAct (the statuses flip): a held status asked for an act
		// this game cannot carry out (a move a status directs, what a status
		// does when given from a verb that does not carry those acts out).
		// The call is well formed and names real members; the verb is refused
		// whole and nothing is saved, so a retry as is cannot help. Not
		// INTERNAL: it is the game's present state refusing, said plainly.
		errors.Is(err, sdk.ErrUnlandedAct),
		// The holdings verbs (rpg-project#368, #1828) have the same shape as
		// the rows above: the request names a real thing, and the world's
		// present state refuses it.
		//
		//   ErrNotDown (Loot) -- the target is a real member, standing up.
		//   Ordinary rather than probe-scoped on purpose: a body is visible,
		//   and there is no secret in whether somebody is on the floor
		//   (design §4.2).
		//
		//   ErrNotHoldable (Hold) -- a prop the member can see that nobody
		//   declared holdable. A thing nobody declared holdable stays
		//   scenery, so this names the pillar rather than hiding it.
		//
		//   ErrAlreadyHeld (Hold or Loot) -- the prop has already left the
		//   floor, whether another member is carrying it or it was looted.
		//
		//   ErrNotAnItem (Loot) -- the visible prop has no item binding, like
		//   Hold's ErrNotHoldable. Session passes this encounter sentinel through.
		//
		// Unseen prop probes instead reach the NOT_FOUND bucket as ErrNoProp
		// for Hold and ErrNoMember for Loot.
		errors.Is(err, sdk.ErrNotDown),
		errors.Is(err, sdk.ErrNotHoldable),
		errors.Is(err, sdk.ErrAlreadyHeld),
		errors.Is(err, encounter.ErrNotAnItem),
		// Trade (rpg-project#369/#370, buy wave of rpg-toolkit#1275) adds
		// three, all the same well-formed-call-the-world-refuses shape as
		// the rows above:
		//
		//   ErrInvalidTradeOffer -- the populated side (Give on a sell,
		//   Receive on a buy) does not name exactly one item, that item has
		//   an empty ID or a nonpositive quantity, both sides carry items
		//   (barter, not yet supported), or neither does. Shaped correctly
		//   as a message; this verb's own rule for THIS wave is what
		//   refuses it. ErrGiveNotSupported (the buy-only wave's own
		//   refusal for a populated Give) is RETIRED as of
		//   rpg-toolkit#1537 -- giving items now has a legal meaning
		//   (selling) -- and this sentinel is what a populated Give now
		//   falls into if IT'S the malformed side (e.g. both sides
		//   populated).
		//
		//   ErrNotAVendor -- the target is a confirmed, visible world NPC
		//   with no npc.CapabilityVendor. Not NotFound: the target exists
		//   and Interact would happily describe it, it just cannot be
		//   traded with.
		//
		//   ErrOutOfStock -- buying: the vendor is real and reachable, and
		//   does not carry the item or not enough of it. World state, not a
		//   malformed request.
		errors.Is(err, sdk.ErrInvalidTradeOffer),
		errors.Is(err, sdk.ErrNotAVendor),
		errors.Is(err, sdk.ErrOutOfStock),
		// Trade learns to charge (rpg-toolkit#1534) and learns to sell
		// (rpg-toolkit#1537): three more join, all refusing a well-formed
		// Trade call over payment or inventory state rather than the shape
		// of the request:
		//
		//   ErrWrongPrice -- the offered currency (Give's on a buy,
		//   Receive's on a sell) does not exactly equal the server-computed
		//   price. The SDK's own doc is emphatic this is a caller offering
		//   the WRONG AMOUNT, never a trusted client price -- the server
		//   alone decides whether an offer is correct, symmetrically for
		//   both directions. Same bucket as ErrCannotAfford above: a
		//   well-formed call the world's own arithmetic refuses.
		//
		//   ErrInsufficientFunds -- the payer's wallet (the actor buying,
		//   or the vendor's own optional Wallet selling) cannot cover the
		//   (already price-verified) cost. Distinct from ErrWrongPrice on
		//   purpose, the SDK's own doc says so: this is a caller who named
		//   the right amount and simply cannot pay it, not a wrong amount.
		//
		//   ErrNotInInventory -- the actor does not hold enough of an item a
		//   verb needs to remove: Trade's selling actor against Give
		//   (rpg-toolkit#1537), or Unpack's actor against the pack it names
		//   (rpg-toolkit#1544, generalized from Sell's own doc when Unpack
		//   reused it). Same shape as ErrOutOfStock above, one direction
		//   over: a real actor, a real item, and the actor's own stored
		//   sheet is what refuses it.
		errors.Is(err, sdk.ErrWrongPrice),
		errors.Is(err, sdk.ErrInsufficientFunds),
		errors.Is(err, sdk.ErrNotInInventory),
		// ErrNotAPack (Unpack, rpg-toolkit#1544) -- ItemID names a real,
		// resolvable catalog item that simply isn't a Pack. Same shape as
		// ErrNotAVendor above: the item exists, it's just the wrong kind
		// for this verb.
		errors.Is(err, sdk.ErrNotAPack),
		// ErrNotATarget (rpg-project#493 R4, Attack) -- the swing named a
		// placed world NPC. The member is real, visible, and standing right
		// there; a merchant is simply not a thing you attack.
		//
		// FAILED_PRECONDITION for ErrNotAVendor's and ErrNotAPack's exact
		// reason: the target exists and every read verb describes it happily,
		// it is just the wrong KIND for this verb. Not NotFound, which would
		// lie about a member the roster carries and the map draws.
		//
		// NOT INVALID_ARGUMENT, and the remedy is what settles it. The request
		// is well formed -- a real session, a real member, a real target -- and
		// no rewriting of it helps. What changes the answer is the CONTENT:
		// authoring the creature as a monster with a disposition, which is the
		// sentence the SDK's message carries. That is a precondition about the
		// world, not a defect in the message.
		//
		// It is also why this is no longer ErrStaleDeclaration, which it used
		// to be (now ABORTED, below). Stale tells a host to re-read the offers
		// and try again, and re-reading answers the same thing forever -- the
		// SDK's candidate universe never contains a world NPC. The sentinel was
		// split off to end that loop, and giving it its predecessor's code here
		// would keep the loop running while looking correct.
		errors.Is(err, sdk.ErrNotATarget),
		// ErrCannotActivate is ErrCannotAfford's shape one verb further out:
		// an ability that could have run and said no. The SDK documents it as
		// not currently reachable through Activate -- Afford consults the same
		// gates the sheet does, so an unavailable ability is a stale selector
		// first -- and it is mapped anyway, for ErrBadCost's reason: the day
		// the two gates disagree, the failure needs a name that is not a lie.
		errors.Is(err, sdk.ErrCannotActivate),
		// The interrupt window (rpg-project#316 rung 3). All three are the
		// same family the bucket already holds -- a well-formed call the
		// world's current state refuses -- and none of them is a caller
		// defect in the request's own shape.
		//
		//   ErrWindowOpen -- the FREEZE, and the only one of the three a
		//   caller sees from a verb other than React: a monster's step
		//   stopped to ask somebody whether they react, and until that
		//   answer arrives no change verb may run. Exactly ErrNotYourTurn's
		//   shape one clock over, and it arrives as a *sdk.WindowOpenError
		//   naming the open windows and who each waits on, so err.Error()
		//   already says who the table is waiting for.
		//
		//   ErrNoWindow -- a declaration id naming no open window: answered
		//   already, or belonging to a fight that moved on. A STALE answer,
		//   not a malformed one (the SDK's own doc says a host maps this to
		//   a stale refusal and ErrNotAudience to a permission one), so it
		//   sits in this bucket rather than in NOT_FOUND
		//   -- the id is opaque and a client echoes it back verbatim, so
		//   "that thing does not exist" would blame the client for a second
		//   click on a button whose question somebody else already closed.
		//
		//   ErrNotOffered -- an answer this window does not offer: an option
		//   it never posed, or the zero Answer. Mapped for ErrBadCost's
		//   reason -- the day the option sets disagree, the failure needs a
		//   name that is not a lie.
		//
		//   ErrStalePause -- a stored pause this build did not write and will
		//   not resume. It reaches the caller from React, from Afford and
		//   from any verb that loads an encounter holding such a pause. The
		//   request is well-formed; the stored question is what is stale, and
		//   the fight must be asked again from a fresh state.
		errors.Is(err, sdk.ErrWindowOpen),
		errors.Is(err, sdk.ErrNoWindow),
		errors.Is(err, sdk.ErrNotOffered),
		errors.Is(err, sdk.ErrStalePause),
		// The two advancement refusals about the character's SITUATION
		// rather than the request (rpg-project#452). ErrCannotAdvance is the
		// level it has not earned, or cannot take yet -- the engine's
		// sentence names the experience total and the threshold, which is
		// the whole of what the player needs. ErrLevelNotOffered is the
		// level this BUILD cannot describe: a row whose subclass or option
		// the content does not yet express, so the honest answer is to
		// refuse the level rather than offer a form with a hole in it.
		//
		// Both are FAILED_PRECONDITION rather than NOT_FOUND: the character
		// and the level both exist, and nothing about the request would
		// change the answer. The same request becomes legal once the
		// situation does -- experience arrives, or the content lands.
		errors.Is(err, sdk.ErrCannotAdvance),
		errors.Is(err, sdk.ErrLevelNotOffered),
		// ErrArmorInFight, ErrSeatedElsewhere (rpg-project#542) -- body
		// armour cannot change while its wearer is in a fight, and a
		// character another run holds cannot join this one. Both requests
		// become legal once the situation does: the fight ends, or the
		// character leaves the other run.
		errors.Is(err, sdk.ErrArmorInFight),
		errors.Is(err, sdk.ErrSeatedElsewhere),
		// ErrDoorHeld (rpg-project#852, R7) -- a door verb (open, close,
		// unlock) refused because a body holding the door's opening bars it
		// against the actor. The request is well formed and the door is real;
		// it becomes legal once the holder leaves his post (cowed, drawn off,
		// down). Its *sdk.DoorHeldError detail is answered above with the
		// reason alone; this case is the bare sentinel's.
		errors.Is(err, sdk.ErrDoorHeld),
		// ErrLineWeighed, ErrLockWorked (rpg-project#989) -- another member's
		// roll waits on this checked line, or on this lock: "the words are
		// heard when they are said". The request is well formed and the line
		// or the lock is real; it becomes legal once the first member's die is
		// answered. The engine's sentence names who is at it, and is the whole
		// message, the shape of a held door.
		errors.Is(err, sdk.ErrLineWeighed),
		errors.Is(err, sdk.ErrLockWorked),
		// ErrLockNeedsKey (rpg-project#1448) -- a lock that lists no check and
		// whose key the member does not carry: it opens only to its key. Well
		// formed, refused before anything is rolled or written, and it
		// becomes legal once the member holds the key: the code a worked lock
		// gets, with the engine's sentence.
		errors.Is(err, sdk.ErrLockNeedsKey),
		// ErrLockNeedsTool (rpg-project#1823) -- a lock whose rolled way
		// names a tool the member's sheet does not hold: picking the lock on
		// a door needs Thieves' Tools. Well formed, refused before anything is
		// rolled or written, and it becomes legal once the member holds the
		// tool: the code a key-only lock gets, with the engine's sentence.
		errors.Is(err, sdk.ErrLockNeedsTool),
		// ErrSharingNotBuilt (rpg-project#935) -- a launch of a dungeon whose
		// party's sharing dial is at a stop not built yet (shared knowledge,
		// rpg-project#937). The dungeon is valid and its author can change
		// the setting: a precondition, never ErrInvalidWorld's broken world.
		// The engine's sentence names the stop.
		errors.Is(err, sdk.ErrSharingNotBuilt),
		// The game table's own state refusing a well-formed move
		// (rpg-project#1458). Each becomes legal when the table changes,
		// never by rebuilding the request:
		//
		//   ErrAlreadyAtTable -- the member already has a seat. State, not
		//   shape, as ErrAlreadyHeld is; ALREADY_EXISTS stays ErrSessionExists's
		//   alone.
		//
		//   ErrNotAtTable -- the member has no seat at this table. The
		//   table's state, never ErrNotSeated's PERMISSION_DENIED, which
		//   means "not in this run".
		//
		//   ErrTableFull -- a well-formed sit the table has no seat for.
		//   Nothing here answers RESOURCE_EXHAUSTED.
		//
		//   ErrHandOpen, ErrNoHand, ErrNotEnoughSeats -- the wrong moment:
		//   a deal or a leave while a hand is being played, a roll or a keep
		//   with none, a deal with too few seats to deal in. The shape of
		//   ErrInBubble.
		//
		//   ErrCannotCover -- the seat's coins do not cover the stake. The
		//   shape of ErrInsufficientFunds.
		//
		//   ErrNoCup, ErrBeatNotPassed, ErrNotShown -- the roll under the
		//   cup (rpg-project#1523): a show with nothing under the cup, a
		//   show before the game's beat has passed, a roll or a keep while
		//   a roll is still under the cup. Each is the table's moment
		//   refusing a well-formed move, and each becomes legal as the
		//   table changes (the beat passes, the roll is shown). The
		//   sentence the session wrote stays.
		errors.Is(err, sdk.ErrAlreadyAtTable),
		errors.Is(err, sdk.ErrNotAtTable),
		errors.Is(err, sdk.ErrTableFull),
		errors.Is(err, sdk.ErrHandOpen),
		errors.Is(err, sdk.ErrNoHand),
		errors.Is(err, sdk.ErrNotEnoughSeats),
		errors.Is(err, sdk.ErrCannotCover),
		errors.Is(err, sdk.ErrNoCup),
		errors.Is(err, sdk.ErrBeatNotPassed),
		errors.Is(err, sdk.ErrNotShown),
		// ErrAlreadyWatching, ErrAlreadyTurned, ErrCheatNotAllowed
		// (rpg-project#1524): a second watch or a second turn in one hand,
		// and a cheat the table does not allow. Each is the table's state
		// refusing a well-formed move; the session's sentence stays.
		errors.Is(err, sdk.ErrAlreadyWatching),
		errors.Is(err, sdk.ErrAlreadyTurned),
		errors.Is(err, sdk.ErrCheatNotAllowed),
		// ErrBarred, ErrTableClosed (rpg-project#1458, the table's tools): a
		// seat the table has barred asking to sit, and a sit or a deal at a
		// table the author closed. The table's own state refusing a
		// well-formed move; the session's sentence stays.
		errors.Is(err, sdk.ErrBarred),
		errors.Is(err, sdk.ErrTableClosed),
		// ErrTableFromBeforeTheChange, ErrCannotPayAtTable
		// (rpg-project#1632): a table saved before the table changed (the
		// rest of the run works; only a new run plays at it), and a stake or
		// fine the wallet cannot cover after the deal asked and was told yes.
		// The table's own state refusing a well-formed move; the session's
		// sentence stays.
		errors.Is(err, sdk.ErrTableFromBeforeTheChange),
		errors.Is(err, sdk.ErrCannotPayAtTable),
		// ErrFightAtTable (rpg-project#1617, ruling 32): a deal while any
		// creature seated at the table is in a fight. The table's own state
		// refusing a well-formed move, and over when the fight is; the
		// session's sentence stays.
		errors.Is(err, sdk.ErrFightAtTable):
		return status.Error(codes.FailedPrecondition, err.Error())

	// ErrCannotMove (rpg-project#990) without its detail: the session's
	// sentence for a hold it does not name.
	case errors.Is(err, sdk.ErrCannotMove):
		return status.Error(codes.FailedPrecondition, (&sdk.CannotMoveError{}).Error())
	// The other status refusals without details (rpg-project#1766).
	case errors.Is(err, sdk.ErrCannotAct):
		return status.Error(codes.FailedPrecondition, (&sdk.CannotActError{}).Error())
	case errors.Is(err, sdk.ErrCannotSpeak):
		return status.Error(codes.FailedPrecondition, (&sdk.CannotSpeakError{}).Error())
	case errors.Is(err, sdk.ErrCannotAnswer):
		return status.Error(codes.FailedPrecondition, (&sdk.CannotAnswerError{}).Error())
	// ErrNoRoom (rpg-project#959): a line or a thing done that would set its
	// doer down where nobody can stand now -- the cells full, a passage's far
	// end crowded.
	case errors.Is(err, sdk.ErrNoRoom):
		return status.Error(codes.FailedPrecondition, sdk.ErrNoRoom.Error())

	// PERMISSION_DENIED -- the authenticated principal is real but owns no
	// current player seat in this session. NotFound would expose roster state;
	// Unauthenticated would deny that authentication already succeeded.
	//
	// ErrNotAudience joins with the interrupt window (rpg-project#316 rung 3):
	// the window is real and open, and this caller is simply not the one being
	// asked. Two fighters can be asked about one step (ruling R3) and each may
	// answer only their own. Same shape as ErrNotSeated -- a real principal
	// reaching for something that is not theirs -- and deliberately NOT
	// ErrNoWindow's bucket, which is what makes "somebody else's window" and
	// "a window nobody is holding open" tell a client different things.
	case errors.Is(err, sdk.ErrNotSeated),
		errors.Is(err, sdk.ErrNotAudience):
		return status.Error(codes.PermissionDenied, err.Error())

	// ALREADY_EXISTS
	case errors.Is(err, sdk.ErrSessionExists):
		return status.Error(codes.AlreadyExists, err.Error())

	// OUT_OF_RANGE -- Story's resume point aged out of the retention window.
	// The fix is deterministic (resync from zero, design rule 6) rather than
	// a state the caller can wait out, which is what sets this apart from
	// FAILED_PRECONDITION.
	case errors.Is(err, sdk.ErrStoryTrimmed):
		return status.Error(codes.OutOfRange, err.Error())

	// ABORTED -- the verb's fenced save found the checkpoint moved: another
	// writer saved between this verb's load and its save (a lease that
	// expired mid-verb, rpg-project#879 S12a). NOTHING landed, so this is
	// not the partial-write story below and must be matched before it (the
	// SDK's SaveError unwraps to both). The client retries the verb against
	// the newer world.
	case errors.Is(err, sdk.ErrStaleCheckpoint):
		return status.Error(codes.Aborted,
			"stale checkpoint: another save landed first and nothing of this verb was written; retry it: "+err.Error())

	// ABORTED -- a Speak reply from an older revision of the conversation,
	// or a React answering a waiting line whose hold is already gone
	// (ErrStaleOption, rpg-project#924). The same optimistic-concurrency
	// story as the stale checkpoint above: nothing was spent, rolled or
	// recorded, and the client refreshes the panel and picks again. The line
	// still exists and may still be offered; it is the revision the reply
	// carried that lost the race, which is ABORTED's meaning in gRPC's own
	// table.
	//
	// ErrStaleDeclaration (rpg-project#925) is the same story on every other
	// verb: an echoed selector no longer names the regenerated offer, because
	// the world moved between the read and the act. Nothing was spent; the
	// client re-reads Turn and Afford and picks again -- ABORTED's "retry at a
	// higher level", and never FAILED_PRECONDITION's "do not retry until the
	// state is fixed", which is the code of the refusals that are sentences
	// for the player. One code, then, says "what you were offered has moved
	// on" on every verb.
	case errors.Is(err, sdk.ErrStaleOption),
		errors.Is(err, sdk.ErrStaleDeclaration):
		return status.Error(codes.Aborted, err.Error())

	// UNAVAILABLE -- a write landed only partially. Retry guidance lives in
	// the SaveReport carried by the SDK's SaveError (design rule 7); errors.As
	// against it is the caller's way to recover which aggregates landed.
	case errors.Is(err, sdk.ErrSaveFailed):
		return status.Error(codes.Unavailable, err.Error())

	// INTERNAL -- storage-side integrity problems, not a caller mistake:
	// stored bytes this module could not have produced, a repository that
	// violated its own contract, or a construction-time failure that should
	// never have reached a running verb in the first place.
	//
	// ErrNoConnection LEFT this bucket with the door verbs (rpg-project#268):
	// it sat here while no verb took a connection ID (rpg-toolkit#1048), and
	// GetDoors/OpenDoor/Unlock name a door again -- a caller naming one the
	// dungeon does not have is a caller mistake, NOT_FOUND above.
	//
	// ErrBadCost joins them at session/v0.17.0: the PROGRAMMER-FACING half of
	// the split ErrCannotAfford describes. It means content or wiring is wrong
	// -- a price keyed to a currency no ledger holds -- and the SDK is explicit
	// that reporting it as "out of actions" would send whoever debugs it to
	// exactly the wrong place. Not reachable from a well-formed call today; it
	// is mapped so that the day something else compiles a price, the failure
	// has a name that is not a lie.
	//
	// ErrBadNPC joins at session/v0.49.0: stored npc.Data that cannot be used
	// as given. It is ErrBadCharacter's shape one content type over -- stored
	// content the host wrote and the SDK cannot build from -- so it belongs
	// beside it rather than in the INVALID_ARGUMENT bucket, where it would
	// blame the caller for a row nobody in this request wrote.
	//
	// ErrBadTurnOutcome is the same shape again: a TurnDriver answered with a
	// TurnOutcome the composition's adapter does not recognize, which is this
	// package's OWN vocabulary going stale against itself, not a caller
	// mistake. Already present in the pinned SDK (v0.21.4) and unmapped here
	// until this audit -- picked up in the same pass as the combat-turn rows
	// above rather than left for the day it actually fires.
	case errors.Is(err, sdk.ErrBadRepository),
		errors.Is(err, sdk.ErrBadCost),
		errors.Is(err, sdk.ErrBadCharacter),
		errors.Is(err, sdk.ErrBadNPC),
		// ErrBadPackContents (Unpack, rpg-toolkit#1544) is ErrBadNPC's shape
		// one content type over: the named item IS a pack, but one of its
		// own Contents lines does not resolve against the catalog -- a
		// content-authoring defect, never reachable through the current
		// catalog (the SDK's own doc says every shipped pack is verified
		// clean), mapped for the day a broken one ships.
		errors.Is(err, sdk.ErrBadPackContents),
		// ErrBadInformation (Afford, rpg-project#543) is a content defect in
		// the rulebook: it refused to describe a compiled action, or a fact
		// carries a value the information seam has no word for. Afford fails
		// closed rather than ship a guessed or missing row, so no caller
		// input causes it and none can fix it. Internal is the honest code.
		errors.Is(err, sdk.ErrBadInformation),
		// ErrStatusCannotAnswer (session v0.302.0) is a fault, not a refusal:
		// a held status's answer depends on a fact the moment did not carry,
		// and the rules refuse rather than read it as false. Nothing was
		// heard, taken or changed, and the message names the holder, the
		// status and the fact. Content or wiring is wrong; no caller input
		// causes it and none can fix it. (The "may end" Afford row is its
		// shown twin, not this error.)
		errors.Is(err, sdk.ErrStatusCannotAnswer),
		errors.Is(err, sdk.ErrInvalidSession),
		errors.Is(err, sdk.ErrNilConfig),
		errors.Is(err, sdk.ErrIncompleteConfig),
		// ErrAmbiguousConfig (rpg-toolkit#1734) is ErrIncompleteConfig's twin
		// one fault over: this server wired both of the SDK's turn-driver
		// doors at once. It is raised by NewManager, so it never reaches a
		// verb at all -- the process fails to start -- and it is mapped here
		// for the reason every construction sentinel is, so that a leak
		// reports server wiring rather than blaming a caller.
		errors.Is(err, sdk.ErrAmbiguousConfig),
		// ErrNoTurnDriver (rpg-toolkit#1734) IS reachable from a verb, unlike
		// the three above: the SDK asks this server which driver serves a
		// session, once per verb, and this reports that the answer was
		// success with no driver. That is a broken contract in
		// internal/orchestrators/session's own cache, which is why it sits
		// with ErrBadRepository's family rather than anywhere a client can
		// read as advice.
		errors.Is(err, sdk.ErrNoTurnDriver),
		errors.Is(err, sdk.ErrBadTurnOutcome),
		// ErrNoIntel (rpg-project#372) is here for ErrBadCost's reason, and
		// the bucket is the whole argument: NO SessionService RPC NAMES AN
		// INTEL RECORD. A client cannot produce this — it is raised when a
		// spawn carries a record id the dungeon does not declare, and the
		// only thing that spawns is THIS SERVER, forwarding the compiled ids
		// dungeonspec minted (internal/orchestrators/lobby's
		// StartEncounter). So it reports wiring on this side of the wire,
		// not a caller mistake, and NotFound or InvalidArgument would blame
		// a client for a list it never sent.
		//
		// Unreachable through this service today, and mapped anyway: the day
		// a verb does take an intel id, the failure needs a name that is not
		// a lie.
		errors.Is(err, sdk.ErrNoIntel),
		// ErrNoFaction (rpg-project#375) for ErrNoIntel's reason, one row
		// down: NO SessionService RPC NAMES A FACTION. It is raised when a
		// spawn names a faction the dungeon does not declare, or spawns a
		// faction's MIND into some other faction, and the only thing that
		// spawns is this server forwarding the placement's own `faction`
		// (internal/orchestrators/lobby's StartEncounter). Wiring on this
		// side of the wire, never a client's list.
		errors.Is(err, sdk.ErrNoFaction):
		return status.Error(codes.Internal, err.Error())

	default:
		return status.Error(codes.Internal, err.Error())
	}
}
