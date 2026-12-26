module github.com/KirkDiggler/rpg-api

go 1.27.0

require (
	github.com/KirkDiggler/rpg-api-protos/gen/go v0.0.0-20261217224849-1fd3f2d00465
	github.com/KirkDiggler/rpg-toolkit/core v0.12.2
	github.com/KirkDiggler/rpg-toolkit/dice v0.3.3
	github.com/KirkDiggler/rpg-toolkit/events v0.6.4
	github.com/KirkDiggler/rpg-toolkit/mind/behavior v0.34.2
	github.com/KirkDiggler/rpg-toolkit/mind/machine v0.4.1
	github.com/KirkDiggler/rpg-toolkit/npc v0.2.1
	github.com/KirkDiggler/rpg-toolkit/play/clock v0.2.0
	github.com/KirkDiggler/rpg-toolkit/play/intel v0.5.0
	github.com/KirkDiggler/rpg-toolkit/play/interrupt v0.1.0
	github.com/KirkDiggler/rpg-toolkit/play/record v0.4.0
	github.com/KirkDiggler/rpg-toolkit/rpgerr v0.1.3
	github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e v0.325.2-0.20261226035549-af76b1ccd143
	github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter v0.348.4-0.20261226041140-a89311aa4eb0
	github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/resolution v0.115.3-0.20261226043830-0b78dfbc8989
	github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session v0.301.2-0.20261226044831-9bd835e1b142
	github.com/KirkDiggler/rpg-toolkit/tools/spatial v0.17.0
	github.com/KirkDiggler/rpg-toolkit/world v0.4.3
	github.com/alicebob/miniredis/v2 v2.35.0
	github.com/google/uuid v1.6.0
	github.com/grpc-ecosystem/go-grpc-middleware/v2 v2.3.2
	github.com/oklog/ulid/v2 v2.1.1
	github.com/redis/go-redis/v9 v9.11.0
	github.com/spf13/cobra v1.9.1
	github.com/stretchr/testify v1.12.1
	github.com/testcontainers/testcontainers-go v0.40.0
	github.com/testcontainers/testcontainers-go/modules/redis v0.40.0
	go.uber.org/mock v0.6.0
	google.golang.org/grpc v1.86.0
	google.golang.org/protobuf v1.36.12
	gopkg.in/yaml.v3 v3.0.1
)

require (
	dario.cat/mergo v1.0.2 // indirect
	github.com/Azure/go-ansiterm v0.0.0-20210617225240-d185dfc1b5a1 // indirect
	github.com/KirkDiggler/rpg-toolkit/game v0.1.0 // indirect
	github.com/KirkDiggler/rpg-toolkit/mechanics/effects v0.9.2-0.20261225153821-75a20fc74770 // indirect
	github.com/KirkDiggler/rpg-toolkit/mechanics/resources v0.3.1 // indirect
	github.com/KirkDiggler/rpg-toolkit/mind/perception v0.4.0 // indirect
	github.com/KirkDiggler/rpg-toolkit/play/game v0.6.0 // indirect
	github.com/KirkDiggler/rpg-toolkit/play/pieces v0.1.0 // indirect
	github.com/Microsoft/go-winio v0.6.2 // indirect
	github.com/cenkalti/backoff/v4 v4.3.0 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/containerd/errdefs v1.0.0 // indirect
	github.com/containerd/errdefs/pkg v0.3.0 // indirect
	github.com/containerd/log v0.1.0 // indirect
	github.com/containerd/platforms v0.2.1 // indirect
	github.com/cpuguy83/dockercfg v0.3.2 // indirect
	github.com/cyberphone/json-canonicalization v0.0.0-20241213102144-19d51d7fe467 // indirect
	github.com/dgryski/go-rendezvous v0.0.0-20200823014737-9f7001d12a5f // indirect
	github.com/distribution/reference v0.6.0 // indirect
	github.com/docker/docker v28.5.1+incompatible // indirect
	github.com/docker/go-connections v0.6.0 // indirect
	github.com/docker/go-units v0.5.0 // indirect
	github.com/ebitengine/purego v0.8.4 // indirect
	github.com/felixge/httpsnoop v1.1.0 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/go-ole/go-ole v1.2.6 // indirect
	github.com/grpc-ecosystem/grpc-gateway/v2 v2.27.5 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/klauspost/compress v1.18.0 // indirect
	github.com/kr/text v0.2.0 // indirect
	github.com/lufia/plan9stats v0.0.0-20211012122336-39d0f177ccd0 // indirect
	github.com/magiconair/properties v1.8.10 // indirect
	github.com/mdelapenya/tlscert v0.2.0 // indirect
	github.com/moby/docker-image-spec v1.3.1 // indirect
	github.com/moby/go-archive v0.1.0 // indirect
	github.com/moby/patternmatcher v0.6.0 // indirect
	github.com/moby/sys/sequential v0.6.0 // indirect
	github.com/moby/sys/user v0.4.0 // indirect
	github.com/moby/sys/userns v0.1.0 // indirect
	github.com/moby/term v0.5.0 // indirect
	github.com/morikuni/aec v1.0.0 // indirect
	github.com/opencontainers/go-digest v1.0.0 // indirect
	github.com/opencontainers/image-spec v1.1.1 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/power-devops/perfstat v0.0.0-20210106213030-5aafc221ea8c // indirect
	github.com/shirou/gopsutil/v4 v4.25.6 // indirect
	github.com/sirupsen/logrus v1.9.3 // indirect
	github.com/spf13/pflag v1.0.6 // indirect
	github.com/tklauser/go-sysconf v0.3.12 // indirect
	github.com/tklauser/numcpus v0.6.1 // indirect
	github.com/yuin/gopher-lua v1.1.1 // indirect
	github.com/yusufpapurcu/wmi v1.2.4 // indirect
	go.opentelemetry.io/auto/sdk v1.2.1 // indirect
	go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp v0.69.0 // indirect
	go.opentelemetry.io/otel v1.47.0 // indirect
	go.opentelemetry.io/otel/log v1.47.0 // indirect
	go.opentelemetry.io/otel/metric v1.47.0 // indirect
	go.opentelemetry.io/otel/trace v1.47.0 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/crypto v0.57.0 // indirect
	golang.org/x/net v0.60.0 // indirect
	golang.org/x/sys v0.48.0 // indirect
	golang.org/x/text v0.42.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260921155816-b14227669459 // indirect
)
