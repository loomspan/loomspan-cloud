package ai.loomspan.cloud.engine;

import ai.loomspan.api.SkillTemplate;
import ai.loomspan.cloud.engine.fixture.MilestoneExecutorConfiguration.MilestoneExecutor;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Primary;

import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Proxy;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.nio.file.Path;
import java.security.MessageDigest;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;

import static ai.loomspan.cloud.engine.InvocationTestEngine.CALLER;
import static ai.loomspan.cloud.engine.InvocationTestEngine.JSON;
import static ai.loomspan.cloud.engine.InvocationTestEngine.SKILL;
import static ai.loomspan.cloud.engine.InvocationTestEngine.invocation;
import static org.assertj.core.api.Assertions.assertThat;

class InvocationMultipartControllerTest {
    private static final String BOUNDARY = "loomspan-invocation-multipart-fixture";
    private static final String FILE_SKILL = "inspect-files";
    private static final String FILE_SCHEMA = """
            name: inspect-files
            description: Read files twice and report their digests
            executor: milestone-host:inspect-files
            input_schema:
              type: object
              properties:
                padding: {type: string}
                documents:
                  type: [array, 'null']
                  items:
                    type: object
                    properties:
                      label: {type: string}
                      attachment:
                        type: string
                        x-loomspan-attachment: {media_type: file, allowed_content_types: [application/octet-stream]}
            """;

    @Test
    void metadataOnlyMultipartUsesOrdinaryInvocation(@TempDir Path directory) throws Exception {
        try (var engine = new InvocationTestEngine(EngineClientIdentityTest.authorizedFixture(directory))) {
            engine.publishLeaf("first");
            var response = send(engine, FixturePart.request(invocation(SKILL, "{\"text\":\"ping\"}", CALLER, true)));
            assertThat(response.statusCode()).as(response.body()).isEqualTo(200);
            var body = JSON.readTree(response.body());
            assertThat(body.get("result").stringValue()).isEqualTo("first/ping");
            assertThat(body.path("executionView").path("sessionId").stringValue())
                    .isEqualTo(body.path("sessionId").stringValue()).isNotBlank();
        }
    }

    @Test
    void preparesMissingParentsAndReadsTheOriginalLargeFileTwice(@TempDir Path directory) throws Exception {
        try (var engine = new InvocationTestEngine(EngineClientIdentityTest.authorizedFixture(directory))) {
            publishFiles(engine);
            byte[] bytes = new byte[1_000_001];
            for (int i = 0; i < bytes.length; i++) {
                bytes[i] = (byte) i;
            }
            var file = new FixturePart("file", null, "filename*=UTF-8''pi%C3%A8ce.bin", "application/octet-stream", bytes);
            var response = send(engine, FixturePart.request(withFiles("{}", mappings("/documents/0/attachment"))), file);
            assertThat(response.statusCode()).as(response.body()).isEqualTo(200);
            var body = JSON.readTree(response.body());
            assertThat(body.path("result").stringValue()).isEqualTo(reads("pièce.bin", bytes));
            assertThat(body.path("sessionId").stringValue()).isNotBlank();
            assertThat(executions(engine)).isEqualTo(1);
        }
    }

    @Test
    void acceptsTwentyFiveFilesWithLargeMetadataAndLongFilename(@TempDir Path directory) throws Exception {
        try (var engine = new InvocationTestEngine(EngineClientIdentityTest.authorizedFixture(directory))) {
            publishFiles(engine);
            var documents = new ArrayList<String>();
            documents.add("LABEL:kept");
            var parts = new ArrayList<FixturePart>();
            var mappings = JSON.createArrayNode();
            for (int i = 1; i <= 25; i++) {
                String filename = (i == 1 ? "a".repeat(600) : "data-" + i) + ".bin";
                byte[] content = i == 25 ? new byte[0] : new byte[]{(byte) i};
                parts.add(FixturePart.binary("file-" + i, filename, content));
                documents.add(reads(filename, content));
            }
            for (int i = 25; i >= 1; i--) {
                mappings.addObject().put("part", "file-" + i).put("path", "/documents/" + i + "/attachment");
            }
            var input = JSON.createObjectNode().put("padding", "x".repeat(2_100_000));
            input.putArray("documents").addObject().put("label", "kept");
            parts.addFirst(FixturePart.request(withFiles(input.toString(), mappings.toString())));
            var response = send(engine, parts.toArray(FixturePart[]::new));
            assertThat(response.statusCode()).as(response.body()).isEqualTo(200);
            assertThat(JSON.readTree(response.body()).path("result").stringValue())
                    .isEqualTo(String.join("\n", documents));
            assertThat(executions(engine)).isEqualTo(1);
        }
    }

