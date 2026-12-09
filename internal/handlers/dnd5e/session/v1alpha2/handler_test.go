package sessionv1alpha2

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	sessionv1alpha2mock "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha2/mock"
	sessionorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/session"
)

// recordStream captures what StreamRecord sends.
type recordStream struct {
	grpc.ServerStream
	ctx  context.Context
	sent chan *sessionpb.StreamRecordResponse
}

func newRecordStream(ctx context.Context) *recordStream {
	return &recordStream{ctx: ctx, sent: make(chan *sessionpb.StreamRecordResponse, 64)}
}

func (s *recordStream) Context() context.Context { return s.ctx }

func (s *recordStream) Send(m *sessionpb.StreamRecordResponse) error {
	s.sent <- m
	return nil
}

func (s *recordStream) next(t *testing.T) *sessionpb.StreamRecordResponse {
	t.Helper()
	select {
	case m := <-s.sent:
		return m
	case <-time.After(2 * time.Second):
		t.Fatal("nothing sent")
		return nil
	}
}

func beat(id string) sdk.RecordEvent {
	return sdk.RecordEvent{Session: "sess-1", ID: id, Beat: "moved", Act: "move:01HF", Fields: json.RawMessage(`{"beat":"moved"}`)}
}

func beats(ids ...string) []sdk.RecordEvent {
	out := make([]sdk.RecordEvent, len(ids))
	for i, id := range ids {
		out[i] = beat(id)
	}
	return out
}

type RecordHandlerSuite struct {
	suite.Suite
	ctrl    *gomock.Controller
	manager *sessionv1alpha2mock.MockManager
	ctx     context.Context
	cancel  context.CancelFunc
}

func TestRecordHandlerSuite(t *testing.T) {
	suite.Run(t, new(RecordHandlerSuite))
}

func (s *RecordHandlerSuite) SetupTest() {
	s.ctrl = gomock.NewController(s.T())
	s.manager = sessionv1alpha2mock.NewMockManager(s.ctrl)
	s.ctx, s.cancel = context.WithCancel(auth.WithPlayerID(context.Background(), "alice"))
}

func (s *RecordHandlerSuite) TearDownTest() { s.cancel() }

func (s *RecordHandlerSuite) handler(broker *sessionorch.RecordBroker) *Handler {
	h, err := New(&HandlerConfig{Manager: s.manager, Broker: broker, Enabled: true})
	s.Require().NoError(err)
	return h
}

func (s *RecordHandlerSuite) run(h *Handler, after string) (*recordStream, chan error) {
	stream := newRecordStream(s.ctx)
	done := make(chan error, 1)
	go func() {
		done <- h.StreamRecord(&sessionpb.StreamRecordRequest{Session: "sess-1", Member: "char-1", AfterId: after}, stream)
	}()
	return stream, done
}

func (s *RecordHandlerSuite) ended(done chan error) error {
	select {
	case err := <-done:
		return err
	case <-time.After(2 * time.Second):
		s.FailNow("StreamRecord did not end")
		return nil
	}
}

// TestStreamRecordCatchUpThenLive: opened after beat 2 of 5, the stream
// replays 3 to 5, then goes live with 6 — and beat 5, which also arrives
// live because it was written between the subscribe and the read, is not
// sent twice.
func (s *RecordHandlerSuite) TestStreamRecordCatchUpThenLive() {
	broker := sessionorch.NewRecordBroker(8)
	s.manager.EXPECT().Record(gomock.Any(), &sdk.RecordReadInput{Session: "sess-1", AfterID: "id-02"}).DoAndReturn(
		func(ctx context.Context, _ *sdk.RecordReadInput) (*sdk.RecordReadOutput, error) {
			// Subscribed before the read: these are queued, not missed.
			s.Require().NoError(broker.PublishRecord(ctx, beats("id-05", "id-06")))
			return &sdk.RecordReadOutput{Events: beats("id-03", "id-04", "id-05")}, nil
		})

	stream, done := s.run(s.handler(broker), "id-02")
	var got []string
	for i := 0; i < 4; i++ {
		got = append(got, stream.next(s.T()).GetEvent().GetId())
	}
	s.Equal([]string{"id-03", "id-04", "id-05", "id-06"}, got)
	select {
	case m := <-stream.sent:
		s.Failf("a duplicate went out", "%v", m)
	case <-time.After(100 * time.Millisecond):
	}
	s.cancel()
	s.NoError(s.ended(done))
}

