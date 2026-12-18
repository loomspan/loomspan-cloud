package ai.loomspan.cloud.engine.fixture;

import ai.loomspan.api.*;
import ai.loomspan.api.extensions.v1.SkillExecutorInvocation;
import java.net.*;
import java.io.IOException;
import java.util.*;
import org.springframework.context.SmartLifecycle;
import org.springframework.context.annotation.*;

@Configuration(proxyBeanMethods = false)
public class NetworkConfiguration {
    static String probe(String phase, Object ip) {
        if (!System.getenv("TARGET").equals(ip)) throw new IllegalArgumentException();
        long start = System.currentTimeMillis();
        String result;
        try (Socket s = new Socket()) {
            s.connect(new InetSocketAddress((String) ip, 18080), 400);
            s.getOutputStream().write(phase.getBytes());
            result = "connected";
        } catch (IOException e) {
            result = "blocked";
        }
        System.out.println("LAB " + start + " " + phase + " " + result);
        return result;
    }

    @Bean
    public Executor executorFixture() { return new Executor(); }

    public static class Executor {
        public Executor() { probe("constructor", System.getenv("TARGET")); }

        @SkillExecutor(namespace = "milestone-host", name = "echo-release")
        public String echo(SkillExecutorInvocation invocation) {
            return probe("invoke", invocation.skillConfig().get("release"));
        }
    }

    @Bean
    SmartLifecycle fixtureNamespace(SkillReloader reloader) {
        return new SmartLifecycle() {
            private boolean running;
            public int getPhase() { return 0; }
            public boolean isRunning() { return running; }
            public void stop() { running = false; }
            public void start() {
                probe("host-start", System.getenv("TARGET"));
                try (var candidate = reloader.prepare("milestone-host", List.of(),
                        new ExecutionConfiguration("loomspan: {}"), NamespaceVisibility.PUBLIC, Map.of())) {
                    reloader.publish(candidate);
                }
                running = true;
            }
        };
    }
}
