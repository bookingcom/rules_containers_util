package dockerfile

import (
	"slices"
	"strings"
	"testing"
)

func TestExternalImages(t *testing.T) {
	t.Parallel()

	const content = `
ARG BASE=unused-default:1
FROM ${BASE} AS configured
FROM --platform=$BUILDPLATFORM "alpine:3.20" AS build
FROM build AS derived
FROM scratch AS final
COPY --from=BUiLD /app /app
COPY --from=0 /app /configured
COPY --from=later /app /later
COPY --from="registry.example/helper:2" /app /helper
RUN --mount='type=bind,from=registry.example/assets:3,"source=/files,from=ignored",target=/data' \
    --mount=type=bind,from=BuIlD,target=/build \
    --mount=type=bind,from=0,target=/external \
    --mount=type=cache,target=/cache true
FROM alpine:3.20 AS later
`

	got, err := ExternalImages(strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"0", "alpine:3.20", "registry.example/assets:3", "registry.example/helper:2"}
	if !slices.Equal(got, want) {
		t.Errorf("ExternalImages = %v, want %v", got, want)
	}
}

func TestExternalImagesFromForwardAlias(t *testing.T) {
	t.Parallel()

	got, err := ExternalImages(strings.NewReader("FROM later AS first\nFROM scratch AS later\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"later"}; !slices.Equal(got, want) {
		t.Errorf("ExternalImages = %v, want %v", got, want)
	}
}

func TestExternalImagesRejectsEmptyFrom(t *testing.T) {
	t.Parallel()

	_, err := ExternalImages(strings.NewReader("FROM \"\"\n"))
	if err == nil || !strings.Contains(err.Error(), "empty base image") {
		t.Errorf("ExternalImages error = %v, want an empty base image error", err)
	}
}

func TestExternalImagesFromRequiresBuildArgument(t *testing.T) {
	t.Parallel()

	for _, base := range []string{`"${BASE:?required}"`, "${BASE:?required}", "${BASE?}"} {
		t.Run(base, func(t *testing.T) {
			t.Parallel()
			content := "ARG BASE=alpine:3.20\nFROM " + base + "\nCOPY --from=registry.example/helper:2 /a /b\n"
			got, err := ExternalImages(strings.NewReader(content))
			if err != nil {
				t.Fatal(err)
			}
			if want := []string{"registry.example/helper:2"}; !slices.Equal(got, want) {
				t.Errorf("ExternalImages = %v, want %v", got, want)
			}
		})
	}
}

func TestExternalImagesOnbuildTriggers(t *testing.T) {
	t.Parallel()

	const declaringStage = `
FROM alpine:3.20 AS base
ONBUILD COPY --from=registry.example/helper:2 /a /b
ONBUILD RUN --mount=type=bind,from=registry.example/assets:3,target=/data true
`

	for _, tt := range []struct {
		name  string
		child string
		want  []string
	}{
		{
			name: "deferred",
			want: []string{"alpine:3.20"},
		},
		{
			name:  "local child",
			child: "FROM base\n",
			want:  []string{"alpine:3.20", "registry.example/assets:3", "registry.example/helper:2"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ExternalImages(strings.NewReader(declaringStage + tt.child))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("ExternalImages = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestExternalImagesCopyImplicitStageIndex(t *testing.T) {
	t.Parallel()

	const content = `
FROM alpine:3.20
COPY --from=busybox:1.36 /bin/busybox /bin/first
COPY --from=1 /bin/busybox /bin/second
`

	got, err := ExternalImages(strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"alpine:3.20", "busybox:1.36"}; !slices.Equal(got, want) {
		t.Errorf("ExternalImages = %v, want %v", got, want)
	}
}

func TestExternalImagesRejectsInvalidCopySources(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name   string
		source string
		want   string
	}{
		{name: "negative index", source: "-1", want: "invalid stage index"},
		{name: "variable", source: "$BASE", want: "does not support variable expansion"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := ExternalImages(strings.NewReader("FROM scratch\nCOPY --from=" + tt.source + " /a /b\n"))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("ExternalImages error = %v, want %q", err, tt.want)
			}
		})
	}
}