// TestStreamRecordLaggedEndsWithStatus: a subscription the broker closes as
// lagged delivers what was queued, then RecordLagged with the last id SENT —
// not the broker's last queued id — as its last message, and the stream ends
// OK. The replay sends ids beyond what was queued, so the two differ: the
// broker queued the commit [id-05] and lagged on the commit [id-06]; the
// client received id-03..id-07.
func (s *RecordHandlerSuite) TestStreamRecordLaggedEndsWithStatus() {
	broker := sessionorch.NewRecordBroker(1)
	s.manager.EXPECT().Record(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, _ *sdk.RecordReadInput) (*sdk.RecordReadOutput, error) {
			s.Require().NoError(broker.PublishRecord(ctx, beats("id-05")))
			_ = broker.PublishRecord(ctx, beats("id-06")) // the second commit overflows
			return &sdk.RecordReadOutput{Events: beats("id-03", "id-04", "id-05", "id-06", "id-07")}, nil
		})

	stream, done := s.run(s.handler(broker), "id-02")
	var got []string
	for i := 0; i < 5; i++ {
		got = append(got, stream.next(s.T()).GetEvent().GetId())
	}
	s.Equal([]string{"id-03", "id-04", "id-05", "id-06", "id-07"}, got, "the queued id-05 is not sent twice")
	lagged := stream.next(s.T()).GetLagged()
	s.Require().NotNil(lagged, "the stream says it lagged")
	s.Equal("id-07", lagged.GetLastId(), "the last id sent, not the broker's last queued id-05")
	s.NoError(s.ended(done))
	s.Empty(stream.sent, "lagged is the last message")
}

// withBadMiddle is three beats whose middle one's fields are not a JSON
// object.
func withBadMiddle() []sdk.RecordEvent {
	events := beats("id-01", "id-02", "id-03")
	events[1].Fields = json.RawMessage(`[1,2]`)
	return events
}

// requireDegradedMiddle: all three beats arrive; the bad one keeps its id,
// beat and act and original raw bytes, so a reader can report the unsupported
// payload explicitly rather than losing either the beat or its evidence.
func (s *RecordHandlerSuite) requireDegradedMiddle(events []*sessionpb.RecordEvent) {
	s.Require().Len(events, 3)
	s.Equal([]string{"id-01", "id-02", "id-03"}, []string{events[0].GetId(), events[1].GetId(), events[2].GetId()})
	s.Equal("moved", events[1].GetBeat())
	s.Equal("move:01HF", events[1].GetAct())
	s.Equal(`[1,2]`, string(events[1].GetFieldsJson()))
	s.Equal(`{"beat":"moved"}`, string(events[0].GetFieldsJson()))
	s.Equal(`{"beat":"moved"}`, string(events[2].GetFieldsJson()))
}

// TestGetRecordDegradesOneBadBeat: one payload that is not a JSON object
// degrades its own beat, never the read; more and restarted still forward.
func (s *RecordHandlerSuite) TestGetRecordDegradesOneBadBeat() {
	s.manager.EXPECT().Record(gomock.Any(), gomock.Any()).
		Return(&sdk.RecordReadOutput{Events: withBadMiddle(), More: true, Restarted: true}, nil)
	out, err := s.handler(sessionorch.NewRecordBroker(8)).GetRecord(s.ctx,
		&sessionpb.GetRecordRequest{Session: "sess-1", Member: "char-1"})
	s.Require().NoError(err)
	s.requireDegradedMiddle(out.GetEvents())
	s.True(out.GetMore())
	s.True(out.GetRestarted())
}

