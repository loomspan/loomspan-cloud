import com.sun.jdi.Bootstrap;
import com.sun.jdi.ClassType;
import com.sun.jdi.ObjectReference;
import com.sun.jdi.ReferenceType;
import com.sun.jdi.StringReference;
import com.sun.jdi.VirtualMachine;
import com.sun.jdi.VMDisconnectedException;
import com.sun.jdi.connect.ListeningConnector;
import com.sun.jdi.event.BreakpointEvent;
import com.sun.jdi.event.ClassPrepareEvent;
import com.sun.jdi.event.VMDeathEvent;
import com.sun.jdi.event.VMDisconnectEvent;
import com.sun.jdi.request.EventRequest;

import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.util.HashSet;
import java.util.Set;

class FinalTraceWriteGate {
    private static final String PACKAGE = "ai.loomspan.internal.runtime.trace.";
    private static final String WRITER = PACKAGE + "NdjsonTraceRecordWriter";

    public static void main(String[] args) throws Exception {
        ListeningConnector listener = Bootstrap.virtualMachineManager().listeningConnectors().stream()
                .filter(connector -> connector.name().equals("com.sun.jdi.SocketListen"))
                .findFirst().orElseThrow();
        var arguments = listener.defaultArguments();
        arguments.get("localAddress").setValue("127.0.0.1");
        arguments.get("port").setValue("0");
        arguments.get("timeout").setValue("45000");
        String address = listener.startListening(arguments);
        System.out.println("LISTENING 127.0.0.1:" + address.substring(address.lastIndexOf(':') + 1));
        System.out.flush();
        VirtualMachine vm;
        try {
            vm = listener.accept(arguments);
        } finally {
            listener.stopListening(arguments);
        }
        var control = new BufferedReader(new InputStreamReader(System.in));
        try {
            if ("arm".equals(control.readLine())) {
                awaitCompletion(vm, control);
            }
        } finally {
            try {
                vm.dispose();
            } catch (VMDisconnectedException ignored) {
                // The fixture already exited.
            }
        }
    }

    private static void awaitCompletion(VirtualMachine vm, BufferedReader control) throws Exception {
        var prepare = vm.eventRequestManager().createClassPrepareRequest();
        prepare.addClassFilter(WRITER);
        prepare.setSuspendPolicy(EventRequest.SUSPEND_EVENT_THREAD);
        prepare.enable();
        Set<ReferenceType> armed = new HashSet<>();
        for (var writer : vm.classesByName(WRITER)) {
            if (writer.isPrepared()) {
                armWriter(vm, writer, armed);
            }
        }
        System.out.println("ARMED");
        System.out.flush();
        while (true) {
            var events = vm.eventQueue().remove();
            try {
                for (var event : events) {
                    if (event instanceof VMDeathEvent || event instanceof VMDisconnectEvent) {
                        throw new IllegalStateException("Engine exited before the final trace append");
                    }
                    if (event instanceof ClassPrepareEvent prepared) {
                        armWriter(vm, prepared.referenceType(), armed);
                    }
                    if (event instanceof BreakpointEvent entry) {
                        String session = completionSession(entry);
                        if (session != null) {
                            System.out.println("TRACE_COMPLETED " + session);
                            System.out.flush();
                            control.readLine();
                            return;
                        }
                    }
                }
            } finally {
                events.resume();
            }
        }
    }

    private static void armWriter(VirtualMachine vm, ReferenceType writer, Set<ReferenceType> armed) {
        if (!armed.add(writer)) {
            return;
        }
        var methods = writer.methodsByName("append", "(Lai/loomspan/internal/core/TraceRecord;)V");
        if (methods.size() != 1 || methods.getFirst().location().codeIndex() != 0) {
            throw new IllegalStateException("Could not locate the exact Framework append entry");
        }
        // A breakpoint at the first bytecode avoids the VM-wide method-entry
        // instrumentation cost while stopping before any real append work.
        var breakpoint = vm.eventRequestManager().createBreakpointRequest(methods.getFirst().location());
        breakpoint.setSuspendPolicy(EventRequest.SUSPEND_EVENT_THREAD);
        breakpoint.enable();
    }

    private static String completionSession(BreakpointEvent entry) throws Exception {
        var thread = entry.thread();
        var record = (ObjectReference) thread.frame(0).getArgumentValues().getFirst();
        var kind = (ObjectReference) record.getValue(record.referenceType().fieldByName("recordType"));
        var enumType = ((ClassType) kind.referenceType()).superclass();
        var name = (StringReference) kind.getValue(enumType.fieldByName("name"));
        if (!name.value().equals("TRACE_COMPLETED")) {
            return null;
        }
        boolean finalizing = thread.frames().stream().anyMatch(frame ->
                frame.location().declaringType().name().equals(PACKAGE + "DefaultExecutionTraceHandle")
                        && frame.location().method().name().equals("finalizeTrace"));
        if (!finalizing) {
            throw new IllegalStateException("Completion append has no finalization frame");
        }
        return ((StringReference) record.getValue(record.referenceType().fieldByName("sessionId"))).value();
    }
}
