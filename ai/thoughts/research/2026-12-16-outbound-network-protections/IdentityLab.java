import ai.loomspan.cloud.engine.ExecutionEngineApplication;
import ai.loomspan.internal.observability.ObservabilityActivationCoordinator;
import java.net.*;
import java.io.*;
import java.nio.file.*;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.availability.*;

/** Test driver inside the engine JVM. Never included in the engine image. */
public class IdentityLab {
    static boolean connects(String address, int port) throws IOException {
        try (var client = new Socket()) {
            client.connect(new InetSocketAddress(address, port), 800);
            return true;
        } catch (ConnectException | SocketTimeoutException expected) {
            return false;
        }
    }

    public static void main(String[] args) throws Exception {
        try (var ctx = SpringApplication.run(ExecutionEngineApplication.class, args);
             var input = new BufferedReader(new InputStreamReader(System.in))) {
            lab.LocalConnector.install(ctx, false);
            var coordinator = ctx.getBean(ObservabilityActivationCoordinator.class);
            var availability = ctx.getBean(ApplicationAvailability.class);
            System.out.println("LAB started");
            for (String cmd; (cmd = input.readLine()) != null;) {
                if (cmd.equals("close")) break;
                String result = switch (cmd) {
                    case "ping" -> {
                        var runtime = coordinator.runtime().orElseThrow();
                        boolean ok = coordinator.enabled() && runtime.instanceId() != null &&
                            runtime.skills().registeredSkillCount() >= 0 &&
                            runtime.activeExecutions().activeCount() >= 0 &&
                            runtime.traces().catalogedTraceCount() >= 0 && runtime.namespaces() != null;
                        yield "runtime=" + ok + " spring=" + availability.getReadinessState();
                    }
                    case "sockets" -> {
                        StringBuilder row = new StringBuilder();
                        for (String ip : new String[]{"127.0.0.1", "127.0.0.2", "::1", "192.0.2.1"})
                            row.append(connects(ip, 8443) ? 'Y' : 'N');
                        row.append(connects("127.0.0.1", 18080) ? 'Y' : 'N');
                        try (var socket = new DatagramSocket()) {
                            for (String ip : new String[]{"127.0.0.1", "::1"}) {
                                try {
                                    socket.send(new DatagramPacket(new byte[]{42}, 1, InetAddress.getByName(ip), 18081));
                                } catch (SocketException rejected) {
                                    // Receiver and firewall counters are the observations.
                                }
                            }
                        }
                        yield row.toString();
                    }
                    case "key" -> {
                        try (var key = Files.newInputStream(Path.of("/run/loomspan/engine-readiness/..data/tls.key"))) {
                            yield "readable";
                        } catch (AccessDeniedException expected) {
                            yield "denied";
                        }
                    }
                    case "refuse", "accept" -> {
                        AvailabilityChangeEvent.publish(ctx, cmd.equals("accept") ?
                            ReadinessState.ACCEPTING_TRAFFIC : ReadinessState.REFUSING_TRAFFIC);
                        yield cmd;
                    }
                    default -> {
                        if (!lab.LocalConnector.command(cmd)) throw new IllegalArgumentException(cmd);
                        yield cmd;
                    }
                };
                System.out.println("LAB " + result);
            }
        }
    }
}
