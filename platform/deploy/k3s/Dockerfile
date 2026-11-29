# Use the module directory as the context after building its pinned Linux binary.
FROM debian:13-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates util-linux \
    && rm -rf /var/lib/apt/lists/*
COPY --chmod=0755 build/loomspan-cloud /usr/local/bin/loomspan-cloud
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/loomspan-cloud"]
