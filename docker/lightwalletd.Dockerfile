# lightwalletd revision pinned by zkool2's regtest workflow.
FROM golang:1.25-bookworm AS builder

RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates \
        git \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src
RUN git init \
    && git remote add origin https://github.com/zecrocks/lightwalletd.git \
    && git fetch --depth 1 origin 09593edbee4ee68d47e5a53f8ce1c83514c4e8e6 \
    && git checkout --detach FETCH_HEAD

ENV CGO_ENABLED=0
RUN go build -o /out/lightwalletd .

FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && mkdir -p /var/lib/lightwalletd

COPY --from=builder /out/lightwalletd /usr/local/bin/lightwalletd

EXPOSE 9067

ENTRYPOINT ["/usr/local/bin/lightwalletd"]
CMD ["--help"]
