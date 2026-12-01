# zkool_graphql from the zkool2 commit Cake Wallet depends on.
FROM rust:1.99-bookworm AS builder

RUN apt-get update && apt-get install -y --no-install-recommends \
        build-essential \
        ca-certificates \
        clang \
        cmake \
        git \
        libclang-dev \
        perl \
        pkg-config \
        protobuf-compiler \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src
RUN git init \
    && git remote add origin https://github.com/cake-tech/zkool2.git \
    && git fetch --depth 1 origin cb3e96f10e58a8fc8632b40636a0c64aa21fb653 \
    && git checkout --detach FETCH_HEAD

ENV RUSTFLAGS='--cfg zcash_unstable="nu7"'
RUN cargo build --release --bin zkool_graphql \
        --no-default-features \
        --features graphql,bundled-sapling-params \
        --manifest-path rust/Cargo.toml

FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && mkdir -p /data

COPY --from=builder /src/target/release/zkool_graphql /usr/local/bin/zkool_graphql

ENV HOME=/data
EXPOSE 8000

ENTRYPOINT ["/usr/local/bin/zkool_graphql"]
CMD ["--help"]