// TestStreamRecordDegradesOneBadBeat: the same on the stream's replay — no
// hole, and the stream stays open.
func (s *RecordHandlerSuite) TestStreamRecordDegradesOneBadBeat() {
	s.manager.EXPECT().Record(gomock.Any(), gomock.Any()).
		Return(&sdk.RecordReadOutput{Events: withBadMiddle()}, nil)
	stream, done := s.run(s.handler(sessionorch.NewRecordBroker(8)), "")
	events := make([]*sessionpb.RecordEvent, 0, 3)
	for i := 0; i < 3; i++ {
		events = append(events, stream.next(s.T()).GetEvent())
	}
	s.requireDegradedMiddle(events)
	select {
	case err := <-done:
		s.Failf("the stream ended on a bad payload", "%v", err)
	case <-time.After(100 * time.Millisecond):
	}
	s.cancel()
	s.NoError(s.ended(done))
}

// TestStreamRecordOlderThanRetentionRestarts: a resume point the record no
// longer reaches opens the stream with RecordRestarted, then replays from the
// oldest retained beat, then goes live.
func (s *RecordHandlerSuite) TestStreamRecordOlderThanRetentionRestarts() {
	broker := sessionorch.NewRecordBroker(8)
	s.manager.EXPECT().Record(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, _ *sdk.RecordReadInput) (*sdk.RecordReadOutput, error) {
			s.Require().NoError(broker.PublishRecord(ctx, beats("id-10")))
			return &sdk.RecordReadOutput{Events: beats("id-08", "id-09"), Restarted: true}, nil
		})

	stream, done := s.run(s.handler(broker), "id-01")
	s.NotNil(stream.next(s.T()).GetRestarted(), "restarted is the first message")
	s.Equal("id-08", stream.next(s.T()).GetEvent().GetId())
	s.Equal("id-09", stream.next(s.T()).GetEvent().GetId())
	s.Equal("id-10", stream.next(s.T()).GetEvent().GetId())
	s.cancel()
	s.NoError(s.ended(done))
}

// TestARunsRecordNeedsNoSeat: in development mode a signed-in caller who
// names the run reads its whole record with no member and no seat
// (rpg-project#1001), by page and by stream alike.
func (s *RecordHandlerSuite) TestARunsRecordNeedsNoSeat() {
	s.manager.EXPECT().Record(gomock.Any(), &sdk.RecordReadInput{Session: "sess-1", Limit: maxRecordPage}).
		Return(&sdk.RecordReadOutput{Events: beats("id-1")}, nil)
	out, err := s.handler(sessionorch.NewRecordBroker(8)).GetRecord(s.ctx, &sessionpb.GetRecordRequest{Session: "sess-1"})
	s.Require().NoError(err)
	s.Len(out.GetEvents(), 1)

	s.manager.EXPECT().Record(gomock.Any(), &sdk.RecordReadInput{Session: "sess-1"}).
		Return(&sdk.RecordReadOutput{Events: beats("id-1")}, nil)
	h := s.handler(sessionorch.NewRecordBroker(8))
	stream := newRecordStream(s.ctx)
	done := make(chan error, 1)
	go func() { done <- h.StreamRecord(&sessionpb.StreamRecordRequest{Session: "sess-1"}, stream) }()
	s.Equal("id-1", stream.next(s.T()).GetEvent().GetId())
	s.cancel()
	s.NoError(s.ended(done))
}