    @Test
    void rejectsMalformedEnvelopesAndImpossibleMappingsBeforeExecution(@TempDir Path directory) throws Exception {
        try (var engine = new InvocationTestEngine(EngineClientIdentityTest.authorizedFixture(directory))) {
            publishFiles(engine);
            var file = FixturePart.binary("file", "attachment.bin", new byte[]{0, 1, 2});
            var other = FixturePart.binary("other", "second.bin", new byte[]{3, 4, 5});
            var request = FixturePart.request(withFiles("{}", mappings("/documents/0/attachment")));
            assertRejected(engine.client.send(engine.request("invoke", "multipart/form-data",
                    HttpRequest.BodyPublishers.ofString("invalid multipart")), HttpResponse.BodyHandlers.ofString()),
                    "multipart", false);
            assertRejected(send(engine, file), "application/json multipart part", false);
            assertRejected(send(engine, request, request, file), "Duplicate multipart part named request", false);
            assertRejected(send(engine, new FixturePart("request", null, null, "text/plain", request.bytes()), file),
                    "application/json multipart part", false);
            assertRejected(send(engine, FixturePart.request("{"), file), "end-of-input", false);
            assertRejected(send(engine, request, file, file), "Duplicate multipart part named file", true);
            assertRejected(send(engine, request), "Missing or repeated multipart file reference", true);
            assertRejected(send(engine, request, file, other), "Unmapped multipart file part", true);
            assertRejected(send(engine, FixturePart.request(withFiles("{}", mappings("/documents/0/~2"))), file),
                    "Invalid JSON Pointer escape", true);
            assertRejected(send(engine, FixturePart.request(withFiles("{}", """
                    [{"part":"file","path":"/documents/0/attachment"},{"part":"other","path":"/documents/0/attachment"}]
                    """)), file, other), "Duplicate or overlapping", true);
            assertRejected(send(engine, FixturePart.request(withFiles("{\"documents\":42}", mappings("/documents/0/attachment"))), file),
                    "requires an object or array parent", true);
            for (String value : List.of("null", "\"existing value\"")) {
                var input = "{\"documents\":[{\"attachment\":" + value + "}]}";
                assertRejected(send(engine, FixturePart.request(withFiles(input, mappings("/documents/0/attachment"))), file),
                        "overwrites supplied input", true);
            }
            assertRejected(send(engine, FixturePart.request(withFiles("{}", mappings("/documents/1/attachment"))), file),
                    "leaves an array gap", true);
            assertThat(executions(engine)).isZero();
        }
    }

    @Test
    void ordinaryInvokeAdmitsReplacementPublishedAfterFilePreparation(@TempDir Path directory) throws Exception {
        try (var engine = new InvocationTestEngine(EngineClientIdentityTest.authorizedFixture(directory), AdmissionProbe.class)) {
            publishFiles(engine);
            var gate = engine.context.getBean(AdmissionGate.class);
            var parts = new FixturePart[]{FixturePart.request(withFiles("{}", mappings("/documents/0/attachment"))),
                    FixturePart.binary("file", "attachment.bin", new byte[]{1, 2, 3})};
            var response = engine.client.sendAsync(multipart(engine, parts), HttpResponse.BodyHandlers.ofString());
            try {
                assertThat(gate.prepared.await(10, TimeUnit.SECONDS)).isTrue();
                assertThat(gate.file).isInstanceOfSatisfying(InvocationMultipartInput.FileResource.class, resource -> {
                    assertThat(resource.getFilename()).isEqualTo("attachment.bin");
                    assertThat(resource.contentType()).isEqualTo("application/octet-stream");
                });
                engine.publish("replacement", "loomspan: {}", Map.of("loomspan/skills/inspect-files.yaml", """
                        name: inspect-files
                        description: Replacement with a scalar input
                        executor: milestone-host:echo-release
                        input_schema:
                          type: object
                          required: [documents]
                          properties:
                            documents: {type: string}
                        """), "60s");
            } finally {
                gate.released.countDown();
            }
            var finished = response.get(10, TimeUnit.SECONDS);
            assertThat(finished.statusCode()).as(finished.body()).isEqualTo(400);
            var error = JSON.readTree(finished.body());
            assertThat(error.path("issues").isArray()).isTrue();
            assertThat(error.path("issues").toString()).contains("documents");
            assertThat(gate.calls).hasValue(1);
            assertThat(executions(engine)).isZero();
        }
    }

