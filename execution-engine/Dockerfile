FROM eclipse-temurin:21-jre
WORKDIR /app
RUN apt-get update && apt-get install -y --no-install-recommends curl && rm -rf /var/lib/apt/lists/*
ARG FRAMEWORK_COMMIT
LABEL ai.loomspan.framework.commit=${FRAMEWORK_COMMIT}
COPY target/loomspan-cloud-execution-engine-0.1.0-SNAPSHOT.jar execution-engine.jar
COPY --chmod=0555 src/main/docker/snapshot-readiness.sh /app/snapshot-readiness.sh
COPY --chmod=0555 src/main/docker/guard-launch.sh /app/guard-launch.sh
USER 10001:10001
ENTRYPOINT ["/app/guard-launch.sh"]
