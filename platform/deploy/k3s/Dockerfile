# Use the module directory after build-cloud --linux-images.
FROM debian:13-slim
ARG TARGETARCH
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates util-linux \
    && rm -rf /var/lib/apt/lists/*
COPY --chmod=0755 build/linux/${TARGETARCH}/loomspan-cloud /usr/local/bin/loomspan-cloud
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/loomspan-cloud"]
