"""Compare the same two fulfillment queries in independent Go modules."""
import os
from pathlib import Path
import re
from shutil import copy, copytree
from subprocess import run
from tempfile import TemporaryDirectory

here = Path(__file__).resolve().parent
repo = here.parents[1]
rpc_file = Path("fulfillment/v1/fulfillment.proto")
fixture = repo / "proto/testdata" / rpc_file
tests = (repo / "internal/cli/testdata/fulfillment/composition_test.go").read_text()
tests = tests.replace("shipping/internal/biz", "shipping/components")
start, end = tests.index("func ports()"), tests.index("func TestChainedReads")
handlers = """package integration
import (
    "context"
    pb "example.org/shipping/api/fulfillment/v1"
    parts "example.org/shipping/components"
)
""" + tests[start:end]


def lines(path):
    return sum(bool(line.strip()) for line in path.read_text().splitlines())


with TemporaryDirectory() as directory:
    tmp = Path(directory).resolve()
    model, app = tmp / "model", tmp / "app"
    run(["go", "build", "-o", tmp / "sf", "./cmd/sf"], cwd=repo, check=True)
    os.environ["PATH"] = str(tmp) + os.pathsep + os.environ["PATH"]
    (model / "proto/api" / rpc_file.parent).mkdir(parents=True)
    copy(fixture, model / "proto/api" / rpc_file)
    (model / "sf.yaml").write_text("name: shipping\ngo_module: example.org/shipping\n")
    (model / "schema/bindings").mkdir(parents=True)
    (model / "schema/bindings/app.yaml").write_text("application: Application\n")
    run(["sf", "generate", "--out", app], cwd=model, check=True)

    # Strip only the two compose options from Buf's canonical fixture layout.
    common = tmp / "common.proto"
    copy(fixture, common)
    run(["buf", "format", "-w", common], cwd=tmp, check=True)
    source = common.read_text()
    base, count = re.subn(r"^        compose: \{\n.*?^        \}\n", "", source, flags=re.M | re.S)
    calls = re.findall(r'"(fulfillment\.v1\.\w+\.\w+)"', source)
    if count != 2 or len(calls) != 5 or len(set(calls)) != 5:
        raise ValueError("review the comparison after changing the fulfillment fixture")
    common.write_text(base)
    run(["buf", "format", "-w", common], cwd=tmp, check=True)
    needs = "needs: {rpc: [" + ", ".join(f'"{rpc}"' for rpc in calls) + "]}\n"
    manual = base.replace("behavior:", needs + "behavior:", 1)

    totals = []
    for side, schema in [("A", manual), ("B", source)]:
        host = tmp / side
        (host / "integration").mkdir(parents=True)
        for name in ["go.mod", "go.sum", "buf.yaml", "buf.lock"]:
            copy(app / name, host)
        for name in ["api/sf/arch", "proto/third_party"]:
            copytree(app / name, host / name)
        proto = host / "proto/api" / rpc_file
        proto.parent.mkdir(parents=True)
        proto.write_text(schema)
        run(["buf", "format", "-w", "proto/api"], cwd=host, check=True)
        (host / "buf.gen.yaml").write_text("""version: v2
plugins:
  - {local: protoc-gen-go, out: api, opt: paths=source_relative}
  - {local: [sf, _plugin, template], out: components, strategy: all, opt: [preset=go-effects]}
  - {local: [sf, _plugin, template], out: components, strategy: all, opt: [preset=go-fsm]}
""")
        run(["buf", "generate", "proto/api"], cwd=host, check=True)
        glue = host / "components/manual.go"
        if side == "A":
            copy(here / "testdata/manual.go", glue)
            run(["gofmt", "-w", glue], check=True)
        shared = host / "integration/handlers.go"
        shared.write_text(handlers)
        (host / "integration/composition_test.go").write_text(tests[:start] + tests[end:])
        run(["gofmt", "-w", "integration"], cwd=host, check=True)
        run(["go", "mod", "tidy"], cwd=host, check=True)
        run(["go", "test", "-race", "-count=3", "./..."], cwd=host, check=True)
        counts = [lines(common), lines(shared), lines(proto) - lines(common), lines(glue) if glue.exists() else 0]
        totals.append(sum(counts))
        print(side, "common proto, handlers, extra proto, manual Go:", *counts, "total:", sum(counts), flush=True)

    for name in ["go.mod", "go.sum", "integration/handlers.go", "integration/composition_test.go"]:
        if (tmp / "A" / name).read_bytes() != (tmp / "B" / name).read_bytes():
            raise ValueError(f"comparison inputs differ: {name}")
    print("Nonblank lines saved:", totals[0] - totals[1])
