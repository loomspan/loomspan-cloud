package ai.loomspan.internal.observability.web;

import ai.loomspan.internal.core.FinalizedTraceArtifact;
import ai.loomspan.internal.core.TraceOutcome;
import ai.loomspan.internal.core.TracePersistencePolicy;
import ai.loomspan.internal.observability.ObservabilityActivationCoordinator;
import ai.loomspan.internal.serialization.LoomspanJacksonCodecs;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.Timeout;
import org.junit.jupiter.api.io.TempDir;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.SpringBootConfiguration;
import org.springframework.boot.autoconfigure.EnableAutoConfiguration;
import org.springframework.boot.security.autoconfigure.SecurityAutoConfiguration;
import org.springframework.boot.security.autoconfigure.UserDetailsServiceAutoConfiguration;
import org.springframework.boot.security.autoconfigure.web.servlet.ServletWebSecurityAutoConfiguration;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.test.annotation.DirtiesContext;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;

import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.TimeUnit;

import static org.assertj.core.api.Assertions.assertThat;

@SpringBootTest(
        classes = ConsoleKnownRunSmokeTest.TestApplication.class,
        webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT,
        properties = {
                "server.address=127.0.0.1",
                "server.shutdown=immediate",
                "loomspan.observability.enabled=true",
                "loomspan.skills.locations=classpath:/observability-test/*.yaml",
                "loomspan.connections.local.driver=openai",
                "loomspan.connections.local.api-key=unused-smoke-key",
                "loomspan.connections.local.base-url=http://127.0.0.1:1/v1",
                "loomspan.models.test.connection=local",
                "loomspan.models.test.provider-model=test-model"
        })
@DirtiesContext
class ConsoleKnownRunSmokeTest
{
    private static final String KEY = UUID.randomUUID().toString().replace("-", "");
    private static final String TRACE = "trace-single-attempt-success";
    private static final String SESSION = "session-single-attempt-success";

    @LocalServerPort
    int port;

    @Autowired
    ObservabilityActivationCoordinator activation;

    @TempDir
    Path output;

    @DynamicPropertySource
    static void configureTargetKey(DynamicPropertyRegistry properties)
    {
        properties.add("loomspan.observability.auth.api-key", () -> KEY);
    }

    @Test
    @Timeout(value = 120, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
    void consoleShowsPinnedKnownRun() throws Exception
    {
        Path fixture = Path.of("loomspan-console-fixtures/traces/single-attempt-success.ndjson").toAbsolutePath();
        var completion = LoomspanJacksonCodecs.defaults().schemaTree().readTree(Files.readAllLines(fixture).getLast());
        assertThat(completion.path("recordType").asString()).isEqualTo("TRACE_COMPLETED");
        var timestamp = completion.path("timestamp").decimalValue();
        Instant finalizedAt = Instant.ofEpochSecond(0, timestamp.movePointRight(9).longValueExact());
        activation.runtime().orElseThrow().traces().publish(new FinalizedTraceArtifact(
                TRACE, SESSION, "default:test-entry", TRACE, "default", Map.of("default", TRACE),
                TraceOutcome.SUCCEEDED, finalizedAt, fixture, Files.size(fixture),
                TracePersistencePolicy.ALWAYS, null));

        String webDirectory = System.getenv("LOOMSPAN_CONSOLE_SMOKE_WEB");
        assertThat(webDirectory).as("Console web directory").isNotBlank();
        Path log = output.resolve("playwright.log");
        var playwright = new ProcessBuilder("node", "node_modules/@playwright/test/cli.js",
                "test", "--config", "playwright.framework.config.ts")
                .directory(Path.of(webDirectory).toFile())
                .redirectErrorStream(true)
                .redirectOutput(log.toFile());
        playwright.environment().put("LOOMSPAN_CONSOLE_SMOKE_TARGET", "http://127.0.0.1:" + port);
        playwright.environment().put("LOOMSPAN_CONSOLE_SMOKE_TARGET_KEY", KEY);
        Process browser = playwright.start();
        try
        {
            assertThat(browser.waitFor(90, TimeUnit.SECONDS)).as("Playwright finished").isTrue();
            System.out.print(Files.readString(log));
            assertThat(browser.exitValue()).as("Playwright result").isZero();
        }
        finally
        {
            List<ProcessHandle> children = browser.descendants().toList();
            for (ProcessHandle child : children.reversed())
            {
                child.destroyForcibly();
            }
            if (browser.isAlive())
            {
                browser.destroyForcibly();
                browser.waitFor(10, TimeUnit.SECONDS);
            }
        }
    }

    @SpringBootConfiguration
    @EnableAutoConfiguration(exclude = {SecurityAutoConfiguration.class,
            UserDetailsServiceAutoConfiguration.class, ServletWebSecurityAutoConfiguration.class},
            excludeName = "org.springframework.boot.security.autoconfigure.actuate.web.servlet.ManagementWebSecurityAutoConfiguration")
    static class TestApplication
    {
    }
}