// TestGetRecordRestarted: a restarted read returns from the oldest retained
// beat with restarted set.
func (s *RecordHandlerSuite) TestGetRecordRestarted() {
	s.manager.EXPECT().Record(gomock.Any(), &sdk.RecordReadInput{Session: "sess-1", AfterID: "id-01", Limit: 50}).Return(
		&sdk.RecordReadOutput{Events: beats("id-07", "id-08"), Restarted: true}, nil)

	out, err := s.handler(sessionorch.NewRecordBroker(8)).GetRecord(s.ctx,
		&sessionpb.GetRecordRequest{Session: "sess-1", Member: "char-1", AfterId: "id-01", Limit: 50})
	s.Require().NoError(err)
	s.True(out.GetRestarted())
	s.Require().Len(out.GetEvents(), 2)
	s.Equal("id-07", out.GetEvents()[0].GetId())
	s.Equal("move:01HF", out.GetEvents()[0].GetAct())
	s.Equal("moved", out.GetEvents()[0].GetBeat())
}

// TestGetRecordPagesWithMore: a page is never unbounded. A limit of zero, or
// above the server's maximum, reads the maximum; `more` says whether retained
// events did not fit, and a page that fits says false.
func (s *RecordHandlerSuite) TestGetRecordPagesWithMore() {
	page := make([]sdk.RecordEvent, maxRecordPage)
	for i := range page {
		page[i] = beat(fmt.Sprintf("id-%04d", i))
	}
	h := s.handler(sessionorch.NewRecordBroker(8))
	for _, limit := range []int32{0, -1, maxRecordPage + 7} {
		s.manager.EXPECT().Record(gomock.Any(), &sdk.RecordReadInput{Session: "sess-1", Limit: maxRecordPage}).
			Return(&sdk.RecordReadOutput{Events: page, More: true}, nil)
		out, err := h.GetRecord(s.ctx, &sessionpb.GetRecordRequest{Session: "sess-1", Member: "char-1", Limit: limit})
		s.Require().NoError(err)
		s.Len(out.GetEvents(), maxRecordPage, "limit %d", limit)
		s.True(out.GetMore(), "the SDK's More is the wire's more (limit %d)", limit)
	}

	s.manager.EXPECT().Record(gomock.Any(), &sdk.RecordReadInput{Session: "sess-1", Limit: 2}).
		Return(&sdk.RecordReadOutput{Events: beats("id-1", "id-2")}, nil)
	out, err := h.GetRecord(s.ctx, &sessionpb.GetRecordRequest{Session: "sess-1", Member: "char-1", Limit: 2})
	s.Require().NoError(err)
	s.Len(out.GetEvents(), 2)
	s.False(out.GetMore(), "a full page with nothing after it is the end")
}

// TestBadAfterIDIsInvalidArgument: an after_id that is not a record id is
// the caller's error on both RPCs, never an empty "caught up" answer.
func (s *RecordHandlerSuite) TestBadAfterIDIsInvalidArgument() {
	refused := fmt.Errorf("record: %w", sdk.ErrBadRecordID)
	s.manager.EXPECT().Record(gomock.Any(), gomock.Any()).Return(nil, refused)
	_, err := s.handler(sessionorch.NewRecordBroker(8)).GetRecord(s.ctx,
		&sessionpb.GetRecordRequest{Session: "sess-1", Member: "char-1", AfterId: "zzz"})
	s.Equal(codes.InvalidArgument, status.Code(err))

	s.manager.EXPECT().Record(gomock.Any(), gomock.Any()).Return(nil, refused)
	stream, done := s.run(s.handler(sessionorch.NewRecordBroker(8)), "zzz")
	s.Equal(codes.InvalidArgument, status.Code(s.ended(done)))
	s.Empty(stream.sent)
}

// TestARecordReaderMustBeSignedInAndNameARun: no seat is asked, but an
// anonymous caller is Unauthenticated and a request with no run is
// InvalidArgument, before any data is read.
func (s *RecordHandlerSuite) TestARecordReaderMustBeSignedInAndNameARun() {
	h := s.handler(sessionorch.NewRecordBroker(8))
	_, err := h.GetRecord(context.Background(), &sessionpb.GetRecordRequest{Session: "sess-1"})
	s.Equal(codes.Unauthenticated, status.Code(err))
	_, err = h.GetRecord(s.ctx, &sessionpb.GetRecordRequest{})
	s.Equal(codes.InvalidArgument, status.Code(err))
	err = h.StreamRecord(&sessionpb.StreamRecordRequest{Session: "sess-1"}, newRecordStream(context.Background()))
	s.Equal(codes.Unauthenticated, status.Code(err))
}

