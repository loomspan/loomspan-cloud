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
import com.sun.jdi.event.EventSet;
import com.sun.jdi.event.VMDeathEvent;
import com.sun.jdi.event.VMDisconnectEvent;
import com.sun.jdi.request.EventRequest;

import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.util.HashMap;
import java.util.HashSet;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;

class FinalTraceWriteGate {
    private static final String PACKAGE = "ai.loomspan.internal.runtime.trace.";
    private static final String WRITER = PACKAGE + "NdjsonTraceRecordWriter";
    private static final String CORE = "ai.loomspan.internal.core.";
    private static final String SESSION = CORE + "LoomspanSession";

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
            if (args.length != 0 && "drain".equals(args[0])) {
                awaitDrainBarriers(vm, control);
            } else if ("arm".equals(control.readLine())) {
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

    private static void awaitDrainBarriers(VirtualMachine vm, BufferedReader control) throws Exception {
        String[] targets = control.readLine().split(" ", -1);
        if (targets.length != 3 || !"arm".equals(targets[0])) throw new IllegalArgumentException("Expected two target skills");
        var held = new ConcurrentHashMap<String, EventSet>();
        Thread.ofVirtual().start(() -> {
            try {
                for (String line; (line = control.readLine()) != null; ) {
                    if (line.equals("stop")) break;
                    var events = held.remove(line);
                    if (events == null) throw new IllegalArgumentException("Unknown barrier " + line);
                    events.resume();
                }
                vm.dispose();
            } catch (Exception ex) {
                ex.printStackTrace(System.err);
                System.exit(1);
            }
        });
        Set<ReferenceType> armed = new HashSet<>();
        for (String name : new String[] { SESSION, WRITER }) {
            var prepare = vm.eventRequestManager().createClassPrepareRequest();
            prepare.addClassFilter(name);
            prepare.setSuspendPolicy(EventRequest.SUSPEND_EVENT_THREAD);
            prepare.enable();
            for (var type : vm.classesByName(name)) {
                if (type.isPrepared()) armDrain(vm, type, armed);
            }
        }
        var sessions = new HashMap<String, String>();
        print("ARMED");
        try {
            while (true) {
                var events = vm.eventQueue().remove();
                boolean parked = false;
                try {
                    for (var event : events) {
                        if (event instanceof VMDeathEvent) throw new IllegalStateException("Engine exited before stopping the gate");
                        if (event instanceof VMDisconnectEvent) return;
                        if (event instanceof ClassPrepareEvent prepared) armDrain(vm, prepared.referenceType(), armed);
                        if (!(event instanceof BreakpointEvent entry)) continue;
                        String key;
                        String detail;
                        if (entry.location().declaringType().name().equals(SESSION)) {
                            var arguments = entry.thread().frame(0).getArgumentValues();
                            String session = ((StringReference) arguments.get(0)).value();
                            String skill = ((StringReference) arguments.get(1)).value();
                            if (!skill.equals(targets[1]) && !skill.equals(targets[2])) continue;
                            var runner = entry.thread().frame(1);
                            if (!runner.location().declaringType().name().equals(CORE + "LoomspanSessionRunner")
                                    || !runner.location().method().name().equals("executeAdmittedRoot")
                                    || runner.getArgumentValues().get(3) == null) {
                                throw new IllegalStateException("Session creation did not follow root claim");
                            }
                            String name = skill.equals(targets[1]) ? "A" : "B";
                            sessions.put(session, name);
                            if (name.equals("B")) continue;
                            var metadata = (ObjectReference) arguments.get(2);
                            String generation = ((StringReference) metadata.getValue(
                                    metadata.referenceType().fieldByName("generationId"))).value();
                            key = "BEFORE_A";
                            detail = session + " " + generation;
                        } else {
                            String session = completionSession(entry);
                            String name = sessions.get(session);
                            if (name == null) continue;
                            key = "FINAL_" + name;
                            detail = session;
                        }
                        if (held.putIfAbsent(key, events) != null) throw new IllegalStateException("Duplicate barrier " + key);
                        parked = true;
                        print(key + " " + detail);
                    }
                } finally {
                    if (!parked) events.resume();
                }
            }
        } catch (VMDisconnectedException ignored) {
            // The test sent the stop command after releasing its barriers.
        }
    }

    private static void print(String line) {
        System.out.println(line);
        System.out.flush();
    }

    private static void armDrain(VirtualMachine vm, ReferenceType type, Set<ReferenceType> armed) {
        if (type.name().equals(WRITER)) {
            armWriter(vm, type, armed);
        } else if (armed.add(type)) {
            var constructors = type.methods().stream().filter(method -> method.isConstructor()).toList();
            if (constructors.size() != 1) {
                throw new IllegalStateException("Could not identify the LoomspanSession constructor: " + constructors);
            }
            var location = constructors.getFirst().locationOfCodeIndex(0);
            if (location == null) throw new IllegalStateException("LoomspanSession constructor has no bytecode entry");
            var breakpoint = vm.eventRequestManager().createBreakpointRequest(location);
            breakpoint.setSuspendPolicy(EventRequest.SUSPEND_EVENT_THREAD);
            breakpoint.enable();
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
