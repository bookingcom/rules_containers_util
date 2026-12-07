# rules_containers_util

A set of rules to operate on container images, such as extracting files or directories from a container image and making them available to Bazel actions.

## Installation

Add to your `MODULE.bazel`:

```starlark
bazel_dep(name = "rules_containers_util", version = "0.0.1")
```

The prebuilt `dockerfile_parser` toolchains are registered automatically. Users who want to build the tool from source instead can opt in via:

```starlark
containers = use_extension("@rules_containers_util//containers:extensions.bzl", "containers")
containers.toolchains(from_source = True)
```

## Usage

### List external Dockerfile images

The parser CLI outputs the Dockerfile AST by default. The `--external-images`
flag outputs a sorted JSON array of image references, deduplicated by literal
spelling.

```sh
dockerfile_parser --external-images --dockerfile Dockerfile
```

The distributed CLI parses this mode with its bundled stable BuildKit grammar,
regardless of the Dockerfile's `# syntax=` directive.

The list covers `FROM`, `COPY --from`, and `RUN --mount=...,from=...` across
all stages. When a literal `FROM` inherits a stage in the same Dockerfile, the
list also includes the sources used by its `ONBUILD COPY` and `ONBUILD RUN`
triggers. A stage without a local child defers its triggers to downstream builds.
The CLI skips external image metadata, local stage references, `scratch`, and
build-argument-dependent `FROM` values. It reports literal references supplied
by named build contexts as written.

### Extract a file or directory

```starlark
load("@rules_containers_util//containers:defs.bzl", "image_extract")

# Extract a single file
image_extract(
    name = "extracted_tool",
    file = "/usr/local/bin/tool",
    image = ":my_image",
)

# Extract a directory
image_extract(
    name = "extracted_data",
    directory = "/opt/data",
    image = ":my_image",
)

# Extract multiple files
image_extract(
    name = "extracted_files",
    files = {
        "/etc/app/config.txt": "config.txt",
        "/usr/local/bin/helper": "helper",
    },
    image = ":my_image",
)
```