// TestRecordFieldsToStruct: nested objects and arrays survive, and an
// integer reads back as a number.
func (s *RecordHandlerSuite) TestRecordFieldsToStruct() {
	evt := beat("id-01")
	evt.Fields = json.RawMessage(`{"beat":"struck","amount":6,"targets":["gate-1"],"attack":{"roll":14,"mods":[{"src":"str","v":3}]}}`)
	out, err := recordEventToProto(evt)
	s.Require().NoError(err)
	fields := out.GetFields().AsMap() //nolint:staticcheck // verify the retained approximate projection, not exact diagnostic decoding.
	s.Equal(float64(6), fields["amount"])
	s.Equal([]any{"gate-1"}, fields["targets"])
	attack := fields["attack"].(map[string]any)
	s.Equal(float64(14), attack["roll"])
	s.Equal("str", attack["mods"].([]any)[0].(map[string]any)["src"])
}

// TestUnreadableFieldsStillSend: a payload that is not a JSON object fails
// its fields, not the beat: id, beat and act still go out.
func (s *RecordHandlerSuite) TestUnreadableFieldsStillSend() {
	evt := beat("id-01")
	evt.Fields = json.RawMessage(`[1,2]`)
	out, err := recordEventToProto(evt)
	s.Error(err)
	s.Equal("id-01", out.GetId())
	s.Equal("moved", out.GetBeat())
	s.Equal(`[1,2]`, string(out.GetFieldsJson()))
}

// TestNewRefusesMissingDependencies is the constructor's contract.
func (s *RecordHandlerSuite) TestNewRefusesMissingDependencies() {
	broker := sessionorch.NewRecordBroker(1)
	for name, cfg := range map[string]*HandlerConfig{
		"nil":     nil,
		"manager": {Broker: broker},
		"broker":  {Manager: s.manager},
	} {
		_, err := New(cfg)
		s.Error(err, name)
	}
}

// stepRow is a table step record row as the encounter writes it: the actor,
// the table, the step's kind and the step's own JSON.
func stepRow(id, step, data string) sdk.RecordEvent {
	evt := beat(id)
	evt.Beat = "table_step"
	evt.Fields = json.RawMessage(`{"beat":"table_step","actor":"alice","table":"mess-hall-table","step":"` + step + `","data":` + data + `}`)
	return evt
}

// TestARecordEntryCarriesItsAudienceAsRecorded: the audience goes out as the
// session gave it, empty included, and is a copy.
func (s *RecordHandlerSuite) TestARecordEntryCarriesItsAudienceAsRecorded() {
	told := beat("id-01")
	told.Audience = []string{"alice"}
	out, err := recordEventToProto(told)
	s.Require().NoError(err)
	s.Equal([]string{"alice"}, out.GetAudience())
	told.Audience[0] = "mallory"
	s.Equal([]string{"alice"}, out.GetAudience(), "the wire holds its own copy")

	out, err = recordEventToProto(beat("id-02"))
	s.Require().NoError(err)
	s.Empty(out.GetAudience(), "the record only")
	s.Nil(out.GetTableStep(), "a beat that is not a table step carries no typed step")
}

