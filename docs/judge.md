# Judge and sandbox

The judge (`oj-judge`) turns a submission into a verdict. It never runs user code directly: compilation, execution and custom checkers all run inside [`ssandbox`](https://github.com/mdgaziur/ssandbox).

## How a submission is judged

1. **Receive.** The worker consumes `{problem_id, submission_id}` from the RabbitMQ `submissions` queue. A semaphore limits concurrency to `available_parallelism - 1` (minimum 1).
2. **Fetch.** It downloads the submission, the problem's time and memory limits, the ordered testcase list and the optional custom checker from the backend. Every request carries the `X-Judge-Server-Secret` header.
3. **Prepare.** It loads `containers/<language>/container.json` and writes the source to a fresh build directory. For Java, if the code declares `class Main`, the source file and commands switch from `Solution` to `Main`.
4. **Compile.** It runs `compile_cmd` in the sandbox with a 30-second limit and 1 GB of memory. A non-zero exit gives `CE`, with the compiler output saved as the submission status.
5. **Run.** For each testcase, in serial order, it downloads the input and expected output, then runs `run_cmd` with the input on stdin and the problem's limits applied.
6. **Check.** It maps the sandbox result to `TLE`, `MLE` or `RE`. Otherwise it compares the output with the default checker or the problem's custom checker to get `AC` or `WA`.
7. **Report.** It posts each testcase result as it finishes. After the first non-`AC` testcase it reports the rest as `SK` and stops.
8. **Finish.** It sets the final verdict and status, then acknowledges the message. If something goes wrong in the judge itself, the submission is marked `SE`.

## Verdicts

| Verdict | Meaning |
|---|---|
| `AC` | Accepted |
| `WA` | Wrong answer |
| `TLE` | Time limit exceeded |
| `MLE` | Memory limit exceeded |
| `RE` | Runtime error (non-zero exit or killed by a signal) |
| `CE` | Compilation error |
| `SE` | System error (a problem in the judge, not in the submission) |
| `SK` | Skipped because an earlier testcase failed |
| `PENDING` | Waiting in the queue or being judged |

## Default checker

The default checker compares the output line by line. Trailing whitespace on each line and trailing blank lines are ignored; everything else, including leading whitespace, must match exactly.

## Custom checkers

A problem can have a custom checker written in C/C++ or Python. The judge compiles C/C++ checkers on the host with `g++ -O3 -std=c++20` (`gcc` for C), then runs the checker inside the sandbox with a 10-second limit and 256 MB of memory:

```
checker <input> <user_output> <expected_output>
```

| Argument | Path inside the sandbox |
|---|---|
| Test input | `/app/input.txt` |
| Contestant's output | `/app/user_output.txt` |
| Expected output | `/app/expected.txt` (empty if the testcase has no output file) |

Exit with status `0` to accept and any other status to reject. Whatever the checker prints to stderr (or stdout, if stderr is empty) is shown to the user as feedback.

A minimal C++ checker that accepts answers within an absolute error of 1e-6:

```cpp
#include <cmath>
#include <cstdio>
#include <fstream>

int main(int argc, char** argv) {
    std::ifstream out(argv[2]), ans(argv[3]);
    double got, want;
    if (!(out >> got)) { std::fprintf(stderr, "no output"); return 1; }
    ans >> want;
    if (std::fabs(got - want) > 1e-6) {
        std::fprintf(stderr, "expected %.9f, got %.9f", want, got);
        return 1;
    }
    std::fprintf(stderr, "ok");
    return 0;
}
```

## Language definitions

Each language is defined in `oj-judge/containers/<name>/container.json`:

```json
{
  "name": "cpp",
  "compile_cmd": ["/usr/bin/g++", "-O3", "/app/solution.cpp", "-o", "/app/solution"],
  "run_cmd": ["/app/solution"],
  "source_file": "solution.cpp",
  "read_only_root": true,
  "copy_dirs": ["/usr", "/lib", "/bin", "/lib64", "/etc", "/sbin"]
}
```

| Field | Description |
|---|---|
| `name` | Language identifier |
| `compile_cmd` | Command that compiles (or byte-compiles or syntax-checks) the source. The build directory is mounted at `/app`. |
| `run_cmd` | Command that runs the program. The testcase input arrives on stdin. |
| `source_file` | File name the submission is written to inside `/app` |
| `read_only_root` | Mount the sandbox root filesystem read-only (default `true`) |
| `copy_dirs` | Host directories bind-mounted into the sandbox root, for toolchains and shared libraries |
| `env` | Optional extra environment variables |

The toolchains themselves are installed in the judge image (`oj-judge/Dockerfile`): GCC/G++, OpenJDK 17, Python 3, Go and Rust.

### Adding a language

1. Install the compiler or runtime in `oj-judge/Dockerfile`.
2. Add `oj-judge/containers/<name>/container.json`.
3. If the name the backend sends differs from the directory name, map it in `Config::load_container_config` in `oj-judge/src/config.rs`.
4. Add a migration in `oj-back/migrations` that extends the `prog_language` enum, and add the value to `validLanguages` in `oj-back/controllers/v1/submissions/submissions.go` and the `ProgLanguage` model.
5. Add the language to the frontend's language pickers and syntax-highlighting map.

## Sandbox internals

`ssandbox` must run as root. Inside the judge container, `entrypoint.sh` moves every existing process into a `manager` cgroup and enables the `cpu`, `memory`, `cpuset` and `pids` controllers for child cgroups. That's why the judge container runs `privileged` with cgroups v2.

For each run, the sandbox:

- creates a cgroup with `memory.max`, `cpu.max` and `pids.max` set
- unshares the mount, PID, network, IPC and UTS namespaces, so there's no network access
- mounts a tmpfs root, bind-mounts `copy_dirs` (read-only when `read_only_root` is set) and the build directory at `/app`, then calls `pivot_root`
- sets `RLIMIT_FSIZE` to cap output size and disables core dumps
- installs a seccomp allow-list (x86_64 only; on other architectures, strict mode is skipped with a warning)
- kills the process with `SIGKILL` once it passes its wall-clock time limit

## Scaling

Workers are stateless: add replicas to consume the queue faster. In production the judge runs on a dedicated node pool (`role=judge` taint and toleration) so judging doesn't compete with the web tier for CPU, which keeps timing measurements stable. See [deployment.md](deployment.md).
