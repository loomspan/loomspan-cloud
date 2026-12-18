import java.net.*;
import java.util.*;
import java.util.concurrent.*;

public class Probe {
    static void serve(int port) throws Exception {
        var tcp = new ServerSocket(port);
        Thread.startVirtualThread(() -> {
            try {
                while (true) {
                    var c = tcp.accept();
                    Thread.startVirtualThread(() -> {
                        try (c) {
                            c.setSoTimeout(2000);
                            c.getOutputStream().write(c.getInputStream().read());
                        } catch (Exception ignored) {}
                    });
                }
            } catch (Exception ex) { throw new RuntimeException(ex); }
        });
        for (var nic : Collections.list(NetworkInterface.getNetworkInterfaces())) {
            for (var addr : Collections.list(nic.getInetAddresses())) {
                if (!(addr instanceof Inet4Address)) continue;
                var udp = new DatagramSocket(new InetSocketAddress(addr, port));
                Thread.startVirtualThread(() -> {
                    try {
                        while (true) {
                            var packet = new DatagramPacket(new byte[32], 32);
                            udp.receive(packet);
                            udp.send(packet);
                        }
                    } catch (Exception ex) { throw new RuntimeException(ex); }
                });
            }
        }
    }

    static String attempt(String name, String host, int port, boolean udp) {
        var address = new InetSocketAddress(host, port);
        try {
            if (udp) {
                try (var c = new DatagramSocket()) {
                    c.connect(address);
                    c.setSoTimeout(1300);
                    c.send(new DatagramPacket(new byte[]{42},1));
                    var packet = new DatagramPacket(new byte[1],1);
                    c.receive(packet);
                    return packet.getData()[0] == 42 ? "ok" : "bad";
                }
            }
            try (var c = new Socket()) {
                c.connect(address,1300);
                if (name.startsWith("api")) return "ok"; // transport only
                c.setSoTimeout(1300);
                c.getOutputStream().write(42);
                return c.getInputStream().read() == 42 ? "ok" : "bad";
            }
        } catch (Exception ex) { return ex.getClass().getSimpleName(); }
    }

    public static void main(String[] args) throws Exception {
        if (args[0].equals("serve")) {
            for (int i=1; i<args.length; i++) serve(Integer.parseInt(args[i]));
            System.out.println("listening");
            new CountDownLatch(1).await();
        }
        try (var pool = Executors.newVirtualThreadPerTaskExecutor()) {
            for (String target : args) {
                var fields = target.split(":");
                for (boolean udp : new boolean[]{false,true}) {
                    if (udp && fields[0].startsWith("api")) continue;
                    pool.submit(() -> {
                        String status = attempt(fields[0], fields[1], Integer.parseInt(fields[2]), udp);
                        System.out.println(fields[0]+" "+(udp?"udp":"tcp")+" "+status);
                    });
                }
            }
        }
    }
}
