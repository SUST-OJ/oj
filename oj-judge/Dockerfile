FROM ubuntu:24.04

# Avoid interactive prompts during package installation
ENV DEBIAN_FRONTEND=noninteractive

# Install dependencies, compilers and runtime environments
RUN apt-get update && apt-get install -y \
    build-essential \
    openjdk-17-jdk \
    python3 \
    golang-go \
    ca-certificates \
    curl \
    git \
    && rm -rf /var/lib/apt/lists/*

# Install Rust via rustup to get the latest stable version (supports edition 2024)
RUN curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh -s -- -y && chmod 755 /root
ENV PATH="/root/.cargo/bin:${PATH}"

WORKDIR /app

# Copy the ssandbox library (which is in the parent directory of oj-judge)
COPY ssandbox /app/ssandbox

# Copy the judge microservice source
COPY oj-judge /app/oj-judge

WORKDIR /app/oj-judge

# Build the judge server in release mode using cache mounts
RUN --mount=type=cache,target=/app/oj-judge/target \
    --mount=type=cache,target=/root/.cargo/registry \
    cargo build --release && \
    cp /app/oj-judge/target/release/oj-judge /app/oj-judge/oj-judge

# Copy and set up the entrypoint script
COPY oj-judge/entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh

# Run the judge server using the entrypoint to handle cgroups
ENTRYPOINT ["/entrypoint.sh"]
CMD ["/app/oj-judge/oj-judge"]