    private static void publishFiles(InvocationTestEngine engine) throws Exception {
        engine.publish("files", "loomspan: {}", Map.of("loomspan/skills/inspect-files.yaml", FILE_SCHEMA), "60s");
    }

    @Test
    void deletionWitnessWaitsForHttpIngressBeforeFrameworkRegistration(@TempDir Path directory) throws Exception {
        try (var engine = new InvocationTestEngine(EngineClientIdentityTest.authorizedFixture(directory), AdmissionProbe.class)) {
            publishFiles(engine);
            var gate = engine.context.getBean(AdmissionGate.class);
            var parts = new FixturePart[]{FixturePart.request(withFiles("{}", mappings("/documents/0/attachment"))),
                    FixturePart.binary("file", "attachment.bin", new byte[]{1, 2, 3})};
            var response = engine.client.sendAsync(multipart(engine, parts), HttpResponse.BodyHandlers.ofString());
            try {
                assertThat(gate.prepared.await(10, TimeUnit.SECONDS)).isTrue();
                engine.publishDeletion("empty");
                var waiting = engine.deletionProbe("empty");
                assertThat(waiting.statusCode()).isEqualTo(200);
                assertThat(JSON.readTree(waiting.body()).path("namespaces")).anySatisfy(row -> {
                    assertThat(row.path("namespace").stringValue()).isEqualTo(InvocationTestEngine.NAMESPACE);
                    assertThat(row.path("publicationVersion").stringValue()).isEqualTo("empty");
                    assertThat(row.path("priorGenerationsDrained").booleanValue()).isTrue();
                });
                assertThat(waiting.headers().firstValue(EngineClientIdentityConfiguration.DELETION_READY)).isEmpty();
                assertThat(waiting.headers().firstValue(EngineClientIdentityConfiguration.DELETION_ACTIVITY_TAIL)).isEmpty();
                assertThat(send(engine, parts).statusCode()).isEqualTo(503);
            } finally {
                gate.released.countDown();
            }
            assertThat(response.get(10, TimeUnit.SECONDS).statusCode()).isBetween(400, 599);
            var ready = engine.deletionProbe("empty");
            assertThat(ready.statusCode()).isEqualTo(200);
            assertThat(ready.headers().firstValue(EngineClientIdentityConfiguration.DELETION_READY))
                    .contains(InvocationTestEngine.NAMESPACE + " " + InvocationTestEngine.CREATION_ID + " empty");
            assertThat(ready.headers().firstValue(EngineClientIdentityConfiguration.DELETION_ACTIVITY_TAIL)).contains("0");
            assertThat(engine.deletionProbe("other").headers().firstValue(EngineClientIdentityConfiguration.DELETION_READY)).isEmpty();
            assertThat(gate.calls).hasValue(1);
            assertThat(executions(engine)).isZero();
        }
    }

    private static int executions(InvocationTestEngine engine) {
        return engine.context.getBean(MilestoneExecutor.class).invocations();
    }

    private static String withFiles(String input, String mappings) {
        String ordinary = invocation(FILE_SKILL, input, CALLER, true);
        return ordinary.substring(0, ordinary.length() - 1) + ",\"files\":" + mappings + "}";
    }

