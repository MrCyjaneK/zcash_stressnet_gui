# Zebra v6.2.1 with the internal miner, the revision zkool2 uses to mine regtest.
FROM rust:1.91-bookworm AS builder

RUN apt-get update && apt-get install -y --no-install-recommends \
        build-essential \
        ca-certificates \
        clang \
        cmake \
        git \
        libclang-dev \
        pkg-config \
        protobuf-compiler \
    && rm -rf /var/lib/apt/lists/*

RUN cargo install --locked \
        --git https://github.com/ZcashFoundation/zebra \
        --tag v6.2.1 \
        --features internal-miner \
        zebrad

FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates \
        curl \
    && rm -rf /var/lib/apt/lists/* \
    && mkdir -p /var/lib/zebra/state /etc/zebra

COPY --from=builder /usr/local/cargo/bin/zebrad /usr/local/bin/zebrad
COPY zebra.toml /etc/zebra/zebrad.toml

ENV HOME=/var/lib/zebra

EXPOSE 18232

ENTRYPOINT ["zebrad"]
CMD ["-c", "/etc/zebra/zebrad.toml", "start"]