// TestATableStepEntryCarriesTheTypedStep: a told step names its seat, its kind
// and its faces, through the act path's one converter.
func (s *RecordHandlerSuite) TestATableStepEntryCarriesTheTypedStep() {
	evt := stepRow("id-01", "rolled", `{"kind":"rolled","seat":"alice","faces":[6,5,3]}`)
	evt.Audience = []string{"alice"}
	out, err := recordEventToProto(evt)
	s.Require().NoError(err)
	s.Require().NotNil(out.GetTableStep())
	s.Equal(sessionpb.TableStepKind_TABLE_STEP_KIND_ROLLED, out.GetTableStep().GetKind())
	s.Equal("alice", out.GetTableStep().GetSeatMemberId())
	s.Equal([]int32{6, 5, 3}, out.GetTableStep().GetFaces())
	s.Equal("mess-hall-table", out.GetTableStep().GetTableId())
	s.Equal([]string{"alice"}, out.GetAudience())
	s.JSONEq(string(evt.Fields), string(out.GetFieldsJson()), "the raw fields stay")
}

// TestAnUnknownKindRowIsTheUnspecifiedKind: a kind this build has no wire
// word for is typed UNSPECIFIED with its seat and audience intact, as on the
// act path's one converter, and the raw fields stay.
func (s *RecordHandlerSuite) TestAnUnknownKindRowIsTheUnspecifiedKind() {
	evt := stepRow("id-01", "brand_new", `{"kind":"brand_new","seat":"alice"}`)
	evt.Audience = []string{"bob"}
	out, err := recordEventToProto(evt)
	s.Require().NoError(err)
	s.Require().NotNil(out.GetTableStep())
	s.Equal(sessionpb.TableStepKind_TABLE_STEP_KIND_UNSPECIFIED, out.GetTableStep().GetKind())
	s.Equal("alice", out.GetTableStep().GetSeatMemberId())
	s.Equal([]string{"bob"}, out.GetAudience())
	s.Equal(string(evt.Fields), string(out.GetFieldsJson()))
}

// TestAnUnreadableRowKeepsItsRawFieldsAndNoTypedStep: data that is no step
// leaves table_step unset (never a part-filled step), keeps the audience and
// the raw fields, and is reported.
func (s *RecordHandlerSuite) TestAnUnreadableRowKeepsItsRawFieldsAndNoTypedStep() {
	for name, evt := range map[string]sdk.RecordEvent{
		"data that is no step":     stepRow("id-03", "rolled", `"nope"`),
		"fields that are no row":   {ID: "id-04", Beat: "table_step", Fields: json.RawMessage(`[1,2]`)},
	} {
		evt.Audience = []string{"bob"}
		out, err := recordEventToProto(evt)
		s.Require().Error(err, name)
		s.Nil(out.GetTableStep(), name)
		s.Equal([]string{"bob"}, out.GetAudience(), name)
		s.Equal(string(evt.Fields), string(out.GetFieldsJson()), name)
	}
}

// TestGetRecordAndStreamRecordCarryTheTypedStepAndSurviveABadRow: one
// unreadable table step row degrades its own entry, never the read.
func (s *RecordHandlerSuite) TestGetRecordAndStreamRecordCarryTheTypedStepAndSurviveABadRow() {
	good := stepRow("id-01", "shown", `{"kind":"shown","seat":"alice","faces":[6,6],"slow":true}`)
	good.Audience = []string{"alice", "bob"}
	bad := stepRow("id-02", "shown", `{"kind":`)
	rows := []sdk.RecordEvent{good, bad, beat("id-03")}
	s.manager.EXPECT().Record(gomock.Any(), gomock.Any()).Return(&sdk.RecordReadOutput{Events: rows}, nil).Times(2)

	out, err := s.handler(sessionorch.NewRecordBroker(8)).GetRecord(s.ctx, &sessionpb.GetRecordRequest{Session: "sess-1", Member: "char-1"})
	s.Require().NoError(err)
	s.requireTypedThenDegraded(out.GetEvents())

	stream, done := s.run(s.handler(sessionorch.NewRecordBroker(8)), "")
	events := make([]*sessionpb.RecordEvent, 0, 3)
	for i := 0; i < 3; i++ {
		events = append(events, stream.next(s.T()).GetEvent())
	}
	s.requireTypedThenDegraded(events)
	s.cancel()
	s.NoError(s.ended(done))
}