    private static String mappings(String path) {
        return "[{\"part\":\"file\",\"path\":\"" + path + "\"}]";
    }

    private static String reads(String filename, byte[] content) throws Exception {
        String sha = HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(content));
        return filename + "|" + content.length + "|" + sha + "|" + content.length + "|" + sha;
    }

    private static void assertRejected(HttpResponse<String> response, String message, boolean hasView) {
        assertThat(response.statusCode()).as(response.body()).isEqualTo(400);
        assertThat(response.headers().firstValue("Content-Type")).hasValueSatisfying(
                value -> assertThat(value).startsWith("application/json"));
        var body = JSON.readTree(response.body());
        assertThat(body.path("message").stringValue()).contains(message);
        assertThat(body.has("sessionId")).isFalse();
        assertThat(body.has("executionView")).isEqualTo(hasView);
        if (hasView) {
            assertThat(body.path("executionView").isNull()).isTrue();
        }
    }

    private static HttpResponse<String> send(InvocationTestEngine engine, FixturePart... parts) throws Exception {
        return engine.client.send(multipart(engine, parts), HttpResponse.BodyHandlers.ofString());
    }

    private static HttpRequest multipart(InvocationTestEngine engine, FixturePart... parts) {
        var chunks = new ArrayList<HttpRequest.BodyPublisher>();
        for (var part : parts) {
            var headers = "--" + BOUNDARY + "\r\n"
                    + "Content-Disposition: form-data; name=\"" + part.name() + "\""
                    + (part.filename() == null ? "" : "; filename=\"" + part.filename() + "\"")
                    + (part.extendedFilename() == null ? "" : "; " + part.extendedFilename()) + "\r\n"
                    + "Content-Type: " + part.contentType() + "\r\n\r\n";
            chunks.add(HttpRequest.BodyPublishers.ofString(headers));
            chunks.add(HttpRequest.BodyPublishers.ofByteArray(part.bytes()));
            chunks.add(HttpRequest.BodyPublishers.ofString("\r\n"));
        }
        chunks.add(HttpRequest.BodyPublishers.ofString("--" + BOUNDARY + "--\r\n"));
        return engine.request("invoke", "multipart/form-data; boundary=" + BOUNDARY,
                HttpRequest.BodyPublishers.concat(chunks.toArray(HttpRequest.BodyPublisher[]::new)));
    }

    private record FixturePart(String name, String filename, String extendedFilename, String contentType, byte[] bytes) {
        static FixturePart request(String request) {
            return new FixturePart("request", null, null, "application/json", request.getBytes(StandardCharsets.UTF_8));
        }

        static FixturePart binary(String name, String filename, byte[] bytes) {
            return new FixturePart(name, filename, null, "application/octet-stream", bytes);
        }
    }

    @TestConfiguration(proxyBeanMethods = false)
    static class AdmissionProbe {
        @Bean
        AdmissionGate admissionGate() {
            return new AdmissionGate();
        }

        @Bean
        @Primary
        SkillTemplate observedTemplate(@Qualifier("skillTemplate") SkillTemplate delegate, AdmissionGate gate) {
            return (SkillTemplate) Proxy.newProxyInstance(SkillTemplate.class.getClassLoader(),
                    new Class<?>[]{SkillTemplate.class}, (proxy, method, args) -> {
                        if ("invoke".equals(method.getName())) {
                            gate.calls.incrementAndGet();
                            var input = (Map<?, ?>) args[2];
                            gate.file = ((Map<?, ?>) ((List<?>) input.get("documents")).getFirst()).get("attachment");
                            gate.prepared.countDown();
                            if (!gate.released.await(10, TimeUnit.SECONDS)) {
                                throw new IllegalStateException("Timed out waiting for test publication");
                            }
                        }
                        try {
                            return method.invoke(delegate, args);
                        } catch (InvocationTargetException failure) {
                            throw failure.getCause();
                        }
                    });
        }
    }

    static final class AdmissionGate {
        private final CountDownLatch prepared = new CountDownLatch(1);
        private final CountDownLatch released = new CountDownLatch(1);
        private final AtomicInteger calls = new AtomicInteger();
        private Object file;
    }
}
