package ai.loomspan.cloud.engine.fixture;

import ai.loomspan.api.ExecutionConfiguration;
import ai.loomspan.api.NamespaceVisibility;
import ai.loomspan.api.SkillExecutor;
import ai.loomspan.api.SkillReloader;
import ai.loomspan.api.extensions.v1.SkillExecutorInvocation;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.SmartLifecycle;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Import;
import org.springframework.context.annotation.Profile;
import org.springframework.core.io.Resource;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.List;
import java.util.Map;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;

@Configuration(proxyBeanMethods = false)
@Profile("milestone-fixture")
@Import({MilestoneInvocationEvidence.class, MilestonePublicationEvidence.class})
public class MilestoneExecutorConfiguration {
    @Bean
    public MilestoneExecutor milestoneExecutor() {
        return new MilestoneExecutor();
    }

    @Bean
    @ConditionalOnProperty(name = "loomspan.milestone.phase-two-lifecycle", havingValue = "true")
    MilestoneWorkedExecutor milestoneWorkedExecutor() {
        return new MilestoneWorkedExecutor();
    }

    @Bean
    SmartLifecycle milestoneHostGeneration(SkillReloader reloader,
                                           @Value("${loomspan.milestone.phase-two-lifecycle:false}") boolean worked) {
        return new SmartLifecycle() {
            private boolean running;

            @Override
            public void start() {
                try (var candidate = reloader.prepare("milestone-host", List.of(),
                        new ExecutionConfiguration(worked
                                ? "loomspan: {executor-config: {milestone-host: {targets: {}}}}"
                                : "loomspan: {}"),
                        NamespaceVisibility.PUBLIC, Map.of())) {
                    reloader.publish(candidate);
                }
                running = true;
            }

            @Override
            public int getPhase() {
                return 0;
            }

            @Override
            public void stop() {
                running = false;
            }

            @Override
            public boolean isRunning() {
                return running;
            }
        };
    }

    public static class MilestoneExecutor {
        private final AtomicInteger invocations = new AtomicInteger();

        public int invocations() {
            return invocations.get();
        }

        @SkillExecutor(namespace = "milestone-host", name = "echo-release")
        public String echo(SkillExecutorInvocation invocation) {
            invocations.incrementAndGet();
            var text = (String) invocation.input().get("text");
            if ("fail".equals(text)) {
                throw new IllegalStateException("Milestone executor received fail");
            }
            if ("slow".equals(text) || "cancel-caller".equals(text)) {
                System.out.println("MILESTONE_EXECUTOR_STARTED " + text);
                try {
                    Thread.sleep("slow".equals(text) ? 33_000 : 1_000);
                } catch (InterruptedException interrupted) {
                    Thread.currentThread().interrupt();
                    throw new IllegalStateException("Milestone executor interrupted", interrupted);
                }
            }
            if (text.length() == 20_971_484 && text.chars().allMatch(ch -> ch == 'x')) {
                text = "large";
            }
            if ("cancel-caller".equals(text)) {
                System.out.println("MILESTONE_EXECUTOR_COMPLETED cancel-caller");
            }
            return invocation.skillConfig().get("release") + "/" + text;
        }

        @SkillExecutor(namespace = "milestone-host", name = "inspect-files")
        public String inspectFiles(SkillExecutorInvocation invocation) throws IOException, NoSuchAlgorithmException {
            int count = invocations.incrementAndGet();
            System.out.println("MILESTONE_FILE_EXECUTED " + count);
            var documents = (List<?>) invocation.input().get("documents");
            var reports = new ArrayList<String>(documents.size());
            for (Object document : documents) {
                var fields = (Map<?, ?>) document;
                if (fields.get("attachment") instanceof Resource file) {
                    reports.add(file.getFilename() + "|" + readFile(file) + "|" + readFile(file));
                } else {
                    reports.add("LABEL:" + fields.get("label"));
                }
            }
            return String.join("\n", reports);
        }

        private static String readFile(Resource file) throws IOException, NoSuchAlgorithmException {
            try (var stream = file.getInputStream()) {
                byte[] bytes = stream.readAllBytes();
                return bytes.length + "|" + HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(bytes));
            }
        }
    }

    static class MilestoneWorkedExecutor {
        @SkillExecutor(namespace = "milestone-host", name = "http", config = "targets")
        public String readRecord(SkillExecutorInvocation invocation) throws IOException, InterruptedException {
            var config = invocation.skillConfig();
            var target = (Map<?, ?>) invocation.consumerExecutorConfig().get(config.get("target"));
            var headers = (Map<?, ?>) target.get("headers");
            var region = (Map<?, ?>) ((List<?>) target.get("regions")).getFirst();
            String result = String.join("|", (String) config.get("method"), (String) target.get("base-url"),
                    (String) headers.get("X-Region"), (String) ((List<?>) region.get("values")).getFirst(),
                    (String) headers.get("Accept"), (String) config.get("path"));
            if (Boolean.TRUE.equals(invocation.input().get("wait"))) {
                awaitWorkedRelease();
            }
            return result;
        }

        private void awaitWorkedRelease() throws IOException, InterruptedException {
            Path release = Path.of("/tmp/loomspan-fixture-worked.release");
            System.out.println("MILESTONE_WORKED_EXECUTOR_STARTED");
            long deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(12);
            try {
                while (System.nanoTime() < deadline) {
                    if (Files.exists(release)) {
                        return;
                    }
                    Thread.sleep(25);
                }
                throw new IllegalStateException("Milestone worked executor gate expired");
            } finally {
                Files.deleteIfExists(release);
            }
        }
    }
}