func (s *RecordHandlerSuite) requireTypedThenDegraded(events []*sessionpb.RecordEvent) {
	s.Require().Len(events, 3)
	s.Require().NotNil(events[0].GetTableStep())
	s.True(events[0].GetTableStep().GetSlow())
	s.Equal([]string{"alice", "bob"}, events[0].GetAudience())
	s.Nil(events[1].GetTableStep(), "an unreadable row has no typed step")
	s.Equal("id-02", events[1].GetId(), "and is not dropped")
	s.Equal(`{"beat":"table_step","actor":"alice","table":"mess-hall-table","step":"shown","data":{"kind":}`, string(events[1].GetFieldsJson()))
	s.Equal("id-03", events[2].GetId(), "the read goes on")
}

// TestTheComparedEntryIsTypedOnTheRecordPath: the compare is told to no one, so
// its audience is empty, and the record (the author's view) types it: the
// turner, the cheat total, every score and who beat it. A spotted step carries
// the engine's shareable flag; a fine carries who got the coins.
func (s *RecordHandlerSuite) TestTheComparedEntryIsTypedOnTheRecordPath() {
	evt := stepRow("id-01", "compared", `{"kind":"compared","seat":"alice","total":12,`+
		`"scores":[{"member":"bob","score":21,"source":"watch"},{"member":"gate-1","score":9,"source":"passive"}],"beaten":["bob"]}`)
	out, err := recordEventToProto(evt)
	s.Require().NoError(err)
	s.Empty(out.GetAudience(), "told to no one")
	step := out.GetTableStep()
	s.Require().NotNil(step)
	s.Equal(sessionpb.TableStepKind_TABLE_STEP_KIND_COMPARED, step.GetKind())
	s.Equal("alice", step.GetSeatMemberId(), "the turner")
	s.Equal(int32(12), step.GetTotal(), "the cheat total")
	s.Require().Len(step.GetScores(), 2)
	s.Equal("bob", step.GetScores()[0].GetMemberId())
	s.Equal(int32(21), step.GetScores()[0].GetScore())
	s.Equal("watch", step.GetScores()[0].GetSource())
	s.Equal("passive", step.GetScores()[1].GetSource())
	s.Equal([]string{"bob"}, step.GetBeatenMemberIds())

	spotted := stepRow("id-02", "spotted", `{"kind":"spotted","seat":"alice","spotter":"bob","shareable":true}`)
	out, err = recordEventToProto(spotted)
	s.Require().NoError(err)
	s.True(out.GetTableStep().GetShareable())
	s.Equal("bob", out.GetTableStep().GetSpotterMemberId())

	fined := stepRow("id-03", "fined", `{"kind":"fined","seat":"bob","amount":25,"payee":"pot"}`)
	out, err = recordEventToProto(fined)
	s.Require().NoError(err)
	s.Equal(sessionpb.TableStepKind_TABLE_STEP_KIND_FINED, out.GetTableStep().GetKind())
	s.Equal(int32(25), out.GetTableStep().GetAmountCopper(), "a fine's coins ride amount_copper")
	s.Equal("pot", out.GetTableStep().GetPayee())
	for kind, want := range map[string]sessionpb.TableStepKind{
		"barred": sessionpb.TableStepKind_TABLE_STEP_KIND_BARRED, "unbarred": sessionpb.TableStepKind_TABLE_STEP_KIND_UNBARRED,
		"called_off": sessionpb.TableStepKind_TABLE_STEP_KIND_CALLED_OFF, "closed": sessionpb.TableStepKind_TABLE_STEP_KIND_CLOSED,
		"reopened": sessionpb.TableStepKind_TABLE_STEP_KIND_REOPENED,
	} {
		out, err = recordEventToProto(stepRow("id-04", kind, `{"kind":"`+kind+`","seat":"bob"}`))
		s.Require().NoError(err, kind)
		s.Equal(want, out.GetTableStep().GetKind(), kind)
	}
}
