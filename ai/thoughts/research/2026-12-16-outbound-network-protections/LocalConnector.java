package lab;

import java.nio.file.Path;
import java.io.IOException;
import jakarta.servlet.ServletException;
import org.apache.catalina.connector.Connector;
import org.apache.catalina.connector.Request;
import org.apache.catalina.connector.Response;
import org.apache.catalina.valves.ValveBase;
import org.apache.tomcat.util.net.SSLHostConfig;
import org.apache.tomcat.util.net.SSLHostConfigCertificate;
import org.springframework.boot.tomcat.TomcatWebServer;
import org.springframework.boot.web.server.servlet.context.ServletWebServerApplicationContext;

/** Added only to the disposable engine. The valve tags requests by connector identity. */
public class LocalConnector {
    private static Connector tcp;
    public static void install(Object ctx, boolean unix) throws Exception {
        var web = (ServletWebServerApplicationContext) ctx;
        var tomcat = ((TomcatWebServer) web.getWebServer()).getTomcat();
        tcp = tomcat.getConnector();
        if (!unix) return;
        var local = new Connector("org.apache.coyote.http11.Http11NioProtocol");
        local.setPort(0);
        local.setSecure(true);
        local.setScheme("https");
        if (!local.setProperty("unixDomainSocketPath", Path.of("probe.sock").toAbsolutePath().toString())
                || !local.setProperty("unixDomainSocketPathPermissions", "rw-------")
                || !local.setProperty("SSLEnabled", "true")) throw new IllegalStateException();
        local.addSslHostConfig(config("server"));
        tomcat.getEngine().getPipeline().addValve(new ValveBase(true) {
            public void invoke(Request req, Response res) throws IOException, ServletException {
                if (req.getConnector() == local) {
                    req.setAttribute("lab.local", Boolean.TRUE);
                    if ("yes".equals(req.getHeader("X-Lab-Guard")) &&
                            (!tcp.getState().isAvailable() ||
                            ((org.apache.coyote.AbstractProtocol<?>) tcp.getProtocolHandler()).isPaused())) {
                        res.setStatus(503);
                        return;
                    }
                }
                getNext().invoke(req, res);
            }
        });
        tomcat.getService().addConnector(local);
        if (!local.getState().isAvailable()) throw new IllegalStateException("local connector unavailable");
    }
    private static SSLHostConfig config(String name) throws Exception {
        var tls = new SSLHostConfig();
        tls.setCertificateVerification("required");
        var trust = java.security.KeyStore.getInstance("PKCS12");
        trust.load(null, null);
        try (var input = java.nio.file.Files.newInputStream(Path.of("ca.crt"))) {
            trust.setCertificateEntry("ca", java.security.cert.CertificateFactory
                    .getInstance("X.509").generateCertificate(input));
        }
        tls.setTrustStore(trust);
        var cert = new SSLHostConfigCertificate(tls, SSLHostConfigCertificate.Type.EC);
        cert.setCertificateFile(Path.of(name+".crt").toAbsolutePath().toString());
        cert.setCertificateKeyFile(Path.of(name+".key").toAbsolutePath().toString());
        tls.addCertificate(cert);
        return tls;
    }
    public static boolean command(String s) throws Exception {
        switch (s) {
            case "wrongdns", "server" -> ((org.apache.coyote.http11.AbstractHttp11Protocol<?>)
                tcp.getProtocolHandler()).addSslHostConfig(config(s), true);
            case "pause" -> tcp.pause();
            case "resume" -> tcp.resume();
            case "stop" -> tcp.stop();
            case "restart" -> tcp.start();
            default -> { return false; }
        }
        System.out.println("TCP lifecycle " + tcp.getState());
        System.out.println(s);
        return true;
    }
}
