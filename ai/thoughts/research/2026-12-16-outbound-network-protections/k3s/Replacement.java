import java.net.*;
import java.nio.charset.StandardCharsets;

// Only the disposable lab's management fixtures send a startup signal here.
public class Replacement {
    public static void main(String[] args) throws Exception {
        try (var listener = new ServerSocket(18082)) {
            System.out.println("listening");
            while (true) {
                try (var c = listener.accept()) {
                    var peer = c.getInetAddress();
                    if (!peer.getHostAddress().startsWith("10.42.")) continue;
                    Thread.startVirtualThread(() -> {
                        var begin = System.nanoTime();
                        for (int i=0; i<12; i++) {
                            long ms = (System.nanoTime()-begin)/1000000;
                            String result = "blocked";
                            try (var socket = new Socket()) {
                                socket.connect(new InetSocketAddress(peer,8080),250);
                                socket.setSoTimeout(500);
                                socket.getOutputStream().write("GET /readyz HTTP/1.0\r\n\r\n".getBytes(StandardCharsets.US_ASCII));
                                result = new String(socket.getInputStream().readNBytes(12), StandardCharsets.US_ASCII);
                            } catch (Exception ignored) {}
                            System.out.println(peer.getHostAddress()+" "+i+" "+ms+" "+result);
                            try { Thread.sleep(150); } catch (InterruptedException e) { return; }
                        }
                    });
                }
            }
        }
    }
}
