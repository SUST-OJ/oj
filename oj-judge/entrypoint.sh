#!/bin/sh
set -e

CGROUP_ROOT="/sys/fs/cgroup"
MANAGER_CGROUP="$CGROUP_ROOT/manager"

# 1. Create the manager cgroup
mkdir -p "$MANAGER_CGROUP"

# 2. Move ALL existing processes from the root cgroup into the manager cgroup
if [ -f "$CGROUP_ROOT/cgroup.procs" ]; then
    while IFS= read -r pid; do
        # Ignore empty lines
        if [ -n "$pid" ]; then
            echo "$pid" > "$MANAGER_CGROUP/cgroup.procs" 2>/dev/null || true
        fi
    done < "$CGROUP_ROOT/cgroup.procs"
fi

# 3. Now that root is empty, enable the controllers for child cgroups
echo "+cpu +memory +cpuset +pids" > "$CGROUP_ROOT/cgroup.subtree_control"

# 4. Hand over execution to your Rust Judge Server
exec "$@"
